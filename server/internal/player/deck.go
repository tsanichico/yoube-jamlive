package player

import "context"

// Deck is what the room needs from a player: mpv on the host machine, or a
// Virtual one that only keeps time (no sound; every guest plays the song on
// their own device).
type Deck interface {
	Run(ctx context.Context)
	Events() <-chan Event
	Load(url string, start float64, paused bool, extra string) (int64, error)
	SetGain(g float64) error
	SetSpeed(v float64) error
	SetProp(name string, v any) error
	SetPause(p bool) error
	Seek(pos float64) error
	SeekExact(pos float64) error
	Stop() error
	TimePos() (float64, error)
	SetDJ(g, prev DJGains) error
}

// DurationHinter is implemented by decks that cannot read a file's length
// themselves: the room tells them before each Load.
type DurationHinter interface {
	Hint(seconds float64)
}

var (
	_ Deck           = (*MPV)(nil)
	_ Deck           = (*Virtual)(nil)
	_ DurationHinter = (*Virtual)(nil)
)
