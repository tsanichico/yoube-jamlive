package ytdlp

import (
	"context"
	"errors"
	"testing"
)

type stubAPI struct {
	err   error
	calls int
}

func (s *stubAPI) Search(context.Context, string, int, int) ([]Video, bool, error) {
	s.calls++
	return []Video{{VideoID: "aaaaaaaaaaa", Title: "from the API"}}, true, s.err
}

func (s *stubAPI) Playlist(context.Context, string, int) (Playlist, error) {
	s.calls++
	return Playlist{ID: "PL1", Title: "api list", Items: []Video{{VideoID: "aaaaaaaaaaa"}}}, s.err
}

func (s *stubAPI) Lookup(context.Context, string) (Video, error) {
	s.calls++
	return Video{VideoID: "aaaaaaaaaaa", Title: "from the API"}, s.err
}

func TestAPIAnswersWithoutYtdlp(t *testing.T) {
	// the yt-dlp path does not exist: any call to it would fail
	c := New("/nonexistent/yt-dlp", "")
	api := &stubAPI{}
	c.SetAPI(api)
	ctx := context.Background()
	if v, more, err := c.Search(ctx, "x", 0, 12); err != nil || len(v) != 1 || !more || v[0].Title != "from the API" {
		t.Errorf("Search = %+v %v %v", v, more, err)
	}
	if pl, err := c.Playlist(ctx, "PL1", 10); err != nil || pl.Title != "api list" {
		t.Errorf("Playlist = %+v %v", pl, err)
	}
	if v, err := c.Lookup(ctx, "aaaaaaaaaaa"); err != nil || v.Title != "from the API" {
		t.Errorf("Lookup = %+v %v", v, err)
	}
	if api.calls != 3 {
		t.Errorf("API called %d times, want 3", api.calls)
	}
}

func TestAPIErrorFallsBackToYtdlp(t *testing.T) {
	c := New("/nonexistent/yt-dlp", "")
	api := &stubAPI{err: errors.New("quota")}
	c.SetAPI(api)
	ctx := context.Background()
	// yt-dlp is missing, so reaching it shows as its own error, never the API's result
	if v, _, err := c.Search(ctx, "x", 0, 12); err == nil || len(v) != 0 {
		t.Errorf("Search after an API error: %+v %v", v, err)
	}
	if _, err := c.Playlist(ctx, "PL1", 10); err == nil {
		t.Error("Playlist did not fall back")
	}
	if _, err := c.Lookup(ctx, "aaaaaaaaaaa"); err == nil {
		t.Error("Lookup did not fall back")
	}
	if api.calls != 3 {
		t.Errorf("API called %d times, want 3", api.calls)
	}
}
