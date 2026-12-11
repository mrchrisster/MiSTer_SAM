package video

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakePlayer(t *testing.T, body string) (H264, string) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "h264player")
	log := filepath.Join(dir, "args")
	os.WriteFile(bin, []byte("#!/bin/sh\necho \"$@\" > "+log+"\n"+body+"\n"), 0o755)
	return H264{Bin: bin}, log
}

func TestPlayerNotInstalled(t *testing.T) {
	if err := (H264{Bin: "/nonexistent/h264player"}).Play(context.Background(), "x.mp4"); !errors.Is(err, ErrNoPlayer) {
		t.Fatalf("got %v", err)
	}
}

func TestPlayerPlaysToEnd(t *testing.T) {
	h, log := fakePlayer(t, "exit 0")
	if err := h.Play(context.Background(), "/tmp/a b.mp4"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(log); strings.TrimSpace(string(b)) != "play /tmp/a b.mp4" {
		t.Fatalf("args %q", b)
	}
}

func TestPlayerRefusedFile(t *testing.T) {
	h, _ := fakePlayer(t, "exit 1")
	if err := h.Play(context.Background(), "x.mp4"); err == nil {
		t.Fatal("refused file gave no error")
	}
}

func TestPlayerStoppedOnCancel(t *testing.T) {
	h, _ := fakePlayer(t, "trap 'exit 0' TERM; sleep 30 & wait")
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(200 * time.Millisecond); cancel() }()
	start := time.Now()
	if err := h.Play(ctx, "x.mp4"); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("player not stopped promptly")
	}
}

func TestPlayerKilledIfItIgnoresTerm(t *testing.T) {
	h, _ := fakePlayer(t, "trap '' TERM; sleep 30")
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(200 * time.Millisecond); cancel() }()
	start := time.Now()
	h.Play(ctx, "x.mp4")
	if d := time.Since(start); d > 6*time.Second {
		t.Fatalf("took %v", d)
	}
}

// The device's player failed with only "exit status 1" in samd's log; its
// own last words say why.
func TestPlayerErrorSaysWhy(t *testing.T) {
	h, _ := fakePlayer(t, "echo 'decoding' >&2; echo 'ui: the framebuffer: too small (614400 bytes)' >&2; exit 1")
	err := h.Play(context.Background(), "x.mp4")
	if err == nil || !strings.Contains(err.Error(), "framebuffer: too small") {
		t.Fatalf("%v", err)
	}
}
