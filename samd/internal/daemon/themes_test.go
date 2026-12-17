package daemon

import (
	"strings"
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
)

const themeIni = `corelist="nes,snes"
gametimer="120"
mute="Yes"
disablebootrom="Yes"
skipmessage="No"
`

// played collects the next n games' file names, pressing next after
// each: a game is a new load_core sent to Main.
func (r *rig) played(t *testing.T, n int) []string {
	t.Helper()
	var out []string
	loads := func() []string {
		var l []string
		for _, c := range r.cmd.all() {
			if strings.HasPrefix(c, "load_core ") {
				l = append(l, c)
			}
		}
		return l
	}
	seen := len(loads())
	if seen > 0 {
		seen-- // the game already playing
	}
	for i := 0; i < n; i++ {
		r.waitFor(t, "a new game", func() bool { return len(loads()) > seen && r.status(t).Path != "" })
		seen = len(loads())
		p := r.status(t).Path
		out = append(out, p[strings.LastIndex(p, "/")+1:])
		r.call(t, "next", "")
		r.waitFor(t, "the next load", func() bool { return len(loads()) > seen || !r.status(t).Active })
		seen = len(loads()) - 1
	}
	return out
}

// A list theme (Sports Bar) plays only its lists, a custom list winning,
// as Best of plays its lists.
func TestThemeListMode(t *testing.T) {
	for _, theme := range []string{"sportsbar", "arcadenight", "hiddengems", "saturday"} {
		t.Run(theme, func(t *testing.T) {
			r := newRig(t, themeIni+`mode="`+theme+`"
`)
			defer r.shutdown(t)
			put(t, r.root, ThemesDir+"/nes_"+theme+".txt", "# NES\nZelda\nNot Owned\n")
			put(t, r.root, ThemesDir+"/snes_"+theme+".txt", "Mario World\n")
			put(t, r.root, ThemesDir+"/snes_"+theme+"_custom.txt", "Nothing I Have\n")
			if rep := r.call(t, "start", ""); !rep.OK {
				t.Fatal(rep.Error)
			}
			for _, g := range r.played(t, 3) {
				if g != "Zelda.nes" {
					t.Fatal(g)
				}
			}
			if m := r.status(t).Mode; m != theme {
				t.Fatal(m)
			}
			r.call(t, "stop", "")
			r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
		})
	}
}

func TestThemeModeNoList(t *testing.T) {
	r := newRig(t, themeIni+`mode="sportsbar"
`)
	defer r.shutdown(t)
	if rep := r.call(t, "start", ""); rep.OK || !strings.Contains(rep.Error, "Sports Bar") {
		t.Fatalf("%+v", rep)
	}
}

// Time Machine plays the years of its range in order, timemachine_games a
// year, and around again; a year no system has a game of is skipped.
func TestTimeMachine(t *testing.T) {
	r := newRig(t, themeIni+`mode="timemachine"
timemachine_years="1985-1991"
timemachine_games="1"
`)
	defer r.shutdown(t)
	put(t, r.root, ThemesDir+"/nes_timemachine.txt", "[1986]\nZelda\n[1985]\nMario\n[1987]\nNot Owned\n[1984]\nZelda\n")
	put(t, r.root, ThemesDir+"/snes_timemachine.txt", "[1990]\nMario World\n[1992]\nMario World\n")
	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	got := strings.Join(r.played(t, 6), ",")
	if want := "Mario.nes,Zelda.nes,Mario World.sfc,Mario.nes,Zelda.nes,Mario World.sfc"; got != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
	if m := r.status(t).Mode; m != "timemachine" {
		t.Fatal(m)
	}
	r.call(t, "stop", "")
	r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
}

// One year only stays on it.
func TestTimeMachineOneYear(t *testing.T) {
	r := newRig(t, themeIni+`mode="timemachine"
timemachine_years="1986"
timemachine_games="1"
`)
	defer r.shutdown(t)
	put(t, r.root, ThemesDir+"/nes_timemachine.txt", "[1986]\nZelda\n[1985]\nMario\n")
	put(t, r.root, ThemesDir+"/snes_timemachine.txt", "[1990]\nMario World\n")
	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	for _, g := range r.played(t, 3) {
		if g != "Zelda.nes" {
			t.Fatal(g)
		}
	}
	r.call(t, "stop", "")
	r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
}

// Same Game plays one game on each system that has it before the next
// game; a game only one system has is left out.
func TestSameGame(t *testing.T) {
	r := newRigWith(t, themeIni+`mode="samegame"
`, func(root string) {
		put(t, root, "/media/fat/games/SNES/Zelda - A Link to the Past (USA).sfc", "x")
		put(t, root, "/media/fat/games/NES/Tetris (USA).nes", "x")
	}, nil)
	defer r.shutdown(t)
	put(t, r.root, ThemesDir+"/nes_samegame.txt", "[Mario]\nMario\n[Zelda]\nZelda\n[Tetris]\nTetris\n")
	put(t, r.root, ThemesDir+"/snes_samegame.txt", "[Mario]\nMario World\n[Zelda]\nZelda - A Link to the Past\n")
	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	got := r.played(t, 8)
	for i := 0; i < len(got); i += 2 {
		pair := got[i] + "," + got[i+1]
		mario := strings.Contains(pair, "Mario.nes") && strings.Contains(pair, "Mario World")
		zelda := strings.Contains(pair, "Zelda.nes") && strings.Contains(pair, "Link to the Past")
		if !mario && !zelda {
			t.Fatalf("not one game on both systems: %v", got)
		}
	}
	if strings.Contains(strings.Join(got, ","), "Tetris") {
		t.Fatalf("a game on one system played: %v", got)
	}
	r.call(t, "stop", "")
	r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
}

// Console Wars alternates the two systems of a match, from the best-of
// lists where a system has one.
func TestConsoleWars(t *testing.T) {
	r := newRig(t, themeIni+`mode="consolewars"
consolewars_match="nes,snes"
`)
	defer r.shutdown(t)
	put(t, r.root, Bestof+"/nes_bestof.txt", "Zelda\n")
	got := r.playedAfterStart(t, 6)
	for i, g := range got {
		want := "Zelda.nes"
		if i%2 == 1 {
			want = "Mario World.sfc"
		}
		if g != want {
			t.Fatalf("game %d: %v", i, got)
		}
	}
	if m := r.status(t).Mode; m != "consolewars" {
		t.Fatal(m)
	}
	r.call(t, "stop", "")
	r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
}

func (r *rig) playedAfterStart(t *testing.T, n int) []string {
	t.Helper()
	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	return r.played(t, n)
}

// With no rival pair in the corelist Console Wars says so.
func TestConsoleWarsNoMatch(t *testing.T) {
	r := newRig(t, `corelist="nes"
gametimer="120"
mode="consolewars"
`)
	defer r.shutdown(t)
	if rep := r.call(t, "start", ""); rep.OK || !strings.Contains(rep.Error, "Console Wars") {
		t.Fatalf("%+v", rep)
	}
}

func TestYearRange(t *testing.T) {
	for in, want := range map[string][2]int{
		"": {0, 9999}, "1991": {1991, 1991}, "1985-1995": {1985, 1995}, "1980s": {1980, 1989}, "90s": {1990, 1999}, " 1990 - 1992 ": {1990, 1992},
	} {
		a, b, err := yearRange(in)
		if err != nil || a != want[0] || b != want[1] {
			t.Errorf("%q: %d-%d %v", in, a, b, err)
		}
	}
	for _, bad := range []string{"soon", "1995-1985", "x0s"} {
		if _, _, err := yearRange(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

func TestSeasonOn(t *testing.T) {
	d := func(s string) time.Time { x, _ := time.Parse("2006-01-02", s); return x }
	for day, want := range map[string]string{
		"2026-12-17": "christmas", "2027-01-06": "christmas", "2027-01-07": "",
		"2027-02-03": "lunarnewyear", "2027-02-06": "lunarnewyear", "2027-02-10": "valentine", "2027-02-14": "valentine",
		"2027-02-15": "lunarnewyear", "2027-02-20": "lunarnewyear", "2027-02-21": "",
		"2026-06-20": "", "2026-06-21": "summer", "2026-08-31": "summer", "2026-09-01": "",
		"2026-10-01": "halloween", "2026-10-31": "halloween", "2026-11-15": "",
	} {
		if got := SeasonOn(d(day)); got != want {
			t.Errorf("%s: %q want %q", day, got, want)
		}
	}
}

// Holidays plays the season of the day, Best of between seasons.
func TestHolidaysMode(t *testing.T) {
	defer func() { now = time.Now }()
	now = func() time.Time { return time.Date(2026, 10, 12, 0, 0, 0, 0, time.Local) }
	v := ini.Values{"mode": "holidays"}
	applyMode(v)
	if v["sam_season"] != "halloween" || v["sam_bestof"] != "no" || ModeFromLegacy(v) != "holidays" {
		t.Fatal(v)
	}
	now = func() time.Time { return time.Date(2026, 11, 12, 0, 0, 0, 0, time.Local) }
	v = ini.Values{"mode": "holidays"}
	applyMode(v)
	if v["sam_season"] != "" || v["sam_bestof"] != "yes" || ModeFromLegacy(v) != "holidays" {
		t.Fatal(v)
	}
	// Saturday Morning turns SAM video on, commercials between the games
	v = ini.Values{"mode": "saturday"}
	applyMode(v)
	if v["samvideo"] != "yes" || v["samvideo_tvc"] != "no" || v["sam_theme"] != "saturday" {
		t.Fatal(v)
	}
}

// Holidays in a season plays its lists; with none, Best of.
func TestHolidaysSession(t *testing.T) {
	defer func() { now = time.Now }()
	now = func() time.Time { return time.Date(2026, 12, 20, 0, 0, 0, 0, time.Local) }
	r := newRig(t, themeIni+`mode="holidays"
`)
	defer r.shutdown(t)
	put(t, r.root, Seasonal+"/nes_christmas.txt", "Zelda\n")
	put(t, r.root, Bestof+"/snes_bestof.txt", "Mario World\n")
	for _, g := range r.playedAfterStart(t, 3) {
		if g != "Zelda.nes" {
			t.Fatal(g)
		}
	}
	if m := r.status(t).Mode; m != "christmas" {
		t.Fatal(m)
	}
	r.call(t, "stop", "")
	r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
	now = func() time.Time { return time.Date(2026, 7, 1, 0, 0, 0, 0, time.Local) } // summer: no list
	for _, g := range r.playedAfterStart(t, 2) {
		if g != "Mario World.sfc" {
			t.Fatal(g)
		}
	}
	r.call(t, "stop", "")
	r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
}

// Saturday Morning leaves out the N64 / PlayStation generation and after
// (Christoph, 2026-12-17): a corelist of only those has nothing to play.
func TestSaturdayOlderSystemsOnly(t *testing.T) {
	r := newRig(t, themeIni+`corelist="gbc,n64"
mode="saturday"
`)
	defer r.shutdown(t)
	put(t, r.root, ThemesDir+"/gbc_saturday.txt", "Mario\n")
	put(t, r.root, ThemesDir+"/n64_saturday.txt", "Mario\n")
	if rep := r.call(t, "start", ""); rep.OK || !strings.Contains(rep.Error, "Saturday Morning") {
		t.Fatalf("%+v", rep)
	}
}
