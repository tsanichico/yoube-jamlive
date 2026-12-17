// Package soundboard lists short sound effects from myinstants.com (by
// scraping its public pages; there is no official API), caches the mp3 files
// on disk and plays them on the host.
package soundboard

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	listTTL     = 10 * time.Minute
	fetchBudget = 10 * time.Second
	maxCache    = 128
	maxFileSize = 2 << 20 // bytes; meme sounds are tiny, refuse anything bigger
	maxResults  = 60
	maxQuery    = 64
)

// Sound is one button on the soundboard.
type Sound struct {
	Title string `json:"title"`
	Path  string `json:"path"` // /media/sounds/<file>.mp3 on myinstants.com
	// Duration in seconds, read from the cached mp3; 0 (omitted) until the file
	// has been downloaded and measured.
	Duration float64 `json:"duration,omitempty"`
}

// pathRe is the only shape of path the host will download. It keeps clients
// from steering the host to arbitrary URLs.
var pathRe = regexp.MustCompile(`^/media/sounds/[A-Za-z0-9._-]+\.mp3$`)

// ValidPath reports whether p is a downloadable myinstants sound path.
func ValidPath(p string) bool {
	return pathRe.MatchString(p) && !strings.Contains(p, "..")
}

var (
	playRe  = regexp.MustCompile(`onclick="play\('([^']+)'`)
	titleRe = regexp.MustCompile(`class="instant-link[^"]*"[^>]*>([^<]+)<`)
)

// parse extracts the sounds from a myinstants list page.
func parse(page string) []Sound {
	var out []Sound
	seen := map[string]bool{}
	for _, blk := range strings.Split(page, `<div class="instant">`)[1:] {
		pm := playRe.FindStringSubmatch(blk)
		tm := titleRe.FindStringSubmatch(blk)
		if pm == nil || tm == nil || !ValidPath(pm[1]) || seen[pm[1]] {
			continue
		}
		title := strings.TrimSpace(html.UnescapeString(tm[1]))
		if title == "" {
			continue
		}
		seen[pm[1]] = true
		out = append(out, Sound{Title: title, Path: pm[1]})
		if len(out) >= maxResults {
			break
		}
	}
	return out
}

type listEntry struct {
	at     time.Time
	sounds []Sound
}

type Client struct {
	BaseURL string
	HTTP    *http.Client

	dir string // where mp3 files are cached

	mu    sync.Mutex
	lists map[string]listEntry
	files map[string]*fileCall // in-flight downloads, by path
	durs  map[string]float64   // measured length in seconds, by path
}

type fileCall struct {
	done chan struct{}
	file string
	err  error
}

// New returns a client that caches downloads under dir.
func New(dir string) *Client {
	return &Client{
		BaseURL: "https://www.myinstants.com",
		HTTP:    &http.Client{Timeout: fetchBudget},
		dir:     dir,
		lists:   map[string]listEntry{},
		files:   map[string]*fileCall{},
		durs:    map[string]float64{},
	}
}

// List returns trending sounds for an empty query, else search results.
func (c *Client) List(ctx context.Context, q string) ([]Sound, error) {
	q = strings.Join(strings.Fields(q), " ")
	if r := []rune(q); len(r) > maxQuery {
		q = string(r[:maxQuery])
	}
	key := strings.ToLower(q)

	c.mu.Lock()
	if e, ok := c.lists[key]; ok && time.Since(e.at) < listTTL {
		c.mu.Unlock()
		return e.sounds, nil
	}
	c.mu.Unlock()

	u := c.BaseURL + "/en/index/us/"
	if q != "" {
		u = c.BaseURL + "/en/search/?name=" + url.QueryEscape(q)
	}
	body, err := c.get(ctx, u, 2<<20)
	if err != nil {
		return nil, err
	}
	sounds := parse(string(body))
	if sounds == nil {
		sounds = []Sound{}
	}

	c.mu.Lock()
	for k, e := range c.lists {
		if time.Since(e.at) >= listTTL {
			delete(c.lists, k)
		}
	}
	if len(c.lists) >= maxCache {
		c.lists = map[string]listEntry{}
	}
	c.lists[key] = listEntry{at: time.Now(), sounds: sounds}
	c.mu.Unlock()
	return c.withDurations(ctx, sounds), nil
}

const (
	probeWorkers = 4
	probeBudget  = 4 * time.Second
)

// withDurations returns a copy of sounds with Duration filled in. Files not
// measured yet are downloaded and measured by a small pool; it waits at most
// probeBudget, the rest keeps going in the background so the next call has them.
func (c *Client) withDurations(ctx context.Context, sounds []Sound) []Sound {
	out := make([]Sound, len(sounds))
	copy(out, sounds)

	var todo []string
	c.mu.Lock()
	for i := range out {
		if d, ok := c.durs[out[i].Path]; ok {
			out[i].Duration = d
		} else {
			todo = append(todo, out[i].Path)
		}
	}
	c.mu.Unlock()
	if len(todo) == 0 {
		return out
	}

	jobs := make(chan string)
	var wg sync.WaitGroup
	for i := 0; i < probeWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range jobs {
				c.measure(p)
			}
		}()
	}
	go func() {
		for _, p := range todo {
			jobs <- p
		}
		close(jobs)
	}()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()

	select {
	case <-done:
	case <-time.After(probeBudget):
	case <-ctx.Done():
	}

	c.mu.Lock()
	for i := range out {
		if d, ok := c.durs[out[i].Path]; ok {
			out[i].Duration = d
		}
	}
	c.mu.Unlock()
	return out
}

// measure downloads p if needed and records its length. Failures are not
// cached, so a later call retries.
func (c *Client) measure(p string) {
	ctx, cancel := context.WithTimeout(context.Background(), fetchBudget+time.Second)
	defer cancel()
	f, err := c.File(ctx, p)
	if err != nil {
		return
	}
	d, err := mp3Duration(f)
	if err != nil || d <= 0 {
		return
	}
	c.mu.Lock()
	c.durs[p] = d.Seconds()
	c.mu.Unlock()
}

func (c *Client) get(ctx context.Context, u string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64)")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("myinstants: HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("myinstants: response too large")
	}
	return b, nil
}

// File returns the local path of a sound, downloading it on first use.
// Concurrent calls for the same sound share one download.
func (c *Client) File(ctx context.Context, p string) (string, error) {
	if !ValidPath(p) {
		return "", errors.New("invalid sound")
	}
	local := filepath.Join(c.dir, path.Base(p))
	if st, err := os.Stat(local); err == nil && st.Size() > 0 {
		return local, nil
	}

	c.mu.Lock()
	if cl, ok := c.files[p]; ok {
		c.mu.Unlock()
		select {
		case <-cl.done:
			return cl.file, cl.err
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	cl := &fileCall{done: make(chan struct{})}
	c.files[p] = cl
	c.mu.Unlock()

	// detached: one caller giving up must not cancel the others' download
	fctx, cancel := context.WithTimeout(context.Background(), fetchBudget)
	cl.file, cl.err = c.download(fctx, p, local)
	cancel()

	c.mu.Lock()
	delete(c.files, p)
	c.mu.Unlock()
	close(cl.done)
	return cl.file, cl.err
}

func (c *Client) download(ctx context.Context, p, local string) (string, error) {
	b, err := c.get(ctx, c.BaseURL+p, maxFileSize)
	if err != nil {
		return "", err
	}
	if len(b) == 0 {
		return "", errors.New("sound file is empty")
	}
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(c.dir, ".dl-*")
	if err != nil {
		return "", err
	}
	_, werr := tmp.Write(b)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmp.Name())
		return "", errors.Join(werr, cerr)
	}
	if err := os.Rename(tmp.Name(), local); err != nil {
		_ = os.Remove(tmp.Name())
		return "", err
	}
	return local, nil
}
