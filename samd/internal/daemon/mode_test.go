package daemon

import (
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
