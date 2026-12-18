package lists

import (
	"path/filepath"
	"strings"
	"testing"
)

// MW, 2026-12-18: kids mode left one Neo Geo game, zupapa.zip, the only
// romset whose short name is its title.
func TestKidsNeoGeoRomsetsByTitle(t *testing.T) {
	rated := ReadLines(filepath.Join("..", "..", "..", ".MiSTer_SAM", "SAM_Rated", "neogeo_rated.txt"))
	if len(rated) == 0 {
		t.Skip("no neogeo_rated.txt")
	}
	titles := map[string]string{
		"2020bb": "2020 Super Baseball", "2020bba": "2020 Super Baseball (set 2)", "bjourney": "Blue's Journey",
		"kabukikl": "Far East of Eden: Kabuki Klash", "neobombe": "Neo Bomberman", "neomrdo": "Neo Mr. Do!",
		"panicbom": "Panic Bomber", "pnyaa": "Pochi and Nyaa", "popbounc": "Pop 'n Bounce",
		"spinmast": "Spinmaster", "tophuntr": "Top Hunter: Roddy & Cathy", "turfmast": "Neo Turf Masters",
		"wjammers": "Windjammers", "zupapa": "Zupapa!", "s1945p": "Strikers 1945 Plus",
		"mslug": "Metal Slug - Super Vehicle-001", "kof98": "The King of Fighters '98",
	}
	var games []string
	for set := range titles {
		games = append(games, "/media/fat/games/NeoGeo/"+set+".zip")
	}
	alt := func(g string) string { return titles[strings.TrimSuffix(filepath.Base(g), ".zip")] }
	without := Apply(games, Filters{Rating: "kids", Rated: rated}).Games
	with := Apply(games, Filters{Rating: "kids", Rated: rated, AltTitle: alt}).Games
	if len(without) > 2 {
		t.Fatalf("the test can't fail: %d without titles", len(without))
	}
	got := map[string]bool{}
	for _, g := range with {
		got[strings.TrimSuffix(filepath.Base(g), ".zip")] = true
	}
	for _, want := range []string{"bjourney", "kabukikl", "neobombe", "neomrdo", "panicbom", "pnyaa", "popbounc", "spinmast", "tophuntr", "turfmast", "wjammers", "zupapa", "s1945p"} {
		if !got[want] {
			t.Errorf("%s (%s) left out", want, titles[want])
		}
	}
	if got["mslug"] || got["kof98"] {
		t.Errorf("unrated games kept: %v", got)
	}
	if got["2020bb"] == got["2020bba"] {
		t.Errorf("2020 Super Baseball: one copy, got %v", got)
	}
	t.Logf("kids Neo Geo: %d without titles, %d with", len(without), len(with))
}
