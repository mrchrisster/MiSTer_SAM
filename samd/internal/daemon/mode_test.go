package daemon

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
)

func TestModeKeyDecidesTheSwitches(t *testing.T) {
	v := ini.Values{"mode": "GOAT", "m82": "yes", "samvideo": "yes"}
	applyMode(v)
	if v["m82"] != "no" || v["sam_goat_list"] != "yes" || v["samvideo"] != "no" {
		t.Fatal(v)
	}
	v = ini.Values{"mode": "commercials"}
	applyMode(v)
	if v["samvideo"] != "yes" || v["samvideo_tvc"] != "yes" {
		t.Fatal(v)
	}
	v = ini.Values{"m82": "yes"} // no mode=: left alone
	applyMode(v)
	if v["m82"] != "yes" || v["sam_goat_list"] != "" {
		t.Fatal(v)
	}
}

func TestModeFromLegacy(t *testing.T) {
	for want, v := range map[string]ini.Values{
		"m82":         {"m82": "Yes", "sam_goat_list": "yes"},
		"goat":        {"sam_goat_list": "yes", "samvideo": "yes", "sam_bestof": "yes"},
		"bestof":      {"sam_bestof": "yes", "samvideo": "yes"},
		"favorites":   {"sam_favorites": "yes", "samvideo": "yes"},
		"halloween":   {"sam_season": "Halloween", "samvideo": "yes"},
		"christmas":   {"sam_season": "christmas"},
		"commercials": {"samvideo": "yes", "samvideo_tvc": "yes"},
		"video":       {"samvideo": "yes"},
		"normal":      {},
	} {
		if got := ModeFromLegacy(v); got != want {
			t.Errorf("%v: got %s want %s", v, got, want)
		}
	}
}

// Every mode= value reads back as itself: the controller's Mode while
// SAM is stopped (Best of showed as Normal, 2026-12-12).
func TestModeKeyReadsBack(t *testing.T) {
	for _, m := range Modes {
		v := ini.Values{"mode": m}
		applyMode(v)
		if got := ModeFromLegacy(v); got != m {
			t.Errorf("mode=%s reads back as %s", m, got)
		}
	}
}

func TestModeM82FromModeKey(t *testing.T) {
	r := newRig(t, baseIni+"mode=\"m82\"\nm82_game_timer=\"300\"\n")
	defer r.shutdown(t)
	put(t, r.root, "/media/fat/games/NES/M82 Game Selectable Working Product Display (USA).nes", "x")
	put(t, r.root, Gamelists+"/m82_list.txt", "Zelda\n")
	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "the M82 BIOS", func() bool { return r.status(t).Core == "nes" })
	if p := r.status(t).Path; p == "" || p[len(p)-len("(USA).nes"):] != "(USA).nes" || !contains(p, "M82") {
		t.Fatalf("not M82: %s", p)
	}
	r.call(t, "stop", "")
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// The status names the mode and the rating filter: the ini's while SAM
// waits, the session's while it plays.
func TestStatusMode(t *testing.T) {
	r := newRig(t, baseIni+"mode=\"goat\"\nrating=\"kids\"\n")
	defer r.shutdown(t)
	if s := r.status(t); s.Mode != "goat" || s.Rating != "kids" {
		t.Fatalf("idle: %+v", s)
	}
	put(t, r.root, IniPath, baseIni)
	if s := r.status(t); strings.Join(s.Corelist, ",") != "nes,snes" || s.Cores != nil {
		t.Fatalf("idle: %+v", s)
	}
	put(t, r.root, IniPath, baseIni+"samvideo=\"yes\"\nsamvideo_tvc=\"yes\"\n")
	if s := r.status(t); s.Mode != "commercials" || s.Rating != "" {
		t.Fatalf("idle, legacy keys: %+v", s)
	}
	put(t, r.root, IniPath, baseIni)
	put(t, r.root, TmpDir+"/gameroulette.ini", "gametimer=\"60\"\n")
	if s := r.status(t); s.Mode != "roulette" {
		t.Fatalf("idle, roulette: %+v", s)
	}
	os.Remove(r.root + TmpDir + "/gameroulette.ini")
	r.call(t, "start", "nes")
	r.waitFor(t, "a game", func() bool { return r.status(t).Core == "nes" })
	if s := r.status(t); s.Mode != "normal" || s.Rating != "" || strings.Join(s.Corelist, ",") != "nes,snes" || len(s.Cores) == 0 {
		t.Fatalf("playing: %+v", s)
	}
	r.call(t, "stop", "")
	r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
}

// A start that can launch nothing leaves why in the status until a game
// launches.
func TestStatusStoppedError(t *testing.T) {
	r := newRig(t, `corelist="gba"
gametimer="120"
`)
	defer r.shutdown(t)
	r.call(t, "start", "")
	r.waitFor(t, "the failure", func() bool { return r.status(t).StoppedError != "" })
	s := r.status(t)
	if s.Active || !strings.Contains(s.StoppedError, "no core has a playable game (gba: no games found)") || s.StoppedAt == 0 {
		t.Fatalf("%+v", s)
	}
	put(t, r.root, IniPath, baseIni)
	r.call(t, "start", "nes")
	r.waitFor(t, "a game", func() bool { return r.status(t).Core == "nes" })
	r.call(t, "stop", "")
	r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
	if s := r.status(t); s.StoppedError != "" {
		t.Fatalf("still the old error after a game: %+v", s)
	}
}

// A core dropped because it can't launch here (CD32 with neither
// AmigaVision layout) is named, with why, in the error.
func TestStatusStoppedErrorUnavailable(t *testing.T) {
	r := newRigWith(t, `corelist="amigacd32"
gametimer="120"
`, func(root string) { put(t, root, "/media/fat/games/AmigaCD32/Game.chd", "x") }, nil)
	defer r.shutdown(t)
	r.call(t, "start", "")
	r.waitFor(t, "the failure", func() bool { return r.status(t).StoppedError != "" })
	if s := r.status(t); !strings.Contains(s.StoppedError, "(amigacd32: AmigaVision CD32 not installed (neither /media/fat/_Console/_Amiga CD32 Games nor /media/fat/_Console/Amiga CD32.mgl))") {
		t.Fatalf("%+v", s)
	}
}

// The current AmigaVision CD32 layout, end to end: only a disc with its
// launcher plays, through that launcher, and the disc is the game shown.
func TestCD32PerGameLaunchers(t *testing.T) {
	disc := "/media/fat/games/AmigaCD32/Alfred Chicken (1993).chd"
	r := newRigWith(t, `corelist="amigacd32"
gametimer="120"
`, func(root string) {
		put(t, root, "/media/fat/_Console/_Amiga CD32 Games/Alfred Chicken (1993).mgl",
			`<mistergamedescription><rbf>_computer/minimig</rbf><setname same_dir="1">CD32-Alfred Chicken (1993)</setname></mistergamedescription>`)
		put(t, root, "/media/fat/_Console/_Amiga CD32 Games/Worms (1995).mgl", `<setname>CD32-Worms (1995)</setname>`)
		put(t, root, "/media/fat/config/CD32-Alfred Chicken (1993).cfg", "\x00../fat/games/AmigaCD32/Alfred Chicken (1993).chd\x00\x00")
		put(t, root, disc, "x")
		put(t, root, "/media/fat/games/AmigaCD32/Deep Core (1993).chd", "x")
	}, nil)
	defer r.shutdown(t)
	r.call(t, "start", "")
	r.waitFor(t, "a CD32 game", func() bool { return r.status(t).Core == "amigacd32" })
	for i := 0; i < 3; i++ {
		s := r.status(t)
		if s.Path != disc || s.Game != "Alfred Chicken (1993)" || s.StoppedError != "" {
			t.Fatalf("%+v", s)
		}
		r.call(t, "next", "")
		time.Sleep(30 * time.Millisecond)
	}
	for _, c := range r.cmd.all() {
		if strings.HasPrefix(c, "load_core") && c != "load_core /media/fat/_Console/_Amiga CD32 Games/Alfred Chicken (1993).mgl" {
			t.Fatal(r.cmd.all())
		}
	}
}

// A one-off corelist the menu left in /tmp (here CD32 alone, not in the
// ini) is named in status; when nothing in it can play, the ini's corelist
// plays instead of SAM stopping.
func TestOneOffCorelistFallsBackToIni(t *testing.T) {
	r := newRigWith(t, baseIni, func(root string) {
		put(t, root, SessionDir+"/corelist.single", "amigacd32\n")
		put(t, root, "/media/fat/games/AmigaCD32/Game.chd", "x")
	}, nil)
	defer r.shutdown(t)
	if s := r.status(t); s.CorelistFrom != SessionDir+"/corelist.single" || strings.Join(s.Corelist, ",") != "amigacd32" {
		t.Fatalf("%+v", s)
	}
	r.call(t, "start", "")
	r.waitFor(t, "a game from the ini's corelist", func() bool { c := r.status(t).Core; return c == "nes" || c == "snes" })
	if s := r.status(t); s.CorelistFrom == "" || s.StoppedError != "" {
		t.Fatalf("%+v", s)
	}
}
