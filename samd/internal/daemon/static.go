package daemon

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/launch"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/lists"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/screen"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/session"
)

// staticWatch skips a game whose picture has not changed for 60 s after
// its boot grace (static_skip=yes) and adds it to <core>_blacklist_custom.txt
// so it is not picked again (the shipped <core>_blacklist.txt is replaced
// by every update; the custom one never is).
type staticWatch struct {
	d         *Daemon
	det       screen.Detector
	blacklist bool
	timer     time.Duration // the game time: a core whose grace plus the check doesn't fit in it is not watched

	mu     sync.Mutex
	cancel context.CancelFunc
	noted  map[string]bool // cores already logged as too slow for the game time
}

func (d *Daemon) staticWatch(v ini.Values, mode string, timer time.Duration) *staticWatch {
	if !v.Bool("static_skip", true) || mode == "m82" {
		return nil
	}
	if mode == "bestof" && v.Bool("bestof_noattract", false) {
		// Best of with the games that have no attract mode: a still title
		// screen is what the user asked to see.
		d.o.Log("static screen check off: Best of shows games without an attract mode (bestof_noattract)")
		return nil
	}
	src := d.screenSource()
	if src == nil {
		return nil
	}
	timeout := time.Duration(v.Int("static_timeout", int(staticTimeout/time.Second))) * time.Second
	if timeout < staticMin {
		// A title screen sits still until its attract mode starts, often
		// 20-40 s: a shorter timeout skips games that were about to move.
		d.o.Log("static_timeout %v is too short for attract modes to start; using %v", timeout, staticMin)
		timeout = staticMin
	}
	det := screen.Detector{Src: src, Static: timeout}
	if d.o.StaticDetector != nil {
		det = d.o.StaticDetector(src)
	}
	return &staticWatch{d: d, det: det, blacklist: v.Bool("static_blacklist", true), timer: timer, noted: map[string]bool{}}
}

// staticTimeout is how long a picture must stay the same, after the grace:
// long enough for a title screen's attract mode to start. Power users can
// change it (static_timeout, in the ini's advanced section), down to
// staticMin; static_blacklist (default yes) turns the blacklisting off.
const (
	staticTimeout = 60 * time.Second
	staticMin     = 45 * time.Second
)

// staticGrace is how long after a launch the picture is not watched: the
// core's BIOS, boot logo or disc loading, before the game's own screens.
// The static timeout counts only after it.
func staticGrace(core string) time.Duration {
	switch core {
	case "nes", "sms", "gg", "gb", "gbc", "atari2600", "atari5200", "atari7800",
		"atarilynx", "coleco", "sg1000", "tgfx16", "vectrex", "intv", "odyssey2":
		return 10 * time.Second // cartridges: the game is up in a second or two
	case "snes", "genesis", "s32x", "gba", "n64", "jaguar", "c64", "coco2", "arcade", "stv":
		return 20 * time.Second // boot logos, arcade POST and self-tests
	case "fds", "neogeo":
		return 30 * time.Second // the FDS disk BIOS; the NeoGeo BIOS and eye-catcher
	case "megacd", "tgfx16cd", "neogeocd", "psx", "saturn", "cdi", "amigacd32", "3do", "amiga", "ao486", "laserdisc":
		return 60 * time.Second // a BIOS plus disc (or disk) loading
	}
	return 30 * time.Second
}

// screenSource opens the scaler once per daemon.
func (d *Daemon) screenSource() screen.Source {
	d.scrOnce.Do(func() {
		if d.o.Screen != nil {
			d.scr = d.o.Screen
			return
		}
		s := &screen.Scaler{}
		if err := s.Open(); err != nil {
			d.o.Log("static screen detection is off: %v", err)
			return
		}
		d.scr = s
	})
	return d.scr
}

// launched starts watching a new game, ending the watch on the last one.
// A game whose time is shorter than its core's grace plus the static check
// is not watched at all: a shorter look can't tell a slow title screen or
// a disc still loading from a game that sits still (decided 2026-12-09).
func (w *staticWatch) launched(g launch.Game) {
	if w == nil {
		return
	}
	w.stop()
	det := w.det
	if det.Grace == 0 {
		core := g.Core
		if g.System != "" {
			core = g.System // an mgls game: its own core's boot time
		}
		det.Grace = staticGrace(core)
	}
	static := det.Static
	if static == 0 {
		static = staticTimeout
	}
	if w.timer > 0 && w.timer < det.Grace+static {
		w.mu.Lock()
		first := !w.noted[g.Core]
		w.noted[g.Core] = true
		w.mu.Unlock()
		if first {
			w.d.o.Log("static screen check off for %s: game time %d s is shorter than its %d s boot grace plus the %d s check",
				g.Core, int(w.timer/time.Second), int(det.Grace/time.Second), int(static/time.Second))
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.mu.Lock()
	w.cancel = cancel
	w.mu.Unlock()
	go func() {
		if !det.Watch(ctx) || ctx.Err() != nil {
			return
		}
		what := "skipped"
		if w.blacklist && w.addToBlacklist(g) {
			what = "skipped and blacklisted"
		}
		// One line the controller reads (summary): "static screen, WHAT
		// (WHY): NAME". The name goes last: titles hold ": " too.
		w.d.o.Log("static screen, %s (no picture change for %d s): %s", what, int(static/time.Second), g.Name)
		w.d.deliver(session.Event{Kind: session.CmdNext})
	}()
}

func (w *staticWatch) stop() {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cancel != nil {
		w.cancel()
		w.cancel = nil
	}
}

// addToBlacklist appends the game's file name to its core's custom
// blacklist and says whether it did.
func (w *staticWatch) addToBlacklist(g launch.Game) bool {
	name := lists.Stem(g.Path)
	if name == "" || name == "." {
		return false
	}
	p := filepath.Join(w.d.o.Gamelists, g.Core+"_blacklist_custom.txt")
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		w.d.o.Log("blacklist: %v", err)
		return false
	}
	defer f.Close()
	if _, err := f.WriteString(name + "\n"); err != nil {
		w.d.o.Log("blacklist: %v", err)
		return false
	}
	w.d.o.Log("added %s to %s", name, filepath.Base(p))
	return true
}
