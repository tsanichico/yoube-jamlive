// Package spectrum measures a whole track as a stream of bar levels, so clients
// can draw a visualizer that follows the song by position. The host decodes the
// audio once; nothing is captured from the speaker, so it works on any OS and
// moves exactly with the song clock, seeks and pauses included.
package spectrum

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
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

	"youbejam/internal/viz"
)

const (
	// Version is the first byte of the data; bump it when the layout or the
	// shaping changes so cached files are measured again.
	Version = 1
	// Bars and FPS are what every frame holds and how many there are per second.
	Bars = viz.SpectrumBars
	FPS  = viz.SpectrumFPS
	// MaxDuration is the longest track analysed (seconds): an hour is about
	// 5.6 MB of frames.
	MaxDuration = 60 * 60

	headerLen  = 8
	timeout    = 4 * time.Minute
	retryAfter = 2 * time.Minute

	// A bar reads full at the track's loud level and empty rangeDB below it;
	// the curve then pushes the middle down so hits stand out of the body.
	rangeDB = 42.0
	curve   = 1.5
)

var (
	// ids become file names, so nothing but YouTube ids gets through
	idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

	// ErrUnavailable means this track has no spectrum.
	ErrUnavailable = errors.New("spectrum is unavailable")
)

// Source opens the audio of a video as a byte stream. The caller closes it.
type Source func(ctx context.Context, videoID string) (io.ReadCloser, error)

// Service analyses tracks in the background, caching results in memory-free
// files on disk and sharing one analysis between concurrent callers.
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
	done chan struct{}
	data []byte
	err  error
}

// NewService caches results as .bin files under dir.
func NewService(ctx context.Context, ffmpegPath string, src Source, dir string, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		ctx:    ctx,
		ffmpeg: ffmpegPath,
		src:    src,
		dir:    dir,
		log:    log.With("component", "spectrum"),
		sem:    make(chan struct{}, 2), // the playing song and the next one
		calls:  map[string]*call{},
		failed: map[string]time.Time{},
	}
}

// Get returns the encoded track (see Encode). duration is its length in
// seconds. Cancelling ctx stops the wait, not the analysis.
func (s *Service) Get(ctx context.Context, videoID string, duration float64) ([]byte, error) {
	if !idRe.MatchString(videoID) || duration <= 0 || duration > MaxDuration {
		return nil, ErrUnavailable
	}
	s.mu.Lock()
	c, running := s.calls[videoID]
	if !running {
		if d := s.load(videoID); d != nil {
			s.mu.Unlock()
			return d, nil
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
		return c.data, c.err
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
	c.data, c.err = s.analyze(videoID, duration)
	if c.err != nil {
		s.log.Info("spectrum failed", "video", videoID, "err", c.err)
		return
	}
	if err := s.save(videoID, c.data); err != nil {
		s.log.Warn("spectrum not saved", "video", videoID, "err", err)
	}
}

func (s *Service) path(videoID string) string { return filepath.Join(s.dir, videoID+".bin") }

func (s *Service) load(videoID string) []byte {
	b, err := os.ReadFile(s.path(videoID))
	if err != nil || !valid(b) {
		return nil
	}
	return b
}

func (s *Service) save(videoID string, b []byte) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	tmp := s.path(videoID) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(videoID))
}

// valid checks the header and that the length matches it.
func valid(b []byte) bool {
	if len(b) < headerLen || b[0] != Version || int(b[1]) != Bars || int(b[2]) != FPS {
		return false
	}
	return len(b) == headerLen+int(binary.LittleEndian.Uint32(b[4:]))*Bars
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

func (s *Service) analyze(videoID string, duration float64) ([]byte, error) {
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
		"-vn", "-ac", "1", "-ar", strconv.Itoa(viz.SpectrumRate), "-f", "s16le", "pipe:1")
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
	db, rerr := Measure(out)
	if rerr != nil {
		_ = cmd.Process.Kill()
	}
	werr := cmd.Wait()
	if err := errors.Join(in.err, rerr, werr); err != nil {
		return nil, fmt.Errorf("decode: %w %s", err, strings.TrimSpace(stderr.String()))
	}
	got := float64(len(db)/Bars) / FPS
	if got < duration*0.9-2 {
		return nil, fmt.Errorf("audio cut short: %.0f of %.0f seconds", got, duration)
	}
	return Encode(db), nil
}

// Measure reads s16le mono audio at viz.SpectrumRate and returns the level of
// every bar in dB, Bars per frame, FPS frames per second. Frame i is the window
// centred on i/FPS seconds, so a bar lines up with the sound it shows rather
// than trailing it by half a window.
func Measure(r io.Reader) ([]float32, error) {
	const half = viz.SpectrumWindow / 2
	br := bufio.NewReaderSize(r, 64<<10)
	sp := viz.NewSpectrum()
	var (
		out    []float32
		frame  [Bars]float32
		pushed = 0
		next   = half // samples needed before frame 0 (its window starts in silence)
		buf    = make([]byte, 8192)
	)
	for {
		n, err := io.ReadFull(br, buf)
		for i := 0; i+1 < n; i += 2 {
			sp.Push(float64(int16(binary.LittleEndian.Uint16(buf[i:]))) / 32768)
			pushed++
			if pushed == next {
				sp.Bars(&frame)
				out = append(out, frame[:]...)
				next += viz.SpectrumHop
			}
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return out, nil
		}
		if err != nil {
			return out, err
		}
	}
}

// Encode turns dB frames into the wire/file layout:
//
//	byte 0     Version
//	byte 1     bars per frame
//	byte 2     frames per second
//	byte 3     0
//	bytes 4-7  frame count, little endian
//	then       count x bars bytes, 0..255, bass to treble
//
// Levels are scaled to the track itself: full at its loud level (the 99th
// percentile, so a stray click does not set it), empty rangeDB below, then
// curved. A silent track is all zeros.
func Encode(db []float32) []byte {
	frames := len(db) / Bars
	out := make([]byte, headerLen+frames*Bars)
	out[0], out[1], out[2] = Version, Bars, FPS
	binary.LittleEndian.PutUint32(out[4:], uint32(frames))
	if frames == 0 {
		return out
	}
	sorted := slices.Clone(db[:frames*Bars])
	slices.Sort(sorted)
	ref := float64(sorted[(len(sorted)-1)*99/100])
	if ref < -90 { // silence
		return out
	}
	for i, v := range db[:frames*Bars] {
		x := math.Max(0, math.Min(1, (float64(v)-(ref-rangeDB))/rangeDB))
		out[headerLen+i] = byte(math.Round(255 * math.Pow(x, curve)))
	}
	return out
}
