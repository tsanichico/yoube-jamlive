package hub

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func req(remote, host string, hdr map[string]string) *http.Request {
	r := httptest.NewRequest("GET", "http://"+host+"/ws", nil)
	r.RemoteAddr = remote
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	return r
}

func TestPeerWithoutProxy(t *testing.T) {
	h := &Hub{token: "tok"}
	ip, local := h.peer(req("127.0.0.1:5000", "localhost:8765", nil))
	if ip != "127.0.0.1" || !local {
		t.Errorf("loopback: ip=%q local=%v", ip, local)
	}
	ip, local = h.peer(req("192.168.1.20:5000", "192.168.1.5:8765", nil))
	if ip != "192.168.1.20" || local {
		t.Errorf("lan: ip=%q local=%v", ip, local)
	}
	// headers mean nothing without -behind-proxy
	_, local = h.peer(req("192.168.1.20:5000", "x", map[string]string{"CF-Connecting-IP": "127.0.0.1"}))
	if local {
		t.Error("a spoofed header made a LAN client local")
	}
}

func TestPeerBehindProxy(t *testing.T) {
	h := &Hub{token: "tok", proxy: true}
	cases := []struct {
		name      string
		r         *http.Request
		wantIP    string
		wantLocal bool
	}{
		{"laptop browser", req("127.0.0.1:5000", "localhost:8765", nil), "127.0.0.1", true},
		{"laptop browser by ip", req("127.0.0.1:5000", "127.0.0.1:8765", nil), "127.0.0.1", true},
		{"cloudflare", req("127.0.0.1:5000", "jam.example.com", map[string]string{"CF-Connecting-IP": "203.0.113.7"}), "203.0.113.7", false},
		{"x-forwarded-for last entry wins", req("127.0.0.1:5000", "jam.example.com", map[string]string{"X-Forwarded-For": "1.2.3.4, 203.0.113.9"}), "203.0.113.9", false},
		{"header says loopback", req("127.0.0.1:5000", "jam.example.com", map[string]string{"CF-Connecting-IP": "127.0.0.1"}), "127.0.0.1", false},
		{"proxy without a header, public name", req("127.0.0.1:5000", "jam.example.com", nil), "127.0.0.1", false},
		{"proxy header on a local name", req("127.0.0.1:5000", "localhost:8765", map[string]string{"CF-Connecting-IP": "203.0.113.7"}), "203.0.113.7", false},
	}
	for _, c := range cases {
		ip, local := h.peer(c.r)
		if ip != c.wantIP || local != c.wantLocal {
			t.Errorf("%s: ip=%q local=%v, want %q %v", c.name, ip, local, c.wantIP, c.wantLocal)
		}
	}
}

func TestIsHostBehindProxy(t *testing.T) {
	h := &Hub{token: "tok", proxy: true}
	remote := map[string]string{"CF-Connecting-IP": "203.0.113.7"}
	if h.IsHost(req("127.0.0.1:1", "jam.example.com", remote)) {
		t.Error("a tunnelled visitor is the host")
	}
	r := req("127.0.0.1:1", "jam.example.com", remote)
	r.URL.RawQuery = "token=tok"
	if !h.IsHost(r) {
		t.Error("the host token no longer works through the tunnel")
	}
	r.URL.RawQuery = "token=nope"
	if h.IsHost(r) {
		t.Error("a wrong token made a host")
	}
}

func TestBucket(t *testing.T) {
	b := newBucket(10, 5)
	for i := 0; i < 5; i++ {
		if !b.take() {
			t.Fatalf("burst message %d refused", i)
		}
	}
	if b.take() {
		t.Error("message past the burst accepted")
	}
	time.Sleep(250 * time.Millisecond) // ~2 tokens back
	if !b.take() {
		t.Error("no token after waiting")
	}
}

func TestCrossOriginIsNeverLocal(t *testing.T) {
	for _, proxy := range []bool{false, true} {
		h := &Hub{token: "tok", proxy: proxy, origins: []string{"*.vercel.app"}}
		// the app on a CDN talking to the laptop, or a hostile page calling localhost
		r := req("127.0.0.1:1", "localhost:8765", map[string]string{"Origin": "https://evil.vercel.app"})
		if h.IsHost(r) {
			t.Errorf("proxy=%v: a page from another origin counted as the host", proxy)
		}
		r.URL.RawQuery = "token=tok"
		if !h.IsHost(r) {
			t.Errorf("proxy=%v: the token no longer works cross-origin", proxy)
		}
		// the laptop's own page keeps working
		if !h.IsHost(req("127.0.0.1:1", "localhost:8765", map[string]string{"Origin": "http://localhost:8765"})) {
			t.Errorf("proxy=%v: same-origin page lost host", proxy)
		}
	}
}

func TestOriginAllowed(t *testing.T) {
	h := &Hub{origins: []string{"jam.example.com", "*.vercel.app"}}
	for o, want := range map[string]bool{
		"https://jam.example.com":              true,
		"https://JAM.example.com":              true,
		"https://my-jam.vercel.app":            true,
		"https://evil.example":                 false,
		"https://jam.example.com.evil.example": false,
		"null":                                 false,
		"":                                     false,
	} {
		if got := h.OriginAllowed(o); got != want {
			t.Errorf("OriginAllowed(%q) = %v, want %v", o, got, want)
		}
	}
}

func TestPeerBehindPrivateProxy(t *testing.T) {
	h := &Hub{token: "tok", proxy: true}
	// a platform router on a private address
	ip, local := h.peer(req("10.1.2.3:4000", "jam.example.com", map[string]string{"Fly-Client-IP": "203.0.113.7"}))
	if ip != "203.0.113.7" || local {
		t.Errorf("private proxy with header: ip=%q local=%v", ip, local)
	}
	ip, local = h.peer(req("10.1.2.3:4000", "jam.example.com", map[string]string{"X-Forwarded-For": "9.9.9.9, 203.0.113.8"}))
	if ip != "203.0.113.8" || local {
		t.Errorf("private proxy with X-Forwarded-For: ip=%q local=%v", ip, local)
	}
	ip, local = h.peer(req("100.64.0.9:4000", "jam.example.com", map[string]string{"CF-Connecting-IP": "203.0.113.9"}))
	if ip != "203.0.113.9" || local {
		t.Errorf("CGNAT proxy: ip=%q local=%v", ip, local)
	}
	// a public peer is not a proxy of ours: its headers are not believed
	ip, local = h.peer(req("198.51.100.5:4000", "jam.example.com", map[string]string{"CF-Connecting-IP": "127.0.0.1"}))
	if ip != "198.51.100.5" || local {
		t.Errorf("public peer spoofing a header: ip=%q local=%v", ip, local)
	}
	// without -behind-proxy nothing changes: the peer is the client
	plain := &Hub{token: "tok"}
	if ip, _ := plain.peer(req("10.1.2.3:4000", "x", map[string]string{"CF-Connecting-IP": "203.0.113.7"})); ip != "10.1.2.3" {
		t.Errorf("header believed without -behind-proxy: %q", ip)
	}
}
