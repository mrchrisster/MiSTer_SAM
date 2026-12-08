package search

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var lists = map[string][]string{
	"nes": {
		"/media/fat/games/NES/Super Mario Bros. 3 (USA).nes",
		"/media/fat/games/NES/Super Mario Bros. (World).nes",
		"/media/fat/games/NES/Dr. Mario (USA).nes",
		"/media/fat/games/NES/Castlevania II - Simon's Quest (USA).nes",
	},
	"snes":   {"/media/fat/games/SNES/Super Mario World (USA).sfc"},
	"arcade": {"/media/fat/_Arcade/Mario Bros..mra"},
}

func names(r []Result) []string {
	var out []string
	for _, x := range r {
		out = append(out, x.Name)
	}
	return out
}

func TestFindRanksAndMatchesAllWords(t *testing.T) {
	got := names(Find(lists, "mario", 0))
	want := []string{"Mario Bros.", "Dr. Mario (USA)", "Super Mario World (USA)", "Super Mario Bros. 3 (USA)", "Super Mario Bros. (World)"}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v\nwant %v", got, want)
		}
	}
	if g := names(Find(lists, "bros 3", 0)); len(g) != 1 || g[0] != "Super Mario Bros. 3 (USA)" {
		t.Fatal(g)
	}
	if g := names(Find(lists, "castlevania: simon's", 0)); len(g) != 1 {
		t.Fatal(g)
	}
	if Find(lists, "  ..  ", 0) != nil {
		t.Fatal("punctuation-only query matched")
	}
	if len(Find(lists, "mario", 2)) != 2 {
		t.Fatal("limit")
	}
}

func TestCatalogReloadsOnlyChangedLists(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string, mt time.Time) {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(body), 0o644)
		os.Chtimes(p, mt, mt)
	}
	t0 := time.Now().Add(-time.Hour)
	write("nes_gamelist.txt", "/g/NES/Zelda.nes\n", t0)
	write("snes_gamelist.txt", "/g/SNES/broken", t0) // no final newline: rejected
	c := &Catalog{Dir: dir}
	l := c.Lists()
	if len(l) != 1 || len(l["nes"]) != 1 {
		t.Fatalf("%v", l)
	}
	write("nes_gamelist.txt", "/g/NES/Zelda.nes\n/g/NES/Metroid.nes\n", t0.Add(time.Minute))
	if l = c.Lists(); len(l["nes"]) != 2 {
		t.Fatalf("change not picked up: %v", l)
	}
	os.Remove(filepath.Join(dir, "nes_gamelist.txt"))
	if l = c.Lists(); len(l) != 0 {
		t.Fatalf("deleted list kept: %v", l)
	}
}

// The same game in many folders showed many times (Mario Bros. on
// atari2600 24 times on the device): once per core now.
func TestFindOncePerCore(t *testing.T) {
	lists := map[string][]string{
		"atari2600": {"/a/Mario Bros. (USA).a26", "/b/Mario Bros. (USA).a26", "/c.zip/Mario Bros. (USA).bin"},
		"atari5200": {"/d/Mario Bros. (USA).a52"},
	}
	r := Find(lists, "mario", 50)
	if len(r) != 2 {
		t.Fatal(r)
	}
}

// "zelda" finds "Legend of Zelda" ahead of names that only contain the
// letters, and one big collection doesn't fill the list.
func TestFindRanksWordsAndSpreadsSystems(t *testing.T) {
	var a26 []string
	for i := 0; i < 30; i++ {
		a26 = append(a26, fmt.Sprintf("/a/Zelda Clone %02d.a26", i))
	}
	lists := map[string][]string{
		"atari2600": a26,
		"nes":       {"/n/Legend of Zelda, The (USA).nes", "/n/Zeldarado.nes"},
		"snes":      {"/s/Zelda no Densetsu (Japan).sfc"},
	}
	r := Find(lists, "zelda", 12)
	got := map[string]int{}
	for _, x := range r {
		got[x.Core]++
	}
	if got["snes"] != 1 || got["nes"] != 2 || got["atari2600"] > 9 || r[len(r)-1].Name == "Zeldarado" && len(r) < 12 {
		t.Fatalf("%v %v", got, r)
	}
	pos := map[string]int{}
	for i, x := range r {
		pos[x.Name] = i
	}
	if pos["Legend of Zelda, The (USA)"] > pos["Zeldarado"] {
		t.Fatal("a whole word anywhere should rank above letters inside a word", r)
	}
}
