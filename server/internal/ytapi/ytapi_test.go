package ytapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseDuration(t *testing.T) {
	for in, want := range map[string]float64{
		"PT3M33S":    213,
		"PT1H2M3S":   3723,
		"PT45S":      45,
		"P1DT1H":     90000,
		"P0D":        0,
		"":           0,
		"not a time": 0,
	} {
		if got := parseDuration(in); got != want {
			t.Errorf("parseDuration(%q) = %v, want %v", in, got, want)
		}
	}
}

// fake serves search, videos, playlists and playlistItems and counts calls.
type fake struct {
	calls map[string]*atomic.Int32
	quota atomic.Bool
}

func newFake() *fake {
	f := &fake{calls: map[string]*atomic.Int32{}}
	for _, k := range []string{"search", "videos", "playlists", "playlistItems"} {
		f.calls[k] = new(atomic.Int32)
	}
	return f
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ep := strings.TrimPrefix(r.URL.Path, "/")
	f.calls[ep].Add(1)
	if r.URL.Query().Get("key") != "k" {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":{"code":400,"message":"API key not valid","errors":[{"reason":"keyInvalid"}]}}`)
		return
	}
	if f.quota.Load() {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"error":{"code":403,"message":"quota","errors":[{"reason":"quotaExceeded"}]}}`)
		return
	}
	switch ep {
	case "search":
		fmt.Fprint(w, `{"items":[`)
		for i := range 30 {
			if i > 0 {
				fmt.Fprint(w, ",")
			}
			fmt.Fprintf(w, `{"id":{"videoId":"vid%08d"}}`, i)
		}
		fmt.Fprint(w, `]}`)
	case "videos":
		ids := strings.Split(r.URL.Query().Get("id"), ",")
		fmt.Fprint(w, `{"items":[`)
		// reversed on purpose: the client must restore the order it asked for
		for i := len(ids) - 1; i >= 0; i-- {
			if ids[i] == "vidMISSING01" {
				continue
			}
			live := "none"
			if ids[i] == "vid00000003" {
				live = "live"
			}
			fmt.Fprintf(w, `{"id":%q,"snippet":{"title":"Song %s","channelId":"UCabc","channelTitle":"Chan","publishedAt":"2020-01-02T03:04:05Z","liveBroadcastContent":%q},"contentDetails":{"duration":"PT3M33S"},"statistics":{"viewCount":"1234"}}`,
				ids[i], ids[i], live)
			if i > 0 {
				fmt.Fprint(w, ",")
			}
		}
		fmt.Fprint(w, `]}`)
	case "playlists":
		fmt.Fprint(w, `{"items":[{"snippet":{"title":"My list"}}]}`)
	case "playlistItems":
		if r.URL.Query().Get("pageToken") == "" {
			fmt.Fprint(w, `{"nextPageToken":"p2","items":[{"contentDetails":{"videoId":"vid00000000"}},{"contentDetails":{"videoId":"vidMISSING01"}}]}`)
		} else {
			fmt.Fprint(w, `{"items":[{"contentDetails":{"videoId":"vid00000001"}}]}`)
		}
	}
}

func testClient(t *testing.T, key string) (*Client, *fake) {
	f := newFake()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	c := New(key, nil)
	c.base = srv.URL
	return c, f
}

func TestSearchPagesFromOneCall(t *testing.T) {
	c, f := testClient(t, "k")
	ctx := context.Background()
	vids, more, err := c.Search(ctx, "Some Band", 0, 12)
	if err != nil || len(vids) != 12 || !more {
		t.Fatalf("page 1: %d vids, more=%v, err=%v", len(vids), more, err)
	}
	if vids[0].VideoID != "vid00000000" || vids[0].Title != "Song vid00000000" || vids[0].Duration != 213 ||
		vids[0].Views != 1234 || vids[0].ChannelID != "UCabc" || vids[0].Uploaded != 1577934245 || vids[0].Thumb == "" {
		t.Errorf("video fields: %+v", vids[0])
	}
	if vids[11].VideoID != "vid00000011" {
		t.Errorf("order lost: item 12 is %s", vids[11].VideoID)
	}
	if vids[3].Duration != 0 {
		t.Errorf("a live video has duration %v, want 0 (unknown)", vids[3].Duration)
	}
	last, more, err := c.Search(ctx, "some band", 24, 12) // same query, other case and page
	if err != nil || len(last) != 6 || more {
		t.Fatalf("last page: %d vids, more=%v, err=%v", len(last), more, err)
	}
	if n := f.calls["search"].Load(); n != 1 {
		t.Errorf("%d search calls for two pages, want 1 (100 quota units each)", n)
	}
	if past, more, _ := c.Search(ctx, "some band", 60, 12); len(past) != 0 || more {
		t.Errorf("past the end: %d vids, more=%v", len(past), more)
	}
}

func TestLookupAndPlaylist(t *testing.T) {
	c, _ := testClient(t, "k")
	ctx := context.Background()
	v, err := c.Lookup(ctx, "vid00000007")
	if err != nil || v.VideoID != "vid00000007" || v.Duration != 213 {
		t.Fatalf("Lookup = %+v, %v", v, err)
	}
	if _, err := c.Lookup(ctx, "vidMISSING01"); err == nil {
		t.Error("Lookup of an unavailable video succeeded")
	}
	pl, err := c.Playlist(ctx, "PLabc", 100)
	if err != nil || pl.Title != "My list" || len(pl.Items) != 2 || pl.Items[1].VideoID != "vid00000001" {
		t.Fatalf("Playlist = %+v, %v (the unavailable entry must be dropped, pages joined)", pl, err)
	}
	if pl, _ := c.Playlist(ctx, "PLabc", 1); len(pl.Items) != 1 {
		t.Errorf("max 1: %d items", len(pl.Items))
	}
}

func TestQuotaPausesTheAPI(t *testing.T) {
	c, f := testClient(t, "k")
	now := time.Now()
	c.nowFunc = func() time.Time { return now }
	f.quota.Store(true)
	if _, _, err := c.Search(context.Background(), "x", 0, 12); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("quota error = %v, want ErrUnavailable", err)
	}
	before := f.calls["search"].Load()
	if _, err := c.Lookup(context.Background(), "vid00000001"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("while paused: %v", err)
	}
	if f.calls["videos"].Load() != 0 || f.calls["search"].Load() != before {
		t.Error("the API was called while paused")
	}
	// an hour later it is asked again, and works once the quota is back
	f.quota.Store(false)
	now = now.Add(quotaPause + time.Second)
	if _, err := c.Lookup(context.Background(), "vid00000001"); err != nil {
		t.Errorf("after the pause: %v", err)
	}
}

func TestBadKeyPausesAndNeverLeaksTheKey(t *testing.T) {
	c, f := testClient(t, "wrong-secret")
	if _, err := c.Lookup(context.Background(), "vid00000001"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("bad key: %v", err)
	}
	if _, err := c.Lookup(context.Background(), "vid00000001"); !errors.Is(err, ErrUnavailable) {
		t.Fatal("second call not short-circuited")
	}
	if n := f.calls["videos"].Load(); n != 1 {
		t.Errorf("%d calls with a refused key, want 1", n)
	}
	// a dead server: the error must not carry the URL (and the key in it)
	c2 := New("secret-key-123", nil)
	c2.base = "http://127.0.0.1:1"
	_, err := c2.Lookup(context.Background(), "vid00000001")
	if err == nil || strings.Contains(err.Error(), "secret-key-123") {
		t.Errorf("error leaks the key: %v", err)
	}
}
