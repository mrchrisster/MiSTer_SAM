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
