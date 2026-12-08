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
	det := screen.Detector{Src: src, Static: time.Duration(v.Int("static_timeout", 60)) * time.Second}
	if d.o.StaticDetector != nil {
		det = d.o.StaticDetector(src)
	}
	return &staticWatch{d: d, det: det, blacklist: v.Bool("static_blacklist", false)}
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
	go func() {
		if !w.det.Watch(ctx) || ctx.Err() != nil {
			return
		}
		w.d.o.Log("static screen for %v: skipping %s", w.det.Static, g.Name)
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
