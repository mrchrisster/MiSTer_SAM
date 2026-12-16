package session

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/launch"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/picker"
)

// startChecks answers StartCheck with the given results in turn (then nil),
// and logs what the session logs.
type startChecks struct {
	mu       sync.Mutex
	results  []error
	checked  []string
	logs     []string
	onLaunch int
	done     []string
}

func (c *startChecks) check(ctx context.Context, g launch.Game) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.checked = append(c.checked, g.Path)
	if len(c.results) == 0 {
		return nil
	}
	err := c.results[0]
	c.results = c.results[1:]
	return err
}

func (c *startChecks) log(f string, a ...any) {
	c.mu.Lock()
	c.logs = append(c.logs, fmt.Sprintf(f, a...))
	c.mu.Unlock()
}

func (c *startChecks) has(s string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, l := range c.logs {
		if strings.Contains(l, s) {
			return true
		}
	}
	return false
}

var notStarted = fmt.Errorf("amiga: AmigaVision did not start x: %w", launch.ErrNotStarted)

func startRig(results ...error) (*rig, *startChecks) {
	r := newRig("amiga", "nes")
	c := &startChecks{results: results}
	r.s.cfg.StartCheck = c.check
	r.s.cfg.Log = c.log
	r.s.cfg.OnLaunch = func(launch.Game) { c.mu.Lock(); c.onLaunch++; c.mu.Unlock() }
	r.s.cfg.GameDone = func(launch.Game) { c.mu.Lock(); c.done = append(c.done, "done"); c.mu.Unlock() }
	return r, c
}

func (r *rig) noLaunch(t *testing.T) {
	t.Helper()
	select {
	case g := <-r.l.launchedC:
		t.Fatalf("launched %+v", g)
	case <-time.After(100 * time.Millisecond):
	}
}

func (r *rig) stop(t *testing.T, done chan result) {
	t.Helper()
	r.events <- Event{Kind: CmdStop}
	r.finish(t, done)
}

func TestStartCheckPasses(t *testing.T) {
	r, c := startRig()
	done := r.start(context.Background(), "amiga")
	r.waitLaunch(t)
	r.noLaunch(t)
	r.stop(t, done)
	if len(c.checked) != 1 || c.onLaunch != 1 || c.has("again") {
		t.Fatalf("%v %v", c.checked, c.logs)
	}
}

// Failed, then the reload started it: the same game, its time from the
// reload, and it plays on.
func TestStartCheckReloadRecovers(t *testing.T) {
	r, c := startRig(notStarted)
	done := r.start(context.Background(), "amiga")
	first := r.waitLaunch(t)
	again := r.waitLaunch(t)
	r.noLaunch(t)
	if again.Core != "amiga" || again.Path != first.Path {
		t.Fatalf("reloaded %+v, was %+v", again, first)
	}
	if st := r.s.Status(); !st.Active || st.Game.Path != first.Path {
		t.Fatalf("%+v", st)
	}
	r.stop(t, done)
	if len(c.checked) != 2 || c.onLaunch != 2 || !c.has("AmigaVision did not start") ||
		!c.has("loading it again") || c.has("skipping") || len(r.p.dropped) != 0 {
		t.Fatalf("%v %v launch hooks %d", c.checked, c.logs, c.onLaunch)
	}
	if !errors.Is(notStarted, launch.ErrNotStarted) {
		t.Fatal("error type")
	}
}

// Failed twice: skipped to the next game; the core stays.
func TestStartCheckTwiceSkips(t *testing.T) {
	r, c := startRig(notStarted, notStarted)
	done := r.start(context.Background(), "amiga")
	first := r.waitLaunch(t)
	r.waitLaunch(t)
	next := r.waitLaunch(t)
	if next.Path == first.Path {
		t.Fatalf("the same game again: %+v", next)
	}
	r.noLaunch(t)
	r.stop(t, done)
	if !c.has("did not start after a reload either; skipping it") || len(r.p.dropped) != 0 ||
		strings.Join(r.l.paths[:2], ",") != first.Path+","+first.Path {
		t.Fatalf("%v %v dropped %v", r.l.paths, c.logs, r.p.dropped)
	}
}

// Two Amiga games in a row that never start: Amiga leaves the session
// (CoreFailed), the other cores play on.
func TestStartCheckDropsTheCore(t *testing.T) {
	r, c := startRig(notStarted, notStarted, notStarted, notStarted)
	r.s.cfg.Picker = &onlyFirst{fakePicker: r.p, core: "amiga", n: 2}
	done := r.start(context.Background(), "")
	for i := 0; i < 5; i++ {
		r.waitLaunch(t)
	}
	r.stop(t, done)
	if strings.Join(r.l.launched, ",") != "amiga,amiga,amiga,amiga,nes" || strings.Join(r.p.dropped, ",") != "amiga" ||
		!c.has("amiga: 2 games in a row did not start; leaving it out for this session") {
		t.Fatalf("%v dropped %v %v", r.l.launched, r.p.dropped, c.logs)
	}
}

// onlyFirst picks core for the first n picks, then the rotation.
type onlyFirst struct {
	*fakePicker
	core string
	n    int
}

func (p *onlyFirst) Next() (picker.Pick, error) {
	if p.n > 0 {
		p.n--
		return p.fakePicker.NextOn(p.core)
	}
	return p.fakePicker.Next()
}
