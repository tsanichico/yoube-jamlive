// Package room holds the single source of truth for a jam session and turns
// client commands and mpv events into state changes.
//
// All state is owned by one goroutine (Run). Everything else talks to it by
// posting closures to r.actions, so no locking is needed around State.
package room

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"youbejam/internal/audio"
	"youbejam/internal/bpm"
	"youbejam/internal/player"
	"youbejam/internal/soundboard"
	"youbejam/internal/store"
	"youbejam/internal/ytdlp"
)

// Broadcaster delivers messages to connected clients.
type Broadcaster interface {
	Broadcast(msg []byte)
	Send(clientID string, msg []byte)
	Close(clientID string)
}

type Config struct {
	// Players are the two decks used for crossfading (mpv, or Virtual ones
	// when the server has no sound and every guest listens on their own device).
	Players [2]player.Deck
	// Headless: no player makes sound; see State.Headless.
	Headless bool
	Video    bool // mpv shows video in a window
	Yt       *ytdlp.Client
	// BPM detects track tempos for BPM-synced crossfades; nil = off.
	BPM    *bpm.Service
	Volume *audio.Volume
	EQ     *audio.EQ
	// DJ: the decks carry the DJ EQ filter chain (player.Options.DJEQ).
	DJ    bool
	Store *store.Store
	Log   *slog.Logger
	// RetryLoadOptions are per-file mpv options for a second attempt when a
	// video fails to load (e.g. a different yt-dlp setup). Empty = no retry.
	RetryLoadOptions string
	// Sound downloads (if needed) and plays one soundboard effect on the host;
	// nil = soundboard off. path is already validated by soundboard.ValidPath.
	Sound func(ctx context.Context, path string) error
	// SoundStop kills every soundboard effect playing on the host (host-only
	// command); nil = soundboard off.
	SoundStop func()
	// JumpscareImage reports whether name is an image in the host's jumpscare
	// folder; nil = jumpscare off.
	JumpscareImage func(name string) bool
	// JumpscareSound is the same for the folder's audio files.
	JumpscareSound func(name string) bool
	// LyricsSet stores a room-wide lyrics choice for a video (mode "pick" with
	// an LRCLIB record id, "none" or "auto") and returns a short description
	// for the audit log; nil = lyrics off. It may block on LRCLIB.
	LyricsSet func(ctx context.Context, videoID, mode string, id int, duration float64) (string, error)
	// LyricsOffset stores a room-wide timing shift (seconds) for the synced
	// record id the video shows now and returns the value kept (clamped,
	// rounded); nil = lyrics off. It may block on LRCLIB.
	LyricsOffset func(ctx context.Context, videoID, title, channel string, duration float64, id int, offset float64) (float64, error)
	// Build names the frontend this binary serves (web.BuildID); it goes out in
	// every welcome so a page left open across a restart can tell it is stale.
	// "" = unknown, clients skip the check.
	Build string
}

const historyMax = 50

// soundGap is the shortest time between two soundboard presses of one client.
const soundGap = 300 * time.Millisecond

// searchGap is the shortest time between two searches or channel lookups of
// one client (each starts yt-dlp on the host; the UI debounces at 450 ms).
var searchGap = 300 * time.Millisecond

// bonusGrace is how long a search waits for its playlist and channel hits once
// the songs are in.
const bonusGrace = 1500 * time.Millisecond

// maxQueue caps the queue: every queued song is analysed (tempo) by the host.
const maxQueue = 300

// lyricsGap is the shortest time between two lyrics choices of one client.
const lyricsGap = time.Second

// lyricsOffsetGap is the same for timing shifts (clients debounce already).
const lyricsOffsetGap = 300 * time.Millisecond

type Room struct {
	playing atomic.Bool // mirrors Status == playing, readable from any goroutine
	cfg     Config
	log     *slog.Logger
	out     Broadcaster
	ctx     context.Context
	actions chan func()

	st    State
	dirty map[string]bool

	// clients holds per-connection facts (IP, device); host-only like auditLog.
	clients map[string]ClientInfo
	// auditLog is host-only: kept out of State so it is never broadcast.
	auditLog []AuditEntry

	saveTimer *time.Timer

	// player state as reported by mpv, per deck; act is the deck playing
	// the current item (see crossfade.go)
	decks   [2]*deck
	act     int
	pre     *preload
	fade    fade
	gainAct float64 // linear gain last set on the active deck
	tempo   tempo   // BPM-sync tempo shift of the active deck, see crossfade.go
	// nextTempo hands autoCrossfade's speed ratio to the swapTo it triggers.
	nextTempo float64
	// nextAlign asks that swapTo also line the incoming beat up with the
	// outgoing one (set with nextTempo, by autoCrossfade only).
	nextAlign bool
	// beat follows the beat sync of the running crossfade (see beatTrack).
	beat beatTrack
	// grids are the beat grids the BPM service measured, by video id. Memory
	// only: they are measured again after a restart.
	grids   map[string]bpm.Grid
	retried bool // current item already retried with RetryLoadOptions

	soundAt  map[string]time.Time // last soundboard press per client
	lyricsAt map[string]time.Time // last lyrics choice per client
	offsetAt map[string]time.Time // last lyrics timing shift per client
	searchAt map[string]time.Time // last search / channel lookup per client

	vote pendingVote // private half of st.Vote, see vote.go

	// chat is the in-memory message history, see chat.go.
	chat   []ChatMessage
	chatAt map[string]time.Time // last chat message per client

	// focus is whether each client's window has focus. Host-only, so it is
	// kept out of State; a client that has not reported yet is absent.
	focus map[string]bool

	volSetAt  time.Time
	volWorker *audio.Latest[int]
	eqWorker  *audio.Latest[[]float64]
}

func New(ctx context.Context, cfg Config) *Room {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	r := &Room{
		cfg:      cfg,
		ctx:      ctx,
		log:      cfg.Log.With("component", "room"),
		actions:  make(chan func(), 512),
		dirty:    map[string]bool{},
		clients:  map[string]ClientInfo{},
		soundAt:  map[string]time.Time{},
		lyricsAt: map[string]time.Time{},
		offsetAt: map[string]time.Time{},
		chatAt:   map[string]time.Time{},
		searchAt: map[string]time.Time{},
		focus:    map[string]bool{},
		fade:     fade{out: -1},
		gainAct:  1,
	}
	for i, p := range cfg.Players {
		r.decks[i] = &deck{p: p, speed: 1}
	}
	r.st.Crossfade = crossfadeDefault
	r.st.Headless = cfg.Headless
	r.st.BPMSync = true
	if cfg.Headless {
		r.st.Crossfade, r.st.BPMSync = 0, false
	}
	r.st.DJ = flatDJ(cfg.DJ)
	r.st.Status = StatusIdle
	r.st.Queue = []Item{}
	r.st.History = []Item{}
	r.st.Members = []Member{}
	r.st.EQ = EQ{
		Freqs:   audio.Freqs,
		MaxGain: audio.MaxGain,
		Bands:   make([]float64, len(audio.Freqs)),
		Presets: []string{},
	}
	return r
}

func (r *Room) SetBroadcaster(b Broadcaster) { r.out = b }

// do schedules f on the room goroutine. Never call from inside the loop.
func (r *Room) do(f func()) {
	select {
	case r.actions <- f:
	case <-r.ctx.Done():
	}
}

// ---- public, goroutine-safe API (used by the hub) ----

func (r *Room) Join(clientID string, isHost bool, info ClientInfo) {
	r.do(func() {
		r.clients[clientID] = info
		r.st.Members = append(r.st.Members, Member{ID: clientID, Name: "Guest", IsHost: isHost})
		r.mark("members")
		defer r.broadcastIPs() // hosts learn the new IP; a new host gets the full map
		if isHost {
			defer r.sendAudit(clientID) // hosts get the log with the first state
			defer r.sendFocus(clientID)
		}
		r.refreshPresets()
		r.status()
		r.out.Send(clientID, Encode("welcome", map[string]any{"memberId": clientID, "isHost": isHost, "build": r.cfg.Build}))
		r.out.Send(clientID, Encode("state", &r.st))
		r.out.Send(clientID, r.chatLog())
	})
}

func (r *Room) Leave(clientID string) {
	r.do(func() {
		if m := r.member(clientID); m != nil {
			r.audit(*m, "leave", "", false)
		}
		delete(r.clients, clientID)
		delete(r.soundAt, clientID)
		delete(r.lyricsAt, clientID)
		delete(r.offsetAt, clientID)
		delete(r.chatAt, clientID)
		delete(r.searchAt, clientID)
		_, reported := r.focus[clientID]
		delete(r.focus, clientID)
		r.st.Members = slices.DeleteFunc(slices.Clone(r.st.Members), func(m Member) bool { return m.ID == clientID })
		r.mark("members")
		if reported {
			r.broadcastFocus()
		}
		r.broadcastIPs()
	})
}

// broadcastIPs sends every host the memberId -> IP map. IPs live in the
// private r.clients, never in State, because State goes to everyone.
func (r *Room) broadcastIPs() {
	ips := make(map[string]string, len(r.clients))
	for id, c := range r.clients {
		ips[id] = c.IP
	}
	msg := Encode("ips", ips)
	for _, m := range r.st.Members {
		if m.IsHost {
			r.out.Send(m.ID, msg)
		}
	}
}

// sendFocus tells one client who is looking. Callers must have checked IsHost.
func (r *Room) sendFocus(clientID string) {
	r.out.Send(clientID, Encode("focus", r.focus))
}

func (r *Room) broadcastFocus() {
	for _, m := range r.st.Members {
		if m.IsHost {
			r.sendFocus(m.ID)
		}
	}
}

// NextItem returns a copy of the first queued track, or false when the queue
// is empty. Blocks like CurrentItem.
func (r *Room) NextItem() (Item, bool) {
	ch := make(chan *Item, 1)
	r.do(func() {
		if len(r.st.Queue) > 0 {
			it := r.st.Queue[0]
			ch <- &it
			return
		}
		ch <- nil
	})
	select {
	case it := <-ch:
		if it != nil {
			return *it, true
		}
	case <-r.ctx.Done():
	}
	return Item{}, false
}

// UpcomingItem returns a copy of the playing or next-queued track with this
// videoID, or false when it is neither. Blocks like CurrentItem.
func (r *Room) UpcomingItem(videoID string) (Item, bool) {
	ch := make(chan *Item, 1)
	r.do(func() {
		if c := r.st.Current; c != nil && c.VideoID == videoID {
			it := *c
			ch <- &it
			return
		}
		if len(r.st.Queue) > 0 && r.st.Queue[0].VideoID == videoID {
			it := r.st.Queue[0]
			ch <- &it
			return
		}
		ch <- nil
	})
	select {
	case it := <-ch:
		if it != nil {
			return *it, true
		}
	case <-r.ctx.Done():
	}
	return Item{}, false
}

// CurrentItem returns a copy of the track now playing, or false when idle.
// Blocks until the room goroutine answers (or the room shuts down).
func (r *Room) CurrentItem() (Item, bool) {
	type reply struct {
		it Item
		ok bool
	}
	ch := make(chan reply, 1)
	r.do(func() {
		if r.st.Current == nil {
			ch <- reply{}
			return
		}
		ch <- reply{*r.st.Current, true}
	})
	select {
	case v := <-ch:
		return v.it, v.ok
	case <-r.ctx.Done():
		return Item{}, false
	}
}

func (r *Room) Handle(clientID string, env Envelope) {
	r.do(func() {
		if err := r.handle(clientID, env); err != nil {
			r.out.Send(clientID, Encode("toast", map[string]any{"msg": err.Error(), "kind": "error"}))
		}
	})
}

// ---- loop ----

func (r *Room) Run() {
	ctx := r.ctx
	r.restore()
	r.initAudio()
	if cur := r.st.Current; cur != nil {
		r.wantBPMAs(true, *cur)
	}
	r.wantBPM(r.st.Queue...)

	r.volWorker = audio.NewLatest(ctx, 0, func(level int) {
		if err := r.cfg.Volume.Set(ctx, level); err != nil {
			r.log.Warn("set volume", "err", err)
		}
	})
	r.eqWorker = audio.NewLatest(ctx, 400*time.Millisecond, func(b []float64) {
		err := r.cfg.EQ.WriteCustom(b)
		if err == nil {
			err = r.cfg.EQ.Load(ctx, audio.CustomPreset)
		}
		if err != nil {
			r.do(func() { r.toastAll("EQ could not be applied: "+err.Error(), "error") })
		}
	})
	go r.pollVolume(ctx)

	hb := time.NewTicker(3 * time.Second)
	defer hb.Stop()
	ft := time.NewTicker(50 * time.Millisecond)
	defer ft.Stop()
	ev0, ev1 := r.decks[0].p.Events(), r.decks[1].p.Events()
	for {
		select {
		case <-ctx.Done():
			r.save()
			return
		case f := <-r.actions:
			f()
		case ev := <-ev0:
			r.onMpv(0, ev)
		case ev := <-ev1:
			r.onMpv(1, ev)
		case <-hb.C:
			if r.st.Status == StatusPlaying {
				r.syncClock()
			}
		case <-ft.C:
			r.tick()
		}
		r.flush()
	}
}

func (r *Room) mark(keys ...string) {
	for _, k := range keys {
		r.dirty[k] = true
	}
}

func (r *Room) status() {
	s, d := StatusPlaying, r.cur()
	switch {
	case r.st.Current == nil:
		s = StatusIdle
	case d.loading || d.buffering:
		s = StatusLoading
	case !d.loaded || d.paused:
		s = StatusPaused
	}
	if s != r.st.Status {
		r.st.Status = s
		r.mark("status")
	}
	r.playing.Store(s == StatusPlaying)
}

// Playing reports whether a track is audibly playing. Safe from any goroutine.
func (r *Room) Playing() bool { return r.playing.Load() }

var persistKeys = []string{"queue", "current", "history", "locks", "status", "crossfade", "bpmSync", "dj", "voteMode", "christmas"}

func (r *Room) flush() {
	r.status()
	r.settleVote()
	r.status() // a passed vote may have changed playback
	r.updateNextSync()
	if len(r.dirty) == 0 || r.out == nil {
		return
	}
	patch := make(map[string]any, len(r.dirty))
	persist := false
	for k := range r.dirty {
		patch[k] = r.st.field(k)
		if slices.Contains(persistKeys, k) {
			persist = true
		}
	}
	clear(r.dirty)
	r.out.Broadcast(Encode("patch", patch))
	if persist {
		r.scheduleSave()
	}
}

// ---- persistence ----

func (r *Room) restore() {
	var p persisted
	if err := r.cfg.Store.Load(&p); err != nil {
		r.log.Warn("load state", "err", err)
		return
	}
	if p.Queue != nil {
		r.st.Queue = p.Queue
	}
	if p.History != nil {
		r.st.History = p.History
	}
	r.st.Current = p.Current
	r.st.Locks = p.Locks
	if p.Crossfade != nil {
		r.st.Crossfade = max(0, min(crossfadeMax, *p.Crossfade))
		if r.cfg.Headless {
			r.st.Crossfade = 0
		}
	}
	if p.BPMSync != nil {
		r.st.BPMSync = *p.BPMSync
	}
	if p.DJ != nil {
		r.st.DJ.Low, r.st.DJ.Mid, r.st.DJ.High = clampDJ(p.DJ.Low), clampDJ(p.DJ.Mid), clampDJ(p.DJ.High)
		r.st.DJ.KillLow, r.st.DJ.KillMid, r.st.DJ.KillHigh = p.DJ.KillLow, p.DJ.KillMid, p.DJ.KillHigh
	}
	r.st.VoteMode = p.VoteMode
	r.st.Christmas = p.Christmas
	r.auditLog = p.Audit
	r.st.Clock = Clock{Pos: p.Pos, At: nowMs()}
	r.status()
}

func (r *Room) scheduleSave() {
	if r.saveTimer != nil {
		return
	}
	r.saveTimer = time.AfterFunc(time.Second, func() {
		r.do(func() {
			r.saveTimer = nil
			r.save()
		})
	})
}

func (r *Room) save() {
	p := persisted{
		Queue:   r.st.Queue,
		Current: r.st.Current,
		Pos:     r.position(),
		History: r.st.History,
		Locks:   r.st.Locks,
		Audit:   r.auditLog,

		VoteMode:  r.st.VoteMode,
		Christmas: r.st.Christmas,
	}
	cf := r.st.Crossfade
	p.Crossfade = &cf
	sync := r.st.BPMSync
	p.BPMSync = &sync
	dj := r.st.DJ
	p.DJ = &dj
	if err := r.cfg.Store.Save(p); err != nil {
		r.log.Warn("save state", "err", err)
	}
}

// ---- helpers ----

func nowMs() int64 { return time.Now().UnixMilli() }

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (r *Room) member(id string) *Member {
	for i := range r.st.Members {
		if r.st.Members[i].ID == id {
			return &r.st.Members[i]
		}
	}
	return nil
}

// nameTaken reports whether another member already uses name (case-insensitive).
// Members from the same IP are skipped: on reconnect the old connection of the
// same device can linger in Members until the hub's Leave lands.
func (r *Room) nameTaken(id, name string) bool {
	ip := r.clients[id].IP
	for _, m := range r.st.Members {
		if m.ID == id || (ip != "" && r.clients[m.ID].IP == ip) {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(m.Name), name) {
			return true
		}
	}
	return false
}

func (r *Room) name(id string) string {
	if m := r.member(id); m != nil {
		return m.Name
	}
	return "Seseorang"
}

func (r *Room) toastAll(msg, kind string) {
	r.out.Broadcast(Encode("toast", map[string]any{"msg": msg, "kind": kind}))
}

// position is the best estimate of the playback position right now.
func (r *Room) position() float64 {
	if r.st.Status == StatusPlaying {
		rate := r.st.Clock.Rate
		if rate <= 0 {
			rate = 1
		}
		return r.st.Clock.Pos + float64(nowMs()-r.st.Clock.At)/1000*rate
	}
	return r.st.Clock.Pos
}

// setClock anchors the clock at pos now, with the active deck's speed as rate
// (left out when it is 1).
func (r *Room) setClock(pos float64) {
	var rate float64
	if sp := r.cur().speed; math.Abs(sp-1) > 0.001 {
		rate = sp
	}
	r.st.Clock = Clock{Pos: math.Max(0, pos), At: nowMs(), Rate: rate}
	r.mark("clock")
}

// syncClock reads the real position from mpv.
func (r *Room) syncClock() {
	d := r.cur()
	if !d.up || !d.loaded || d.loading {
		return
	}
	pos, err := d.p.TimePos()
	if err != nil {
		return
	}
	r.setClock(pos)
}

func (r *Room) pushHistory(it Item) {
	h := append(slices.Clone(r.st.History), it)
	if len(h) > historyMax {
		h = h[len(h)-historyMax:]
	}
	r.st.History = h
	r.mark("history")
}

// ---- playback ----

// playItem switches to it, crossfading briefly if something is playing.
func (r *Room) playItem(it Item, start float64) error {
	return r.swapTo(it, start, r.skipFade())
}

// load (re)loads it on the active deck without any fade.
func (r *Room) load(it Item, start float64, paused bool, extra string) error {
	d := r.cur()
	r.tempo = tempo{}
	r.setSpeed(r.act, 1)
	r.setBeatSync(false) // a plain load is not lined up with anything
	r.wantBPMAs(true, it)
	r.st.Current = &it
	r.mark("current")
	r.setClock(start)
	d.loaded, d.loading, d.buffering, d.paused = false, true, false, paused
	if !d.up {
		d.loading = false
		return fmt.Errorf("player is not ready: %v", player.ErrNotConnected)
	}
	r.showVideo(r.act, false)
	id, err := loadItem(d, it, start, paused, extra)
	if err != nil {
		d.loading = false
		return fmt.Errorf("player is not ready: %v", err)
	}
	d.loaded, d.entryID = true, id
	return nil
}

// advance moves to the next queue item (or stops when the queue is empty),
// fading over dur when something is audible.
func (r *Room) advance(dur time.Duration) error {
	if cur := r.st.Current; cur != nil {
		r.pushHistory(*cur)
	}
	if len(r.st.Queue) > 0 {
		it := r.st.Queue[0]
		r.st.Queue = slices.Clone(r.st.Queue[1:])
		r.mark("queue")
		return r.swapTo(it, 0, dur)
	}
	r.setBeatSync(false)
	r.st.Current = nil
	r.mark("current")
	r.tempo = tempo{}
	r.setClock(0)
	if r.fadeOutStop(dur) {
		return nil // stopDeck resets the speed when the fade ends
	}
	r.endFade(true)
	r.dropPreload()
	d := r.cur()
	d.loaded, d.loading, d.buffering = false, false, false
	if d.up {
		_ = d.p.Stop()
	}
	r.setSpeed(r.act, 1)
	return nil
}

func (r *Room) play() error {
	if r.st.Current == nil {
		if len(r.st.Queue) == 0 {
			return fmt.Errorf("the queue is empty")
		}
		return r.advance(0)
	}
	d := r.cur()
	if !d.loaded {
		return r.playItem(*r.st.Current, r.st.Clock.Pos)
	}
	if !d.up {
		return player.ErrNotConnected
	}
	return d.p.SetPause(false)
}

func (r *Room) pause() error {
	d := r.cur()
	if !d.loaded || !d.up {
		return nil
	}
	r.endFade(true)
	return d.p.SetPause(true)
}

func (r *Room) prev() error {
	if r.st.Current != nil && r.position() > 3 {
		return r.seek(0)
	}
	if len(r.st.History) == 0 {
		if r.st.Current != nil {
			return r.seek(0)
		}
		return nil
	}
	last := r.st.History[len(r.st.History)-1]
	r.st.History = slices.Clone(r.st.History[:len(r.st.History)-1])
	r.mark("history")
	if cur := r.st.Current; cur != nil {
		r.st.Queue = insertAfter(r.st.Queue, *cur, "")
		r.mark("queue")
	}
	return r.playItem(last, 0)
}

func (r *Room) seek(pos float64) error {
	if r.st.Current == nil {
		return nil
	}
	if d := r.st.Current.Duration; d > 0 {
		pos = math.Min(pos, math.Max(0, d-1))
	}
	pos = math.Max(0, pos)
	d := r.cur()
	if !d.loaded || !d.up {
		r.setClock(pos)
		return nil
	}
	r.endFade(true)
	if err := d.p.Seek(pos); err != nil {
		return err
	}
	r.setClock(pos) // optimistic; playback-restart resyncs
	return nil
}

// ---- mpv events ----

func (r *Room) onMpv(i int, ev player.Event) {
	dk := r.decks[i]
	switch ev.Event {
	case "ready":
		dk.up = true
		dk.loaded, dk.loading, dk.buffering, dk.paused = false, false, false, true
		dk.speed = 1 // a fresh mpv process
		dk.djGraphReset()
		if i == r.act {
			r.tempo = tempo{}
		}
		r.log.Info("player ready", "deck", i)
	case "start-file", "seek":
		// a new file rebuilds the DJ EQ filter graph once its audio starts,
		// and so does every seek (mpv recreates lavfi graphs at their initial
		// gains, with no audio-reconfig); playback-restart re-sends
		dk.djGraphReset()
	case "audio-reconfig", "playback-restart":
		// the graph exists now (audio-reconfig may also mean it was rebuilt)
		if ev.Event == "audio-reconfig" {
			dk.djGraphReset()
		}
		dk.djRetry = time.Time{}
		r.applyDJ()
	case "down":
		dk.up = false
	}
	if i != r.act {
		r.onStandby(i, ev)
		return
	}
	switch ev.Event {
	case "ready":
		if r.cfg.Video {
			_ = dk.p.SetProp("force-window", true)
		}
		r.gainAct = 1
	case "down":
		pos := r.position()
		dk.loaded, dk.loading, dk.buffering = false, false, false
		r.setClock(pos)
		if r.st.Current != nil {
			r.toastAll("The mpv player closed and was restarted. Press play to continue.", "info")
		}
	case "playback-restart":
		dk.loading = false
		r.syncClock()
		if r.fade.out >= 0 && r.fade.in && r.fade.start.IsZero() {
			r.fade.start = time.Now()
		}
	case "property-change":
		switch ev.Name {
		case "pause":
			var p bool
			if json.Unmarshal(ev.Data, &p) == nil {
				dk.paused = p
				r.syncClock()
			}
		case "paused-for-cache":
			var b bool
			if json.Unmarshal(ev.Data, &b) == nil {
				dk.buffering = b
				r.syncClock()
			}
		case "duration":
			var d float64
			if json.Unmarshal(ev.Data, &d) == nil && d > 0 && r.st.Current != nil && dk.loaded &&
				math.Abs(r.st.Current.Duration-d) > 0.5 {
				c := *r.st.Current
				c.Duration = d
				r.st.Current = &c
				r.mark("current")
			}
		}
	case "end-file":
		if ev.PlaylistEntry != 0 && ev.PlaylistEntry != dk.entryID {
			return // a file we already replaced
		}
		switch ev.Reason {
		case "eof":
			dk.loaded = false
			if err := r.advance(0); err != nil {
				r.toastAll(err.Error(), "error")
			}
		case "error":
			if cur := r.st.Current; cur != nil && !r.retried && r.cfg.RetryLoadOptions != "" {
				r.retried = true
				r.log.Info("load failed, retrying", "video", cur.VideoID, "err", ev.FileError)
				if err := r.load(*cur, r.st.Clock.Pos, false, r.cfg.RetryLoadOptions); err == nil {
					return
				}
			}
			title := "video"
			if r.st.Current != nil {
				title = r.st.Current.Title
			}
			msg := "Could not play " + title
			if ev.FileError != "" {
				msg += ": " + ev.FileError
			}
			r.toastAll(msg+". Skipping to the next song.", "error")
			dk.loaded = false
			if err := r.advance(0); err != nil {
				r.toastAll(err.Error(), "error")
			}
		}
	}
}

// ---- audio ----

func (r *Room) initAudio() {
	ctx := r.ctx
	go func() {
		level, muted, err := r.cfg.Volume.Get(ctx)
		r.do(func() {
			if err != nil {
				r.log.Warn("volume unavailable", "err", err)
				return
			}
			r.st.Volume = Volume{Available: true, Level: level, Muted: muted}
			r.mark("volume")
		})
	}()
	if !r.cfg.EQ.Available() {
		r.log.Warn("EasyEffects not available, EQ disabled")
		return
	}
	r.st.EQ.Available = true
	r.refreshPresets()
	go func() {
		name, err := r.cfg.EQ.Current(ctx)
		r.do(func() {
			if err != nil {
				r.log.Warn("easyeffects current preset", "err", err)
				return
			}
			r.st.EQ.Preset = name
			if b, ok := r.cfg.EQ.Bands(name); ok {
				r.st.EQ.Bands = b
			}
			r.mark("eq")
		})
	}()
}

func (r *Room) refreshPresets() {
	if !r.st.EQ.Available {
		return
	}
	p := r.cfg.EQ.Presets()
	if p == nil {
		p = []string{}
	}
	if !slices.Equal(p, r.st.EQ.Presets) {
		r.st.EQ.Presets = p
		r.mark("eq")
	}
}

func (r *Room) pollVolume(ctx context.Context) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		level, muted, err := r.cfg.Volume.Get(ctx)
		if err != nil {
			continue
		}
		r.do(func() {
			if time.Since(r.volSetAt) < 2*time.Second {
				return // ignore readings racing our own writes
			}
			v := Volume{Available: true, Level: level, Muted: muted}
			if v != r.st.Volume {
				r.st.Volume = v
				r.mark("volume")
			}
		})
	}
}

// ---- commands ----

type lockKind int

const (
	lockNone lockKind = iota
	lockPlayback
	lockQueue
	lockVolume
	lockEQ
	lockSound
	lockChat
	hostOnly
)

var commandLock = map[string]lockKind{
	"join": lockNone, "search": lockNone, "channel": lockNone, "presence": lockNone,
	"queue.add": lockQueue, "queue.addMany": lockQueue, "queue.remove": lockQueue, "queue.move": lockQueue, "queue.clear": lockQueue,
	"play": lockPlayback, "pause": lockPlayback, "seek": lockPlayback, "next": lockPlayback,
	"prev": lockPlayback, "playNow": lockPlayback,
	"vote.cast": lockPlayback, "voteMode.set": hostOnly, "christmas.set": hostOnly,
	"volume.set": lockVolume, "volume.mute": lockVolume, "crossfade.set": lockVolume, "bpmSync.set": lockVolume,
	"eq.preset": lockEQ, "eq.bands": lockEQ, "eq.bypass": lockEQ, "dj.set": lockEQ,
	"sound.play": lockSound,
	// Lyrics belong to the playing track, so they share its lock. Never voted.
	"lyrics.set": lockPlayback, "lyrics.offset": lockPlayback,
	"sound.stop": hostOnly,
	"lock.set":   hostOnly, "kick": hostOnly, "audit.get": hostOnly, "audit.clear": hostOnly,
	"jumpscare.send": hostOnly, "reload.all": hostOnly,
	"chat.send": lockChat, "chat.delete": hostOnly, "chat.clear": hostOnly,
}

func (r *Room) allowed(m *Member, k lockKind) bool {
	if m.IsHost {
		return true
	}
	switch k {
	case hostOnly:
		return false
	case lockPlayback:
		return !r.st.Locks.Playback
	case lockQueue:
		return !r.st.Locks.Queue
	case lockVolume:
		return !r.st.Locks.Volume
	case lockEQ:
		return !r.st.Locks.EQ
	case lockSound:
		return !r.st.Locks.Sound
	case lockChat:
		return !r.st.Locks.Chat
	}
	return true
}

func decode[T any](raw json.RawMessage) (T, error) {
	var v T
	if len(raw) == 0 {
		return v, nil
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, fmt.Errorf("invalid payload")
	}
	return v, nil
}

func (r *Room) handle(clientID string, env Envelope) (err error) {
	m := r.member(clientID)
	if m == nil {
		return nil
	}
	k, ok := commandLock[env.Type]
	if !ok {
		return fmt.Errorf("unknown command: %s", env.Type)
	}
	if !r.allowed(m, k) {
		r.audit(*m, env.Type, "", true)
		return fmt.Errorf("locked by the host")
	}

	if r.st.VoteMode && !m.IsHost && votedCommands[env.Type] {
		return r.propose(*m, env) // audited as vote.start, then on passing
	}

	actor, pre := *m, r.auditBefore(env) // m may dangle if members change
	defer func() {
		if err == nil {
			r.auditAfter(actor, env, pre)
		}
	}()

	switch env.Type {
	case "join":
		p, err := decode[struct{ Name string }](env.Payload)
		if err != nil {
			return err
		}
		name := strings.TrimSpace(p.Name)
		if len([]rune(name)) > 32 {
			name = string([]rune(name)[:32])
		}
		if name != "" && r.nameTaken(clientID, name) {
			r.out.Send(clientID, Encode("nameTaken", map[string]any{"name": name}))
			return nil
		}
		if name != "" {
			m.Name = name
			r.mark("members")
		}

	case "search":
		p, err := decode[struct {
			Q      string `json:"q"`
			ReqID  int    `json:"reqId"`
			Offset int    `json:"offset"`
		}](env.Payload)
		if err != nil {
			return err
		}
		if r.searchTooFast(clientID) {
			r.out.Send(clientID, Encode("searchResult", map[string]any{"reqId": p.ReqID, "items": []ytdlp.Video{},
				"more": false, "error": "terlalu cepat, tunggu sebentar"}))
			return nil
		}
		offset := max(p.Offset, 0)
		_, isList := ytdlp.ParsePlaylistID(p.Q)
		if offset >= searchMax || (offset > 0 && isList) {
			// past the page cap (also for clients skipping the UI) or a
			// playlist, which always arrives whole: nothing more to fetch
			r.out.Send(clientID, Encode("searchResult", map[string]any{"reqId": p.ReqID, "items": []ytdlp.Video{}, "more": false}))
			return nil
		}
		go func() {
			var items []ytdlp.Video
			var err error
			more := false
			res := map[string]any{"reqId": p.ReqID}
			if plID, ok := ytdlp.ParsePlaylistID(p.Q); ok {
				var pl ytdlp.Playlist
				pl, err = r.cfg.Yt.Playlist(r.ctx, plID, maxBatch)
				items = pl.Items
				if err == nil {
					res["playlist"] = map[string]any{"id": pl.ID, "title": pl.Title, "count": len(pl.Items)}
				}
			} else {
				// playlists are a bonus, first page only: their failure never hides the songs
				plsCh := make(chan []ytdlp.PlaylistHit, 1)
				if offset == 0 {
					go func() {
						h, _ := r.cfg.Yt.SearchPlaylists(r.ctx, p.Q, 3)
						plsCh <- h
					}()
				} else {
					plsCh <- nil
				}
				chCh := make(chan []ytdlp.ChannelHit, 1)
				if offset == 0 {
					go func() {
						h, _ := r.cfg.Yt.SearchChannels(r.ctx, p.Q, 2)
						chCh <- h
					}()
				} else {
					chCh <- nil
				}
				items, more, err = r.cfg.Yt.Search(r.ctx, p.Q, offset, searchPage)
				more = more && offset+searchPage < searchMax
				// the bonus lookups never hold the songs back for long: on a small
				// server three yt-dlp runs at once crawl, and the songs are what the
				// guest is waiting for
				grace := time.NewTimer(bonusGrace)
				defer grace.Stop()
				for i := 0; i < 2; i++ {
					select {
					case h := <-plsCh:
						plsCh = nil
						if len(h) > 0 {
							res["playlists"] = h
						}
					case h := <-chCh:
						chCh = nil
						if len(h) > 0 {
							res["channels"] = h
						}
					case <-grace.C:
						i = 2
					}
				}
			}
			res["items"] = items
			res["more"] = more
			if err != nil {
				res["error"] = err.Error()
			}
			if items == nil {
				res["items"] = []ytdlp.Video{}
			}
			r.out.Send(clientID, Encode("searchResult", res))
		}()

	case "channel":
		p, err := decode[struct {
			Ref    string `json:"ref"`
			Sort   string `json:"sort"`
			ReqID  int    `json:"reqId"`
			Offset int    `json:"offset"`
		}](env.Payload)
		if err != nil {
			return err
		}
		if r.searchTooFast(clientID) {
			r.out.Send(clientID, Encode("searchResult", map[string]any{"reqId": p.ReqID, "items": []ytdlp.Video{},
				"more": false, "error": "terlalu cepat, tunggu sebentar"}))
			return nil
		}
		// ref is a channel id, or a pasted link to a channel page
		id, handle, ok := ytdlp.ParseChannelRef(p.Ref)
		if !ok {
			// answered like any other failure: the client is waiting for this reqId
			r.out.Send(clientID, Encode("searchResult", map[string]any{"reqId": p.ReqID, "items": []ytdlp.Video{},
				"more": false, "error": "channel link not recognised"}))
			return nil
		}
		offset := max(p.Offset, 0)
		if offset >= searchMax {
			r.out.Send(clientID, Encode("searchResult", map[string]any{"reqId": p.ReqID, "items": []ytdlp.Video{}, "more": false}))
			return nil
		}
		order := ytdlp.ChannelPopular
		if p.Sort == ytdlp.ChannelLatest {
			order = ytdlp.ChannelLatest
		}
		go func() {
			res := map[string]any{"reqId": p.ReqID, "items": []ytdlp.Video{}, "more": false}
			defer func() { r.out.Send(clientID, Encode("searchResult", res)) }()
			if id == "" {
				var err error
				if id, err = r.cfg.Yt.ResolveHandle(r.ctx, handle); err != nil {
					res["error"] = err.Error()
					return
				}
			}
			// the head is a bonus, first page only: its failure never hides the videos
			head := ytdlp.ChannelHit{ID: id}
			infoCh := make(chan ytdlp.ChannelHit, 1)
			if offset == 0 {
				go func() {
					h, _ := r.cfg.Yt.ChannelInfo(r.ctx, id)
					infoCh <- h
				}()
			} else {
				infoCh <- head
			}
			items, more, err := r.cfg.Yt.ChannelVideos(r.ctx, id, order, offset, searchPage)
			if h := <-infoCh; h.ID != "" {
				head = h
			}
			if head.Title == "" && len(items) > 0 {
				head.Title = items[0].Channel
			}
			res["channel"] = head
			if err != nil {
				res["error"] = err.Error()
				return
			}
			if items != nil {
				res["items"] = items
			}
			res["more"] = more && offset+searchPage < searchMax
		}()

	case "queue.add":
		if len(r.st.Queue) >= maxQueue {
			return fmt.Errorf("antrean penuh (%d lagu)", maxQueue)
		}
		p, err := decode[struct {
			Input     string  `json:"input"`
			VideoID   string  `json:"videoId"`
			Title     string  `json:"title"`
			Channel   string  `json:"channel"`
			ChannelID string  `json:"channelId"`
			Duration  float64 `json:"duration"`
			Views     int64   `json:"views"`
			Uploaded  int64   `json:"uploaded"`
			Next      bool    `json:"next"`
		}](env.Payload)
		if err != nil {
			return err
		}
		src := p.VideoID
		if src == "" {
			src = p.Input
		}
		vid, ok := ytdlp.ParseVideoID(src)
		if !ok {
			return fmt.Errorf("invalid YouTube link or ID")
		}
		by := m.Name
		if p.Title != "" {
			r.addItem(clientID, Item{VideoID: vid, Title: p.Title, Channel: p.Channel, ChannelID: cleanChannelID(p.ChannelID),
				Thumb: ytdlp.Thumb(vid), Duration: math.Max(0, p.Duration), Views: max(0, p.Views),
				Uploaded: cleanUploaded(p.Uploaded), AddedBy: by}, p.Next)
			return nil
		}
		r.out.Send(clientID, Encode("toast", map[string]any{"msg": "Fetching video info…", "kind": "info"}))
		go func() {
			v, err := r.cfg.Yt.Lookup(r.ctx, vid)
			r.do(func() {
				if err != nil {
					r.out.Send(clientID, Encode("toast", map[string]any{"msg": "Failed: " + err.Error(), "kind": "error"}))
					return
				}
				r.addItem(clientID, Item{VideoID: v.VideoID, Title: v.Title, Channel: v.Channel, ChannelID: v.ChannelID,
					Thumb: v.Thumb, Duration: v.Duration, Views: v.Views, Uploaded: cleanUploaded(v.Uploaded), AddedBy: by}, p.Next)
			})
		}()

	case "queue.addMany":
		if len(r.st.Queue) >= maxQueue {
			return fmt.Errorf("antrean penuh (%d lagu)", maxQueue)
		}
		type addReq struct {
			VideoID   string  `json:"videoId"`
			Title     string  `json:"title"`
			Channel   string  `json:"channel"`
			ChannelID string  `json:"channelId"`
			Duration  float64 `json:"duration"`
			Views     int64   `json:"views"`
			Uploaded  int64   `json:"uploaded"`
		}
		p, err := decode[struct {
			Items []addReq `json:"items"`
			Next  bool     `json:"next"`
		}](env.Payload)
		if err != nil {
			return err
		}
		if len(p.Items) > maxBatch {
			p.Items = p.Items[:maxBatch]
		}
		items := make([]Item, 0, len(p.Items))
		for _, a := range p.Items {
			vid, ok := ytdlp.ParseVideoID(a.VideoID)
			if !ok || a.Title == "" {
				continue
			}
			items = append(items, Item{VideoID: vid, Title: a.Title, Channel: a.Channel, ChannelID: cleanChannelID(a.ChannelID),
				Thumb: ytdlp.Thumb(vid), Duration: math.Max(0, a.Duration), Views: max(0, a.Views),
				Uploaded: cleanUploaded(a.Uploaded), AddedBy: m.Name})
		}
		if len(items) == 0 {
			return fmt.Errorf("no songs could be added")
		}
		r.enqueue(clientID, items, p.Next)
		r.out.Send(clientID, Encode("toast", map[string]any{
			"msg": fmt.Sprintf("Added %s", count(len(items), "song", "songs")), "kind": "success"}))

	case "queue.remove":
		p, err := decode[struct{ ID string }](env.Payload)
		if err != nil {
			return err
		}
		if q, it := removeItem(r.st.Queue, p.ID); it != nil {
			r.st.Queue = q
			r.mark("queue")
		}

	case "queue.move":
		p, err := decode[struct {
			ID      string `json:"id"`
			AfterID string `json:"afterId"`
		}](env.Payload)
		if err != nil {
			return err
		}
		if q, ok := moveItem(r.st.Queue, p.ID, p.AfterID); ok {
			r.st.Queue = q
		}
		r.mark("queue") // always echo so the mover's optimistic view is corrected

	case "queue.clear":
		r.st.Queue = []Item{}
		r.mark("queue")

	case "play", "pause", "seek", "next", "prev", "playNow":
		return r.playbackCommand(env)

	case "vote.cast":
		p, err := decode[struct {
			ID  string `json:"id"`
			Yes bool   `json:"yes"`
		}](env.Payload)
		if err != nil {
			return err
		}
		r.castVote(*m, p.ID, p.Yes)

	case "voteMode.set":
		p, err := decode[struct{ On bool }](env.Payload)
		if err != nil {
			return err
		}
		r.st.VoteMode = p.On
		r.mark("voteMode")

	case "christmas.set":
		p, err := decode[struct{ On bool }](env.Payload)
		if err != nil {
			return err
		}
		r.st.Christmas = p.On
		r.mark("christmas")

	case "volume.set":
		p, err := decode[struct{ Level int }](env.Payload)
		if err != nil {
			return err
		}
		if !r.st.Volume.Available {
			return fmt.Errorf("volume control is unavailable")
		}
		r.st.Volume.Level = max(0, min(100, p.Level))
		r.volSetAt = time.Now()
		r.mark("volume")
		r.volWorker.Set(r.st.Volume.Level)

	case "volume.mute":
		p, err := decode[struct{ Muted bool }](env.Payload)
		if err != nil {
			return err
		}
		r.st.Volume.Muted = p.Muted
		r.volSetAt = time.Now()
		r.mark("volume")
		go func() {
			if err := r.cfg.Volume.SetMute(r.ctx, p.Muted); err != nil {
				r.log.Warn("set mute", "err", err)
			}
		}()

	case "crossfade.set":
		p, err := decode[struct{ Seconds int }](env.Payload)
		if err != nil {
			return err
		}
		if r.cfg.Headless {
			return fmt.Errorf("crossfade butuh host dengan speaker; room ini tidak punya")
		}
		r.st.Crossfade = max(0, min(crossfadeMax, p.Seconds))
		r.mark("crossfade")
		if r.st.Crossfade == 0 {
			r.dropPreload()
		}

	case "bpmSync.set":
		p, err := decode[struct{ On bool }](env.Payload)
		if err != nil {
			return err
		}
		if r.cfg.Headless {
			return fmt.Errorf("BPM sync butuh host dengan speaker; room ini tidak punya")
		}
		r.st.BPMSync = p.On
		r.mark("bpmSync")

	case "eq.preset":
		if !r.st.EQ.Available {
			return fmt.Errorf("EasyEffects is unavailable")
		}
		p, err := decode[struct{ Name string }](env.Payload)
		if err != nil {
			return err
		}
		r.refreshPresets()
		if !slices.Contains(r.st.EQ.Presets, p.Name) {
			return fmt.Errorf("preset not found")
		}
		r.st.EQ.Preset = p.Name
		if b, ok := r.cfg.EQ.Bands(p.Name); ok {
			r.st.EQ.Bands = b
		}
		r.mark("eq")
		go func() {
			if err := r.cfg.EQ.Load(r.ctx, p.Name); err != nil {
				r.do(func() { r.toastAll("Could not load preset: "+err.Error(), "error") })
			}
		}()

	case "eq.bands":
		if !r.st.EQ.Available {
			return fmt.Errorf("EasyEffects is unavailable")
		}
		p, err := decode[struct{ Bands []float64 }](env.Payload)
		if err != nil {
			return err
		}
		if len(p.Bands) != len(audio.Freqs) {
			return fmt.Errorf("jumlah band harus %d", len(audio.Freqs))
		}
		b := make([]float64, len(p.Bands))
		for i, g := range p.Bands {
			if math.IsNaN(g) {
				g = 0
			}
			b[i] = math.Round(math.Max(-audio.MaxGain, math.Min(audio.MaxGain, g))*10) / 10
		}
		r.st.EQ.Bands = b
		r.st.EQ.Preset = audio.CustomPreset
		if !slices.Contains(r.st.EQ.Presets, audio.CustomPreset) {
			r.st.EQ.Presets = append(slices.Clone(r.st.EQ.Presets), audio.CustomPreset)
			slices.Sort(r.st.EQ.Presets)
		}
		r.mark("eq")
		r.eqWorker.Set(b)

	case "eq.bypass":
		if !r.st.EQ.Available {
			return fmt.Errorf("EasyEffects is unavailable")
		}
		p, err := decode[struct{ On bool }](env.Payload)
		if err != nil {
			return err
		}
		r.st.EQ.Bypass = p.On
		r.mark("eq")
		go func() {
			if err := r.cfg.EQ.SetBypass(r.ctx, p.On); err != nil {
				r.do(func() { r.toastAll("Could not bypass EQ: "+err.Error(), "error") })
			}
		}()

	case "dj.set":
		if !r.st.DJ.Available {
			return fmt.Errorf("DJ EQ is unavailable")
		}
		p, err := decode[struct {
			Low      float64 `json:"low"`
			Mid      float64 `json:"mid"`
			High     float64 `json:"high"`
			KillLow  bool    `json:"killLow"`
			KillMid  bool    `json:"killMid"`
			KillHigh bool    `json:"killHigh"`
		}](env.Payload)
		if err != nil {
			return err
		}
		r.setDJ(p.Low, p.Mid, p.High, p.KillLow, p.KillMid, p.KillHigh)

	case "sound.play":
		p, err := decode[struct {
			Path  string `json:"path"`
			Title string `json:"title"`
		}](env.Payload)
		if err != nil {
			return err
		}
		if r.cfg.Sound == nil {
			return fmt.Errorf("soundboard is unavailable")
		}
		if !soundboard.ValidPath(p.Path) {
			return fmt.Errorf("invalid sound")
		}
		if t := r.soundAt[clientID]; time.Since(t) < soundGap {
			return fmt.Errorf("too fast")
		}
		r.soundAt[clientID] = time.Now()
		play := r.cfg.Sound
		go func() {
			if err := play(r.ctx, p.Path); err != nil {
				r.do(func() {
					r.out.Send(clientID, Encode("toast", map[string]any{"msg": "Sound failed: " + err.Error(), "kind": "error"}))
				})
			}
		}()

	case "lyrics.set":
		p, err := decode[struct {
			VideoID string `json:"videoId"`
			Mode    string `json:"mode"`
			ID      int    `json:"id"`
		}](env.Payload)
		if err != nil {
			return err
		}
		if r.cfg.LyricsSet == nil {
			return fmt.Errorf("lyrics are unavailable")
		}
		switch {
		case p.Mode != "pick" && p.Mode != "none" && p.Mode != "auto":
			return fmt.Errorf("invalid lyrics mode")
		case p.Mode == "pick" && p.ID <= 0:
			return fmt.Errorf("invalid lyrics id")
		case r.st.Current == nil || r.st.Current.VideoID != p.VideoID:
			return fmt.Errorf("the song has changed")
		}
		if t := r.lyricsAt[clientID]; time.Since(t) < lyricsGap {
			return fmt.Errorf("too fast")
		}
		r.lyricsAt[clientID] = time.Now()
		set, dur, actor := r.cfg.LyricsSet, r.st.Current.Duration, *m
		go func() {
			desc, err := set(r.ctx, p.VideoID, p.Mode, p.ID, dur)
			r.do(func() {
				if err != nil {
					r.out.Send(clientID, Encode("toast", map[string]any{"msg": "Could not change the lyrics: " + err.Error(), "kind": "error"}))
					return
				}
				r.audit(actor, "lyrics.set", desc, false) // logged here, once it took effect
				r.out.Broadcast(Encode("lyricsChanged", map[string]any{"videoId": p.VideoID}))
			})
		}()

	case "lyrics.offset":
		p, err := decode[struct {
			VideoID string  `json:"videoId"`
			ID      int     `json:"id"`
			Offset  float64 `json:"offset"`
		}](env.Payload)
		if err != nil {
			return err
		}
		if r.cfg.LyricsOffset == nil {
			return fmt.Errorf("lyrics are unavailable")
		}
		switch {
		case p.ID <= 0 || math.IsNaN(p.Offset) || math.IsInf(p.Offset, 0):
			return fmt.Errorf("invalid lyrics offset")
		case r.st.Current == nil || r.st.Current.VideoID != p.VideoID:
			return fmt.Errorf("the song has changed")
		}
		if t := r.offsetAt[clientID]; time.Since(t) < lyricsOffsetGap {
			return fmt.Errorf("too fast")
		}
		r.offsetAt[clientID] = time.Now()
		set, cur, actor := r.cfg.LyricsOffset, *r.st.Current, *m
		go func() {
			off, err := set(r.ctx, p.VideoID, cur.Title, cur.Channel, cur.Duration, p.ID, p.Offset)
			r.do(func() {
				if err != nil {
					r.out.Send(clientID, Encode("toast", map[string]any{"msg": "Could not sync the lyrics: " + err.Error(), "kind": "error"}))
					return
				}
				r.audit(actor, "lyrics.offset", fmt.Sprintf("%+.1f s", off), false)
				r.out.Broadcast(Encode("lyricsOffset", map[string]any{"videoId": p.VideoID, "id": p.ID, "offset": off}))
			})
		}()

	case "sound.stop":
		if r.cfg.SoundStop == nil {
			return fmt.Errorf("soundboard is unavailable")
		}
		r.cfg.SoundStop()

	case "chat.send":
		p, err := decode[struct{ Text string }](env.Payload)
		if err != nil {
			return err
		}
		return r.postChat(*m, p.Text)

	case "chat.delete":
		p, err := decode[struct{ ID string }](env.Payload)
		if err != nil {
			return err
		}
		r.deleteChat(p.ID)

	case "chat.clear":
		r.clearChat()

	case "lock.set":
		p, err := decode[struct {
			Key   string `json:"key"`
			Value bool   `json:"value"`
		}](env.Payload)
		if err != nil {
			return err
		}
		switch p.Key {
		case "playback":
			r.st.Locks.Playback = p.Value
		case "queue":
			r.st.Locks.Queue = p.Value
		case "volume":
			r.st.Locks.Volume = p.Value
		case "eq":
			r.st.Locks.EQ = p.Value
		case "sound":
			r.st.Locks.Sound = p.Value
		case "chat":
			r.st.Locks.Chat = p.Value
		default:
			return fmt.Errorf("unknown lock")
		}
		r.mark("locks")

	case "kick":
		p, err := decode[struct{ MemberID string }](env.Payload)
		if err != nil {
			return err
		}
		if t := r.member(p.MemberID); t != nil && !t.IsHost {
			r.out.Close(p.MemberID)
		}

	case "presence":
		p, err := decode[struct{ Focused bool }](env.Payload)
		if err != nil {
			return err
		}
		if old, ok := r.focus[clientID]; !ok || old != p.Focused {
			r.focus[clientID] = p.Focused
			r.broadcastFocus()
		}

	case "jumpscare.send":
		p, err := decode[struct {
			Target string `json:"target"`
			Image  string `json:"image"`
			Sound  string `json:"sound"`
		}](env.Payload)
		if err != nil {
			return err
		}
		if r.cfg.JumpscareImage == nil || !r.cfg.JumpscareImage(p.Image) {
			return fmt.Errorf("jumpscare image not found")
		}
		if p.Sound != "" && (r.cfg.JumpscareSound == nil || !r.cfg.JumpscareSound(p.Sound)) {
			return fmt.Errorf("jumpscare sound not found")
		}
		msg := Encode("jumpscare", map[string]any{"image": p.Image, "sound": p.Sound})
		sent := 0
		for _, t := range r.st.Members {
			if !t.IsHost && (p.Target == "" || t.ID == p.Target) {
				r.out.Send(t.ID, msg)
				sent++
			}
		}
		if sent == 0 {
			return fmt.Errorf("no jumpscare target")
		}

	case "reload.all":
		// every non-host browser reloads the page, e.g. to pick up a new build
		msg := Encode("reload", nil)
		sent := 0
		for _, t := range r.st.Members {
			if !t.IsHost {
				r.out.Send(t.ID, msg)
				sent++
			}
		}
		if sent == 0 {
			return fmt.Errorf("no guests")
		}

	case "audit.get":
		if !m.IsHost {
			return fmt.Errorf("host only")
		}
		r.sendAudit(clientID)

	case "audit.clear":
		r.auditLog = nil
		r.scheduleSave()
		r.sendAudit(clientID)
		for _, h := range r.st.Members {
			if h.IsHost && h.ID != clientID {
				r.sendAudit(h.ID)
			}
		}
	}
	return nil
}

// playbackCommand runs one of votedCommands, either straight from handle or
// after its vote passed.
func (r *Room) playbackCommand(env Envelope) error {
	switch env.Type {
	case "playNow":
		p, err := decode[struct{ ID string }](env.Payload)
		if err != nil {
			return err
		}
		q, it := removeItem(r.st.Queue, p.ID)
		if it == nil {
			return nil
		}
		r.st.Queue = q
		r.mark("queue")
		if cur := r.st.Current; cur != nil {
			r.pushHistory(*cur)
		}
		return r.playItem(*it, 0)

	case "play":
		return r.play()

	case "pause":
		return r.pause()

	case "seek":
		p, err := decode[struct{ Pos float64 }](env.Payload)
		if err != nil {
			return err
		}
		return r.seek(p.Pos)

	case "next":
		return r.advance(r.skipFade())

	case "prev":
		return r.prev()
	}
	return nil
}

// maxBatch caps how many songs one playlist add can bring in.
const maxBatch = 200

// search pages: searchPage results each, at most searchMax in total
const (
	searchPage = 12
	searchMax  = 96
)

// cleanChannelID keeps a client's channel id only when it is one: other
// clients get it back as a link target.
func cleanChannelID(s string) string {
	if ytdlp.ValidChannelID(s) {
		return s
	}
	return ""
}

// cleanUploaded drops an upload time that cannot be real (negative or ahead
// of the clock by more than a day).
func cleanUploaded(sec int64) int64 {
	if sec <= 0 || sec > time.Now().Add(24*time.Hour).Unix() {
		return 0
	}
	return sec
}

// searchTooFast reports whether this client searched less than searchGap ago;
// otherwise it records this search.
func (r *Room) searchTooFast(clientID string) bool {
	if time.Since(r.searchAt[clientID]) < searchGap {
		return true
	}
	r.searchAt[clientID] = time.Now()
	return false
}

func (r *Room) addItem(clientID string, it Item, next bool) {
	if r.enqueue(clientID, []Item{it}, next) {
		return // started playing right away
	}
	r.out.Send(clientID, Encode("toast", map[string]any{"msg": "Added: " + it.Title, "kind": "success"}))
}

// enqueue assigns ids and adds items in order. If nothing is playing, the
// first item starts right away (reported true when that was the only item).
func (r *Room) enqueue(clientID string, items []Item, next bool) bool {
	if free := maxQueue - len(r.st.Queue); free < len(items) {
		if free <= 0 {
			return true // full: the commands check this first and tell the sender
		}
		items = items[:free]
	}
	for i := range items {
		items[i].ID = newID()
	}
	r.auditEnqueued(clientID, items)
	if r.st.Current == nil {
		if err := r.playItem(items[0], 0); err != nil {
			r.out.Send(clientID, Encode("toast", map[string]any{"msg": err.Error(), "kind": "error"}))
		}
		items = items[1:]
		if len(items) == 0 {
			return true
		}
	}
	r.st.Queue = insertBatch(r.st.Queue, items, next)
	r.mark("queue")
	r.wantBPM(items...)
	return false
}

// ---- BPM ----

// wantBPM asks the BPM service for the tempo of items that lack one. The
// answer comes back through applyBPM on the room goroutine.
func (r *Room) wantBPM(items ...Item) {
	r.wantBPMAs(false, items...)
}

// wantBPMAs is wantBPM; now puts the items ahead of the analysis queue.
func (r *Room) wantBPMAs(now bool, items ...Item) {
	if r.cfg.BPM == nil {
		return
	}
	for _, it := range items {
		if _, ok := r.grids[it.VideoID]; (it.BPM > 0 && ok) || it.Duration < minBPMDuration {
			continue
		}
		vid := it.VideoID
		req := r.cfg.BPM.RequestGrid
		if now {
			req = r.cfg.BPM.RequestGridNow
		}
		req(vid, it.Duration, func(g bpm.Grid) {
			if g.BPM > 0 {
				r.do(func() {
					if r.grids == nil {
						r.grids = map[string]bpm.Grid{}
					}
					r.grids[vid] = g
					r.applyBPM(vid, g.BPM)
				})
			}
		})
	}
}

// applyBPM stores a detected tempo on every queued/current item of videoID.
func (r *Room) applyBPM(videoID string, b float64) {
	if c := r.st.Current; c != nil && c.VideoID == videoID && c.BPM != b {
		n := *c
		n.BPM = b
		r.st.Current = &n
		r.mark("current")
	}
	if slices.ContainsFunc(r.st.Queue, func(it Item) bool { return it.VideoID == videoID && it.BPM != b }) {
		q := slices.Clone(r.st.Queue)
		for i := range q {
			if q[i].VideoID == videoID {
				q[i].BPM = b
			}
		}
		r.st.Queue = q
		r.mark("queue")
	}
}
