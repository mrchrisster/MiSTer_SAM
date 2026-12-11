package lists

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var sample = []string{
	"/media/fat/games/NES/USA/Super Mario Bros. (World).nes",
	"/media/fat/games/NES/Europe/Super Mario Bros. (World).nes",
	"/media/fat/games/NES/USA/Super Mario Bros. (Rev 1).nes",
	"/media/fat/games/NES/USA/Zelda (USA).nes",
	"/media/fat/games/NES/Hacks/Zelda Hack (USA).nes",
	"/media/fat/games/NES/USA/Contra (USA) (Beta).nes",
	"/media/fat/games/NES/USA/1990 - Tetris (USA).nes",
	"/media/fat/games/NES/USA/Tetris (Japan).nes",
	"/media/fat/games/NES/USA/Bios Test (USA).nes",
	"/media/fat/games/NES/USA/biosphere (USA).nes",
	"/media/fat/games/NES/Pack.zip/Metroid (USA).nes",
	"/media/fat/games/NES/USA/Duck Hunt (USA).nes",
	"/media/fat/games/NES/USA/Unsupported Thing.nes",
	"/media/fat/games/NES/_Vertical/Galaga (USA).nes",
	"",
	"/media/fat/games/NES/USA/Excitebike (USA).nes",
}

type tcase struct {
	name string
	f    Filters
	// files for main's script
	catex, userex, rated, blacklist []string
}

// awkDir returns a folder whose "awk" behaves like the MiSTer's (BusyBox),
// falling back to gawk. mawk lacks the interval expressions main's strict
// mode uses, so it can't stand in for the MiSTer.
func awkDir(t *testing.T) string {
	dir := t.TempDir()
	for _, cand := range [][]string{{"busybox", "awk"}, {"gawk"}} {
		p, err := exec.LookPath(cand[0])
		if err != nil {
			continue
		}
		script := "#!/bin/sh\nexec " + p
		if len(cand) > 1 {
			script += " " + cand[1]
		}
		os.WriteFile(filepath.Join(dir, "awk"), []byte(script+" \"$@\"\n"), 0o755)
		return dir
	}
	t.Skip("needs busybox or gawk to run main's awk")
	return ""
}

func TestFiltersMatchMain(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	awk := awkDir(t)
	cases := []tcase{
		{name: "defaults", f: Filters{}},
		{name: "path filter", f: Filters{PathFilter: "/USA/"}},
		{name: "disc", f: Filters{DiscCore: true}},
		{name: "arcade vertical", f: Filters{Arcade: true, ArcadeOrient: "vertical"}},
		{name: "arcade no match", f: Filters{Arcade: true, ArcadeOrient: "sideways"}},
		{name: "strict", f: Filters{DupeMode: "strict"}},
		{name: "exclude words", f: Filters{Exclude: []string{"readme", "unsupported", "bios"}}},
		{name: "category exclude", catex: []string{sample[3], sample[11]}},
		{name: "user exclude", userex: []string{"Zelda (USA).nes", "/somewhere/else/Duck Hunt (USA).zip"}},
		{name: "mature", f: Filters{Rating: "mature"}, rated: []string{"contra", "TETRIS"}},
		{name: "blacklist", blacklist: []string{"Duck Hunt (USA)", "Galaga (USA)"}},
		{name: "blacklist everything", f: Filters{PathFilter: "Duck"}, blacklist: []string{"Duck Hunt (USA)"}},
		// kids mode matches exact titles, not main's path substrings:
		// TestKidsFilterExactTitles.
		{name: "all together", f: Filters{PathFilter: "/NES/", DupeMode: "strict", Exclude: []string{"bios"}, Rating: "mature"},
			rated: []string{"Mario", "Tetris", "Zelda"}, blacklist: []string{"Tetris (Japan)"}, userex: []string{"Zelda (USA).nes"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name string, lines []string) string {
				if lines == nil {
					return filepath.Join(dir, "missing-"+name)
				}
				p := filepath.Join(dir, name)
				os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
				return p
			}
			f := c.f
			f.CategoryExclude, f.UserExclude, f.Rated, f.Blacklist = c.catex, c.userex, c.rated, c.blacklist
			got := Apply(sample, f).Games

			cmd := exec.Command("bash", "testdata/main_filter.sh")
			cmd.Stdin = strings.NewReader(strings.Join(sample, "\n") + "\n")
			b2s := map[bool]string{true: "1", false: "0"}
			cmd.Env = append(os.Environ(), "PATH="+awk+":"+os.Getenv("PATH"),
				"PATHFILTER="+f.PathFilter, "DISC="+b2s[f.DiscCore], "ARCADE="+b2s[f.Arcade],
				"ARCADEORIENT="+f.ArcadeOrient, "DUPE="+f.DupeMode, "RATING="+f.Rating,
				"CATEX="+write("catex", c.catex), "USEREX="+write("userex", c.userex),
				"RATED="+write("rated", c.rated), "BLACKLIST="+write("blacklist", c.blacklist),
				"EXCLUDE="+strings.Join(f.Exclude, " "))
			out, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}
			want := nonBlank(strings.Split(string(out), "\n"))
			if strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("got\n  %s\nmain\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
			}
			if len(got) == 0 {
				t.Log("empty result")
			}
		})
	}
}

func TestPathFilterMatchingNothingIgnored(t *testing.T) {
	games := []string{"/media/fat/_Arcade/Metal Slug.mra", "/media/fat/_Arcade/Pac-Man.mra"}
	r := Apply(games, Filters{PathFilter: "_The 1990s", Arcade: true})
	if len(r.Games) != 2 {
		t.Fatalf("a path filter matching no game left %v, want every game", r.Games)
	}
	r = Apply(append(games, "/media/fat/_Arcade/_Organized/_2 Year/_The 1990s/Metal Slug.mra"), Filters{PathFilter: "_The 1990s", Arcade: true})
	if len(r.Games) != 1 {
		t.Fatalf("a matching path filter left %v, want the one game", r.Games)
	}
}

func TestStemKeepsTitleDots(t *testing.T) {
	for in, want := range map[string]string{
		"/games/NES/Mario.nes":                                "Mario",
		"E.T.'s Rugby League":                                 "E.T.'s Rugby League",
		"Demo: CeBIT Demo 90 (Red Sector Inc.)(OCS)":          "Demo: CeBIT Demo 90 (Red Sector Inc.)(OCS)",
		"/media/fat/games/PSX/Final Fantasy VII (Disc 1).chd": "Final Fantasy VII (Disc 1)",
		"Demo: Megademo Vol.2":                                "Demo: Megademo Vol.2",
		"Dr. Mario":                                           "Dr. Mario",
	} {
		if got := Stem(in); got != want {
			t.Errorf("Stem(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestKidsFilterExactTitles(t *testing.T) {
	games := []string{
		"/media/fat/games/GAMEBOY/Final Fantasy Legend III (USA).gb",
		"/media/fat/games/GAMEBOY/Legend of Zelda, The - Link's Awakening (USA, Europe) (Rev 2).gb",
		"/media/fat/games/GAMEBOY/Legend of Zelda, The - Link's Awakening (Japan).gb",
		"/media/fat/games/NES/Legend/Contra (USA).nes",
		"/media/fat/games/NES/Mega Man 2 (USA).nes",
		"/media/fat/games/NES/Mega Man (USA).nes",
		"/media/fat/games/NES/Super Mario Bros. (W) [!].nes",
		"/media/fat/_Arcade/Street Fighter II - The World Warrior (World 910522).mra",
		"Altered Beast",
	}
	rated := []string{"# a comment", "Legend ", "Legend of Zelda, The - Link's Awakening", "Mega Man",
		"super mario bros.", "Street Fighter II: The World Warrior", "Altered_Beast"}
	got := Apply(games, Filters{Rating: "kids", Rated: rated}).Games
	want := []string{games[1], games[5], games[6], games[7], games[8]}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}
