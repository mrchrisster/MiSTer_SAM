package daemon

import (
	"os"
	"strings"
	"testing"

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
		"goat":        {"sam_goat_list": "yes", "samvideo": "yes"},
		"commercials": {"samvideo": "yes", "samvideo_tvc": "yes"},
		"video":       {"samvideo": "yes"},
		"normal":      {},
	} {
		if got := ModeFromLegacy(v); got != want {
			t.Errorf("%v: got %s want %s", v, got, want)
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

// A core dropped because it can't launch here (CD32 without its MGL) is
// named, with why, in the error.
func TestStatusStoppedErrorUnavailable(t *testing.T) {
	r := newRigWith(t, `corelist="amigacd32"
gametimer="120"
`, func(root string) { put(t, root, "/media/fat/games/AmigaCD32/Game.chd", "x") }, nil)
	defer r.shutdown(t)
	r.call(t, "start", "")
	r.waitFor(t, "the failure", func() bool { return r.status(t).StoppedError != "" })
	if s := r.status(t); !strings.Contains(s.StoppedError, "(amigacd32: launch: /media/fat/_Console/Amiga CD32.mgl missing") {
		t.Fatalf("%+v", s)
	}
}
