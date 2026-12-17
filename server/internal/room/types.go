package room

import "encoding/json"

type Item struct {
	ID       string  `json:"id"`
	VideoID  string  `json:"videoId"`
	Title    string  `json:"title"`
	Channel  string  `json:"channel"`
	Thumb    string  `json:"thumb"`
	Duration float64 `json:"duration"` // seconds, 0 = unknown/live
	AddedBy  string  `json:"addedBy"`
	Views    int64   `json:"views"` // 0 = unknown
	// BPM is the detected tempo, 0 = unknown (not detected yet, or not confident).
	BPM float64 `json:"bpm,omitempty"`
	// ChannelID ("UC…") makes the channel name a link; "" = unknown (items
	// queued before this existed).
	ChannelID string `json:"channelId,omitempty"`
	// Uploaded is the upload time in unix seconds, 0 = unknown. Approximate
	// unless the item was added by link (see ytdlp.Video).
	Uploaded int64 `json:"uploaded,omitempty"`
}

// Clock: playback position Pos (seconds) at server time At (unix ms).
// While status is "playing", clients extrapolate: Pos + Rate*(now-At)/1000.
// Rate is mpv's playback speed while a BPM-sync tempo shift is running; 0
// means 1.
type Clock struct {
	Pos  float64 `json:"pos"`
	At   int64   `json:"at"`
	Rate float64 `json:"rate,omitempty"`
}

type Status string

const (
	StatusIdle    Status = "idle"
	StatusLoading Status = "loading"
	StatusPlaying Status = "playing"
	StatusPaused  Status = "paused"
)

type Volume struct {
	Available bool `json:"available"`
	Level     int  `json:"level"`
	Muted     bool `json:"muted"`
}

type EQ struct {
	Available bool      `json:"available"`
	Presets   []string  `json:"presets"`
	Preset    string    `json:"preset"`
	Bands     []float64 `json:"bands"`
	Freqs     []float64 `json:"freqs"`
	MaxGain   float64   `json:"maxGain"`
	Bypass    bool      `json:"bypass"`
}

// DJEQ is the DJ-mixer style 3-band EQ, applied on the mpv decks (music
// only, unlike EQ which is EasyEffects on all host audio). Gains are dB in
// Min..Max; a kill flag silences that band regardless of its gain.
type DJEQ struct {
	Available bool    `json:"available"`
	Low       float64 `json:"low"`
	Mid       float64 `json:"mid"`
	High      float64 `json:"high"`
	KillLow   bool    `json:"killLow"`
	KillMid   bool    `json:"killMid"`
	KillHigh  bool    `json:"killHigh"`
	Min       float64 `json:"min"`
	Max       float64 `json:"max"`
}

type Locks struct {
	Playback bool `json:"playback"`
	Queue    bool `json:"queue"`
	Volume   bool `json:"volume"`
	EQ       bool `json:"eq"`
	Sound    bool `json:"sound"`
	Chat     bool `json:"chat"`
}

// Vote is a guest's playback command waiting for the room's approval.
type Vote struct {
	ID     string `json:"id"`
	Action string `json:"action"` // the command type, e.g. "next"
	By     string `json:"by"`     // proposer's name
	Title  string `json:"title"`  // track acted on
	// Pos is the seek target in seconds (0 for other actions).
	Pos       float64  `json:"pos"`
	Yes       []string `json:"yes"` // member ids
	No        []string `json:"no"`
	Needed    int      `json:"needed"`    // yes votes required to pass
	ExpiresAt int64    `json:"expiresAt"` // server unix ms
}

type Member struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	IsHost bool   `json:"isHost"`
}

type State struct {
	Queue   []Item   `json:"queue"`
	Current *Item    `json:"current"`
	Status  Status   `json:"status"`
	Clock   Clock    `json:"clock"`
	Volume  Volume   `json:"volume"`
	EQ      EQ       `json:"eq"`
	DJ      DJEQ     `json:"dj"`
	Locks   Locks    `json:"locks"`
	Members []Member `json:"members"`
	History []Item   `json:"history"`
	// Crossfade is the fade length in seconds between tracks, 0 = off.
	Crossfade int `json:"crossfade"`
	// BPMSync tempo-matches the next track to the current one during an
	// automatic crossfade, then eases back to normal speed.
	BPMSync bool `json:"bpmSync"`
	// NextSync is the speed ratio the next queue item will get when the
	// automatic crossfade starts; null when no tempo shift will be applied.
	NextSync *float64 `json:"nextSync"`
	// BeatSync is true for as long as the current track is the one that was
	// lined up beat to beat with the song before it (cleared when another
	// track loads or playback stops), so clients can show it.
	BeatSync bool `json:"beatSync"`
	// Headless: the server has no sound of its own (no mpv). The room clock
	// runs on a virtual player and every guest listens on their own device,
	// which also mixes the crossfade (see Mix); no host volume and no EQ.
	Headless bool `json:"headless"`
	// Mix is the crossfade running right now, null otherwise. Devices that
	// play the audio themselves fade between the two songs by it.
	Mix *Mix `json:"mix"`
	// VoteMode makes guests' playback commands go through a vote.
	VoteMode bool  `json:"voteMode"`
	Vote     *Vote `json:"vote"` // null when no vote is running
	// Christmas turns on the room-wide Christmas theme (snow, lights,
	// confetti) on every client; each device can still opt out of the motion.
	Christmas bool `json:"christmas"`
}

// Mix describes a running crossfade from VideoID into State.Current. Clock is
// the outgoing song's clock (State.Clock is the incoming one's), so a client
// can keep the two at the same distance and the beats together. StartAt is
// server unix ms, 0 while the incoming song is still loading.
type Mix struct {
	VideoID string `json:"videoId"`
	Clock   Clock  `json:"clock"`
	StartAt int64  `json:"startAt"`
	DurMs   int64  `json:"durMs"`
}

// field returns the top-level state field for a patch key.
func (s *State) field(k string) any {
	switch k {
	case "queue":
		return s.Queue
	case "current":
		return s.Current
	case "status":
		return s.Status
	case "clock":
		return s.Clock
	case "volume":
		return s.Volume
	case "eq":
		return s.EQ
	case "dj":
		return s.DJ
	case "locks":
		return s.Locks
	case "members":
		return s.Members
	case "history":
		return s.History
	case "crossfade":
		return s.Crossfade
	case "bpmSync":
		return s.BPMSync
	case "nextSync":
		return s.NextSync
	case "beatSync":
		return s.BeatSync
	case "voteMode":
		return s.VoteMode
	case "vote":
		return s.Vote
	case "christmas":
		return s.Christmas
	case "headless":
		return s.Headless
	case "mix":
		return s.Mix
	}
	return nil
}

// Envelope is the wire format for all WebSocket messages.
type Envelope struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

func Encode(typ string, payload any) []byte {
	var raw json.RawMessage
	if payload != nil {
		raw, _ = json.Marshal(payload)
	}
	b, _ := json.Marshal(Envelope{Type: typ, Payload: raw})
	return b
}

// persisted is what survives a restart.
type persisted struct {
	Queue   []Item  `json:"queue"`
	Current *Item   `json:"current"`
	Pos     float64 `json:"pos"`
	History []Item  `json:"history"`
	Locks   Locks   `json:"locks"`
	// Crossfade is nil in state saved before crossfade existed.
	Crossfade *int `json:"crossfade,omitempty"`
	// BPMSync is nil in state saved before BPM sync existed (= on).
	BPMSync *bool `json:"bpmSync,omitempty"`
	// DJ is nil in state saved before the DJ EQ existed (= flat).
	DJ        *DJEQ `json:"dj,omitempty"`
	VoteMode  bool  `json:"voteMode,omitempty"`
	Christmas bool  `json:"christmas,omitempty"`
	// Audit is the host-only action log.
	Audit []AuditEntry `json:"audit,omitempty"`
}
