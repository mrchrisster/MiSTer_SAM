package search

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
	want := []string{"Dr. Mario (USA)", "Mario Bros.", "Super Mario Bros. (World)", "Super Mario World (USA)", "Super Mario Bros. 3 (USA)"}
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

// On the device "mario" listed 50 "Mario ..." hacks before Super Mario
// World and "zelda" buried the NES Legend of Zelda under "Zelda ..." hacks:
// a word anywhere counts as much as a word at the start, originals come
// before hacks / translations / betas, USA / World / Europe before other
// regions, and one region of a game is shown.
func TestFindPrefersOriginals(t *testing.T) {
	var snes []string
	for i := 0; i < 20; i++ {
		snes = append(snes, fmt.Sprintf("/s/Mario Hack %02d (Hack).sfc", i), fmt.Sprintf("/s/Mario %02d (PD).sfc", i))
	}
	snes = append(snes, "/s/Super Mario World (Japan).sfc", "/s/Super Mario World (USA).sfc", "/s/Super Mario World (Europe) [T+Ger].sfc")
	nes := []string{"/n/Zelda Hack [h1].nes", "/n/Zelda II (Beta).nes", "/n/Legend of Zelda, The (Japan).nes", "/n/Legend of Zelda, The (USA) (Rev 1).nes", "/n/BS Zelda (Japan) [T+Eng].nes"}
	r := Find(map[string][]string{"snes": snes}, "mario", 5)
	if len(r) == 0 || r[0].Name != "Super Mario World (USA)" {
		t.Fatalf("%v", names(r))
	}
	r = Find(map[string][]string{"nes": nes}, "zelda", 10)
	if r[0].Name != "Legend of Zelda, The (USA) (Rev 1)" {
		t.Fatalf("%v", names(r))
	}
	for _, x := range r {
		if x.Name == "Legend of Zelda, The (Japan).nes" || x.Name == "Legend of Zelda, The (Japan)" {
			t.Fatalf("second region shown: %v", names(r))
		}
	}
	if r = Find(map[string][]string{"nes": nes}, "legend of zelda", 10); r[0].Name != "Legend of Zelda, The (USA) (Rev 1)" {
		t.Fatalf("%v", names(r))
	}
	if Flawed("Super Mario World (USA)") != 0 || Flawed("Mario (Hack)") == 0 || Flawed("Zelda [T+Eng]") == 0 || Flawed("Zelda [h1C]") == 0 || Flawed("Turrican (1990)(A500)") != 0 || Flawed("Blink 4 (Zelda Hack)") == 0 || Flawed("Candory (Ponpoko bootleg with Mario)") == 0 {
		t.Fatal("flaw tags")
	}
}

// From the device: names only in the tags (authors, a hack's origin)
// don't match the title, a hack with the original's name in its tag sits
// below the originals, USA before Europe, and a known game (many regions)
// before a one-off.
func TestFindTitleOnlyAndPopular(t *testing.T) {
	lists := map[string][]string{
		"c64":  {"/c/Airfight (19xx)(Mario Walther)(de).prg", "/c/Mario (19xx)(-)(de).prg"},
		"nes":  {"/n/Dr. Fred (Dr. Mario Hack).nes", "/n/Zelda 2.nes", "/n/Blink 4 (Zelda Hack).nes", "/n/Legend of Zelda, The (USA).nes", "/n/Legend of Zelda, The (USA) (Rev A).nes", "/n/Legend of Zelda, The (Europe).nes", "/n/Zelda no Densetsu (Japan).nes"},
		"n64":  {"/6/Legend of Zelda, The - Majora's Mask (Europe).z64", "/6/Legend of Zelda, The - Majora's Mask (USA).z64"},
		"snes": {"/s/Mario Paint (USA).sfc", "/s/Super Mario World (USA).sfc", "/s/Super Mario World (Europe).sfc", "/s/Super Mario World (Japan).sfc", "/s/Super Mario World (USA) (Rev 1).sfc"},
	}
	r := Find(lists, "mario", 50)
	pos := map[string]int{}
	for i, x := range r {
		pos[x.Name] = i
	}
	if pos["Super Mario World (USA)"] > pos["Mario Paint (USA)"] || pos["Airfight (19xx)(Mario Walther)(de)"] < pos["Mario Paint (USA)"] || pos["Dr. Fred (Dr. Mario Hack)"] < pos["Airfight (19xx)(Mario Walther)(de)"] {
		t.Fatalf("%v", names(r))
	}
	r = Find(lists, "zelda", 50)
	if r[0].Name != "Legend of Zelda, The (USA)" {
		t.Fatalf("%v", names(r))
	}
	for _, x := range r {
		if strings.Contains(x.Name, "Majora") && x.Name != "Legend of Zelda, The - Majora's Mask (USA)" {
			t.Fatalf("Europe chosen over USA: %v", names(r))
		}
	}
	if r[len(r)-1].Name != "Blink 4 (Zelda Hack)" {
		t.Fatalf("hack not last: %v", names(r))
	}
}
