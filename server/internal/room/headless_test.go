package room

import (
	"context"
	"testing"
	"time"

	"youbejam/internal/audio"
	"youbejam/internal/player"
	"youbejam/internal/store"
)

func headlessRoom(t *testing.T, run bool) *Room {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := New(ctx, Config{
		Players:  [2]player.Deck{player.NewVirtual(), player.NewVirtual()},
		Headless: true,
		Volume:   audio.NewVolume("x"),
		EQ:       audio.NewEQ("easyeffects", t.TempDir()),
		Store:    st,
	})
	r.out = nopOut{}
	r.st.Members = []Member{{ID: "g", Name: "Ani"}}
	if run {
		for _, d := range r.cfg.Players {
			go d.Run(ctx)
		}
		go r.Run()
	}
	return r
}

// waitReady blocks until both decks reported "ready" (a song queued earlier
// would fail with "player is not ready").
func waitReady(t *testing.T, r *Room) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		ch := make(chan bool, 1)
		r.do(func() { ch <- r.decks[0].up && r.decks[1].up })
		if <-ch {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("decks never became ready")
}

func TestHeadlessPlaysTheQueueWithoutAnyPlayer(t *testing.T) {
	r := headlessRoom(t, true)
	waitReady(t, r)
	r.Handle("g", Envelope{Type: "queue.addMany", Payload: []byte(
		`{"items":[{"videoId":"aaaaaaaaaaa","title":"one","duration":0.5},{"videoId":"bbbbbbbbbbb","title":"two","duration":30}]}`)})

	current := func() string {
		it, ok := r.CurrentItem()
		if !ok {
			return ""
		}
		return it.Title
	}
	deadline := time.Now().Add(5 * time.Second)
	for current() != "one" {
		if time.Now().After(deadline) {
			t.Fatalf("first song never started (current %q)", current())
		}
		time.Sleep(20 * time.Millisecond)
	}
	// the virtual clock runs the 0.5 s song out and the room moves on by itself
	for current() != "two" {
		if time.Now().After(deadline) {
			t.Fatalf("room did not advance after the first song (current %q)", current())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !r.Playing() {
		time.Sleep(200 * time.Millisecond)
		if !r.Playing() {
			t.Error("second song is not playing")
		}
	}
}

func TestHeadlessCrossfadePublishesMix(t *testing.T) {
	r := headlessRoom(t, true)
	waitReady(t, r)
	r.Handle("g", Envelope{Type: "crossfade.set", Payload: []byte(`{"seconds":2}`)})
	r.Handle("g", Envelope{Type: "queue.addMany", Payload: []byte(
		`{"items":[{"videoId":"aaaaaaaaaaa","title":"one","duration":6},{"videoId":"bbbbbbbbbbb","title":"two","duration":60}]}`)})

	type snap struct {
		current string
		mix     *Mix
		served  bool
	}
	read := func() snap {
		ch := make(chan snap, 1)
		r.do(func() {
			var s snap
			if c := r.st.Current; c != nil {
				s.current = c.VideoID
			}
			if m := r.st.Mix; m != nil {
				c := *m
				s.mix = &c
			}
			ch <- s
		})
		return <-ch
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		s := read()
		if s.mix != nil && s.mix.StartAt > 0 {
			if s.current != "bbbbbbbbbbb" || s.mix.VideoID != "aaaaaaaaaaa" || s.mix.DurMs <= 0 || s.mix.Clock.Pos <= 0 {
				t.Fatalf("current %q, mix %+v", s.current, *s.mix)
			}
			if _, ok := r.UpcomingItem("aaaaaaaaaaa"); !ok {
				t.Error("audio of the song fading out is not served")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no crossfade (current %q, mix %v)", s.current, s.mix)
		}
		time.Sleep(20 * time.Millisecond)
	}
	for read().mix != nil {
		if time.Now().After(deadline) {
			t.Fatal("mix was never cleared")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
