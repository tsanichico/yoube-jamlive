package room

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

type lyricsCall struct {
	video, mode string
	id          int
	dur         float64
}

func lyricsRoom(fail error) (*Room, *chatOut, chan lyricsCall) {
	calls := make(chan lyricsCall, 4)
	r := New(context.Background(), Config{
		LyricsSet: func(_ context.Context, v, mode string, id int, dur float64) (string, error) {
			calls <- lyricsCall{v, mode, id, dur}
			return "Right – Song", fail
		},
	})
	out := &chatOut{}
	r.SetBroadcaster(out)
	r.st.Members = []Member{{ID: "h", Name: "Host", IsHost: true}, {ID: "g", Name: "Ani"}}
	r.st.Current = &Item{ID: "i1", VideoID: "vid", Title: "Song", Duration: 200}
	return r, out, calls
}

// settle runs the closure the async LyricsSet posts back to the room loop.
func settle(t *testing.T, r *Room) {
	t.Helper()
	select {
	case f := <-r.actions:
		f()
	case <-time.After(2 * time.Second):
		t.Fatal("LyricsSet result never reached the room")
	}
}

func TestLyricsSet(t *testing.T) {
	r, out, calls := lyricsRoom(nil)
	if err := send(r, "g", "lyrics.set", `{"videoId":"vid","mode":"pick","id":42}`); err != nil {
		t.Fatal(err)
	}
	if c := <-calls; c != (lyricsCall{"vid", "pick", 42, 200}) {
		t.Fatalf("call = %+v", c)
	}
	settle(t, r)
	if len(out.all) != 1 || out.all[0].Type != "lyricsChanged" {
		t.Fatalf("broadcast = %+v", out.all)
	}
	if n := len(r.auditLog); n != 1 || r.auditLog[0].Action != "lyrics.set" || r.auditLog[0].Detail != "Right – Song" {
		t.Fatalf("audit = %+v", r.auditLog)
	}

	if send(r, "g", "lyrics.set", `{"videoId":"vid","mode":"auto"}`) == nil {
		t.Error("second choice inside the gap accepted")
	}
	delete(r.lyricsAt, "g")
	for _, p := range []string{
		`{"videoId":"old","mode":"pick","id":1}`, // song changed
		`{"videoId":"vid","mode":"pick","id":0}`, // no id
		`{"videoId":"vid","mode":"x"}`,           // unknown mode
	} {
		if send(r, "g", "lyrics.set", p) == nil {
			t.Errorf("accepted %s", p)
		}
		delete(r.lyricsAt, "g")
	}
}

func TestLyricsSetLockedAndNotVoted(t *testing.T) {
	r, _, calls := lyricsRoom(nil)
	r.st.Locks.Playback = true
	if send(r, "g", "lyrics.set", `{"videoId":"vid","mode":"none"}`) == nil {
		t.Fatal("guest changed lyrics while playback is locked")
	}
	if err := send(r, "h", "lyrics.set", `{"videoId":"vid","mode":"none"}`); err != nil {
		t.Fatal(err)
	}
	<-calls
	settle(t, r)

	r.st.Locks.Playback = false
	r.st.VoteMode = true
	if err := send(r, "g", "lyrics.set", `{"videoId":"vid","mode":"auto"}`); err != nil {
		t.Fatal(err)
	}
	if r.st.Vote != nil {
		t.Fatal("lyrics.set started a vote")
	}
	<-calls
	settle(t, r)
}

func TestLyricsSetFailureToasts(t *testing.T) {
	r, out, calls := lyricsRoom(errors.New("lyrics not found on LRCLIB"))
	if err := send(r, "g", "lyrics.set", `{"videoId":"vid","mode":"pick","id":9}`); err != nil {
		t.Fatal(err)
	}
	<-calls
	settle(t, r)
	if len(out.all) != 0 || out.count("g", "toast") != 1 {
		t.Fatalf("want a toast to the sender only: all=%v sent=%v", out.all, out.sent)
	}
	if len(r.auditLog) != 0 {
		t.Fatalf("failed change audited: %+v", r.auditLog)
	}
}

type offsetCall struct {
	video, title string
	dur          float64
	id           int
	off          float64
}

func offsetRoom(fail error) (*Room, *chatOut, chan offsetCall) {
	r, out, _ := lyricsRoom(nil)
	calls := make(chan offsetCall, 4)
	r.cfg.LyricsOffset = func(_ context.Context, v, title, _ string, dur float64, id int, off float64) (float64, error) {
		calls <- offsetCall{v, title, dur, id, off}
		return 1.5, fail
	}
	return r, out, calls
}

func TestLyricsOffset(t *testing.T) {
	r, out, calls := offsetRoom(nil)
	if err := send(r, "g", "lyrics.offset", `{"videoId":"vid","id":42,"offset":1.53}`); err != nil {
		t.Fatal(err)
	}
	if c := <-calls; c != (offsetCall{"vid", "Song", 200, 42, 1.53}) {
		t.Fatalf("call = %+v", c)
	}
	settle(t, r)
	if len(out.all) != 1 || out.all[0].Type != "lyricsOffset" {
		t.Fatalf("broadcast = %+v", out.all)
	}
	var p struct {
		VideoID string  `json:"videoId"`
		ID      int     `json:"id"`
		Offset  float64 `json:"offset"`
	}
	if err := json.Unmarshal(out.all[0].Payload, &p); err != nil || p.VideoID != "vid" || p.ID != 42 || p.Offset != 1.5 {
		t.Fatalf("payload = %+v err=%v", p, err)
	}
	if n := len(r.auditLog); n != 1 || r.auditLog[0].Action != "lyrics.offset" || r.auditLog[0].Detail != "+1.5 s" {
		t.Fatalf("audit = %+v", r.auditLog)
	}

	if send(r, "g", "lyrics.offset", `{"videoId":"vid","id":42,"offset":2}`) == nil {
		t.Error("second shift inside the gap accepted")
	}
	for _, p := range []string{
		`{"videoId":"old","id":42,"offset":1}`, // song changed
		`{"videoId":"vid","id":0,"offset":1}`,  // no record
	} {
		delete(r.offsetAt, "g")
		if send(r, "g", "lyrics.offset", p) == nil {
			t.Errorf("accepted %s", p)
		}
	}
}

func TestLyricsOffsetLockedAndNotVoted(t *testing.T) {
	r, _, calls := offsetRoom(nil)
	r.st.Locks.Playback = true
	if send(r, "g", "lyrics.offset", `{"videoId":"vid","id":42,"offset":1}`) == nil {
		t.Fatal("guest shifted lyrics while playback is locked")
	}
	r.st.Locks.Playback = false
	r.st.VoteMode = true
	if err := send(r, "g", "lyrics.offset", `{"videoId":"vid","id":42,"offset":1}`); err != nil {
		t.Fatal(err)
	}
	if r.st.Vote != nil {
		t.Fatal("lyrics.offset started a vote")
	}
	<-calls
	settle(t, r)
}

func TestLyricsOffsetFailureToasts(t *testing.T) {
	r, out, calls := offsetRoom(errors.New("the lyrics have changed"))
	if err := send(r, "g", "lyrics.offset", `{"videoId":"vid","id":42,"offset":1}`); err != nil {
		t.Fatal(err)
	}
	<-calls
	settle(t, r)
	if len(out.all) != 0 || out.count("g", "toast") != 1 || len(r.auditLog) != 0 {
		t.Fatalf("want only a toast to the sender: all=%v sent=%v audit=%v", out.all, out.sent, r.auditLog)
	}
}
