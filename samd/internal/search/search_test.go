package search

import (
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
