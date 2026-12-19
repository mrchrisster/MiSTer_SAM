package picker

import (
	"bufio"
	"errors"
	"fmt"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/cores"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/index"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/lists"
)

func games(core string, n int, ext string) []string {
	var out []string
	for i := 0; i < n; i++ {
		out = append(out, "/g/"+core+"/game"+string(rune('a'+i))+ext)
	}
	return out
}

func testPicker(cfg Config) *Picker {
	if cfg.Store == nil {
		cfg.Store = MemStore{}
	}
	if cfg.Exists == nil {
		cfg.Exists = func(string) bool { return true }
	}
	cfg.Rand = rand.New(rand.NewPCG(1, 2))
	return New(cfg)
}

func TestEveryCorePlaysBeforeOneRepeats(t *testing.T) {
	store := MemStore{"nes": games("nes", 20, ".nes"), "snes": games("snes", 20, ".sfc"), "gb": games("gb", 20, ".gb")}
	p := testPicker(Config{Corelist: []string{"nes", "snes", "gb"}, Store: store})
	for round := 0; round < 5; round++ {
		seen := map[string]bool{}
		for i := 0; i < 3; i++ {
			pk, err := p.Next()
			if err != nil {
				t.Fatal(err)
			}
			seen[pk.Core] = true
		}
		// A round can straddle the refill, so allow the previous round's
		// last core once; over 3 picks at least 2 different cores appear.
		if len(seen) < 2 {
			t.Errorf("round %d: %v", round, seen)
		}
	}
	p2 := testPicker(Config{Corelist: []string{"nes", "snes"}, Store: store})
	prev := ""
	for i := 0; i < 20; i++ {
		pk, _ := p2.Next()
		if pk.Core == prev {
			t.Fatalf("pick %d repeated %s with two cores", i, prev)
		}
		prev = pk.Core
	}
}

func TestNorepeat(t *testing.T) {
	store := MemStore{"nes": games("nes", 5, ".nes")}
	p := testPicker(Config{Corelist: []string{"nes"}, Store: store, Norepeat: true})
	seen := map[string]bool{}
	for i := 0; i < 5; i++ {
		pk, err := p.Next()
		if err != nil {
			t.Fatal(err)
		}
		if seen[pk.Path] {
			t.Fatalf("%s repeated before the list ran out", pk.Path)
		}
		seen[pk.Path] = true
	}
	if _, err := p.Next(); err != nil {
		t.Fatalf("list should refill: %v", err)
	}
}

func TestFiltersApplied(t *testing.T) {
	store := MemStore{"nes": {"/g/USA/a.nes", "/g/EU/b.nes"}}
	p := testPicker(Config{Corelist: []string{"nes"}, Store: store,
		Filters: func(string) lists.Filters { return lists.Filters{PathFilter: "/USA/"} }})
	for i := 0; i < 10; i++ {
		pk, _ := p.Next()
		if pk.Path != "/g/USA/a.nes" {
			t.Fatalf("filter ignored: %s", pk.Path)
		}
	}
}

func TestSourcesReplaceFullList(t *testing.T) {
	store := MemStore{"nes": games("nes", 10, ".nes")}
	p := testPicker(Config{Corelist: []string{"nes"}, Store: store, Norepeat: true,
		Sources: map[string][]string{"nes": {"/g/nes/category pick.nes"}}})
	for i := 0; i < 3; i++ {
		pk, _ := p.Next()
		if pk.Path != "/g/nes/category pick.nes" {
			t.Fatalf("category source ignored: %s", pk.Path)
		}
	}
}

func TestMissingFilesRebuildThenDrop(t *testing.T) {
	store := MemStore{"nes": {"/gone/a.nes", "/gone/b.nes"}, "snes": {"/ok/a.sfc"}}
	builds := 0
	p := testPicker(Config{Corelist: []string{"nes", "snes"}, Store: store,
		Exists: func(p string) bool { return strings.HasPrefix(p, "/ok/") },
		Build:  func(core string) ([]string, error) { builds++; return nil, nil }})
	for i := 0; i < 6; i++ {
		pk, err := p.Next()
		if err != nil {
			t.Fatal(err)
		}
		if pk.Core != "snes" {
			t.Fatalf("picked %v", pk)
		}
	}
	if strings.Join(p.Active(), ",") != "snes" {
		t.Errorf("nes should be dropped: %v", p.Active())
	}
	if builds == 0 {
		t.Error("stale list was not rebuilt")
	}
	if _, ok := store["nes"]; ok {
		t.Error("an empty rebuild should remove the old list")
	}
}

func TestBuildsMissingList(t *testing.T) {
	store := MemStore{}
	p := testPicker(Config{Corelist: []string{"gb"}, Store: store,
		Build: func(core string) ([]string, error) { return games(core, 3, ".gb"), nil }})
	if _, err := p.Next(); err != nil {
		t.Fatal(err)
	}
	if len(store["gb"]) != 3 {
		t.Error("built list not saved")
	}
}

func TestChecks(t *testing.T) {
	p := testPicker(Config{Corelist: []string{"psx", "nes", "ao486"}, Store: MemStore{
		"psx":   {"/g/psx/Pack.zip/Game.chd"},
		"nes":   {"/g/nes/readme.txt", "/g/nes/Pack.zip/Mario.nes"},
		"ao486": {"/g/dos/Doom.vhd"},
	}})
	for i := 0; i < 10; i++ {
		pk, err := p.Next()
		if err != nil {
			t.Fatal(err)
		}
		if pk.Path != "/g/nes/Pack.zip/Mario.nes" {
			t.Fatalf("bad pick %v", pk)
		}
	}
}

// mgls plays MGLs and the arcade favourites' MRAs; ao486 takes only MGLs.
func TestChecksMGLsTakeMRAs(t *testing.T) {
	p := testPicker(Config{Corelist: []string{"mgls", "ao486"}, Store: MemStore{
		"mgls":  {"/fav/Pac-Man.mra", "/fav/readme.txt"},
		"ao486": {"/g/dos/Doom.mra"},
	}})
	for i := 0; i < 10; i++ {
		pk, err := p.Next()
		if err != nil {
			t.Fatal(err)
		}
		if pk.Core != "mgls" || pk.Path != "/fav/Pac-Man.mra" {
			t.Fatalf("bad pick %v", pk)
		}
	}
}

func TestNoGames(t *testing.T) {
	p := testPicker(Config{Corelist: []string{"nes", "bogus"}, Store: MemStore{}})
	// The error says why each core dropped out.
	if _, err := p.Next(); !errors.Is(err, ErrNoGames) || err.Error() != "no core has a playable game (nes: no games found)" {
		t.Fatalf("got %v", err)
	}
	// Games that the filters all take out say so.
	p = testPicker(Config{Corelist: []string{"nes"}, Store: MemStore{"nes": games("nes", 3, ".nes")},
		Filters: func(string) lists.Filters { return lists.Filters{Exclude: []string{"gamea", "gameb", "gamec"}} }})
	if _, err := p.Next(); err == nil || !strings.Contains(err.Error(), "nes: no games left after the filters") {
		t.Fatalf("filtered: %v", err)
	}
}

func TestWeighted(t *testing.T) {
	store := MemStore{"nes": games("nes", 9, ".nes"), "gb": games("gb", 1, ".gb")}
	p := testPicker(Config{Corelist: []string{"nes", "gb"}, Store: store, CoreWeight: true})
	n := map[string]int{}
	for i := 0; i < 2000; i++ {
		pk, _ := p.Next()
		n[pk.Core]++
	}
	if n["nes"] < 1600 || n["gb"] < 100 {
		t.Errorf("weights off: %v", n)
	}
}

// Best-of mode: Transform narrows each full list, Weight sets the odds
// without building lists, and WeightNoRepeat never plays a core twice in
// a row.
func TestTransformWeightNoRepeat(t *testing.T) {
	store := MemStore{"nes": games("nes", 9, ".nes"), "gb": games("gb", 9, ".gb"), "sms": games("sms", 9, ".sms")}
	p := testPicker(Config{Corelist: []string{"nes", "gb", "sms"}, Store: store, CoreWeight: true, WeightNoRepeat: true,
		Transform: func(core string, g []string) []string { return g[:1] },
		Weight:    func(core string) int { return map[string]int{"nes": 100, "gb": 10, "sms": 10}[core] },
	})
	n, last := map[string]int{}, ""
	for i := 0; i < 3000; i++ {
		pk, err := p.Next()
		if err != nil {
			t.Fatal(err)
		}
		if pk.Core == last {
			t.Fatalf("%s twice in a row", last)
		}
		if pk.Path != store[pk.Core][0] {
			t.Fatalf("not transformed: %s", pk.Path)
		}
		last = pk.Core
		n[pk.Core]++
	}
	// nes is picked whenever it may be (after gb or sms: 100 of 110), so
	// about half the picks; gb and sms a quarter each.
	if n["nes"] < 1250 || n["gb"] < 600 || n["sms"] < 600 {
		t.Errorf("weights off: %v", n)
	}
}

func TestFileStoreAndBuilder(t *testing.T) {
	root := t.TempDir()
	mk := func(rel string) {
		p := filepath.Join(root, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
	}
	mk("media/fat/_Arcade/Pac-Man.mra")
	mk("media/fat/_Arcade/_ST-V/Astra.mra")
	mk("media/fat/_Arcade/.hidden/Old.mra")
	mk("media/fat/_Arcade/cores/x.rbf")
	// update_all's arcade organizer: links, and folders of links or copies.
	mk("media/fat/_Arcade/_Organized/_2 Year/1980/Pac-Man.mra")
	os.MkdirAll(filepath.Join(root, "media/fat/_Arcade/_Alt"), 0o755)
	os.Symlink("../Pac-Man.mra", filepath.Join(root, "media/fat/_Arcade/_Alt/Pac-Man.mra"))
	os.Symlink("_Alt", filepath.Join(root, "media/fat/_Arcade/_Linked"))
	mk("media/fat/_DOS Games/Doom.MGL")
	mk("media/fat/games/Amiga/listings/games.txt")
	os.WriteFile(filepath.Join(root, "media/fat/games/Amiga/listings/games.txt"), []byte("Turrican\nLemmings\n"), 0o644)
	os.WriteFile(filepath.Join(root, "media/fat/games/Amiga/listings/demos.txt"), []byte("State of the Art\n"), 0o644)
	mk("media/fat/games/PSX/b.chd")
	mk("media/fat/games/PSX/a.cue")
	b := Builder{Root: root, Scanner: index.Scanner{Root: root, Roots: []string{"/media/fat/games"}}}
	check := func(core, want string) {
		t.Helper()
		got, err := b.Build(core)
		if err != nil {
			t.Fatal(err)
		}
		sort.Strings(got)
		if strings.Join(got, "|") != want {
			t.Errorf("%s: %v", core, got)
		}
	}
	check("arcade", "/media/fat/_Arcade/Pac-Man.mra|/media/fat/_Arcade/_ST-V/Astra.mra")
	check("stv", "/media/fat/_Arcade/_ST-V/Astra.mra")
	check("ao486", "/media/fat/_DOS Games/Doom.MGL")
	check("amiga", "Demo: State of the Art|Lemmings|Turrican")
	check("psx", "/media/fat/games/PSX/a.cue|/media/fat/games/PSX/b.chd")
	b.AmigaSelect = "games"
	check("amiga", "Lemmings|Turrican")

	// The Favorites script's folder: games as .mgl files, arcade games as
	// links to their MRAs, a "cores" link and core shortcuts (links to .rbf).
	fav := "media/fat/_@Favorites"
	mk(fav + "/Sonic.mgl")
	mk(fav + "/Shooters/Gradius.mgl")
	os.Symlink("../_Arcade/Pac-Man.mra", filepath.Join(root, fav, "Pac-Man.mra"))
	os.Symlink("../../_Arcade/_ST-V/Astra.mra", filepath.Join(root, fav, "Shooters/Astra.mra"))
	os.Symlink("../_Arcade/Gone.mra", filepath.Join(root, fav, "Gone.mra")) // broken
	os.Symlink("../_Arcade/cores", filepath.Join(root, fav, "cores"))
	os.Symlink("../_Arcade/cores/x.rbf", filepath.Join(root, fav, "X.rbf"))
	os.Symlink("../_Arcade/_Alt", filepath.Join(root, fav, "Linked.mra")) // a folder
	b.MGLDirs = []string{"/" + fav}
	check("mgls", "/"+fav+"/Pac-Man.mra|/"+fav+"/Shooters/Astra.mra|/"+fav+"/Shooters/Gradius.mgl|/"+fav+"/Sonic.mgl")
	check("ao486", "/media/fat/_DOS Games/Doom.MGL") // ao486 and x68k still skip links

	fs := FileStore{Dir: filepath.Join(root, "lists")}
	fs.Save("nes", []string{"/a.nes"})
	if l, ok := fs.Load("nes"); !ok || len(l) != 1 {
		t.Error("store round trip")
	}
	fs.Save("nes", nil)
	if _, ok := fs.Load("nes"); ok {
		t.Error("nil save should remove")
	}
}

func TestIniConfig(t *testing.T) {
	dir := t.TempDir()
	gl, rated, sess := filepath.Join(dir, "gl"), filepath.Join(dir, "rated"), filepath.Join(dir, "sess")
	for _, d := range []string{gl, rated, sess} {
		os.MkdirAll(d, 0o755)
	}
	w := func(p, s string) { os.WriteFile(p, []byte(s), 0o644) }
	w(filepath.Join(rated, "nes_rated.txt"), "Mario\n")
	w(filepath.Join(rated, "snes_rated.txt"), "Zelda\n")
	w(filepath.Join(gl, "nes_blacklist.txt"), "Bad Game\n")
	w(filepath.Join(gl, "nes_excludelist.txt"), "Ignored.nes\n")
	v := iniOf("corelist=\"nes,gb\"\nkids_safe=\"yes\"\nnespathfilter=\"/USA/\"\nexclude=( bios )\narcadeorient=\"Vertical\"\n")

	if got := strings.Join(SessionCorelist(v, sess, rated), ","); got != "nes" {
		t.Errorf("kids corelist %q", got)
	}
	v2 := iniOf("corelist=\"gb\"\nrating=\"kids\"\n")
	if got := strings.Join(SessionCorelist(v2, sess, rated), ","); got != "nes,snes" {
		t.Errorf("no rated core enabled: %q", got)
	}
	w(filepath.Join(sess, "corelist"), "snes\nnes\n")
	if got := strings.Join(SessionCorelist(iniOf("corelist=\"gb\"\n"), sess, rated), ","); got != "snes,nes" {
		t.Errorf("menu corelist file: %q", got)
	}
	w(filepath.Join(sess, "corelist.single"), "psx\n")
	if got := strings.Join(SessionCorelist(iniOf(""), sess, rated), ","); got != "psx" {
		t.Errorf("single core: %q", got)
	}

	f := FiltersFromIni(v, gl, rated)("nes")
	if f.PathFilter != "/USA" || f.Rating != "kids" || len(f.Rated) != 1 || len(f.Blacklist) != 1 || len(f.UserExclude) != 1 || strings.Join(f.Exclude, ",") != "bios" || f.ArcadeOrient != "vertical" || f.Arcade {
		t.Errorf("nes filters %+v", f)
	}
	w(filepath.Join(gl, "nes_blacklist_custom.txt"), "Static Game\n")
	if f := FiltersFromIni(v, gl, rated)("nes"); strings.Join(f.Blacklist, ",") != "Bad Game,Static Game" {
		t.Errorf("shipped + custom blacklist: %q", f.Blacklist)
	}
	// Kids mode with no list for a core plays none of its games (main
	// drops the core): a core that gets in another way (GOAT, a one-core
	// pick, a commercial) must not play unrated games.
	if g := FiltersFromIni(v, gl, rated)("gb"); len(lists.Apply([]string{"/games/GB/Tetris.gb"}, g).Games) != 0 {
		t.Errorf("kids mode played a game of a core with no rated list: %+v", g)
	}
	// Mature mode with no list leaves the core as it is.
	if g := FiltersFromIni(iniOf("rating=\"mature\"\n"), gl, rated)("gb"); len(lists.Apply([]string{"/games/GB/Tetris.gb"}, g).Games) != 1 {
		t.Errorf("mature mode without a list dropped the core's games: %+v", g)
	}
	// amiga is filtered too (it was skipped), without the demos.
	w(filepath.Join(rated, "amiga_rated.txt"), "Lemmings\n")
	if g := lists.Apply([]string{"Demo: Lemmings Party", "Lemmings", "Turrican"}, FiltersFromIni(v, gl, rated)("amiga")).Games; strings.Join(g, "|") != "Lemmings" {
		t.Errorf("amiga kids: %q", g)
	}
	w(filepath.Join(sess, "nes_gamelist.txt"), "/a.nes\n\n")
	if s := SessionSources(sess, []string{"nes", "gb"}); len(s) != 1 || len(s["nes"]) != 1 {
		t.Errorf("sources %v", s)
	}
}

func iniOf(s string) ini.Values {
	return ini.Parse(bufio.NewScanner(strings.NewReader(s)))
}

// The Hexen report: kids mode, an N64 commercial, then its game. SAM video
// finds a commercial's game in Playable, which must hold the ratings.
func TestPlayableHoldsTheRatings(t *testing.T) {
	store := MemStore{"n64": {"/games/N64/Hexen (USA).z64", "/games/N64/Pokemon Stadium 2 (USA).z64", "/games/N64/Pokemon Stadium (USA).z64"}}
	p := testPicker(Config{Corelist: []string{"n64"}, Store: store, Norepeat: true,
		Filters: func(string) lists.Filters {
			return lists.Filters{Rating: "kids", Rated: []string{"Pokemon Stadium", "Pokemon Stadium 2"}}
		}})
	got := p.Playable("n64")
	if len(got) != 2 || strings.Contains(strings.Join(got, "|"), "Hexen") {
		t.Fatalf("playable %q", got)
	}
	// norepeat using up the shuffle list does not shrink it.
	p.Next()
	p.Next()
	if l := p.Playable("n64"); len(l) != 2 {
		t.Errorf("after picks: %q", l)
	}
}

// A core with no ROMs (or none surviving filters) must be scanned at most once
// per session by Playable, not re-scanned on every commercial lookup.
func TestPlayableCachesEmpty(t *testing.T) {
	builds := 0
	p := testPicker(Config{
		Corelist: []string{"atari5200"},
		Store:    MemStore{},
		Build: func(core string) ([]string, error) {
			builds++
			return nil, nil
		},
	})
	for i := 0; i < 5; i++ {
		if l := p.Playable("atari5200"); len(l) != 0 {
			t.Fatalf("call %d: got %q, want empty", i, l)
		}
	}
	if builds != 1 {
		t.Fatalf("Build called %d times for empty core, want 1", builds)
	}
}

// The menu's Game categories: with .excludetags samd matches the names
// itself and ignores the per-core snapshots older menus wrote; without it
// the snapshots still apply.
func TestFiltersCategoryTags(t *testing.T) {
	gl := t.TempDir()
	os.WriteFile(filepath.Join(gl, "nes_gamelist_exclude.txt"), []byte("/games/NES/Old.nes\n"), 0o644)
	f := FiltersFromIni(iniOf(""), gl, t.TempDir())("nes")
	if len(f.CategoryExclude) != 1 || len(f.ExcludeCats) != 0 {
		t.Fatalf("without .excludetags: %+v", f)
	}
	os.WriteFile(filepath.Join(gl, ".excludetags"), []byte("Hack\n\nBeta\n"), 0o644)
	f = FiltersFromIni(iniOf(""), gl, t.TempDir())("nes")
	if len(f.CategoryExclude) != 0 || strings.Join(f.ExcludeCats, ",") != "Hack,Beta" {
		t.Fatalf("with .excludetags: %+v", f)
	}
	// An empty file (every category on) ignores the snapshots too.
	os.WriteFile(filepath.Join(gl, ".excludetags"), nil, 0o644)
	f = FiltersFromIni(iniOf(""), gl, t.TempDir())("nes")
	if len(f.CategoryExclude) != 0 || len(f.ExcludeCats) != 0 {
		t.Fatalf("empty .excludetags: %+v", f)
	}
}

// A user's <core>_gamelist_custom.txt plays alone on its core, is never
// rebuilt or rewritten, loses to a session list from the menu, and a game
// missing from it is skipped without rescanning the full list.
func TestCustomList(t *testing.T) {
	dir := t.TempDir()
	custom := "# my favourites\r\n/ok/Zelda.nes\r\n\r\n/gone/Metroid.nes\r\n/ok/Mario.nes" // CRLF, no final newline
	if err := os.WriteFile(filepath.Join(dir, "nes"+CustomSuffix), []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "gb"+CustomSuffix), []byte("/ok/Tetris.gb\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "snes"+CustomSuffix), []byte("# nothing yet\n\n"), 0o644)
	sources := map[string][]string{"gb": {"/ok/category.gb"}}
	set := CustomSources(dir, []string{"nes", "gb", "snes", "smd"}, sources,
		func(string) []string { t.Fatal("full paths need no full list"); return nil }, nil)
	if strings.Join(set, ",") != "nes" {
		t.Fatalf("custom cores %v", set)
	}
	if strings.Join(sources["nes"], "|") != "/ok/Zelda.nes|/gone/Metroid.nes|/ok/Mario.nes" {
		t.Fatalf("custom list read as %q", sources["nes"])
	}
	if sources["gb"][0] != "/ok/category.gb" {
		t.Errorf("the menu's session list should win: %v", sources["gb"])
	}
	full := games("nes", 20, ".nes")
	store := MemStore{"nes": full}
	builds := 0
	p := testPicker(Config{Corelist: []string{"nes"}, Store: store, Norepeat: true,
		Sources: sources, Custom: map[string]bool{"nes": true},
		Exists: func(p string) bool { return strings.HasPrefix(p, "/ok/") },
		Build:  func(string) ([]string, error) { builds++; return nil, nil }})
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		pk, err := p.Next()
		if err != nil {
			t.Fatal(err)
		}
		seen[pk.Path] = true
	}
	if len(seen) != 2 || !seen["/ok/Zelda.nes"] || !seen["/ok/Mario.nes"] {
		t.Errorf("played %v, want only the custom list's games", seen)
	}
	if builds != 0 {
		t.Errorf("a missing custom game rebuilt the full list %d times", builds)
	}
	if len(store["nes"]) != len(full) {
		t.Error("the full list was changed")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "nes"+CustomSuffix)); string(b) != custom {
		t.Error("the custom list was rewritten")
	}
}

// Custom list lines may be file names (with or without the extension, any
// case) or a part of a name; a full path is used as it is.
func TestCustomListNames(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "snes"+CustomSuffix), []byte(strings.Join([]string{
		"# notes",
		"super metroid (usa).SFC",          // file name, other case
		"Chrono Trigger (USA)",             // without the extension
		"zelda",                            // part of a name: every Zelda
		"/media/usb0/games/SNES/Other.sfc", // a path: as it is
		"Not A Game",                       // matches nothing
		"Super Metroid (USA)",              // a game once
	}, "\n")+"\n"), 0o644)
	full := []string{
		"/media/fat/games/SNES/Chrono Trigger (USA).sfc",
		"/media/fat/games/SNES/Super Metroid (USA).sfc",
		"/media/fat/games/SNES/Zelda - A Link to the Past (USA).sfc",
		"/media/fat/games/SNES/Pack.zip/BS Zelda (Japan).sfc",
		"/media/fat/games/SNES/Super Mario World (USA).sfc",
	}
	loads := 0
	var logged []string
	sources := map[string][]string{}
	CustomSources(dir, []string{"snes"}, sources, func(string) []string { loads++; return full },
		func(f string, a ...any) { logged = append(logged, fmt.Sprintf(f, a...)) })
	want := []string{
		"/media/fat/games/SNES/Super Metroid (USA).sfc",
		"/media/fat/games/SNES/Chrono Trigger (USA).sfc",
		"/media/fat/games/SNES/Zelda - A Link to the Past (USA).sfc",
		"/media/fat/games/SNES/Pack.zip/BS Zelda (Japan).sfc",
		"/media/usb0/games/SNES/Other.sfc",
	}
	if strings.Join(sources["snes"], "|") != strings.Join(want, "|") {
		t.Errorf("resolved\n%q\nwant\n%q", sources["snes"], want)
	}
	if loads != 1 {
		t.Errorf("full list read %d times", loads)
	}
	if !strings.Contains(strings.Join(logged, "\n"), `no game matches "Not A Game"`) {
		t.Errorf("an unmatched line is not logged: %q", logged)
	}
	// Only unmatched lines: the core gets an empty source and drops out.
	os.WriteFile(filepath.Join(dir, "gb"+CustomSuffix), []byte("Nothing Here\n"), 0o644)
	sources = map[string][]string{}
	if set := CustomSources(dir, []string{"gb"}, sources, func(string) []string { return full }, nil); len(set) != 1 || sources["gb"] == nil || len(sources["gb"]) != 0 {
		t.Errorf("unmatched list: set %v, source %q", set, sources["gb"])
	}
}

func TestCustomExample(t *testing.T) {
	dir := t.TempDir()
	if err := WriteCustomExample(filepath.Join(dir, "missing")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "missing")); err == nil {
		t.Error("made the game list folder")
	}
	if err := WriteCustomExample(dir); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, CustomExample)
	os.WriteFile(p, []byte("mine\n"), 0o644)
	WriteCustomExample(dir)
	if b, _ := os.ReadFile(p); string(b) != "mine\n" {
		t.Error("an existing example was replaced")
	}
	if _, ok := cores.Get("example"); ok {
		t.Error("example is a core: the instructions would be played")
	}
}

// countingBuild records which cores were scanned.
func countingBuild(lists map[string][]string, built *[]string) func(string) ([]string, error) {
	return func(core string) ([]string, error) {
		*built = append(*built, core)
		return lists[core], nil
	}
}

func TestFirstLaunchPlaysArcadeFromTheTop(t *testing.T) {
	var built []string
	full := map[string][]string{"arcade": games("arcade", 5, ".mra"), "nes": games("nes", 5, ".nes"), "snes": games("snes", 5, ".sfc")}
	for seed := uint64(0); seed < 20; seed++ {
		built = nil
		p := testPicker(Config{Corelist: []string{"nes", "arcade", "snes"}, Build: countingBuild(full, &built),
			Quick: func(core string) []string { return []string{"/_Arcade/Top.mra"} }})
		p.cfg.Rand = rand.New(rand.NewPCG(seed, 2))
		pk, err := p.Next()
		if err != nil {
			t.Fatal(err)
		}
		if pk.Core != "arcade" || pk.Path != "/_Arcade/Top.mra" {
			t.Fatalf("seed %d: first pick %v", seed, pk)
		}
		if len(built) != 0 {
			t.Fatalf("seed %d: the first pick scanned %v", seed, built)
		}
	}
}

func TestFirstPickPrefersAReadyList(t *testing.T) {
	var built []string
	for seed := uint64(0); seed < 20; seed++ {
		built = nil
		p := testPicker(Config{Corelist: []string{"arcade", "nes", "snes"},
			Store: MemStore{"snes": games("snes", 5, ".sfc")},
			Build: countingBuild(map[string][]string{"arcade": games("arcade", 5, ".mra"), "nes": games("nes", 5, ".nes")}, &built),
			Quick: func(string) []string { return []string{"/_Arcade/Top.mra"} }})
		p.cfg.Rand = rand.New(rand.NewPCG(seed, 2))
		pk, err := p.Next()
		if err != nil || pk.Core != "snes" || len(built) != 0 {
			t.Fatalf("seed %d: %v %v, scanned %v", seed, pk, err, built)
		}
	}
}

func TestFirstPickFallsBackWhenArcadeIsEmpty(t *testing.T) {
	var built []string
	p := testPicker(Config{Corelist: []string{"arcade", "nes"},
		Build: countingBuild(map[string][]string{"nes": games("nes", 5, ".nes")}, &built),
		Quick: func(string) []string { return nil }})
	for i := 0; i < 5; i++ {
		pk, err := p.Next()
		if err != nil || pk.Core != "nes" {
			t.Fatalf("pick %d: %v %v", i, pk, err)
		}
	}
	if got := p.Active(); len(got) != 1 || got[0] != "nes" {
		t.Fatalf("active %v, want arcade dropped", got)
	}
}

func TestFirstPickQuickHonoursFilters(t *testing.T) {
	p := testPicker(Config{Corelist: []string{"arcade"},
		Build: func(string) ([]string, error) { return nil, nil },
		Quick: func(string) []string { return []string{"/_Arcade/Bad.mra", "/_Arcade/Good.mra"} },
		Filters: func(string) lists.Filters {
			return lists.Filters{Blacklist: []string{"Bad"}, Arcade: true}
		}})
	pk, err := p.Next()
	if err != nil || pk.Path != "/_Arcade/Good.mra" {
		t.Fatalf("%v %v", pk, err)
	}
}

func TestFirstPickNoGamesAnywhere(t *testing.T) {
	p := testPicker(Config{Corelist: []string{"arcade", "nes"},
		Build: func(string) ([]string, error) { return nil, nil },
		Quick: func(string) []string { return nil }})
	if _, err := p.Next(); !errors.Is(err, ErrNoGames) {
		t.Fatalf("got %v", err)
	}
}

// syncStore is a MemStore safe for the background builds.
type syncStore struct {
	mu sync.Mutex
	m  MemStore
}

func (s *syncStore) Load(core string) ([]string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.m.Load(core)
}

func (s *syncStore) Save(core string, games []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.m.Save(core, games)
}

// While the background builds run, a pick never waits for a core's scan
// when another core is ready (office MiSTer: a pick came 32 s late).
func TestPicksDontWaitForTheBackgroundBuild(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	store := &syncStore{m: MemStore{"snes": games("snes", 20, ".sfc"), "gb": games("gb", 20, ".gb")}}
	p := testPicker(Config{Corelist: []string{"nes", "snes", "gb"}, Store: store, Background: true,
		Build: func(core string) ([]string, error) {
			<-release // the scan of nes takes "minutes"
			return games(core, 5, ".nes"), nil
		}})
	done := make(chan []string)
	go func() {
		var got []string
		for i := 0; i < 12; i++ {
			pk, err := p.Next()
			if err != nil {
				got = append(got, err.Error())
				break
			}
			got = append(got, pk.Core)
		}
		done <- got
	}()
	select {
	case got := <-done:
		for _, c := range got {
			if c != "snes" && c != "gb" {
				t.Fatalf("picked %v while nes was scanning", got)
			}
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a pick waited for the nes scan")
	}
}

// A refilled shuffle list doesn't start with the game that just played:
// with two Favorites, 1942 showed twice in a row on the MiSTer.
func TestNorepeatAcrossRefill(t *testing.T) {
	store := MemStore{"mgls": {"/fav/Duck Hunt.mgl", "/fav/1942.mra"}}
	p := testPicker(Config{Corelist: []string{"mgls"}, Store: store, Norepeat: true})
	prev := ""
	for i := 0; i < 200; i++ {
		pk, err := p.Next()
		if err != nil {
			t.Fatal(err)
		}
		if pk.Path == prev {
			t.Fatalf("pick %d: %s twice in a row", i, pk.Path)
		}
		prev = pk.Path
	}
}

// Pool says how many of a core's games the filters leave, of its list, once
// the list is filtered; norepeat's used-up games still count.
func TestPool(t *testing.T) {
	store := MemStore{"nes": {"/g/USA/a.nes", "/g/EU/b.nes", "/g/USA/c.nes", ""}}
	p := testPicker(Config{Corelist: []string{"nes"}, Store: store, Norepeat: true,
		Filters: func(string) lists.Filters { return lists.Filters{PathFilter: "/USA/"} }})
	if _, _, ok := p.Pool("nes"); ok {
		t.Fatal("a pool before any list was filtered")
	}
	if _, err := p.Next(); err != nil {
		t.Fatal(err)
	}
	if n, of, ok := p.Pool("nes"); !ok || n != 2 || of != 3 {
		t.Fatalf("pool %d of %d (%v), want 2 of 3", n, of, ok)
	}
	if _, _, ok := p.Pool("snes"); ok {
		t.Fatal("a pool for a core not in play")
	}
}
