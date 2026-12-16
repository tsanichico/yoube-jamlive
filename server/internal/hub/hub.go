// Package hub manages WebSocket clients and relays messages to the room.
package hub

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"youbejam/internal/room"
)

type Hub struct {
	room  *room.Room
	token string
	log   *slog.Logger

	// proxy: the server sits behind a tunnel or reverse proxy on this machine
	// (see peer). origins: extra Origin hosts allowed on the WebSocket.
	proxy   bool
	origins []string

	mu      sync.Mutex
	clients map[string]*client
}

type client struct {
	id     string
	ip     string // "" for the host machine (loopback), which may open many tabs
	send   chan []byte
	cancel context.CancelFunc
}

func New(r *room.Room, hostToken string, log *slog.Logger) *Hub {
	return &Hub{room: r, token: hostToken, log: log.With("component", "hub"), clients: map[string]*client{}}
}

// SetProxy tells the hub that a tunnel or reverse proxy on this machine
// (cloudflared, ngrok, nginx...) forwards the traffic. Every proxied request
// then arrives from loopback, so loopback alone must not mean "the host":
// see peer.
func (h *Hub) SetProxy(on bool) { h.proxy = on }

// SetOrigins allows WebSocket pages served from these hosts (e.g.
// "jam.example.com", patterns like "*.example.com") besides the host the
// request itself was made to.
func (h *Hub) SetOrigins(o []string) { h.origins = o }

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func isLoopback(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// peer says who made the request: the client's IP, and whether it is the host
// machine itself (the browser on this laptop, reached over loopback).
//
// Without a proxy that is the connection's own address. Behind a proxy on this
// machine every client is a loopback connection, so the real address comes
// from the header the proxy sets (CF-Connecting-IP, else the last
// X-Forwarded-For entry, which is the one the proxy itself appended), and a
// loopback connection only counts as the host when it carries no such header
// and was made to a local name: a proxied request names the public host.
func (h *Hub) peer(r *http.Request) (ip string, local bool) {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	local = isLoopback(r.RemoteAddr)
	if h.proxy && !local && isPrivate(ip) {
		// a proxy in front of us on a private network (a platform's router, a
		// Caddy in another container): it is the one that sets the header
		if fwd := forwardedIP(r); fwd != "" {
			return fwd, false
		}
		return ip, false
	}
	if local && crossOrigin(r) {
		// a page served from another site (the app on a CDN, or a hostile page
		// in the host's browser calling localhost) is not the laptop's own page:
		// only the host token makes it the host
		local = false
	} else if h.proxy && local {
		if fwd := forwardedIP(r); fwd != "" {
			return fwd, false
		}
		if !localName(r.Host) {
			return ip, false
		}
	}
	return ip, local
}

// crossOrigin: the request comes from a page of another origin than the one
// it is made to. Browsers always send Origin then; scripts and same-origin GETs
// may not.
func crossOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return false
	}
	u, err := url.Parse(o)
	return err != nil || !strings.EqualFold(u.Host, r.Host)
}

// OriginAllowed: the Origin header names a host allowed by -origins.
func (h *Hub) OriginAllowed(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	for _, p := range h.origins {
		if ok, _ := path.Match(strings.ToLower(strings.TrimSpace(p)), strings.ToLower(u.Host)); ok {
			return true
		}
	}
	return false
}

func isPrivate(ip string) bool {
	p := net.ParseIP(ip)
	return p != nil && (p.IsPrivate() || p.IsLinkLocalUnicast() || isCGNAT(p))
}

// isCGNAT: 100.64.0.0/10, where some platforms put their proxies.
func isCGNAT(ip net.IP) bool {
	v4 := ip.To4()
	return v4 != nil && v4[0] == 100 && v4[1]&0xc0 == 64
}

// ClientIP is the address to rate-limit and log a request under.
func (h *Hub) ClientIP(r *http.Request) string {
	ip, _ := h.peer(r)
	return ip
}

func forwardedIP(r *http.Request) string {
	for _, name := range []string{"CF-Connecting-IP", "Fly-Client-IP"} {
		if v := strings.TrimSpace(r.Header.Get(name)); net.ParseIP(v) != nil {
			return v
		}
	}
	xff := r.Header.Values("X-Forwarded-For")
	if len(xff) == 0 {
		return ""
	}
	parts := strings.Split(strings.Join(xff, ","), ",")
	if v := strings.TrimSpace(parts[len(parts)-1]); net.ParseIP(v) != nil {
		return v
	}
	return ""
}

// localName: the request was made to localhost or a loopback address.
func localName(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// IsHost reports whether the request comes from the host machine or carries
// the host token.
func (h *Hub) IsHost(r *http.Request) bool {
	if _, local := h.peer(r); local {
		return true
	}
	t := r.URL.Query().Get("token")
	return t != "" && subtle.ConstantTimeCompare([]byte(t), []byte(h.token)) == 1
}

func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		// A browser sends the page's Origin: it must be this server's own host
		// (or one listed with -origins), so another site cannot open a socket
		// as the visitor. Clients that send no Origin (scripts) pass.
		OriginPatterns: h.origins,
	})
	if err != nil {
		return
	}
	conn.SetReadLimit(64 * 1024)

	ip, local := h.peer(r)
	ctx, cancel := context.WithCancel(r.Context())
	c := &client{id: newID(), send: make(chan []byte, 128), cancel: cancel}
	if !local {
		c.ip = ip
	}
	h.mu.Lock()
	// One connection per IP: the newest wins, so a phone that reloads or
	// reconnects is never locked out by its own stale socket.
	var old []*client
	for _, o := range h.clients {
		if c.ip != "" && o.ip == c.ip {
			old = append(old, o)
		}
	}
	h.clients[c.id] = c
	h.mu.Unlock()
	for _, o := range old {
		h.closeWith(o, room.Encode("replaced", nil))
	}
	isHost := h.IsHost(r)
	h.log.Info("client connected", "id", c.id, "addr", r.RemoteAddr, "host", isHost)

	defer func() {
		cancel()
		h.mu.Lock()
		delete(h.clients, c.id)
		h.mu.Unlock()
		h.room.Leave(c.id)
		_ = conn.CloseNow()
		h.log.Info("client left", "id", c.id)
	}()

	go h.writeLoop(ctx, conn, c)
	h.room.Join(c.id, isHost, room.ClientInfo{IP: ip, Device: room.ParseDevice(r.UserAgent())})

	// Flood guard: a real client sends a handful of messages a second (a DJ
	// slider drag is the busiest). Past that, messages are dropped, and a
	// socket that keeps flooding is closed. The host machine is exempt.
	limit := newBucket(msgRate, msgBurst)
	over := 0

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var env room.Envelope
		if json.Unmarshal(data, &env) != nil {
			continue
		}
		if env.Type == "ping" {
			// answered here, off the room loop, to keep RTT honest
			var p struct {
				T0 float64 `json:"t0"`
			}
			_ = json.Unmarshal(env.Payload, &p)
			h.trySend(c, room.Encode("pong", map[string]any{"t0": p.T0, "serverTime": time.Now().UnixMilli()}))
			continue
		}
		if c.ip != "" && !limit.take() {
			if over++; over >= msgFlood {
				h.log.Warn("closing a flooding client", "id", c.id, "ip", c.ip)
				_ = conn.Close(websocket.StatusPolicyViolation, "too many messages")
				return
			}
			continue
		}
		h.room.Handle(c.id, env)
	}
}

const (
	msgRate  = 30  // messages per second a client may keep up
	msgBurst = 60  // short bursts above that
	msgFlood = 300 // dropped messages after which the socket is closed
)

// bucket is a token bucket: rate tokens per second up to burst.
type bucket struct {
	rate, burst, tokens float64
	last                time.Time
}

func newBucket(rate, burst float64) *bucket {
	return &bucket{rate: rate, burst: burst, tokens: burst, last: time.Now()}
}

func (b *bucket) take() bool {
	now := time.Now()
	b.tokens = min(b.burst, b.tokens+now.Sub(b.last).Seconds()*b.rate)
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func (h *Hub) writeLoop(ctx context.Context, conn *websocket.Conn, c *client) {
	keepalive := time.NewTicker(20 * time.Second)
	defer keepalive.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = conn.Close(websocket.StatusNormalClosure, "")
			return
		case msg := <-c.send:
			wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Write(wctx, websocket.MessageText, msg)
			cancel()
			if err != nil {
				c.cancel()
				return
			}
		case <-keepalive.C:
			pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := conn.Ping(pctx)
			cancel()
			if err != nil {
				c.cancel()
				return
			}
		}
	}
}

func (h *Hub) trySend(c *client, msg []byte) {
	select {
	case c.send <- msg:
	default:
		h.log.Warn("client too slow, dropping", "id", c.id)
		c.cancel()
	}
}

func (h *Hub) Broadcast(msg []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, c := range h.clients {
		h.trySend(c, msg)
	}
}

// Clients returns how many clients are connected.
func (h *Hub) Clients() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

// BroadcastViz sends band levels (0..100 each) to every client. Unlike
// Broadcast it never drops a slow client: a viz frame is worthless a moment
// later, so a full queue just skips it.
func (h *Hub) BroadcastViz(levels []int) {
	msg := room.Encode("viz", map[string]any{"bands": levels})
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, c := range h.clients {
		select {
		case c.send <- msg:
		default:
		}
	}
}

func (h *Hub) Send(id string, msg []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c, ok := h.clients[id]; ok {
		h.trySend(c, msg)
	}
}

func (h *Hub) Close(id string) {
	h.mu.Lock()
	c, ok := h.clients[id]
	h.mu.Unlock()
	if !ok {
		return
	}
	h.closeWith(c, room.Encode("kicked", nil))
}

// closeWith sends a final notice, then drops the client once the writer has
// had a moment to flush it.
func (h *Hub) closeWith(c *client, notice []byte) {
	h.trySend(c, notice)
	time.AfterFunc(300*time.Millisecond, c.cancel)
}
