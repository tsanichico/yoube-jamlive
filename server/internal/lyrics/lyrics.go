// Package lyrics finds song lyrics on LRCLIB (https://lrclib.net), a free,
// community-run service. Only artist, track and duration leave the host.
package lyrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// SyncTolerance is the largest gap (seconds) between the video and the LRCLIB
// track for which the line timestamps are still trusted. Longer cuts, intros
// or skits would highlight the wrong line, so those get plain lyrics only.
const SyncTolerance = 3.0

const (
	foundTTL    = 24 * time.Hour
	missTTL     = time.Hour
	errTTL      = time.Minute
	fetchBudget = 10 * time.Second
	maxCache    = 512
)

type Line struct {
	T    float64 `json:"t"` // seconds from track start
	Text string  `json:"text"`
}

// Where a Result came from: the automatic match, a record someone picked by
// hand, or a hand-set "this song has no lyrics".
const (
	SourceAuto   = "auto"
	SourceManual = "manual"
	SourceNone   = "none"
)

// Choice modes for Set.
const (
	ModePick = "pick" // use LRCLIB record ID
	ModeNone = "none" // show no lyrics
	ModeAuto = "auto" // forget the choice, match automatically again
)

// MaxOffset bounds the room-wide timing shift of synced lyrics (seconds).
const MaxOffset = 60.0

// Result is what clients receive. Synced is set only when the timestamps are
// trusted; otherwise Plain carries the text. ID, Artist and Track name the
// LRCLIB record used.
type Result struct {
	Found  bool   `json:"found"`
	Synced []Line `json:"synced,omitempty"`
	Plain  string `json:"plain,omitempty"`
	Source string `json:"source,omitempty"`
	ID     int    `json:"id,omitempty"`
	Artist string `json:"artist,omitempty"`
	Track  string `json:"track,omitempty"`
	// Offset (seconds) shifts every synced line: a line shows at T+Offset.
	// Set by hand for the record in ID; never part of the cache.
	Offset float64 `json:"offset,omitempty"`
}

// choice is a room-wide, hand-made lyrics decision for one video: a picked
// record or "none" (Mode), and/or a timing Offset for the synced record Rec.
// Mode "" keeps the automatic match and only carries an offset.
type choice struct {
	Mode   string  `json:"mode"` // ModePick, ModeNone or "" (automatic)
	ID     int     `json:"id,omitempty"`
	Offset float64 `json:"offset,omitempty"`
	Rec    int     `json:"rec,omitempty"`
}

func (ch choice) manual() bool { return ch.Mode == ModePick || ch.Mode == ModeNone }

// valid reports whether a loaded entry still means something.
func (ch choice) valid() bool {
	switch ch.Mode {
	case ModeNone:
		return true
	case ModePick:
		return ch.ID > 0
	case "":
		return ch.Offset != 0 && ch.Rec > 0
	}
	return false
}

type Client struct {
	BaseURL string
	HTTP    *http.Client

	mu       sync.Mutex
	cache    map[string]cacheEntry
	inflight map[string]*call
	choices  map[string]choice // videoID -> manual choice
	gen      uint64            // bumped by Set; stale lookups must not cache
	path     string            // where choices are saved; "" = memory only
}

type cacheEntry struct {
	at  time.Time
	ttl time.Duration
	res Result
}

type call struct {
	done chan struct{}
	res  Result
}

func New() *Client {
	return &Client{
		BaseURL:  "https://lrclib.net",
		HTTP:     &http.Client{Timeout: fetchBudget},
		cache:    map[string]cacheEntry{},
		inflight: map[string]*call{},
		choices:  map[string]choice{},
	}
}

// SetStore loads the saved manual choices from path and saves every later
// change there. A missing file is not an error.
func (c *Client) SetStore(path string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.path = path
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var m map[string]choice
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	for id, ch := range m {
		if ch.valid() {
			c.choices[id] = ch
		}
	}
	return nil
}

// saveLocked writes the choices atomically. Caller holds c.mu.
func (c *Client) saveLocked() error {
	if c.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(c.choices, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}

// Lookup returns lyrics for one video. Concurrent calls for the same videoID
// share a single upstream fetch. It never returns an error: a failure is a
// Result with Found=false (cached briefly), so playback never depends on it.
func (c *Client) Lookup(ctx context.Context, videoID, title, channel string, duration float64) Result {
	c.mu.Lock()
	if e, ok := c.cache[videoID]; ok && time.Since(e.at) < e.ttl {
		res := c.withOffsetLocked(videoID, e.res)
		c.mu.Unlock()
		return res
	}
	if cl, ok := c.inflight[videoID]; ok {
		c.mu.Unlock()
		select {
		case <-cl.done:
			return c.withOffset(videoID, cl.res)
		case <-ctx.Done():
			return Result{}
		}
	}
	cl := &call{done: make(chan struct{})}
	c.inflight[videoID] = cl
	ch := c.choices[videoID]
	manual := ch.manual()
	gen := c.gen
	c.mu.Unlock()

	// Detached from the caller's context: one phone leaving must not cancel
	// the fetch the others are waiting on.
	fctx, cancel := context.WithTimeout(context.Background(), fetchBudget)
	slog.Info("lyrics: lookup", "video", videoID, "title", title, "channel", channel, "duration", duration, "choice", ch.Mode)
	var res Result
	var err error
	switch {
	case manual && ch.Mode == ModeNone:
		res = Result{Source: SourceNone}
	case manual:
		// A failed fetch of the chosen record stays an error (short TTL): it
		// must not quietly fall back to the automatic match someone rejected.
		res, err = c.fetchID(fctx, ch.ID, duration)
	default:
		res, err = c.fetch(fctx, title, channel, duration)
		res.Source = SourceAuto
	}
	cancel()
	slog.Info("lyrics: result", "video", videoID, "found", res.Found, "source", res.Source, "synced", len(res.Synced), "plain_chars", len(res.Plain), "err", err)

	ttl := foundTTL
	switch {
	case err != nil:
		ttl = errTTL
	case !res.Found:
		ttl = missTTL
	}
	c.mu.Lock()
	for k, e := range c.cache {
		if time.Since(e.at) >= e.ttl {
			delete(c.cache, k)
		}
	}
	if len(c.cache) >= maxCache {
		c.cache = map[string]cacheEntry{}
	}
	// A Set during the fetch already cached (or cleared) the new answer.
	if c.gen == gen {
		c.cache[videoID] = cacheEntry{at: time.Now(), ttl: ttl, res: res}
	}
	if c.inflight[videoID] == cl {
		delete(c.inflight, videoID)
	}
	c.mu.Unlock()

	cl.res = res
	close(cl.done)
	return c.withOffset(videoID, res)
}

// withOffset adds the hand-set timing offset when it belongs to this record.
func (c *Client) withOffset(videoID string, res Result) Result {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.withOffsetLocked(videoID, res)
}

func (c *Client) withOffsetLocked(videoID string, res Result) Result {
	res.Offset = 0
	if ch, ok := c.choices[videoID]; ok && ch.Offset != 0 && ch.Rec == res.ID && res.ID > 0 && len(res.Synced) > 0 {
		res.Offset = ch.Offset
	}
	return res
}

// SetOffset stores a room-wide timing offset for the synced lyrics videoID
// shows now. id must be that record (the client saw it), so a shift meant
// for one record never lands on another. The offset is clamped to
// ±MaxOffset, rounded to 0.1 s, and returned. Changing the lyrics (Set)
// drops it.
func (c *Client) SetOffset(ctx context.Context, videoID, title, channel string, duration float64, id int, offset float64) (float64, error) {
	if id <= 0 || math.IsNaN(offset) || math.IsInf(offset, 0) {
		return 0, errors.New("invalid offset")
	}
	res := c.Lookup(ctx, videoID, title, channel, duration)
	if len(res.Synced) == 0 {
		return 0, errors.New("these lyrics are not synced")
	}
	if res.ID != id {
		return 0, errors.New("the lyrics have changed")
	}
	offset = math.Round(math.Max(-MaxOffset, math.Min(MaxOffset, offset))*10) / 10
	if offset == 0 {
		offset = 0 // no -0 in JSON
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	ch := c.choices[videoID]
	if ch.Mode == ModePick && ch.ID != id || ch.Mode == ModeNone {
		return 0, errors.New("the lyrics have changed") // changed during the lookup
	}
	ch.Offset, ch.Rec = offset, id
	if offset == 0 {
		ch.Rec = 0
	}
	if ch.Mode == "" && offset == 0 {
		delete(c.choices, videoID)
	} else {
		c.choices[videoID] = ch
	}
	if err := c.saveLocked(); err != nil {
		slog.Warn("lyrics: save choices", "path", c.path, "err", err)
	}
	slog.Info("lyrics: offset", "video", videoID, "id", id, "offset", offset)
	return offset, nil
}

// Set records a room-wide manual choice for videoID and returns the lyrics it
// now resolves to. For ModePick the record is fetched first and the choice is
// only kept if it has lyrics; the client sends nothing but the LRCLIB id, so
// the text always comes from LRCLIB itself. ModeAuto forgets the choice.
func (c *Client) Set(ctx context.Context, videoID, mode string, id int, duration float64) (Result, error) {
	var res Result
	switch mode {
	case ModePick:
		if id <= 0 {
			return Result{}, errors.New("invalid lyrics id")
		}
		fctx, cancel := context.WithTimeout(ctx, fetchBudget)
		var err error
		res, err = c.fetchID(fctx, id, duration)
		cancel()
		if err != nil {
			return Result{}, err
		}
	case ModeNone:
		res = Result{Source: SourceNone}
	case ModeAuto:
	default:
		return Result{}, fmt.Errorf("unknown lyrics mode: %q", mode)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.gen++
	delete(c.cache, videoID)
	delete(c.inflight, videoID) // waiters keep their old call; new lookups start fresh
	if mode == ModeAuto {
		delete(c.choices, videoID)
	} else {
		ch := choice{Mode: mode}
		if mode == ModePick {
			ch.ID = id
		}
		c.choices[videoID] = ch
		c.cache[videoID] = cacheEntry{at: time.Now(), ttl: foundTTL, res: res}
	}
	if err := c.saveLocked(); err != nil {
		slog.Warn("lyrics: save choices", "path", c.path, "err", err)
	}
	slog.Info("lyrics: choice", "video", videoID, "mode", mode, "id", id)
	return res, nil
}

// fetchID loads one LRCLIB record by id.
func (c *Client) fetchID(ctx context.Context, id int, duration float64) (Result, error) {
	var rec record
	if err := c.getJSON(ctx, "/api/get/"+strconv.Itoa(id), nil, &rec); err != nil {
		if errors.Is(err, errNotFound) {
			return Result{}, errors.New("lyrics not found on LRCLIB")
		}
		return Result{}, err
	}
	if !rec.usable() {
		return Result{}, errors.New("this record has no lyrics")
	}
	res := build(rec, duration)
	res.Source = SourceManual
	return res, nil
}

type record struct {
	ID           int     `json:"id"`
	TrackName    string  `json:"trackName"`
	ArtistName   string  `json:"artistName"`
	AlbumName    string  `json:"albumName"`
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
	PlainLyrics  string  `json:"plainLyrics"`
	SyncedLyrics string  `json:"syncedLyrics"`
}

func (r record) usable() bool {
	return !r.Instrumental && (strings.TrimSpace(r.PlainLyrics) != "" || strings.TrimSpace(r.SyncedLyrics) != "")
}

var errNotFound = errors.New("not found")

func (c *Client) getJSON(ctx context.Context, path string, q url.Values, out any) error {
	slog.Info("lyrics: request", "path", path, "query", q.Encode())
	u := c.BaseURL + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "yoube-jam")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return errNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("lrclib: %s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

const (
	maxCands   = 5 // (artist, track) guesses tried per lookup
	maxPoolReq = 20
)

// fetch runs a layered lookup and stops at the first usable hit: exact
// /api/get per guess, then field search per guess, then looser searches. All
// search hits are pooled and scored against every guess (see pick), so a swapped
// "Title - Artist" or a wrong channel guess still lands on the right record.
func (c *Client) fetch(ctx context.Context, title, channel string, duration float64) (Result, error) {
	cands := candidates(title, channel)
	for i, p := range cands {
		slog.Info("lyrics: candidate", "n", i, "artist", p.artist, "track", p.track)
	}
	if len(cands) == 0 {
		return Result{}, nil
	}

	var pool []record
	seen := map[string]bool{}
	reqs := 0
	// search returns an error only for real failures; "not found" is an empty hit.
	search := func(q url.Values) error {
		key := q.Encode()
		if seen[key] || reqs >= maxPoolReq {
			return nil
		}
		seen[key] = true
		reqs++
		var recs []record
		if err := c.getJSON(ctx, "/api/search", q, &recs); err != nil && !errors.Is(err, errNotFound) {
			return err
		}
		slog.Info("lyrics: search hits", "n", len(recs))
		pool = append(pool, recs...)
		return nil
	}
	best := func() (Result, bool) {
		if rec, ok := pick(pool, cands, channelArtist(channel)+" "+cleanNoise(title), duration); ok {
			slog.Info("lyrics: picked", "artist", rec.ArtistName, "track", rec.TrackName, "dur", rec.Duration, "pool", len(pool))
			return build(rec, duration), true
		}
		return Result{}, false
	}

	for i, p := range cands {
		q := url.Values{"artist_name": {p.artist}, "track_name": {p.track}}
		if duration > 0 {
			q.Set("duration", strconv.Itoa(int(math.Round(duration))))
		}
		var rec record
		err := c.getJSON(ctx, "/api/get", q, &rec)
		if err == nil {
			slog.Info("lyrics: get hit", "artist", rec.ArtistName, "track", rec.TrackName, "dur", rec.Duration, "usable", rec.usable())
		}
		if err == nil && rec.usable() {
			return build(rec, duration), nil
		}
		if err != nil && !errors.Is(err, errNotFound) {
			return Result{}, err
		}

		if err := search(url.Values{"artist_name": {p.artist}, "track_name": {p.track}}); err != nil {
			return Result{}, err
		}
		if i == 0 {
			if err := search(url.Values{"q": {strings.TrimSpace(p.artist + " " + p.track)}}); err != nil {
				return Result{}, err
			}
		}
		if res, ok := best(); ok {
			return res, nil
		}
	}

	// Looser rounds, each with a different query composition; stop at the first
	// round that yields an acceptable record.
	clean := cleanNoise(title)
	spaced := strings.TrimSpace(sepRe.ReplaceAllString(clean, " "))
	rounds := [][]url.Values{{{"track_name": {cands[0].track}}}}
	for _, p := range cands {
		rounds = append(rounds, []url.Values{{"q": {strings.TrimSpace(p.artist + " " + p.track)}}})
	}
	rounds = append(rounds,
		[]url.Values{{"q": {spaced}}},
		[]url.Values{{"q": {tidy(widen(title))}}},
		[]url.Values{{"q": {strings.TrimSpace(channelArtist(channel) + " " + cands[0].track)}}},
		[]url.Values{{"q": {keyWords(spaced, 6)}}},
	)
	for _, p := range cands[1:] {
		rounds = append(rounds, []url.Values{{"track_name": {p.track}}, {"q": {p.track}}})
	}
	for _, qs := range rounds {
		for _, q := range qs {
			if q.Get("q") == "" && q.Get("track_name") == "" {
				continue
			}
			if err := search(q); err != nil {
				return Result{}, err
			}
		}
		if res, ok := best(); ok {
			return res, nil
		}
	}
	return Result{}, nil
}

// pick chooses the best pooled record (highest score; see score).
func pick(recs []record, cands []pair, hint string, duration float64) (record, bool) {
	var best record
	bestScore, found := -1, false
	for _, r := range recs {
		if !r.usable() {
			continue
		}
		if s := score(r, cands, hint, duration); s > bestScore {
			best, bestScore, found = r, s, true
		}
	}
	return best, found
}

// score rates one record against the guesses, or -1 if it is not acceptable.
// Its track must match one of the guesses; it is then accepted only if the
// artist also matches (a guess or the channel name) or, failing that, the
// track name is near-exact and the duration within 5s. Higher is better:
// track match, artist match, then bonus (duration gap, synced lyrics).
func score(r record, cands []pair, hint string, duration float64) int {
	near := duration > 0 && r.Duration > 0 && math.Abs(r.Duration-duration) <= 5
	match := -1
	for _, p := range cands {
		ts := trackSim(r.TrackName, p.track)
		if ts == 0 {
			continue
		}
		as := artistSim(r.ArtistName, p.artist, hint)
		if as == 0 && !(ts >= 3 && near) {
			continue
		}
		if s := ts*10 + as*4; s > match {
			match = s
		}
	}
	if match < 0 {
		return -1
	}
	return match + bonus(r, duration)
}

// bonus favours a close duration and synced lyrics.
func bonus(r record, duration float64) int {
	b := 0
	if duration > 0 && r.Duration > 0 {
		d := math.Abs(r.Duration - duration)
		switch {
		case d <= SyncTolerance:
			b = 6
		case d <= 10:
			b = 3
		}
	}
	if strings.TrimSpace(r.SyncedLyrics) != "" {
		b++
	}
	return b
}

// Candidate is one search hit offered for a manual choice.
type Candidate struct {
	ID       int     `json:"id"`
	Artist   string  `json:"artist"`
	Track    string  `json:"track"`
	Album    string  `json:"album,omitempty"`
	Duration float64 `json:"duration"`
	// Diff is record minus video length in seconds (0 when either is unknown).
	Diff float64 `json:"diff"`
	// Synced: picking it gives timed lines (has them and Diff within SyncTolerance).
	Synced bool `json:"synced"`
}

const (
	MaxQueryRunes = 100
	maxResults    = 20
)

// Search runs a free LRCLIB search for a manual choice. An empty q searches
// for the best guess from the title, which is returned as the query used.
// Hits are ranked like the automatic match but none are dropped for not
// matching the guesses: the person picking knows better.
func (c *Client) Search(ctx context.Context, q, title, channel string, duration float64) (string, []Candidate, error) {
	cands := candidates(title, channel)
	q = strings.TrimSpace(q)
	if q == "" && len(cands) > 0 {
		q = strings.TrimSpace(cands[0].artist + " " + cands[0].track)
	}
	if rs := []rune(q); len(rs) > MaxQueryRunes {
		q = string(rs[:MaxQueryRunes])
	}
	if q == "" {
		return "", []Candidate{}, nil
	}
	fctx, cancel := context.WithTimeout(ctx, fetchBudget)
	defer cancel()
	var recs []record
	if err := c.getJSON(fctx, "/api/search", url.Values{"q": {q}}, &recs); err != nil && !errors.Is(err, errNotFound) {
		return q, nil, err
	}

	hint := channelArtist(channel) + " " + cleanNoise(title)
	type ranked struct {
		rec   record
		score int
	}
	var rs []ranked
	seen := map[int]bool{}
	for _, r := range recs {
		if !r.usable() || r.ID <= 0 || seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		s := score(r, cands, hint, duration)
		if s < 0 {
			s = bonus(r, duration) - 1000 // unmatched: after every match
		}
		rs = append(rs, ranked{r, s})
	}
	sort.SliceStable(rs, func(i, j int) bool { return rs[i].score > rs[j].score })
	if len(rs) > maxResults {
		rs = rs[:maxResults]
	}
	out := make([]Candidate, 0, len(rs))
	for _, x := range rs {
		r := x.rec
		cd := Candidate{ID: r.ID, Artist: r.ArtistName, Track: r.TrackName, Album: r.AlbumName, Duration: r.Duration}
		if duration > 0 && r.Duration > 0 {
			cd.Diff = math.Round((r.Duration-duration)*10) / 10
			cd.Synced = math.Abs(r.Duration-duration) <= SyncTolerance && len(ParseLRC(r.SyncedLyrics)) > 0
		}
		out = append(out, cd)
	}
	return q, out, nil
}

// build turns a record into a Result, applying the sync-trust rule.
func build(rec record, duration float64) Result {
	res := Result{ID: rec.ID, Artist: rec.ArtistName, Track: rec.TrackName}
	trusted := duration > 0 && rec.Duration > 0 && math.Abs(rec.Duration-duration) <= SyncTolerance
	if trusted {
		if lines := ParseLRC(rec.SyncedLyrics); len(lines) > 0 {
			res.Synced = lines
			res.Found = true
			return res
		}
	}
	plain := strings.TrimSpace(rec.PlainLyrics)
	if plain == "" {
		// Only timestamps available but not trusted: show the text without them.
		var b strings.Builder
		for _, l := range ParseLRC(rec.SyncedLyrics) {
			b.WriteString(l.Text)
			b.WriteByte('\n')
		}
		plain = strings.TrimSpace(b.String())
	}
	res.Plain = plain
	res.Found = plain != ""
	return res
}

var (
	tagRe   = regexp.MustCompile(`\[(\d+):(\d{1,2})(?:[.:](\d{1,3}))?\]`)
	wordRe  = regexp.MustCompile(`<\d+:\d{1,2}(?:[.:]\d{1,3})?>`)
	spaceRe = regexp.MustCompile(`\s+`)
)

// ParseLRC parses "[mm:ss.xx] text" lines (several timestamps per line are
// allowed) into lines sorted by time. Metadata tags and empty lines are dropped.
func ParseLRC(s string) []Line {
	var out []Line
	for _, raw := range strings.Split(s, "\n") {
		raw = strings.TrimSpace(raw)
		tags := tagRe.FindAllStringSubmatchIndex(raw, -1)
		if len(tags) == 0 || tags[0][0] != 0 {
			continue
		}
		// Timestamps must be contiguous at the start of the line.
		end := 0
		var times []float64
		for _, m := range tags {
			if m[0] != end {
				break
			}
			end = m[1]
			mins, _ := strconv.Atoi(raw[m[2]:m[3]])
			sec, _ := strconv.Atoi(raw[m[4]:m[5]])
			t := float64(mins*60 + sec)
			if m[6] >= 0 {
				if f, err := strconv.ParseFloat("0."+raw[m[6]:m[7]], 64); err == nil {
					t += f
				}
			}
			times = append(times, t)
		}
		text := strings.TrimSpace(wordRe.ReplaceAllString(raw[end:], ""))
		if text == "" {
			continue
		}
		for _, t := range times {
			out = append(out, Line{T: t, Text: text})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].T < out[j].T })
	return out
}

var (
	noiseBracket = regexp.MustCompile(`(?i)\s*[(\[][^)\]]*(official|video|audio|lyric|lirik|terjemahan|\bmv\b|m/v|\bhd\b|\bhq\b|4k|visuali[sz]er|explicit|clip|music|remaster|\blive\b|acoustic|version|\bcover\b|\bsub\b|\bft\b|feat|prod\.)[^)\]]*[)\]]`)
	noisePlain   = regexp.MustCompile(`(?i)\b(official\s+(music\s+)?(video|audio|lyric\s+video)|live\s+(video|session|performance|version|clip)|lyric\s+video|lyrics?\s+video|video\s+clip|(\d{4}\s+)?remaster(ed)?(\s+\d{4})?|lyrics?|lirik|official)\b`)
	featRe       = regexp.MustCompile(`(?i)\s+(ft\.?|feat\.?|featuring)\s+.*$`)
	topicRe      = regexp.MustCompile(`(?i)\s*-\s*topic$`)
	vevoRe       = regexp.MustCompile(`(?i)\s*(vevo|official)$`)
	sepRe        = regexp.MustCompile(`\s+[-–—|]\s+`)
	multiRe      = regexp.MustCompile(`(?i)\s*(?:,|&|×|\s+x\s+|\s+and\s+|\s+vs\.?\s+)\s*`)
	trailParenRe = regexp.MustCompile(`\s*[(\[][^)\]]*[)\]]\s*$`)
)

func tidy(s string) string {
	return strings.Trim(spaceRe.ReplaceAllString(s, " "), " -–—|:\"'")
}

// widen maps full-width forms and CJK brackets to ASCII so the noise regexes
// see "【MV】" as "[MV]" and "｜" as "|". Case is preserved.
func widen(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 0xFF01 && r <= 0xFF5E:
			r -= 0xFEE0
		case r == 0x3000:
			return ' '
		}
		switch r {
		case '【', '「', '『', '〈', '《':
			return '['
		case '】', '」', '』', '〉', '》':
			return ']'
		case '／':
			return '/'
		}
		return r
	}, s)
}

// cleanNoise strips "(Official Video)", "[HD]", "Lyrics", "Remastered 2011" and
// the like. If that leaves nothing (a song literally called "Lyrics"), the
// untouched title is kept.
func cleanNoise(title string) string {
	w := widen(title)
	t := tidy(noisePlain.ReplaceAllString(noiseBracket.ReplaceAllString(w, ""), ""))
	t = dropNoiseTail(t)
	if t == "" {
		t = tidy(w)
	}
	return t
}

var noiseWords = map[string]bool{
	"official": true, "live": true, "video": true, "audio": true, "music": true, "lyric": true, "lyrics": true,
	"lirik": true, "session": true, "performance": true, "version": true, "clip": true, "hd": true, "hq": true,
	"mv": true, "visualizer": true, "remastered": true, "acoustic": true,
}

// dropNoiseTail removes trailing " - segment" parts made only of noise words
// ("Artist - Song - Live Video" -> "Artist - Song") so the split is not thrown off.
func dropNoiseTail(t string) string {
	for {
		locs := sepRe.FindAllStringIndex(t, -1)
		if len(locs) == 0 {
			return t
		}
		last := locs[len(locs)-1]
		ws := words(t[last[1]:])
		if len(ws) == 0 {
			return tidy(t[:last[0]])
		}
		for _, w := range ws {
			if !noiseWords[w] {
				return t
			}
		}
		t = tidy(t[:last[0]])
	}
}

// keyWords keeps the first n words longer than two characters, a last-resort
// query that survives stray punctuation or tags in the title.
func keyWords(s string, n int) string {
	var out []string
	for _, w := range words(s) {
		if len([]rune(w)) > 2 {
			out = append(out, w)
		}
		if len(out) == n {
			break
		}
	}
	return strings.Join(out, " ")
}

func channelArtist(channel string) string {
	return tidy(vevoRe.ReplaceAllString(topicRe.ReplaceAllString(widen(channel), ""), ""))
}

// CleanTitle guesses (artist, track) from a YouTube title and channel name.
// "Artist - Title (Official Video)" is split on the first dash; otherwise the
// cleaned channel name is the artist.
func CleanTitle(title, channel string) (artist, track string) {
	t := cleanNoise(title)
	artist = channelArtist(channel)

	if loc := sepRe.FindStringIndex(t); loc != nil {
		left, right := tidy(t[:loc[0]]), tidy(t[loc[1]:])
		if left != "" && right != "" {
			artist, track = left, right
		}
	}
	if track == "" {
		track = t
	}
	return tidy(featRe.ReplaceAllString(artist, "")), tidy(featRe.ReplaceAllString(track, ""))
}

type pair struct{ artist, track string }

// candidates lists plausible (artist, track) readings of a video, most likely
// first: the dash split, the swapped split ("Title - Artist"), channel as artist
// with the whole title as track, then variants (first of several artists, each
// side of "Romaji / Original", track without a trailing bracket).
func candidates(title, channel string) []pair {
	var out []pair
	seen := map[string]bool{}
	add := func(a, tr string) {
		a = tidy(featRe.ReplaceAllString(a, ""))
		tr = tidy(featRe.ReplaceAllString(tr, ""))
		if tr == "" {
			return
		}
		k := fold(a) + "|" + fold(tr)
		if seen[k] {
			return
		}
		seen[k] = true
		out = append(out, pair{a, tr})
	}

	// variants adds readings derived from p, right after p itself.
	variants := func(p pair) {
		if first := multiRe.Split(p.artist, 2)[0]; first != "" && first != p.artist {
			add(first, p.track)
		}
		if parts := strings.Split(p.track, " / "); len(parts) > 1 {
			for _, part := range parts {
				add(p.artist, part)
			}
		}
		if stripped := trailParenRe.ReplaceAllString(p.track, ""); stripped != p.track {
			add(p.artist, stripped)
		}
	}

	t := cleanNoise(title)
	a, tr := CleanTitle(title, channel)
	add(a, tr)
	variants(pair{a, tr})
	if loc := sepRe.FindStringIndex(t); loc != nil {
		left, right := tidy(t[:loc[0]]), tidy(t[loc[1]:])
		if left != "" && right != "" {
			add(right, left)
		}
	}
	if segs := sepRe.Split(t, -1); len(segs) > 2 {
		add(tidy(segs[0]), tidy(segs[1]))
		add(tidy(segs[1]), tidy(segs[0]))
	}
	add(channelArtist(channel), t)
	if len(out) > maxCands {
		out = out[:maxCands]
	}
	return out
}

var accents = strings.NewReplacer(
	"à", "a", "á", "a", "â", "a", "ã", "a", "ä", "a", "å", "a", "ā", "a",
	"è", "e", "é", "e", "ê", "e", "ë", "e", "ē", "e",
	"ì", "i", "í", "i", "î", "i", "ï", "i", "ī", "i",
	"ò", "o", "ó", "o", "ô", "o", "õ", "o", "ö", "o", "ø", "o", "ō", "o",
	"ù", "u", "ú", "u", "û", "u", "ü", "u", "ū", "u",
	"ç", "c", "ñ", "n", "ß", "ss", "ý", "y", "ÿ", "y", "š", "s", "ž", "z", "ł", "l",
)

// words lowercases s, drops accents and width, and splits it on anything that
// is not a letter or digit.
func words(s string) []string {
	s = accents.Replace(strings.ToLower(widen(s)))
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func fold(s string) string { return strings.Join(words(s), "") }

// trackSim scores two track names: 3 equal, 2 one contains the other (min 3
// chars), 1 word overlap >= 60% (Jaccard), 0 unrelated.
func trackSim(a, b string) int {
	fa, fb := fold(a), fold(b)
	if fa == "" || fb == "" {
		return 0
	}
	if fa == fb {
		return 3
	}
	if len(fa) >= 3 && len(fb) >= 3 && (strings.Contains(fa, fb) || strings.Contains(fb, fa)) {
		return 2
	}
	wa, wb := words(a), words(b)
	set := map[string]bool{}
	for _, w := range wa {
		set[w] = true
	}
	inter, union := 0, len(set)
	seenB := map[string]bool{}
	for _, w := range wb {
		if seenB[w] {
			continue
		}
		seenB[w] = true
		if set[w] {
			inter++
		} else {
			union++
		}
	}
	if union > 0 && float64(inter)/float64(union) >= 0.6 {
		return 1
	}
	return 0
}

// artistSim is 2 when the record's artist equals or contains/is contained in
// the guessed artist or the channel name, else 0.
func artistSim(recArtist string, guesses ...string) int {
	fr := fold(recArtist)
	if fr == "" {
		return 0
	}
	for _, g := range guesses {
		fg := fold(g)
		if fg == "" {
			continue
		}
		if fr == fg || len(fg) >= 3 && strings.Contains(fr, fg) || len(fr) >= 3 && strings.Contains(fg, fr) {
			return 2
		}
	}
	return 0
}
