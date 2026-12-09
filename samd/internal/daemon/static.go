package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/launch"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/screen"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/session"
)

// staticWatch skips a game whose picture has not changed for
// static_timeout seconds (static_skip=yes), and with static_blacklist=yes
// adds it to <core>_blacklist.txt so it is not picked again.
type staticWatch struct {
	d         *Daemon
	det       screen.Detector
	blacklist bool

	mu     sync.Mutex
	cancel context.CancelFunc
}

func (d *Daemon) staticWatch(v ini.Values, mode string) *staticWatch {
	if !v.Bool("static_skip", false) || mode == "m82" {
		return nil
	}
	src := d.screenSource()
	if src == nil {
		return nil
	}
	timeout := time.Duration(v.Int("static_timeout", 60)) * time.Second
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
	return &staticWatch{d: d, det: det, blacklist: v.Bool("static_blacklist", false)}
}

// staticMin is the shortest static_timeout used.
const staticMin = 45 * time.Second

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
	case "megacd", "tgfx16cd", "neogeocd", "psx", "saturn", "cdi", "amigacd32", "3do", "amiga", "ao486":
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
func (w *staticWatch) launched(g launch.Game) {
	if w == nil {
		return
	}
	w.stop()
	ctx, cancel := context.WithCancel(context.Background())
	w.mu.Lock()
	w.cancel = cancel
	w.mu.Unlock()
	det := w.det
	if det.Grace == 0 {
		det.Grace = staticGrace(g.Core)
	}
	go func() {
		if !det.Watch(ctx) || ctx.Err() != nil {
			return
		}
		w.d.o.Log("static screen for %v: skipping %s", det.Static, g.Name)
		if w.blacklist {
			w.addToBlacklist(g)
		}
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

func (w *staticWatch) addToBlacklist(g launch.Game) {
	name := strings.TrimSuffix(filepath.Base(g.Path), filepath.Ext(g.Path))
	if name == "" || name == "." {
		return
	}
	p := filepath.Join(w.d.o.Gamelists, g.Core+"_blacklist.txt")
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		w.d.o.Log("blacklist: %v", err)
		return
	}
	defer f.Close()
	f.WriteString(name + "\n")
	w.d.o.Log("added %s to %s", name, filepath.Base(p))
}
