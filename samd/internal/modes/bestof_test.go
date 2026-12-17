package modes

import (
	"os"
	"strings"
	"testing"
)

func TestBestOfExactTitles(t *testing.T) {
	games := []string{
		"/g/NES/Contra Force (USA).nes",
		"/g/NES/Contra (Japan).nes",
		"/g/NES/Contra (USA).nes",
		"/g/NES/Contra (USA) (Beta).nes",
		"/g/NES/Legend of Zelda, The (USA) (Rev 1).nes",
		"/g/NES/Legend of Zelda, The (USA).nes",
		"/g/NES/Super Mario Bros. 3 (Europe).nes",
		"/g/NES/Super Mario Bros. 3 (USA) [h].nes",
	}
	text := "# comment\nContra\r\nThe Legend of Zelda\n\nSuper Mario Bros. 3\nMissing Game\ncontra\n"
	got := BestOf(text, games)
	want := []string{
		"/g/NES/Contra (USA).nes",
		"/g/NES/Legend of Zelda, The (USA) (Rev 1).nes",
		"/g/NES/Super Mario Bros. 3 (Europe).nes",
		"/g/NES/Contra (Japan).nes", // a second "contra" line takes the next copy
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s", strings.Join(got, "\n"))
	}
	if n := BestOfCount(text); n != 5 {
		t.Fatal(n)
	}
}

func TestBestOfAlternativeNamesAndRomsets(t *testing.T) {
	games := []string{
		"/g/NeoGeo/garou.zip",
		"/g/NeoGeo/Metal Slug 3.neo",
		"/g/_Arcade/Street Fighter II' Champion Edition (World 920513).mra",
		"/g/MegaCD/Sonic CD (USA)/Sonic CD (USA).chd",
	}
	text := "Garou - Mark of the Wolves | garou\nMetal Slug 3 | mslug3\nStreet Fighter II': Champion Edition\nSonic the Hedgehog CD | Sonic CD\n"
	got := BestOf(text, games)
	if len(got) != 4 {
		t.Fatalf("%q", got)
	}
}

func TestTitleKey(t *testing.T) {
	for a, b := range map[string]string{
		"Legend of Zelda, The - A Link to the Past": "The Legend of Zelda: A Link to the Past",
		"Ghouls 'N Ghosts":                          "Ghouls'n Ghosts",
		"Pocky & Rocky":                             "Pocky and Rocky",
		"super_mario_world":                         "Super Mario World",
	} {
		if TitleKey(a) != TitleKey(b) {
			t.Errorf("%q %q: %q != %q", a, b, TitleKey(a), TitleKey(b))
		}
	}
	if TitleKey("Contra") == TitleKey("Contra Force") {
		t.Fatal("contra")
	}
}

// The shipped lists: every file index.txt names is there and has titles.
func TestShippedBestOfLists(t *testing.T) {
	dir := "../../../.MiSTer_SAM/SAM_Bestof/"
	idx, err := os.ReadFile(dir + "index.txt")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, f := range strings.Fields(string(idx)) {
		b, err := os.ReadFile(dir + f)
		if err != nil {
			t.Fatal(err)
		}
		if c := BestOfCount(string(b)); c < 10 || c > 100 {
			t.Errorf("%s: %d titles", f, c)
		}
		n++
	}
	if n < 30 {
		t.Fatalf("only %d lists", n)
	}
}

// The shipped seasonal lists: index.txt names every one, each has titles,
// is named <core>_<season>.txt (the pattern Update SAM fetches) and every
// season is there.
func TestShippedSeasonalLists(t *testing.T) {
	dir := "../../../.MiSTer_SAM/SAM_Seasonal/"
	idx, err := os.ReadFile(dir + "index.txt")
	if err != nil {
		t.Fatal(err)
	}
	seasons := map[string]int{}
	for _, f := range strings.Fields(string(idx)) {
		b, err := os.ReadFile(dir + f)
		if err != nil {
			t.Fatal(err)
		}
		if BestOfCount(string(b)) == 0 {
			t.Errorf("%s: no titles", f)
		}
		core, season, ok := strings.Cut(strings.TrimSuffix(f, ".txt"), "_")
		if !ok || core == "" || !isSeason(season) {
			t.Errorf("%s: not <core>_<season>.txt", f)
		}
		seasons[season]++
	}
	if seasons["halloween"] < 10 || seasons["christmas"] < 10 ||
		seasons["valentine"] < 5 || seasons["lunarnewyear"] < 5 || seasons["summer"] < 5 {
		t.Fatalf("lists: %v", seasons)
	}
}

func isSeason(s string) bool {
	switch s {
	case "halloween", "christmas", "valentine", "lunarnewyear", "summer":
		return true
	}
	return false
}

func TestSplitExtras(t *testing.T) {
	m, e := SplitExtras("# c\nHome Alone\n ~Ice Climber\n~ Snow Bros.\n")
	if BestOfCount(m) != 1 || e != "Ice Climber\nSnow Bros.\n" {
		t.Fatalf("%q %q", m, e)
	}
}
