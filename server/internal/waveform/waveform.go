// Package waveform measures the loudness shape of a whole track so clients can
// draw it as the seek bar.
package waveform

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// Bins is the number of points per track, enough for the widest seek bar.
	Bins = 800
	// MaxDuration is the longest track analysed (seconds).
	MaxDuration = 2 * 60 * 60

	sampleRate   = 8000
	frameSamples = sampleRate / 20 // 50 ms
	timeout      = 4 * time.Minute
	retryAfter   = 2 * time.Minute
)

var (
	// ids become file names, so nothing but YouTube ids gets through
	idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

	// ErrUnavailable means this track has no waveform.
	ErrUnavailable = errors.New("waveform is unavailable")
)

// Source opens the audio of a video as a byte stream. The caller closes it.
type Source func(ctx context.Context, videoID string) (io.ReadCloser, error)

// Service analyses tracks in the background, caching results in memory and on
// disk and sharing one analysis between concurrent callers.
type Service struct {
	ctx    context.Context
	ffmpeg string
	src    Source
	dir    string
	log    *slog.Logger
	sem    chan struct{}

	mu     sync.Mutex
	calls  map[string]*call
	failed map[string]time.Time
}

type call struct {
	done  chan struct{}
	peaks []int
	err   error
}

// NewService caches results as JSON files under dir.
func NewService(ctx context.Context, ffmpegPath string, src Source, dir string, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		ctx:    ctx,
		ffmpeg: ffmpegPath,
		src:    src,
		dir:    dir,
		log:    log.With("component", "waveform"),
		sem:    make(chan struct{}, 2), // the playing song and the next one
		calls:  map[string]*call{},
		failed: map[string]time.Time{},
	}
}

// Get returns Bins levels (0..100) for the track. duration is its length in
// seconds. Cancelling ctx stops the wait, not the analysis.
func (s *Service) Get(ctx context.Context, videoID string, duration float64) ([]int, error) {
	if !idRe.MatchString(videoID) || duration <= 0 || duration > MaxDuration {
		return nil, ErrUnavailable
	}
	s.mu.Lock()
	c, running := s.calls[videoID]
	if !running {
		if p := s.load(videoID); p != nil {
			s.mu.Unlock()
			return p, nil
		}
		if time.Since(s.failed[videoID]) < retryAfter {
			s.mu.Unlock()
			return nil, ErrUnavailable
		}
		c = &call{done: make(chan struct{})}
		s.calls[videoID] = c
		go s.work(videoID, duration, c)
	}
	s.mu.Unlock()
	select {
	case <-c.done:
		return c.peaks, c.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Service) work(videoID string, duration float64, c *call) {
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
	c.peaks, c.err = s.analyze(videoID, duration)
	if c.err != nil {
		s.log.Info("waveform failed", "video", videoID, "err", c.err)
		return
	}
	if err := s.save(videoID, c.peaks); err != nil {
		s.log.Warn("waveform not saved", "video", videoID, "err", err)
	}
}

func (s *Service) path(videoID string) string { return filepath.Join(s.dir, videoID+".json") }

func (s *Service) load(videoID string) []int {
	b, err := os.ReadFile(s.path(videoID))
	if err != nil {
		return nil
	}
	var p []int
	if json.Unmarshal(b, &p) != nil || len(p) != Bins {
		return nil
	}
	return p
}

func (s *Service) save(videoID string, p []int) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	tmp := s.path(videoID) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(videoID))
}

// errReader remembers why a stream ended, so a broken download is not mistaken
// for a short track.
type errReader struct {
	r   io.Reader
	err error
}

func (e *errReader) Read(p []byte) (int, error) {
	n, err := e.r.Read(p)
	if err != nil && err != io.EOF {
		e.err = err
	}
	return n, err
}

func (s *Service) analyze(videoID string, duration float64) ([]int, error) {
	ctx, cancel := context.WithTimeout(s.ctx, timeout)
	defer cancel()
	rc, err := s.src(ctx, videoID)
	if err != nil {
		return nil, fmt.Errorf("audio: %w", err)
	}
	defer rc.Close()
	in := &errReader{r: rc}

	cmd := exec.CommandContext(ctx, s.ffmpeg, "-v", "error", "-nostdin",
		"-t", strconv.Itoa(MaxDuration), "-i", "pipe:0",
		"-vn", "-ac", "1", "-ar", strconv.Itoa(sampleRate), "-f", "s16le", "pipe:1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdin = in
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	frames, rerr := energies(out)
	if rerr != nil {
		_ = cmd.Process.Kill()
	}
	werr := cmd.Wait()
	if err := errors.Join(in.err, rerr, werr); err != nil {
		return nil, fmt.Errorf("decode: %w %s", err, strings.TrimSpace(stderr.String()))
	}
	got := float64(len(frames)) * frameSamples / sampleRate
	if got < duration*0.9-2 {
		return nil, fmt.Errorf("audio cut short: %.0f of %.0f seconds", got, duration)
	}
	return shape(frames, Bins), nil
}

// energies returns the mean square of each 50 ms frame of s16le mono audio.
func energies(r io.Reader) ([]float64, error) {
	br := bufio.NewReaderSize(r, 64<<10)
	buf := make([]byte, frameSamples*2)
	var out []float64
	for {
		n, err := io.ReadFull(br, buf)
		if n >= 2 {
			var sum float64
			for i := 0; i+1 < n; i += 2 {
				v := float64(int16(binary.LittleEndian.Uint16(buf[i:]))) / 32768
				sum += v * v
			}
			out = append(out, sum/float64(n/2))
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return out, nil
		}
		if err != nil {
			return out, err
		}
	}
}

// shape turns frame energies into bins levels 0..100. RMS rather than peaks
// (loud masters peak almost everywhere), scaled to the track's own loud parts,
// with the contrast raised so verses, drops and breaks stand apart.
func shape(frames []float64, bins int) []int {
	out := make([]int, bins)
	if len(frames) == 0 {
		return out
	}
	rms := make([]float64, bins)
	for i := range rms {
		a := i * len(frames) / bins
		b := max(a+1, (i+1)*len(frames)/bins)
		var sum float64
		for _, e := range frames[a:b] {
			sum += e
		}
		rms[i] = math.Sqrt(sum / float64(b-a))
	}
	sorted := slices.Clone(rms)
	slices.Sort(sorted)
	ref := sorted[(len(sorted)-1)*98/100]
	if ref < 1e-4 { // silence
		return out
	}
	for i, v := range rms {
		out[i] = int(math.Round(100 * math.Pow(math.Min(1, v/ref), 1.6)))
	}
	return out
}
