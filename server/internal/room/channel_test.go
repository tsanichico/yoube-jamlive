package room

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"youbejam/internal/ytdlp"
)

const testChan = "UCSJ4gkVC6NrvII8umztf0Ow"

type channelReply struct {
	Items   []ytdlp.Video    `json:"items"`
	More    bool             `json:"more"`
	Channel ytdlp.ChannelHit `json:"channel"`
	Error   string           `json:"error"`
}

// channelRoom has a yt-dlp that answers every call with a full page of 12
// videos of one channel and logs the URL (its last argument) of each call.
func channelRoom(t *testing.T) (*Room, chan Envelope, func() []string) {
	t.Helper()
	gap := searchGap
	searchGap = 0 // these tests send lookups back to back
	t.Cleanup(func() { searchGap = gap })
	dir := t.TempDir()
	urls := filepath.Join(dir, "urls")
	body := `{"channel":"Lofi Girl","channel_id":"` + testChan + `","uploader_id":"@LofiGirl","entries":[`
	for i := range 12 {
		if i > 0 {
			body += ","
		}
		body += `{"id":"vid` + string(rune('a'+i)) + `aaaaaaa","title":"x","timestamp":1607299200}`
	}
	body += `]}`
	script := filepath.Join(dir, "yt-dlp")
	src := "#!/bin/sh\nfor a; do :; done\necho \"$a\" >> " + urls + "\nprintf '%s' '" + body + "'\n"
	if err := os.WriteFile(script, []byte(src), 0o755); err != nil {
		t.Fatal(err)
	}
	r := New(context.Background(), Config{Yt: ytdlp.New(script, "")})
	ch := make(chan Envelope, 4)
	r.out = chanOut{ch}
	r.st.Members = []Member{{ID: "g", Name: "Ani"}}
	return r, ch, func() []string {
		b, _ := os.ReadFile(urls)
		return strings.Fields(string(b))
	}
}

func channelResult(t *testing.T, ch chan Envelope) channelReply {
	t.Helper()
	select {
	case e := <-ch:
		if e.Type != "searchResult" {
			t.Fatalf("got %s", e.Type)
		}
		var res channelReply
		if err := json.Unmarshal(e.Payload, &res); err != nil {
			t.Fatal(err)
		}
		return res
	case <-time.After(5 * time.Second):
		t.Fatal("no searchResult")
	}
	return channelReply{}
}

func hasURL(urls []string, want string) bool {
	for _, u := range urls {
		if u == want {
			return true
		}
	}
	return false
}

func TestChannelPage(t *testing.T) {
	r, ch, urls := channelRoom(t)

	if err := send(r, "g", "channel", `{"ref":"`+testChan+`","sort":"popular","reqId":1}`); err != nil {
		t.Fatal(err)
	}
	res := channelResult(t, ch)
	if len(res.Items) != 12 || !res.More || res.Error != "" {
		t.Fatalf("first page: %d items, more=%v, error=%q", len(res.Items), res.More, res.Error)
	}
	if res.Channel.ID != testChan || res.Channel.Title != "Lofi Girl" || res.Channel.Handle != "@LofiGirl" {
		t.Errorf("head: %+v", res.Channel)
	}
	if v := res.Items[0]; v.ChannelID != testChan || v.Channel != "Lofi Girl" || v.Uploaded != 1607299200 {
		t.Errorf("video: %+v", v)
	}
	got := urls()
	if !hasURL(got, "https://www.youtube.com/playlist?list=UULPSJ4gkVC6NrvII8umztf0Ow") {
		t.Errorf("popular list not asked for: %q", got)
	}

	// newest first, last page: the cap ends it even when YouTube has more
	if err := send(r, "g", "channel", `{"ref":"`+testChan+`","sort":"latest","reqId":2,"offset":84}`); err != nil {
		t.Fatal(err)
	}
	if res := channelResult(t, ch); len(res.Items) != 12 || res.More {
		t.Fatalf("last page: %d items, more=%v", len(res.Items), res.More)
	}
	if got := urls(); !hasURL(got, "https://www.youtube.com/playlist?list=UULFSJ4gkVC6NrvII8umztf0Ow") {
		t.Errorf("latest list not asked for: %q", got)
	}

	// past the cap: answered at once, yt-dlp never runs
	before := len(urls())
	if err := send(r, "g", "channel", `{"ref":"`+testChan+`","sort":"latest","reqId":3,"offset":96}`); err != nil {
		t.Fatal(err)
	}
	if res := channelResult(t, ch); len(res.Items) != 0 || res.More {
		t.Fatalf("past cap: %+v", res)
	}
	if len(urls()) != before {
		t.Error("yt-dlp ran past the page cap")
	}
}

// A pasted @handle link is resolved to the channel id first.
func TestChannelByHandleLink(t *testing.T) {
	r, ch, urls := channelRoom(t)
	if err := send(r, "g", "channel", `{"ref":"https://www.youtube.com/@LofiGirl","sort":"popular","reqId":1}`); err != nil {
		t.Fatal(err)
	}
	res := channelResult(t, ch)
	if res.Channel.ID != testChan || len(res.Items) != 12 {
		t.Fatalf("got %+v", res)
	}
	if got := urls(); len(got) == 0 || got[0] != "https://www.youtube.com/@LofiGirl" {
		t.Errorf("handle not resolved first: %q", got)
	}
}

// Only a channel id or a channel link gets through: nothing else reaches
// yt-dlp. The asker still gets its reply, or its view would load forever.
func TestChannelBadRef(t *testing.T) {
	r, ch, urls := channelRoom(t)
	for _, ref := range []string{"", "lofi girl", "https://www.youtube.com/watch?v=dQw4w9WgXcQ", "https://evil.example/channel/" + testChan, "--exec=id",
		"https://www.youtube.com/@a-handle-longer-than-youtube-allows-0123456789"} {
		b, _ := json.Marshal(map[string]any{"ref": ref, "sort": "popular", "reqId": 1})
		if err := send(r, "g", "channel", string(b)); err != nil {
			t.Fatalf("ref %q: %v", ref, err)
		}
		if res := channelResult(t, ch); res.Error == "" || len(res.Items) != 0 || res.More {
			t.Errorf("ref %q: got %+v, want an error reply", ref, res)
		}
	}
	if got := urls(); len(got) != 0 {
		t.Errorf("yt-dlp ran for a bad ref: %q", got)
	}
}

// The channel id and upload time a client sends with a song are kept only
// when they can be real: other clients get the id back as a link target.
func TestQueueAddCleansChannelAndUploaded(t *testing.T) {
	r, _, _ := channelRoom(t)
	r.out = nopOut{}
	r.st.Current = &Item{ID: "cur", VideoID: "curcurcurcu"} // so adds land in the queue
	future := time.Now().Add(48 * time.Hour).Unix()

	add := func(payload map[string]any) {
		t.Helper()
		b, _ := json.Marshal(payload)
		if err := send(r, "g", "queue.add", string(b)); err != nil {
			t.Fatal(err)
		}
	}
	add(map[string]any{"videoId": "aaaaaaaaaaa", "title": "A", "channelId": testChan, "uploaded": 1607299200})
	add(map[string]any{"videoId": "bbbbbbbbbbb", "title": "B", "channelId": "javascript:alert(1)", "uploaded": -5})
	add(map[string]any{"videoId": "ccccccccccc", "title": "C", "uploaded": future})
	many, _ := json.Marshal(map[string]any{"items": []map[string]any{
		{"videoId": "ddddddddddd", "title": "D", "channelId": testChan, "uploaded": 1607299200},
		{"videoId": "eeeeeeeeeee", "title": "E", "channelId": "UCnope", "uploaded": future},
	}})
	if err := send(r, "g", "queue.addMany", string(many)); err != nil {
		t.Fatal(err)
	}

	want := []struct {
		id       string
		uploaded int64
	}{{testChan, 1607299200}, {"", 0}, {"", 0}, {testChan, 1607299200}, {"", 0}}
	if len(r.st.Queue) != len(want) {
		t.Fatalf("queue has %d items, want %d", len(r.st.Queue), len(want))
	}
	for i, w := range want {
		if it := r.st.Queue[i]; it.ChannelID != w.id || it.Uploaded != w.uploaded {
			t.Errorf("item %d (%s): channelId=%q uploaded=%d, want %q %d", i, it.Title, it.ChannelID, it.Uploaded, w.id, w.uploaded)
		}
	}
}
