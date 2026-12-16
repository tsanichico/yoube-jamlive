package room

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"youbejam/internal/ytdlp"
)

// chanOut hands each sent message to the test (search replies come from a goroutine).
type chanOut struct{ ch chan Envelope }

func (o chanOut) Broadcast([]byte) {}
func (o chanOut) Close(string)     {}
func (o chanOut) Send(_ string, b []byte) {
	var e Envelope
	_ = json.Unmarshal(b, &e)
	o.ch <- e
}

type searchReply struct {
	Items []ytdlp.Video `json:"items"`
	More  bool          `json:"more"`
	Error string        `json:"error"`
}

func searchRoom(t *testing.T) (*Room, chan Envelope, string) {
	t.Helper()
	gap := searchGap
	searchGap = 0 // these tests send searches back to back
	t.Cleanup(func() { searchGap = gap })
	dir := t.TempDir()
	counter := filepath.Join(dir, "count")
	// always a full page of 12 entries
	body := `{"entries":[`
	for i := range 12 {
		if i > 0 {
			body += ","
		}
		body += `{"id":"vid` + string(rune('a'+i)) + `aaaaaaa","title":"x"}`
	}
	body += `]}`
	script := filepath.Join(dir, "yt-dlp")
	src := "#!/bin/sh\necho x >> " + counter + "\nprintf '%s' '" + body + "'\n"
	if err := os.WriteFile(script, []byte(src), 0o755); err != nil {
		t.Fatal(err)
	}
	r := New(context.Background(), Config{Yt: ytdlp.New(script, "")})
	ch := make(chan Envelope, 4)
	r.out = chanOut{ch}
	r.st.Members = []Member{{ID: "g", Name: "Ani"}}
	return r, ch, counter
}

func reply(t *testing.T, ch chan Envelope) searchReply {
	t.Helper()
	select {
	case e := <-ch:
		if e.Type != "searchResult" {
			t.Fatalf("got %s", e.Type)
		}
		var res searchReply
		if err := json.Unmarshal(e.Payload, &res); err != nil {
			t.Fatal(err)
		}
		return res
	case <-time.After(5 * time.Second):
		t.Fatal("no searchResult")
	}
	return searchReply{}
}

func TestSearchPageCap(t *testing.T) {
	r, ch, counter := searchRoom(t)

	if err := send(r, "g", "search", `{"q":"dewa 19","reqId":1,"offset":12}`); err != nil {
		t.Fatal(err)
	}
	if res := reply(t, ch); len(res.Items) != 12 || !res.More {
		t.Fatalf("middle page: %d items, more=%v", len(res.Items), res.More)
	}
	// the 8th page is the last one even when YouTube has more
	if err := send(r, "g", "search", `{"q":"dewa 19","reqId":2,"offset":84}`); err != nil {
		t.Fatal(err)
	}
	if res := reply(t, ch); len(res.Items) != 12 || res.More {
		t.Fatalf("last page: %d items, more=%v", len(res.Items), res.More)
	}
	// past the cap: answered at once, yt-dlp never runs
	b, _ := os.ReadFile(counter)
	before := len(b)
	if err := send(r, "g", "search", `{"q":"dewa 19","reqId":3,"offset":96}`); err != nil {
		t.Fatal(err)
	}
	if res := reply(t, ch); len(res.Items) != 0 || res.More {
		t.Fatalf("past cap: %+v", res)
	}
	if b, _ := os.ReadFile(counter); len(b) != before {
		t.Error("yt-dlp ran past the page cap")
	}
}

func TestSearchGap(t *testing.T) {
	r, ch, _ := searchRoom(t)
	searchGap = time.Hour
	if err := send(r, "g", "search", `{"q":"dewa 19","reqId":1,"offset":0}`); err != nil {
		t.Fatal(err)
	}
	if res := reply(t, ch); res.Error != "" {
		t.Fatalf("first search refused: %q", res.Error)
	}
	// a second one at once is answered with an error, not dropped: the client waits on reqId
	if err := send(r, "g", "search", `{"q":"dewa 19","reqId":2,"offset":0}`); err != nil {
		t.Fatal(err)
	}
	if res := reply(t, ch); res.Error == "" || len(res.Items) != 0 {
		t.Fatalf("second search not refused: %+v", res)
	}
	// channel lookups share the gap
	if err := send(r, "g", "channel", `{"ref":"UCuAXFkgsw1L7xaCfnd5JJOw","sort":"popular","reqId":3,"offset":0}`); err != nil {
		t.Fatal(err)
	}
	if res := reply(t, ch); res.Error == "" {
		t.Fatalf("channel lookup not refused: %+v", res)
	}
}
