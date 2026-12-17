package soundboard

import (
	"context"
	"errors"
	"log/slog"
	"os/exec"
	"sync"
)

// maxPlaying caps simultaneous effects so button mashing cannot fork-bomb the
// host; extra presses are dropped.
const maxPlaying = 4

var ErrBusy = errors.New("too many sounds at once")

// Player plays a local audio file on the host through PipeWire, as a one-shot
// process separate from the mpv decks (it never touches room state).
type Player struct {
	bin  string
	args []string
	sem  chan struct{}
	log  *slog.Logger

	mu     sync.Mutex
	active map[*exec.Cmd]context.CancelFunc
	epoch  uint64 // bumped by StopAll so presses still downloading never start
}

// NewPlayer prefers pw-play and falls back to mpv. It returns an error when
// neither is installed.
func NewPlayer(log *slog.Logger) (*Player, error) {
	p := &Player{sem: make(chan struct{}, maxPlaying), log: log, active: map[*exec.Cmd]context.CancelFunc{}}
	if bin, err := exec.LookPath("pw-play"); err == nil {
		p.bin = bin
		return p, nil
	}
	if bin, err := exec.LookPath("mpv"); err == nil {
		p.bin, p.args = bin, []string{"--no-video", "--really-quiet", "--no-terminal"}
		return p, nil
	}
	return nil, errors.New("pw-play or mpv not found")
}

// Epoch identifies the current stop generation. Take it before a slow step
// (download) and pass it to PlayAt so a Stop in between cancels the press.
func (p *Player) Epoch() uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.epoch
}

// Play starts file and returns right away. The process is killed when ctx ends.
func (p *Player) Play(ctx context.Context, file string) error {
	return p.PlayAt(ctx, file, p.Epoch())
}

// PlayAt is Play, but it does nothing when StopAll ran after epoch was taken.
func (p *Player) PlayAt(ctx context.Context, file string, epoch uint64) error {
	select {
	case p.sem <- struct{}{}:
	default:
		return ErrBusy
	}
	pctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(pctx, p.bin, append(append([]string{}, p.args...), file)...)

	p.mu.Lock()
	if epoch != p.epoch {
		p.mu.Unlock()
		cancel()
		<-p.sem
		return nil
	}
	if err := cmd.Start(); err != nil {
		p.mu.Unlock()
		cancel()
		<-p.sem
		return err
	}
	p.active[cmd] = cancel
	p.mu.Unlock()

	go func() {
		defer func() { <-p.sem }()
		err := cmd.Wait()
		p.mu.Lock()
		delete(p.active, cmd)
		p.mu.Unlock()
		cancel()
		if err != nil && pctx.Err() == nil {
			p.log.Warn("soundboard play", "err", err)
		}
	}()
	return nil
}

// StopAll kills every sound playing now and cancels presses that are still
// downloading. It returns how many playing sounds it stopped.
func (p *Player) StopAll() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.epoch++
	n := len(p.active)
	for _, cancel := range p.active {
		cancel()
	}
	return n
}
