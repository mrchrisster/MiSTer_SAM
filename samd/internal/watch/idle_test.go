package watch

import (
	"testing"
	"time"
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
