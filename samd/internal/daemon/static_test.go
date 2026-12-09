package daemon

import (
	"os"
	"strings"
	"testing"
	"time"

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

func TestStaticScreenOffByDefault(t *testing.T) {
	r := newRigWith(t, baseIni, nil, func(o *Options) { o.Screen, o.StaticDetector = stillScreen{}, fastStatic })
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
