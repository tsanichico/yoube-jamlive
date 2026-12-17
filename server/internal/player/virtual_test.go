package player

import (
	"math"
	"testing"
	"time"
)

func wait(t *testing.T, v *Virtual, name string) Event {
	t.Helper()
	for {
		select {
		case ev := <-v.Events():
			if ev.Event == name {
				return ev
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("no %q event", name)
		}
	}
}

func TestVirtualPlaysToTheEnd(t *testing.T) {
	v := NewVirtual()
	v.Hint(0.3)
	id, err := v.Load("x", 0, false, "")
	if err != nil {
		t.Fatal(err)
	}
	wait(t, v, "playback-restart")
	time.Sleep(100 * time.Millisecond)
	if p, err := v.TimePos(); err != nil || p < 0.05 || p > 0.2 {
		t.Fatalf("TimePos = %v, %v", p, err)
	}
	ev := wait(t, v, "end-file")
	if ev.Reason != "eof" || ev.PlaylistEntry != id {
		t.Fatalf("end-file = %+v, want eof for entry %d", ev, id)
	}
	if _, err := v.TimePos(); err == nil {
		t.Error("TimePos works after the file ended")
	}
}

func TestVirtualPauseSeekSpeed(t *testing.T) {
	v := NewVirtual()
	v.Hint(100)
	v.Load("x", 10, true, "")
	wait(t, v, "playback-restart")
	time.Sleep(60 * time.Millisecond)
	if p, _ := v.TimePos(); p != 10 {
		t.Fatalf("a paused preload moved: %v", p)
	}
	_ = v.SetPause(false)
	time.Sleep(100 * time.Millisecond)
	p, _ := v.TimePos()
	if p < 10.05 || p > 10.3 {
		t.Fatalf("after unpausing: %v", p)
	}
	_ = v.SetPause(true)
	held, _ := v.TimePos()
	time.Sleep(60 * time.Millisecond)
	if again, _ := v.TimePos(); again != held {
		t.Fatalf("paused clock moved: %v -> %v", held, again)
	}
	_ = v.Seek(50)
	if p, _ := v.TimePos(); p != 50 {
		t.Fatalf("seek: %v", p)
	}
	_ = v.SetPause(false)
	_ = v.SetSpeed(2)
	time.Sleep(100 * time.Millisecond)
	if p, _ := v.TimePos(); math.Abs(p-50.2) > 0.1 {
		t.Fatalf("double speed: %v", p)
	}
}

func TestVirtualReplacedFileDoesNotEnd(t *testing.T) {
	v := NewVirtual()
	v.Hint(0.1)
	v.Load("a", 0, false, "")
	v.Hint(100)
	id2, _ := v.Load("b", 0, false, "")
	time.Sleep(250 * time.Millisecond)
	if _, err := v.TimePos(); err != nil {
		t.Fatalf("second file ended with the first one's timer: %v", err)
	}
	for len(v.Events()) > 0 {
		if ev := <-v.Events(); ev.Event == "end-file" {
			t.Fatalf("unexpected end-file %+v (entry %d)", ev, id2)
		}
	}
}
