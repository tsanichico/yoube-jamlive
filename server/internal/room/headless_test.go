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

func TestHeadlessHasNoCrossfade(t *testing.T) {
	r := headlessRoom(t, false)
	if !r.st.Headless || r.st.Crossfade != 0 || r.st.BPMSync {
		t.Fatalf("state = headless %v crossfade %d bpmSync %v", r.st.Headless, r.st.Crossfade, r.st.BPMSync)
	}
	if err := send(r, "g", "crossfade.set", `{"seconds":8}`); err == nil {
		t.Error("crossfade.set accepted on a room without speakers")
	}
	if r.st.Crossfade != 0 {
		t.Errorf("crossfade = %d", r.st.Crossfade)
	}
}
