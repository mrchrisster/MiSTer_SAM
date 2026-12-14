package launch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// amigaRig is a launcher for AmigaVision with a fake clock: each Sleep moves
// the clock on and lets the test act as the Amiga would at that time.
type amigaRig struct {
	l     *Launcher
	clock time.Time
	slept time.Duration
	at    func(elapsed time.Duration) // called after each Sleep
	logs  []string
}

func newAmigaRig(t *testing.T, agsCurrent bool) *amigaRig {
	l, _, _ := newLauncher(t)
	r := &amigaRig{l: l, clock: time.Date(2026, 12, 13, 22, 26, 3, 0, time.UTC)}
	l.AmigaPath = "/media/fat/games/Amiga"
	l.Now = func() time.Time { return r.clock }
	l.Sleep = func(ctx context.Context, d time.Duration) bool {
		if ctx.Err() != nil {
			return false
		}
		r.clock = r.clock.Add(d)
		r.slept += d
		if r.at != nil {
			r.at(r.slept)
		}
		return true
	}
	l.Log = func(f string, a ...any) { r.logs = append(r.logs, fmt.Sprintf(f, a...)) }
	put(t, l.Root, l.AmigaPath+"/AmigaVision.hdf", "RDSK")
	put(t, l.Root, "/media/fat/_Computer/Amiga.mgl", "")
	if agsCurrent {
		// Left by the last game AmigaVision booted (Wings, at 14:24).
		r.writeCurrent(t, "Wings", time.Date(2026, 12, 13, 14, 24, 0, 0, time.UTC))
	}
	return r
}

// writeCurrent is AmigaVision writing ags_current as it boots a game.
func (r *amigaRig) writeCurrent(t *testing.T, title string, when time.Time) {
	p := r.l.Root + r.l.AmigaPath + "/shared/ags_current"
	put(t, r.l.Root, r.l.AmigaPath+"/shared/ags_current", title+"\n")
	if err := os.Chtimes(p, when, when); err != nil {
		t.Fatal(err)
	}
}

func TestAmigaVisionStarted(t *testing.T) {
	r := newAmigaRig(t, true)
	g, err := r.l.Launch(context.Background(), "amiga", "Carrier Command (OCS)[en]")
	if err != nil {
		t.Fatal(err)
	}
	r.at = func(e time.Duration) {
		if e == 4*time.Second {
			r.writeCurrent(t, "Carrier Command (OCS)[en]", r.clock)
		}
	}
	if err := r.l.Started(context.Background(), g); err != nil || r.slept != 4*time.Second {
		t.Fatalf("%v after %v", err, r.slept)
	}
}

// The same title as the last game, written in the same second as before:
// only the size tells (a clock that never moved, say 1970 without NTP).
func TestAmigaVisionStartedSameTime(t *testing.T) {
	r := newAmigaRig(t, true)
	g, _ := r.l.Launch(context.Background(), "amiga", "Wings")
	r.at = func(e time.Duration) {
		if e == 2*time.Second {
			r.writeCurrent(t, "Wings (AGA)", time.Date(2026, 12, 13, 14, 24, 0, 0, time.UTC))
		}
	}
	if err := r.l.Started(context.Background(), g); err != nil {
		t.Fatal(err)
	}
}

// Dec 13, 22:26: the Amiga stayed on the Kickstart "insert disk" screen and
// ags_current kept the morning's Wings.
func TestAmigaVisionDidNotStart(t *testing.T) {
	r := newAmigaRig(t, true)
	g, _ := r.l.Launch(context.Background(), "amiga", "Carrier Command (OCS)[en]")
	err := r.l.Started(context.Background(), g)
	if !errors.Is(err, ErrNotStarted) || r.slept != AgsWait ||
		err.Error() != "amiga: AmigaVision did not start Carrier Command (OCS)[en]: did not start" {
		t.Fatalf("%v after %v", err, r.slept)
	}
	// The launch again (as the session's reload does) waits for a fresh write.
	g, _ = r.l.Launch(context.Background(), "amiga", g.LaunchPath())
	r.slept = 0
	r.at = func(e time.Duration) {
		if e == 13*time.Second {
			r.writeCurrent(t, "Carrier Command (OCS)[en]", r.clock)
		}
	}
	if err := r.l.Started(context.Background(), g); err != nil || r.slept != 13*time.Second {
		t.Fatalf("%v after %v", err, r.slept)
	}
}

// AmigaVision deletes ags_current when it can't boot the title (Dec 14 on the
// device, an unknown title): not started. Deleted and then written: started.
func TestAgsCurrentDeleted(t *testing.T) {
	r := newAmigaRig(t, true)
	g, _ := r.l.Launch(context.Background(), "amiga", "Nonexistent Title Zzz")
	cur := r.l.Root + r.l.AmigaPath + "/shared/ags_current"
	r.at = func(e time.Duration) {
		if e == 5*time.Second {
			os.Remove(cur)
		}
	}
	if err := r.l.Started(context.Background(), g); !errors.Is(err, ErrNotStarted) || r.slept != AgsWait {
		t.Fatalf("%v after %v", err, r.slept)
	}
	r = newAmigaRig(t, true)
	g, _ = r.l.Launch(context.Background(), "amiga", "Wings")
	cur = r.l.Root + r.l.AmigaPath + "/shared/ags_current"
	r.at = func(e time.Duration) {
		switch e {
		case 2 * time.Second:
			os.Remove(cur)
		case 6 * time.Second:
			r.writeCurrent(t, "Wings", r.clock)
		}
	}
	if err := r.l.Started(context.Background(), g); err != nil || r.slept != 6*time.Second {
		t.Fatalf("%v after %v", err, r.slept)
	}
}

// Dec 14 on the device: the first launch's AmigaVision deleted ags_current,
// so the reload found none before and none after and could not tell. The
// reload (and the next Amiga game) compare with the stamp samd saw last.
func TestReloadAfterDeleteStillFails(t *testing.T) {
	r := newAmigaRig(t, true)
	g, _ := r.l.Launch(context.Background(), "amiga", "Nonexistent Title Zzz")
	cur := r.l.Root + r.l.AmigaPath + "/shared/ags_current"
	r.at = func(e time.Duration) {
		if e == 5*time.Second {
			os.Remove(cur)
		}
	}
	if err := r.l.Started(context.Background(), g); !errors.Is(err, ErrNotStarted) {
		t.Fatal(err)
	}
	r.at, r.slept = nil, 0
	g, _ = r.l.Launch(context.Background(), "amiga", g.LaunchPath())
	if err := r.l.Started(context.Background(), g); !errors.Is(err, ErrNotStarted) || r.slept != AgsWait {
		t.Fatalf("reload: %v after %v", err, r.slept)
	}
	// The next game writes it: started.
	r.slept = 0
	g, _ = r.l.Launch(context.Background(), "amiga", "Wings")
	r.at = func(e time.Duration) {
		if e == 5*time.Second {
			r.writeCurrent(t, "Wings", r.clock)
		}
	}
	if err := r.l.Started(context.Background(), g); err != nil || r.slept != 5*time.Second {
		t.Fatalf("%v after %v", err, r.slept)
	}
}

// No ags_current before or after: nothing to go by, so no verdict (a setup
// that never writes it must not have every game skipped).
func TestNoAgsCurrentPasses(t *testing.T) {
	r := newAmigaRig(t, false)
	g, _ := r.l.Launch(context.Background(), "amiga", "Lotus")
	if err := r.l.Started(context.Background(), g); err != nil || len(r.logs) == 0 ||
		!strings.Contains(r.logs[len(r.logs)-1], "can't tell whether Lotus started") {
		t.Fatalf("%v %q", err, r.logs)
	}
	// Written for the first time: started.
	r = newAmigaRig(t, false)
	g, _ = r.l.Launch(context.Background(), "amiga", "Lotus")
	r.at = func(e time.Duration) {
		if e == 5*time.Second {
			r.writeCurrent(t, "Lotus", r.clock)
		}
	}
	if err := r.l.Started(context.Background(), g); err != nil || r.slept != 5*time.Second {
		t.Fatalf("%v after %v", err, r.slept)
	}
}

// Other games and a turn that ended pass without a verdict.
func TestStartedOnlyChecksAmigaVision(t *testing.T) {
	r := newAmigaRig(t, true)
	g, err := r.l.Launch(context.Background(), "nes", "/media/fat/games/NES/x.nes")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.l.Started(context.Background(), g); err != nil || r.slept != 0 {
		t.Fatalf("%v after %v", err, r.slept)
	}
	g, _ = r.l.Launch(context.Background(), "amiga", "Wings")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := r.l.Started(ctx, g); err != nil {
		t.Fatal(err)
	}
}
