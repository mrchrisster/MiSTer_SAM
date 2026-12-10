package session

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/launch"
)

func TestHistoryBackSkipsPathlessAndCaps(t *testing.T) {
	var h History
	if _, ok := h.Previous(); ok {
		t.Fatal("empty history has a previous game")
	}
	h.Push(launch.Game{Core: "nes", Path: "/a"})
	if _, ok := h.Back(); ok {
		t.Fatal("one game has no previous")
	}
	h.Push(launch.Game{Core: "amiga"}) // no path: not replayable
	h.Push(launch.Game{Core: "snes", Path: "/b"})
	if p, ok := h.Previous(); !ok || p.Path != "/a" {
		t.Fatalf("previous %+v %v", p, ok)
	}
	if p, ok := h.Back(); !ok || p.Path != "/a" || len(h.games) != 0 {
		t.Fatalf("back %+v %v left %d", p, ok, len(h.games))
	}
	for i := 0; i < HistoryLen+5; i++ {
		h.Push(launch.Game{Core: "nes", Path: fmt.Sprint(i)})
	}
	if len(h.games) != HistoryLen || h.games[0].Path != "5" {
		t.Fatalf("cap: %d, oldest %s", len(h.games), h.games[0].Path)
	}
	var nilH *History
	nilH.Push(launch.Game{})
	if _, ok := nilH.Back(); ok {
		t.Fatal("nil history went back")
	}
}

func TestPrevGoesBackTwiceThenIsIgnored(t *testing.T) {
	r := newRig("nes", "snes")
	r.s.cfg.History = &History{}
	done := r.start(context.Background(), "")
	g1 := r.waitLaunch(t)
	// Nothing to go back to: the game keeps playing.
	r.events <- Event{Kind: CmdPrev}
	select {
	case g := <-r.l.launchedC:
		t.Fatalf("prev with no history launched %+v", g)
	case <-time.After(100 * time.Millisecond):
	}
	r.events <- Event{Kind: CmdNext}
	g2 := r.waitLaunch(t)
	r.events <- Event{Kind: InputNext}
	r.waitLaunch(t)
	r.events <- Event{Kind: CmdPrev}
	if g := r.waitLaunch(t); g.Core != g2.Core || g.Path != g2.Path {
		t.Fatalf("prev gave %+v, want %+v", g, g2)
	}
	r.events <- Event{Kind: InputPrev}
	if g := r.waitLaunch(t); g.Core != g1.Core || g.Path != g1.Path {
		t.Fatalf("second prev gave %+v, want %+v", g, g1)
	}
	if _, ok := r.s.cfg.History.Previous(); ok {
		t.Fatal("history should be back at the first game")
	}
	r.events <- Event{Kind: CmdStop}
	if res := r.finish(t, done); res.end != EndMenu {
		t.Fatalf("ended %v", res.end)
	}
}
