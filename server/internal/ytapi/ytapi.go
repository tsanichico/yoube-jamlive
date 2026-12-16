// Package ytapi is a client for the YouTube Data API v3, used before yt-dlp
// for search, playlist and single-video info. YouTube often blocks data
// center addresses for yt-dlp ("confirm you're not a bot"); the official API
// does not care where it is called from, but its free quota is small (a
// search costs 100 units of a 10,000 daily budget, a video lookup 1), so any
// failure here, a spent quota included, falls back to yt-dlp.
package ytapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"youbejam/internal/ytdlp"
)

// ErrUnavailable: the API is switched off for now (quota spent, key refused);
// callers go to yt-dlp without asking again.
var ErrUnavailable = errors.New("YouTube API unavailable")

const (
	baseURL     = "https://www.googleapis.com/youtube/v3"
	searchMax   = 50 // one search call returns this many hits; paging cuts them up
	cacheTTL    = 10 * time.Minute
	quotaPause  = time.Hour // quota resets at midnight Pacific; ask again every hour
	keyPause    = 24 * time.Hour
	errorPause  = 30 * time.Second // network trouble or a 5xx: let the next call retry soon
	maxResponse = 4 << 20
)

type Client struct {
	key  string
	base string
	hc   *http.Client
	log  *slog.Logger

	mu      sync.Mutex
	until   time.Time // no calls before this
	cache   map[string]searchEntry
	nowFunc func() time.Time
}

type searchEntry struct {
	at   time.Time
	vids []ytdlp.Video
}

func New(key string, log *slog.Logger) *Client {
	if log == nil {
		log = slog.Default()
	}
	return &Client{
		key:     key,
		base:    baseURL,
		hc:      &http.Client{Timeout: 15 * time.Second},
		log:     log.With("component", "ytapi"),
		cache:   map[string]searchEntry{},
		nowFunc: time.Now,
	}
}

// ---- transport ----

type apiError struct {
	Error struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Errors  []struct {
			Reason string `json:"reason"`
		} `json:"errors"`
	} `json:"error"`
}

func (c *Client) pause(d time.Duration, why string) {
	c.mu.Lock()
	c.until = c.nowFunc().Add(d)
	c.mu.Unlock()
	c.log.Warn("YouTube API paused, using yt-dlp", "for", d.String(), "why", why)
}

func (c *Client) get(ctx context.Context, endpoint string, q url.Values, out any) error {
	c.mu.Lock()
	blocked := c.nowFunc().Before(c.until)
	c.mu.Unlock()
	if blocked {
		return ErrUnavailable
	}
	q.Set("key", c.key)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/"+endpoint+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		// url.Error would carry the request URL, and with it the key
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		c.pause(errorPause, err.Error())
		return fmt.Errorf("YouTube API: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return fmt.Errorf("YouTube API: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		var ae apiError
		_ = json.Unmarshal(body, &ae)
		reason := ""
		if len(ae.Error.Errors) > 0 {
			reason = ae.Error.Errors[0].Reason
		}
		switch {
		case reason == "quotaExceeded" || reason == "dailyLimitExceeded" || reason == "rateLimitExceeded":
			c.pause(quotaPause, reason)
			return ErrUnavailable
		case reason == "keyInvalid" || reason == "forbidden" && strings.Contains(ae.Error.Message, "not enabled"),
			reason == "accessNotConfigured", resp.StatusCode == http.StatusBadRequest && strings.Contains(ae.Error.Message, "API key"):
			c.pause(keyPause, "key refused: "+reason)
			return ErrUnavailable
		case resp.StatusCode >= 500:
			c.pause(errorPause, resp.Status)
		}
		return fmt.Errorf("YouTube API: %s %s", resp.Status, reason)
	}
	return json.Unmarshal(body, out)
}

// ---- videos ----

type videoItem struct {
	ID      string `json:"id"`
	Snippet struct {
		Title        string `json:"title"`
		ChannelID    string `json:"channelId"`
		ChannelTitle string `json:"channelTitle"`
		PublishedAt  string `json:"publishedAt"`
		Live         string `json:"liveBroadcastContent"`
	} `json:"snippet"`
	Details struct {
		Duration string `json:"duration"`
	} `json:"contentDetails"`
	Stats struct {
		Views string `json:"viewCount"`
	} `json:"statistics"`
}

func (v videoItem) video() ytdlp.Video {
	out := ytdlp.Video{
		VideoID:   v.ID,
		Title:     v.Snippet.Title,
		Channel:   v.Snippet.ChannelTitle,
		ChannelID: v.Snippet.ChannelID,
		Thumb:     ytdlp.Thumb(v.ID),
	}
	if v.Snippet.Live == "none" || v.Snippet.Live == "" {
		out.Duration = parseDuration(v.Details.Duration)
	} // live and upcoming: 0 = unknown
	out.Views, _ = strconv.ParseInt(v.Stats.Views, 10, 64)
	if t, err := time.Parse(time.RFC3339, v.Snippet.PublishedAt); err == nil {
		out.Uploaded = t.Unix()
	}
	return out
}

var durRe = regexp.MustCompile(`^P(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

// parseDuration reads an ISO 8601 duration like PT1H2M3S (0 when it is not one).
func parseDuration(s string) float64 {
	m := durRe.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	n := func(i int) float64 { f, _ := strconv.ParseFloat(m[i], 64); return f }
	return n(1)*86400 + n(2)*3600 + n(3)*60 + n(4)
}

// videos fetches the details of ids (any number), in the order given;
// unavailable videos are left out.
func (c *Client) videos(ctx context.Context, ids []string) ([]ytdlp.Video, error) {
	byID := make(map[string]ytdlp.Video, len(ids))
	for rest := ids; len(rest) > 0; {
		n := min(len(rest), 50)
		var res struct {
			Items []videoItem `json:"items"`
		}
		err := c.get(ctx, "videos", url.Values{
			"part":       {"snippet,contentDetails,statistics"},
			"id":         {strings.Join(rest[:n], ",")},
			"maxResults": {"50"},
		}, &res)
		if err != nil {
			return nil, err
		}
		for _, it := range res.Items {
			byID[it.ID] = it.video()
		}
		rest = rest[n:]
	}
	out := make([]ytdlp.Video, 0, len(ids))
	for _, id := range ids {
		if v, ok := byID[id]; ok {
			out = append(out, v)
		}
	}
	return out, nil
}

// Lookup fetches one video (1 quota unit).
func (c *Client) Lookup(ctx context.Context, id string) (ytdlp.Video, error) {
	vs, err := c.videos(ctx, []string{id})
	if err != nil {
		return ytdlp.Video{}, err
	}
	if len(vs) == 0 {
		return ytdlp.Video{}, fmt.Errorf("YouTube API: video %s not found", id)
	}
	return vs[0], nil
}

// Search returns hits [offset, offset+n) of the query. One call (100 quota
// units) fetches up to 50 hits, kept for ten minutes, so paging through them
// costs nothing more; past 50 there is nothing more to show.
func (c *Client) Search(ctx context.Context, q string, offset, n int) ([]ytdlp.Video, bool, error) {
	q = strings.TrimSpace(q)
	if q == "" || n <= 0 {
		return nil, false, nil
	}
	key := strings.ToLower(q)
	c.mu.Lock()
	e, ok := c.cache[key]
	if ok && c.nowFunc().Sub(e.at) > cacheTTL {
		delete(c.cache, key)
		ok = false
	}
	c.mu.Unlock()
	if !ok {
		var res struct {
			Items []struct {
				ID struct {
					VideoID string `json:"videoId"`
				} `json:"id"`
			} `json:"items"`
		}
		err := c.get(ctx, "search", url.Values{
			"part":       {"id"},
			"type":       {"video"},
			"q":          {q},
			"maxResults": {strconv.Itoa(searchMax)},
		}, &res)
		if err != nil {
			return nil, false, err
		}
		ids := make([]string, 0, len(res.Items))
		for _, it := range res.Items {
			if it.ID.VideoID != "" {
				ids = append(ids, it.ID.VideoID)
			}
		}
		vids, err := c.videos(ctx, ids)
		if err != nil {
			return nil, false, err
		}
		e = searchEntry{at: c.nowFunc(), vids: vids}
		c.mu.Lock()
		for k, old := range c.cache {
			if c.nowFunc().Sub(old.at) > cacheTTL {
				delete(c.cache, k)
			}
		}
		c.cache[key] = e
		c.mu.Unlock()
	}
	offset = max(offset, 0)
	if offset >= len(e.vids) {
		return []ytdlp.Video{}, false, nil
	}
	end := min(offset+n, len(e.vids))
	return append([]ytdlp.Video(nil), e.vids[offset:end]...), end < len(e.vids), nil
}

// Playlist returns the first max videos of a playlist (about 1 + 2 quota units per 50).
func (c *Client) Playlist(ctx context.Context, id string, max int) (ytdlp.Playlist, error) {
	var head struct {
		Items []struct {
			Snippet struct {
				Title string `json:"title"`
			} `json:"snippet"`
		} `json:"items"`
	}
	if err := c.get(ctx, "playlists", url.Values{"part": {"snippet"}, "id": {id}}, &head); err != nil {
		return ytdlp.Playlist{}, err
	}
	if len(head.Items) == 0 {
		return ytdlp.Playlist{}, fmt.Errorf("YouTube API: playlist %s not found or private", id)
	}
	pl := ytdlp.Playlist{ID: id, Title: head.Items[0].Snippet.Title}
	var ids []string
	token := ""
	for len(ids) < max {
		q := url.Values{"part": {"contentDetails"}, "playlistId": {id}, "maxResults": {"50"}}
		if token != "" {
			q.Set("pageToken", token)
		}
		var page struct {
			NextPageToken string `json:"nextPageToken"`
			Items         []struct {
				Details struct {
					VideoID string `json:"videoId"`
				} `json:"contentDetails"`
			} `json:"items"`
		}
		if err := c.get(ctx, "playlistItems", q, &page); err != nil {
			return ytdlp.Playlist{}, err
		}
		for _, it := range page.Items {
			if it.Details.VideoID != "" && len(ids) < max {
				ids = append(ids, it.Details.VideoID)
			}
		}
		if page.NextPageToken == "" {
			break
		}
		token = page.NextPageToken
	}
	items, err := c.videos(ctx, ids)
	if err != nil {
		return ytdlp.Playlist{}, err
	}
	pl.Items = items
	return pl, nil
}
