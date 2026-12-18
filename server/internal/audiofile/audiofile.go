// Package audiofile keeps the audio of the playing and the next song as plain
// files, so a guest can listen on its own device whatever YouTube does: some
// videos refuse to be embedded, and a device may not reach YouTube at all. The
// host downloads the track once with yt-dlp and serves it over HTTP (with
// Range, so the client can seek).
package audiofile

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"youbejam/internal/ytproxy"
)

const (
	// MaxDuration is the longest track fetched (seconds).
	MaxDuration = 2 * 60 * 60

	keepFiles  = 30 // newest files kept on disk
	timeout    = 4 * time.Minute
	retryAfter = 30 * time.Second
	tmpPrefix  = "dl-"
)

var (
	// ids become file names, so nothing but YouTube ids gets through
	idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

	// ErrUnavailable means this track has no audio file.
	ErrUnavailable = errors.New("audio is unavailable")
)

// Service downloads tracks in the background and shares one download between
// concurrent callers.
type Service struct {
	ctx context.Context
	yt  string // yt-dlp
	dir string
	log *slog.Logger
	sem chan struct{}

	mu     sync.Mutex
	calls  map[string]*call
	failed map[string]time.Time
	proxy  string // audio downloads go through it (see package ytproxy)
}

type call struct {
	done chan struct{}
	path string
	err  error
}

// NewService stores files under dir. ytdlpPath is the yt-dlp binary.
func NewService(ctx context.Context, ytdlpPath, dir string, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	s := &Service{
		ctx:    ctx,
		yt:     ytdlpPath,
		dir:    dir,
		log:    log.With("component", "audiofile"),
		sem:    make(chan struct{}, 2), // the playing song and the next one
		calls:  map[string]*call{},
		failed: map[string]time.Time{},
	}
	s.sweepTemp()
	return s
}

// SetProxy sends the downloads through proxy. Call it before the first Get.
func (s *Service) SetProxy(proxy string) { s.proxy = proxy }

// Get returns the path of the track's audio file, downloading it first when
// needed. duration is the track length in seconds. Cancelling ctx stops the
// wait, not the download.
func (s *Service) Get(ctx context.Context, videoID string, duration float64) (string, error) {
	if !idRe.MatchString(videoID) || duration > MaxDuration {
		return "", ErrUnavailable
	}
	s.mu.Lock()
	c, running := s.calls[videoID]
	if !running {
		if p := s.find(videoID); p != "" {
			s.mu.Unlock()
			now := time.Now()
			_ = os.Chtimes(p, now, now) // recently used files outlive the sweep
			return p, nil
		}
		if time.Since(s.failed[videoID]) < retryAfter {
			s.mu.Unlock()
			return "", ErrUnavailable
		}
		c = &call{done: make(chan struct{})}
		s.calls[videoID] = c
		go s.work(videoID, c)
	}
	s.mu.Unlock()
	select {
	case <-c.done:
		return c.path, c.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// Open returns the track's audio file if it is already on disk, without
// downloading anything.
func (s *Service) Open(videoID string) (*os.File, bool) {
	if !idRe.MatchString(videoID) {
		return nil, false
	}
	p := s.find(videoID)
	if p == "" {
		return nil, false
	}
	f, err := os.Open(p)
	return f, err == nil
}

// Prefetch starts the download without waiting for it.
func (s *Service) Prefetch(videoID string, duration float64) {
	go func() {
		ctx, cancel := context.WithTimeout(s.ctx, timeout)
		defer cancel()
		_, _ = s.Get(ctx, videoID, duration)
	}()
}

func (s *Service) work(videoID string, c *call) {
	defer func() {
		s.mu.Lock()
		delete(s.calls, videoID)
		if c.err != nil && s.ctx.Err() == nil {
			s.failed[videoID] = time.Now()
		}
		s.mu.Unlock()
		close(c.done)
	}()
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	case <-s.ctx.Done():
		c.err = s.ctx.Err()
		return
	}
	c.path, c.err = s.download(videoID)
	if c.err != nil {
		s.log.Info("audio download failed", "video", videoID, "err", c.err)
		return
	}
	s.sweep()
}

// download fetches the audio into a temporary name, then renames it, so a
// half-written file is never served.
func (s *Service) download(videoID string) (string, error) {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(s.ctx, timeout)
	defer cancel()
	// m4a (AAC) plays in every browser. No JS runtime: it gives HTTP 403 on
	// the stream URLs, like playback.
	args := append([]string{"--no-warnings", "--ignore-config", "--no-playlist", "--quiet"}, ytproxy.Args(s.proxy)...)
	cmd := exec.CommandContext(ctx, s.yt, append(args,
		"-f", "ba[ext=m4a]/ba", "-o", filepath.Join(s.dir, tmpPrefix+videoID+".%(ext)s"),
		"https://www.youtube.com/watch?v="+videoID)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if i := strings.LastIndex(msg, "ERROR:"); i >= 0 {
			msg = strings.TrimSpace(msg[i+6:])
		}
		if msg == "" {
			msg = err.Error()
		}
		s.removeTemp(videoID)
		return "", errors.New(ytproxy.Redact(msg, s.proxy))
	}
	matches, _ := filepath.Glob(filepath.Join(s.dir, tmpPrefix+videoID+".*"))
	for _, m := range matches {
		ext := filepath.Ext(m)
		if ext == ".part" || ext == ".ytdl" || ext == ".temp" {
			continue
		}
		final := filepath.Join(s.dir, videoID+ext)
		if err := os.Rename(m, final); err != nil {
			return "", err
		}
		s.removeTemp(videoID)
		return final, nil
	}
	s.removeTemp(videoID)
	return "", errors.New("yt-dlp wrote no audio file")
}

// find returns the finished file of a track, "" when there is none.
func (s *Service) find(videoID string) string {
	matches, _ := filepath.Glob(filepath.Join(s.dir, videoID+".*"))
	for _, m := range matches {
		if fi, err := os.Stat(m); err == nil && fi.Mode().IsRegular() && fi.Size() > 0 {
			return m
		}
	}
	return ""
}

func (s *Service) removeTemp(videoID string) {
	matches, _ := filepath.Glob(filepath.Join(s.dir, tmpPrefix+videoID+".*"))
	for _, m := range matches {
		_ = os.Remove(m)
	}
}

// sweepTemp drops downloads a crash left half done.
func (s *Service) sweepTemp() {
	matches, _ := filepath.Glob(filepath.Join(s.dir, tmpPrefix+"*"))
	for _, m := range matches {
		_ = os.Remove(m)
	}
}

// sweep keeps the newest keepFiles files.
func (s *Service) sweep() {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return
	}
	type f struct {
		path string
		at   time.Time
	}
	var files []f
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), tmpPrefix) {
			continue
		}
		if fi, err := e.Info(); err == nil {
			files = append(files, f{filepath.Join(s.dir, e.Name()), fi.ModTime()})
		}
	}
	if len(files) <= keepFiles {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].at.After(files[j].at) })
	for _, old := range files[keepFiles:] {
		_ = os.Remove(old.path)
	}
}
