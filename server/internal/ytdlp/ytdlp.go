// Package ytdlp wraps the yt-dlp CLI for search and metadata lookup.
package ytdlp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
	"youbejam/internal/ytproxy"
)

type Video struct {
	VideoID   string  `json:"videoId"`
	Title     string  `json:"title"`
	Channel   string  `json:"channel"`
	ChannelID string  `json:"channelId"` // "UC…", "" = unknown
	Thumb     string  `json:"thumb"`
	Duration  float64 `json:"duration"` // 0 = unknown / live
	Views     int64   `json:"views"`    // 0 = unknown
	// Uploaded is the upload time in unix seconds, 0 = unknown. Lists (search,
	// playlist, channel) only carry YouTube's "3 years ago", so it is
	// approximate there; Lookup gives the real one.
	Uploaded int64 `json:"uploaded"`
}

// API is another source of search results and video info (the YouTube Data
// API), tried before yt-dlp; any error sends the call on to yt-dlp.
type API interface {
	Search(ctx context.Context, q string, offset, n int) ([]Video, bool, error)
	Playlist(ctx context.Context, id string, max int) (Playlist, error)
	Lookup(ctx context.Context, id string) (Video, error)
}

type Client struct {
	Path      string
	JSRuntime string

	api API // set once at start-up, before the first call (SetAPI)
	// proxy is what audio downloads go through (see package ytproxy); "" = direct.
	proxy string

	mu       sync.Mutex
	cache    map[string]cacheEntry
	plCache  map[string]plEntry
	plsCache map[string]plsEntry
	vuCache  map[string]vuEntry
	vuFlight map[string]*vuCall

	chHits  ttlCache[[]ChannelHit]
	chPages ttlCache[chanPage]
	chInfo  ttlCache[ChannelHit]
	handles ttlCache[string]
}

// ttlCache is a small expiring cache. The zero value is ready to use.
type ttlCache[V any] struct {
	mu sync.Mutex
	m  map[string]ttlItem[V]
}

type ttlItem[V any] struct {
	at time.Time
	v  V
}

func (c *ttlCache[V]) get(key string, ttl time.Duration) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[key]
	if !ok || time.Since(e.at) >= ttl {
		var zero V
		return zero, false
	}
	return e.v, true
}

// put stores v and drops every entry older than ttl.
func (c *ttlCache[V]) put(key string, ttl time.Duration, v V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]ttlItem[V]{}
	}
	for k, e := range c.m {
		if time.Since(e.at) >= ttl {
			delete(c.m, k)
		}
	}
	c.m[key] = ttlItem[V]{at: time.Now(), v: v}
}

// PlaylistHit is one playlist found by keyword search.
type PlaylistHit struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Channel string `json:"channel"`
	Thumb   string `json:"thumb"` // "" = none
}

type plsEntry struct {
	at  time.Time
	res []PlaylistHit
}

type cacheEntry struct {
	at   time.Time
	res  []Video
	more bool
}

// SetAPI puts a, tried first, in front of yt-dlp for Search, Playlist and
// Lookup. Call it before the client is used.
func (c *Client) SetAPI(a API) { c.api = a }

func New(path, jsRuntime string) *Client {
	return &Client{Path: path, JSRuntime: jsRuntime, cache: map[string]cacheEntry{}, plCache: map[string]plEntry{}, plsCache: map[string]plsEntry{}, vuCache: map[string]vuEntry{}, vuFlight: map[string]*vuCall{}}
}

var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// ParseVideoID extracts a YouTube video ID from an ID or URL.
func ParseVideoID(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if idRe.MatchString(s) {
		return s, true
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", false
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	host = strings.TrimPrefix(host, "m.")
	host = strings.TrimPrefix(host, "music.")
	var id string
	switch host {
	case "youtu.be":
		id = strings.Trim(u.Path, "/")
	case "youtube.com", "youtube-nocookie.com":
		if v := u.Query().Get("v"); v != "" {
			id = v
		} else {
			parts := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(parts) >= 2 {
				switch parts[0] {
				case "shorts", "embed", "live", "v":
					id = parts[1]
				}
			}
		}
	}
	if idRe.MatchString(id) {
		return id, true
	}
	return "", false
}

var listRe = regexp.MustCompile(`^[A-Za-z0-9_-]{10,64}$`)

// ParsePlaylistID extracts the playlist ID (the list= query) from a YouTube URL.
func ParsePlaylistID(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", false
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	host = strings.TrimPrefix(host, "m.")
	host = strings.TrimPrefix(host, "music.")
	if host != "youtube.com" && host != "youtu.be" {
		return "", false
	}
	id := u.Query().Get("list")
	if listRe.MatchString(id) {
		return id, true
	}
	return "", false
}

func Thumb(id string) string { return "https://i.ytimg.com/vi/" + id + "/mqdefault.jpg" }

func (c *Client) run(ctx context.Context, args ...string) ([]byte, error) {
	return c.runJS(ctx, true, args...)
}

// runJS runs yt-dlp, passing the JS runtime only when js is set. Stream URLs
// that ffmpeg/mpv will open must be resolved without it (JS-derived URLs give
// HTTP 403 there).
func (c *Client) runJS(ctx context.Context, js bool, args ...string) ([]byte, error) {
	base := []string{"--no-warnings", "--ignore-config"}
	if js && c.JSRuntime != "" {
		base = append(base, "--js-runtimes", c.JSRuntime)
	}
	cmd := exec.CommandContext(ctx, c.Path, append(base, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if i := strings.LastIndex(msg, "ERROR:"); i >= 0 {
			msg = strings.TrimSpace(msg[i+6:])
		}
		if msg == "" {
			msg = err.Error()
		}
		return nil, errors.New(msg)
	}
	return out, nil
}

type rawEntry struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Channel   string  `json:"channel"`
	ChannelID string  `json:"channel_id"`
	Uploader  string  `json:"uploader"`
	Duration  float64 `json:"duration"`
	IsLive    bool    `json:"is_live"`
	LiveStat  string  `json:"live_status"`
	Views     int64   `json:"view_count"`
	Timestamp float64 `json:"timestamp"` // null (live, unknown) decodes as 0
}

func (e rawEntry) video() Video {
	ch := e.Channel
	if ch == "" {
		ch = e.Uploader
	}
	v := Video{VideoID: e.ID, Title: e.Title, Channel: ch, Thumb: Thumb(e.ID), Duration: e.Duration, Views: e.Views}
	if ValidChannelID(e.ChannelID) {
		v.ChannelID = e.ChannelID
	}
	if e.Timestamp > 0 {
		v.Uploaded = int64(e.Timestamp)
	}
	return v
}

// approxDate makes flat lists carry an upload time: yt-dlp turns YouTube's
// "3 years ago" into a timestamp. Without it every flat entry has none.
var approxDate = []string{"--extractor-args", "youtubetab:approximate_date"}

// Search returns up to n results for query q, skipping the first offset.
// more reports that YouTube had a full page, so a later page may exist.
func (c *Client) Search(ctx context.Context, q string, offset, n int) (vids []Video, more bool, err error) {
	q = strings.TrimSpace(q)
	if q == "" || n <= 0 {
		return nil, false, nil
	}
	offset = max(offset, 0)
	key := fmt.Sprintf("%d:%d:%s", n, offset, strings.ToLower(q))
	c.mu.Lock()
	if e, ok := c.cache[key]; ok && time.Since(e.at) < 5*time.Minute {
		c.mu.Unlock()
		return e.res, e.more, nil
	}
	c.mu.Unlock()

	if c.api != nil {
		if vids, more, err := c.api.Search(ctx, q, offset, n); err == nil {
			return vids, more, nil
		}
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	args := append([]string{"--flat-playlist", "-J"}, approxDate...)
	if offset > 0 {
		// yt-dlp pages through YouTube's continuations itself; the skipped
		// entries cost about one extra request, not a full re-run.
		args = append(args, "--playlist-items", fmt.Sprintf("%d-%d", offset+1, offset+n))
	}
	out, err := c.run(ctx, append(args, fmt.Sprintf("ytsearch%d:%s", offset+n, q))...)
	if err != nil {
		return nil, false, err
	}
	var res struct {
		Entries []rawEntry `json:"entries"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, false, err
	}
	vids = make([]Video, 0, len(res.Entries))
	for _, e := range res.Entries {
		if !idRe.MatchString(e.ID) {
			continue // channels/playlists
		}
		vids = append(vids, e.video())
	}
	more = len(res.Entries) >= n
	c.mu.Lock()
	for k, e := range c.cache {
		if time.Since(e.at) > 5*time.Minute {
			delete(c.cache, k)
		}
	}
	c.cache[key] = cacheEntry{at: time.Now(), res: vids, more: more}
	c.mu.Unlock()
	return vids, more, nil
}

type rawThumb struct {
	URL    string  `json:"url"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type rawHit struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Channel    string     `json:"channel"`
	Uploader   string     `json:"uploader"`
	Handle     string     `json:"uploader_id"`            // "@name" on channels
	Subs       float64    `json:"channel_follower_count"` // null decodes as 0
	Thumbnails []rawThumb `json:"thumbnails"`
}

// parsePlaylistHits keeps playlist entries (PL…/RD… IDs) of a flat search page
// and drops videos/channels.
func parsePlaylistHits(out []byte, n int) ([]PlaylistHit, error) {
	var res struct {
		Entries []rawHit `json:"entries"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, err
	}
	hits := make([]PlaylistHit, 0, n)
	for _, e := range res.Entries {
		if idRe.MatchString(e.ID) || !listRe.MatchString(e.ID) || e.Title == "" {
			continue
		}
		ch := e.Channel
		if ch == "" {
			ch = e.Uploader
		}
		h := PlaylistHit{ID: e.ID, Title: e.Title, Channel: ch}
		if k := len(e.Thumbnails); k > 0 {
			h.Thumb = e.Thumbnails[k-1].URL
		}
		hits = append(hits, h)
		if len(hits) == n {
			break
		}
	}
	return hits, nil
}

// SearchPlaylists returns up to n playlists matching q (YouTube's playlist filter).
func (c *Client) SearchPlaylists(ctx context.Context, q string, n int) ([]PlaylistHit, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, nil
	}
	key := fmt.Sprintf("%d:%s", n, strings.ToLower(q))
	c.mu.Lock()
	if e, ok := c.plsCache[key]; ok && time.Since(e.at) < 5*time.Minute {
		c.mu.Unlock()
		return e.res, nil
	}
	c.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := c.run(ctx, "--flat-playlist", "-J", "--playlist-end", fmt.Sprint(n+4),
		"https://www.youtube.com/results?search_query="+url.QueryEscape(q)+"&sp=EgIQAw%253D%253D")
	if err != nil {
		return nil, err
	}
	hits, err := parsePlaylistHits(out, n)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	for k, e := range c.plsCache {
		if time.Since(e.at) > 5*time.Minute {
			delete(c.plsCache, k)
		}
	}
	c.plsCache[key] = plsEntry{at: time.Now(), res: hits}
	c.mu.Unlock()
	return hits, nil
}

type Playlist struct {
	ID    string  `json:"id"`
	Title string  `json:"title"`
	Items []Video `json:"-"`
}

type plEntry struct {
	at time.Time
	pl Playlist
}

// Playlist returns up to max playable entries of a playlist (or mix).
func (c *Client) Playlist(ctx context.Context, id string, max int) (Playlist, error) {
	key := fmt.Sprintf("%d:%s", max, id)
	c.mu.Lock()
	if e, ok := c.plCache[key]; ok && time.Since(e.at) < 5*time.Minute {
		c.mu.Unlock()
		return e.pl, nil
	}
	c.mu.Unlock()

	if c.api != nil {
		if pl, err := c.api.Playlist(ctx, id, max); err == nil {
			return pl, nil
		}
	}

	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	out, err := c.run(ctx, append([]string{"--flat-playlist", "-J", "--playlist-end", fmt.Sprint(max)},
		append(approxDate, "https://www.youtube.com/playlist?list="+id)...)...)
	if err != nil {
		return Playlist{}, err
	}
	var res struct {
		Title   string     `json:"title"`
		Entries []rawEntry `json:"entries"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return Playlist{}, err
	}
	pl := Playlist{ID: id, Title: res.Title, Items: make([]Video, 0, len(res.Entries))}
	for _, e := range res.Entries {
		if !idRe.MatchString(e.ID) || unavailable(e.Title) {
			continue
		}
		pl.Items = append(pl.Items, e.video())
	}
	c.mu.Lock()
	for k, e := range c.plCache {
		if time.Since(e.at) > 5*time.Minute {
			delete(c.plCache, k)
		}
	}
	c.plCache[key] = plEntry{at: time.Now(), pl: pl}
	c.mu.Unlock()
	return pl, nil
}

func unavailable(title string) bool {
	switch title {
	case "[Private video]", "[Deleted video]", "[Unavailable video]":
		return true
	}
	return false
}

// Lookup fetches metadata for a single video.
func (c *Client) Lookup(ctx context.Context, id string) (Video, error) {
	if c.api != nil {
		if v, err := c.api.Lookup(ctx, id); err == nil {
			return v, nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	out, err := c.run(ctx, "-J", "--no-playlist", "--skip-download", "https://www.youtube.com/watch?v="+id)
	if err != nil {
		return Video{}, err
	}
	var e rawEntry
	if err := json.Unmarshal(out, &e); err != nil {
		return Video{}, err
	}
	if e.ID == "" {
		e.ID = id
	}
	v := e.video()
	if e.IsLive || e.LiveStat == "is_live" {
		v.Duration = 0
	}
	return v, nil
}

// AudioStream starts yt-dlp downloading the best audio stream of a video to a
// pipe. Going through yt-dlp (rather than handing its URL to ffmpeg) keeps the
// headers some YouTube clients demand; a bare URL gives ffmpeg HTTP 403. No JS
// runtime, like playback. Close stops the download.
func (c *Client) AudioStream(ctx context.Context, id string) (io.ReadCloser, error) {
	if !idRe.MatchString(id) {
		return nil, errors.New("invalid video id")
	}
	args := append([]string{"--no-warnings", "--ignore-config", "--no-playlist", "--quiet"}, ytproxy.Args(c.proxy)...)
	cmd := exec.CommandContext(ctx, c.Path, append(args, "-f", "ba/b", "-o", "-", "https://www.youtube.com/watch?v="+id)...)
	s, err := startStream(cmd)
	if s != nil {
		s.proxy = c.proxy
	}
	return s, err
}

// SetDownloadProxy sends audio downloads (not search or song info) through
// proxy. Call it at start-up, before the first download.
func (c *Client) SetDownloadProxy(raw string) error {
	p, err := ytproxy.Parse(raw)
	if err != nil {
		return err
	}
	c.proxy = p
	return nil
}

// startStream starts cmd with its stdout as the stream.
func startStream(cmd *exec.Cmd) (*audioStream, error) {
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &audioStream{r: out, cmd: cmd, stderr: stderr}, nil
}

type audioStream struct {
	r      io.Reader
	cmd    *exec.Cmd
	stderr *bytes.Buffer
	once   sync.Once
	werr   error  // what wait got, set inside once
	proxy  string // taken out of error texts
}

// wait reaps yt-dlp exactly once. Read (at EOF) and Close often get here at
// the same moment from different goroutines: closing kills the download, which
// ends a read blocked on it. exec.Cmd.Wait must never run twice at once: the
// second call blocks forever, and that froze bpm workers for good.
func (a *audioStream) wait() error {
	a.once.Do(func() { a.werr = a.cmd.Wait() })
	return a.werr
}

func (a *audioStream) Read(p []byte) (int, error) {
	n, err := a.r.Read(p)
	if err == io.EOF {
		// distinguish a finished download from a failed one
		if werr := a.wait(); werr != nil {
			msg := strings.TrimSpace(a.stderr.String())
			if i := strings.LastIndex(msg, "ERROR:"); i >= 0 {
				msg = strings.TrimSpace(msg[i+6:])
			}
			if msg == "" {
				msg = werr.Error()
			}
			return n, errors.New(ytproxy.Redact(msg, a.proxy))
		}
	}
	return n, err
}

// Close stops the download. Killing a process that already ended is harmless.
func (a *audioStream) Close() error {
	_ = a.cmd.Process.Kill()
	_ = a.wait()
	return nil
}

const (
	videoURLTTL   = 20 * time.Minute
	videoURLCap   = 256
	videoURLLimit = 30 * time.Second
)

type vuEntry struct {
	at  time.Time
	url string
}

type vuCall struct {
	done chan struct{}
	url  string
	err  error
}

// VideoURL resolves a direct, muted-playable (video-only is fine) stream URL
// for a <video> element. Resolved without the JS runtime (JS-derived URLs give
// HTTP 403). Results are cached for 20 minutes (googlevideo URLs expire);
// errors are not cached. Concurrent calls for one id share a single yt-dlp run.
func (c *Client) VideoURL(ctx context.Context, id string) (string, error) {
	if !idRe.MatchString(id) {
		return "", errors.New("invalid video id")
	}
	c.mu.Lock()
	if e, ok := c.vuCache[id]; ok && time.Since(e.at) < videoURLTTL {
		c.mu.Unlock()
		return e.url, nil
	}
	if cl, ok := c.vuFlight[id]; ok {
		c.mu.Unlock()
		select {
		case <-cl.done:
			return cl.url, cl.err
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	cl := &vuCall{done: make(chan struct{})}
	c.vuFlight[id] = cl
	c.mu.Unlock()

	// Detached from the caller's context: one client leaving must not cancel
	// the lookup the others are waiting on.
	fctx, cancel := context.WithTimeout(context.Background(), videoURLLimit)
	cl.url, cl.err = c.fetchVideoURL(fctx, id)
	cancel()

	c.mu.Lock()
	if cl.err == nil {
		for k, e := range c.vuCache {
			if time.Since(e.at) >= videoURLTTL {
				delete(c.vuCache, k)
			}
		}
		if len(c.vuCache) >= videoURLCap {
			c.vuCache = map[string]vuEntry{}
		}
		c.vuCache[id] = vuEntry{at: time.Now(), url: cl.url}
	}
	delete(c.vuFlight, id)
	c.mu.Unlock()
	close(cl.done)
	return cl.url, cl.err
}

func (c *Client) fetchVideoURL(ctx context.Context, id string) (string, error) {
	out, err := c.runJS(ctx, false, "-g", "--no-playlist",
		// the client plays it muted, and without a JS runtime YouTube offers no
		// muted+audio mp4, so ask for video-only (avc1 plays in every browser)
		"-f", "bv*[ext=mp4][vcodec^=avc1][protocol^=http][height<=480]/bv*[ext=mp4][height<=480]/bv*[height<=480]/best[height<=480]",
		"https://www.youtube.com/watch?v="+id)
	if err != nil {
		return "", err
	}
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "http") {
			return l, nil
		}
	}
	return "", errors.New("yt-dlp did not return a video URL")
}
