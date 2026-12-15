package watch

import (
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mister"
)

func TestIdleLeft(t *testing.T) {
	now := time.Unix(1000, 0)
	r := IdleRules{Timeout: 60 * time.Second, MenuOnly: true}
	s := IdleState{Now: now, Main: true, Menu: true, LastActivity: now.Add(-20 * time.Second), CoreSince: now.Add(-5 * time.Minute)}
	if left, why := IdleLeft(s, r); left != 40*time.Second || why != "" {
		t.Fatal(left, why)
	}
	s.CoreSince = now.Add(-10 * time.Second) // the core settles for a minute
	if left, _ := IdleLeft(s, r); left != 50*time.Second {
		t.Fatal(left)
	}
	s.Menu = false
	if _, why := IdleLeft(s, r); why == "" {
		t.Fatal("menu only, off the menu, still counting")
	}
	s.LastActivity = now.Add(-time.Hour)
	s.Menu, s.CoreSince = true, time.Time{}
	if left, _ := IdleLeft(s, r); left != 0 || ShouldStart(s, r) != true {
		t.Fatal(left)
	}
}

func TestBlockingName(t *testing.T) {
	if n := blockingName("/bin/bash /media/fat/scripts/mister_sam_on.sh startmonitor"); n != "mister_sam_on.sh" {
		t.Fatalf("got %q", n)
	}
	if n := blockingName("python3 /tmp/update_all.py"); n != "update_all.py" {
		t.Fatalf("got %q", n)
	}
	if w := blockingWhy("/bin/bash /media/fat/scripts/mister_sam_on.sh", 1234); w != "when mister_sam_on.sh ends (pid 1234)" {
		t.Fatalf("got %q", w)
	}
}

func TestCoveredAt(t *testing.T) {
	t0 := time.Date(2026, 12, 12, 13, 0, 0, 0, time.UTC)
	session, mainStart := t0, t0
	w := &Watcher{cfg: Config{
		Covered: func() time.Time { return session },
		Main:    func() mister.MainState { return mister.MainState{Since: mainStart} },
	}}
	// The later of the two: a core load since SAM's last session counts.
	mainStart = t0.Add(time.Minute)
	if got := w.coveredAt(); !got.Equal(mainStart) {
		t.Fatalf("Main started later: %v", got)
	}
	session = t0.Add(time.Hour)
	if got := w.coveredAt(); !got.Equal(session) {
		t.Fatalf("session later: %v", got)
	}
	// After a samd restart (no session remembered) Main's start alone.
	session = time.Time{}
	if got := w.coveredAt(); !got.Equal(mainStart) {
		t.Fatalf("no session: %v", got)
	}
}
