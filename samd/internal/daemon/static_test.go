package daemon

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/launch"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/screen"
)

type stillScreen struct{}

func (stillScreen) Sample() (screen.Sig, error) {
	return screen.Sig(strings.Repeat("x", 4+screen.GridX*screen.GridY*3)), nil
}

func fastStatic(src screen.Source) screen.Detector {
	return screen.Detector{Src: src, Every: 10 * time.Millisecond, Grace: 10 * time.Millisecond, Static: 50 * time.Millisecond}
}

func TestStaticScreenSkipsAndBlacklists(t *testing.T) {
	r := newRigWith(t, baseIni+"static_skip=\"Yes\"\nstatic_blacklist=\"Yes\"\n", nil, func(o *Options) {
		o.Screen, o.StaticDetector = stillScreen{}, fastStatic
	})
	defer r.shutdown(t)
	r.call(t, "start", "nes")
	r.waitFor(t, "a game", func() bool { return r.status(t).Path != "" })
	first := r.status(t).Path
	r.waitFor(t, "a skip", func() bool { p := r.status(t).Path; return p != "" && p != first })
	r.call(t, "stop", "")
	b, _ := os.ReadFile(r.root + Gamelists + "/nes_blacklist_custom.txt")
	name := strings.TrimSuffix(first[strings.LastIndex(first, "/")+1:], ".nes")
	if !strings.Contains(string(b), name+"\n") {
		t.Fatalf("blacklist %q lacks %s", b, name)
	}
}

func TestStaticScreenOff(t *testing.T) {
	r := newRigWith(t, baseIni+"static_skip=\"No\"\n", nil, func(o *Options) { o.Screen, o.StaticDetector = stillScreen{}, fastStatic })
	defer r.shutdown(t)
	r.call(t, "start", "nes")
	r.waitFor(t, "a game", func() bool { return r.status(t).Path != "" })
	first := r.status(t).Path
	time.Sleep(300 * time.Millisecond)
	if r.status(t).Path != first {
		t.Fatal("skipped with static_skip off")
	}
	r.call(t, "stop", "")
}

func TestStaticOffWhenGameTimeTooShort(t *testing.T) {
	var logs []string
	d := &Daemon{o: Options{Gamelists: t.TempDir(), Log: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }}}
	g := launch.Game{Core: "cdi", Path: "/media/fat/games/CD-i/Still.chd", Name: "Still"}
	det := screen.Detector{Src: stillScreen{}, Static: staticTimeout}
	// CD-i: 60 s grace + 60 s check = 120 s. 90 s is too short.
	w := &staticWatch{d: d, det: det, timer: 90 * time.Second, noted: map[string]bool{}}
	w.launched(g)
	w.launched(g)
	if w.cancel != nil {
		t.Fatal("watched a game whose time can't fit the check")
	}
	if len(logs) != 1 || !strings.Contains(logs[0], "check off for cdi") {
		t.Fatalf("logs %q: want one note", logs)
	}
	// 120 s fits: watched.
	w.timer = 120 * time.Second
	w.launched(g)
	if w.cancel == nil {
		t.Fatal("a game time that fits was not watched")
	}
	w.stop()
	// A cartridge's 10 s grace fits in 90 s.
	w.timer = 90 * time.Second
	w.launched(launch.Game{Core: "nes", Path: "/x/a.nes", Name: "a"})
	if w.cancel == nil {
		t.Fatal("nes at 90 s was not watched")
	}
	w.stop()
}

// Best of with the games without an attract mode: a still screen is what the
// user asked for, so nothing is skipped or blacklisted.
func TestStaticOffForBestOfNoAttract(t *testing.T) {
	r := newRigWith(t, baseIni+"static_skip=\"Yes\"\nmode=\"bestof\"\nbestof_noattract=\"Yes\"\n", nil, func(o *Options) {
		o.Screen, o.StaticDetector = stillScreen{}, fastStatic
	})
	defer r.shutdown(t)
	put(t, r.root, Bestof+"/nes_bestof.txt", "Zelda\nMario\n")
	r.call(t, "start", "")
	r.waitFor(t, "a game", func() bool { return r.status(t).Path != "" })
	first := r.status(t).Path
	time.Sleep(300 * time.Millisecond)
	if r.status(t).Path != first {
		t.Fatal("static check skipped a best-of game with bestof_noattract on")
	}
	r.call(t, "stop", "")
	if _, err := os.Stat(r.root + Gamelists + "/nes_blacklist_custom.txt"); err == nil {
		t.Fatal("blacklisted a best-of game with bestof_noattract on")
	}
}
