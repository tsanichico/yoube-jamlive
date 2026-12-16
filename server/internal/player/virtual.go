package player

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrNoFile is returned by TimePos when nothing is loaded.
var ErrNoFile = errors.New("no file loaded")

// Virtual is a Deck without audio: it keeps the position of a track like mpv
// would (play, pause, seek, speed, end of file) so the room clock runs on a
// server with no sound card. The sound comes from every guest's own device,
// which follows this clock.
type Virtual struct {
	events chan Event

	mu       sync.Mutex
	loaded   bool
	paused   bool
	pos      float64   // position at `at`
	at       time.Time // when pos was taken
	speed    float64
	duration float64 // 0 = unknown, never ends
	hint     float64 // duration for the next Load
	entry    int64
	end      *time.Timer
}

func NewVirtual() *Virtual {
	return &Virtual{events: make(chan Event, 256), speed: 1, paused: true}
}

func (v *Virtual) Events() <-chan Event { return v.events }

// Run announces the deck, like mpv does once its IPC is up, and then idles.
func (v *Virtual) Run(ctx context.Context) {
	v.emit(Event{Event: "ready"})
	<-ctx.Done()
	v.mu.Lock()
	v.stopTimer()
	v.mu.Unlock()
}

func (v *Virtual) Hint(seconds float64) {
	v.mu.Lock()
	v.hint = seconds
	v.mu.Unlock()
}

func (v *Virtual) emit(ev Event) {
	select {
	case v.events <- ev:
	default:
	}
}

// now is the position right now. Call with mu held.
func (v *Virtual) now() float64 {
	p := v.pos
	if v.loaded && !v.paused {
		p += time.Since(v.at).Seconds() * v.speed
	}
	if v.duration > 0 && p > v.duration {
		p = v.duration
	}
	return p
}

func (v *Virtual) stopTimer() {
	if v.end != nil {
		v.end.Stop()
		v.end = nil
	}
}

// arm schedules the end of the file. Call with mu held, after any change of
// position, pause state or speed.
func (v *Virtual) arm() {
	v.stopTimer()
	if !v.loaded || v.paused || v.duration <= 0 || v.speed <= 0 {
		return
	}
	left := (v.duration - v.now()) / v.speed
	entry := v.entry
	v.end = time.AfterFunc(time.Duration(max(left, 0)*float64(time.Second)), func() {
		v.mu.Lock()
		if v.entry != entry || !v.loaded {
			v.mu.Unlock()
			return
		}
		v.loaded = false
		v.pos = v.duration
		v.mu.Unlock()
		v.emit(Event{Event: "end-file", Reason: "eof", PlaylistEntry: entry})
	})
}

// Load starts the file at start. The url is not opened: the room has the
// song's length from its search, passed by Hint.
func (v *Virtual) Load(_ string, start float64, paused bool, _ string) (int64, error) {
	v.mu.Lock()
	v.entry++
	entry := v.entry
	v.loaded, v.paused = true, paused
	v.pos, v.at = max(start, 0), time.Now()
	v.duration = v.hint
	v.arm()
	v.mu.Unlock()
	v.emit(Event{Event: "start-file", PlaylistEntry: entry})
	// mpv answers playback-restart once the first audio is ready
	go func() {
		time.Sleep(30 * time.Millisecond)
		v.mu.Lock()
		ok := v.entry == entry && v.loaded
		if ok && !v.paused {
			v.at = time.Now() // the clock starts when playback does
		}
		v.mu.Unlock()
		if ok {
			v.emit(Event{Event: "playback-restart"})
		}
	}()
	return entry, nil
}

func (v *Virtual) SetPause(p bool) error {
	v.mu.Lock()
	if v.loaded && v.paused != p {
		v.pos, v.at = v.now(), time.Now()
		v.paused = p
		v.arm()
	} else {
		v.paused = p
	}
	v.mu.Unlock()
	v.emit(Event{Event: "property-change", Name: "pause", Data: boolJSON(p)})
	return nil
}

func (v *Virtual) Seek(pos float64) error {
	v.mu.Lock()
	if !v.loaded {
		v.mu.Unlock()
		return ErrNoFile
	}
	if v.duration > 0 {
		pos = min(pos, v.duration)
	}
	v.pos, v.at = max(pos, 0), time.Now()
	v.arm()
	v.mu.Unlock()
	v.emit(Event{Event: "seek"})
	v.emit(Event{Event: "playback-restart"})
	return nil
}

func (v *Virtual) SeekExact(pos float64) error { return v.Seek(pos) }

func (v *Virtual) SetSpeed(s float64) error {
	v.mu.Lock()
	v.pos, v.at = v.now(), time.Now()
	v.speed = max(0.25, min(4, s))
	v.arm()
	v.mu.Unlock()
	return nil
}

func (v *Virtual) Stop() error {
	v.mu.Lock()
	v.loaded = false
	v.stopTimer()
	v.mu.Unlock()
	return nil
}

func (v *Virtual) TimePos() (float64, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.loaded {
		return 0, ErrNoFile
	}
	return v.now(), nil
}

// no sound here: nothing to mix, filter or switch
func (v *Virtual) SetGain(float64) error     { return nil }
func (v *Virtual) SetProp(string, any) error { return nil }
func (v *Virtual) SetDJ(_, _ DJGains) error  { return nil }

func boolJSON(b bool) []byte {
	if b {
		return []byte("true")
	}
	return []byte("false")
}
