package daemon

import (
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

func TestStaticGameDoneShortTimer(t *testing.T) {
	dir := t.TempDir()
	d := &Daemon{o: Options{Gamelists: dir, Log: func(string, ...any) {}}}
	w := &staticWatch{d: d, blacklist: true}
	g := launch.Game{Core: "cdi", Path: "/media/fat/games/CD-i/Still.chd", Name: "Still"}
	read := func() string { b, _ := os.ReadFile(dir + "/cdi_blacklist_custom.txt"); return string(b) }

	w.watched, w.changed = 30*time.Second, true
	w.gameDone(g, true)
	if read() != "" {
		t.Fatal("a picture that changed was blacklisted")
	}
	w.watched, w.changed = 10*time.Second, false
	w.gameDone(g, true)
	if read() != "" {
		t.Fatal("10 s of watching is too little to judge")
	}
	w.watched, w.changed = 30*time.Second, false
	w.gameDone(g, false)
	if read() != "" {
		t.Fatal("a game ended by a button was judged")
	}
	w.watched, w.changed = 30*time.Second, false
	w.gameDone(g, true)
	if read() != "Still\n" {
		t.Fatalf("a still game whose timer ran out: blacklist %q", read())
	}
}
