package audiofile

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGetRejectsBadInput(t *testing.T) {
	s := NewService(context.Background(), "yt-dlp-does-not-exist", t.TempDir(), nil)
	for _, id := range []string{"", "short", "../../etc/passwd", "abcdefghijk/"} {
		if _, err := s.Get(context.Background(), id, 100); err != ErrUnavailable {
			t.Errorf("Get(%q) = %v, want ErrUnavailable", id, err)
		}
	}
	if _, err := s.Get(context.Background(), "abcdefghijk", MaxDuration+1); err != ErrUnavailable {
		t.Errorf("too long: %v, want ErrUnavailable", err)
	}
}

func TestGetServesCachedFile(t *testing.T) {
	dir := t.TempDir()
	want := filepath.Join(dir, "abcdefghijk.m4a")
	if err := os.WriteFile(want, []byte("audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := NewService(context.Background(), "yt-dlp-does-not-exist", dir, nil)
	got, err := s.Get(context.Background(), "abcdefghijk", 200)
	if err != nil || got != want {
		t.Fatalf("Get = %q, %v; want %q", got, err, want)
	}
}

func TestFailedDownloadIsNotRetriedAtOnce(t *testing.T) {
	s := NewService(context.Background(), "yt-dlp-does-not-exist", t.TempDir(), nil)
	if _, err := s.Get(context.Background(), "abcdefghijk", 100); err == nil {
		t.Fatal("expected an error without yt-dlp")
	}
	start := time.Now()
	if _, err := s.Get(context.Background(), "abcdefghijk", 100); err != ErrUnavailable {
		t.Fatalf("second Get = %v, want ErrUnavailable", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("second Get should fail fast")
	}
}

func TestSweepKeepsNewest(t *testing.T) {
	dir := t.TempDir()
	s := NewService(context.Background(), "x", dir, nil)
	now := time.Now()
	for i := 0; i < keepFiles+5; i++ {
		p := filepath.Join(dir, "id"+string(rune('a'+i%26))+string(rune('a'+i/26))+".m4a")
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		at := now.Add(-time.Duration(i) * time.Minute)
		_ = os.Chtimes(p, at, at)
	}
	s.sweep()
	entries, _ := os.ReadDir(dir)
	if len(entries) != keepFiles {
		t.Fatalf("%d files left, want %d", len(entries), keepFiles)
	}
}

func TestDownloadGoesThroughProxyAndHidesIt(t *testing.T) {
	dir := t.TempDir()
	seen := filepath.Join(dir, "args")
	// a yt-dlp that records its arguments and fails the way a bad proxy does
	script := filepath.Join(dir, "yt-dlp")
	body := "#!/bin/sh\necho \"$@\" > " + seen + "\necho 'ERROR: ProxyError: cannot connect to http://bob:hunter2@px.example:3128' >&2\nexit 1\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	s := NewService(context.Background(), script, filepath.Join(dir, "audio"), nil)
	s.SetProxy("http://bob:hunter2@px.example:3128")
	_, err := s.Get(context.Background(), "abcdefghijk", 100)
	if err == nil {
		t.Fatal("expected the failing yt-dlp to fail")
	}
	for _, leak := range []string{"bob", "hunter2", "px.example"} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("error shows %q: %v", leak, err)
		}
	}
	got, _ := os.ReadFile(seen)
	if !strings.Contains(string(got), "--proxy http://bob:hunter2@px.example:3128") {
		t.Errorf("yt-dlp was called without the proxy: %s", got)
	}
}
