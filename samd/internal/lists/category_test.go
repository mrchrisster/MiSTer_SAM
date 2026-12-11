package lists

import (
	"reflect"
	"testing"
)

func TestCategoryMatch(t *testing.T) {
	cases := []struct {
		cat  string
		game string
		want bool
	}{
		{"Hack", "/media/fat/games/NES/Zelda (Zelda Hack).nes", true},
		{"Hack", "/media/fat/games/NES/Hacks/Zelda (USA).nes", true},
		{"Hack", "/media/fat/games/NES/Pack.zip/4 Hacks/Zelda (USA).nes", true},
		{"Hack", "/media/fat/games/NES/Zelda (U) [h1C].nes", true},
		{"Hack", "/media/fat/games/NES/Zelda (U) [hI].nes", true},
		{"Hack", "/media/fat/games/NES/Zelda (U) [hack].nes", true},
		{"Hack", "/media/fat/games/NES/Hack Attack (USA).nes", false}, // a title word
		{"Hack", "/media/fat/games/NES/Shack (USA).nes", false},
		{"Hack", "/media/fat/games/NES/Zelda (U) [b1].nes", false},
		{"hack", "/media/fat/games/NES/Zelda (Hacked).nes", true}, // name ignores case
		{"Beta", "/media/fat/games/NES/Contra (USA) (Beta 2).nes", true},
		{"Beta", "/media/fat/games/NES/Alphabet (USA).nes", false},
		{"Prototype", "/media/fat/games/SNES/Star Fox 2 (Japan) (Proto).sfc", true},
		{"Prototype", "/media/fat/games/SNES/Prototypes/Star Fox 2.sfc", true},
		{"Demo", "/media/fat/games/Genesis/Sonic (USA) (Kiosk).md", true},
		{"Demo", "/media/fat/games/Genesis/Demolition Man (USA).md", false},
		{"Unlicensed", "/media/fat/games/NES/Bible Adventures (USA) (Unl).nes", true},
		{"Unlicensed", "/media/fat/games/NES/Unlicensed/Bible Adventures.nes", true},
		{"Bootleg", "/media/fat/_Arcade/Pac-Man (Hangly, bootleg).mra", true},
		{"Bootleg", "/media/fat/games/NES/Mario (U) [p1].nes", true},
		{"Homebrew", "/media/fat/games/NES/Homebrew/Micro Mages.nes", true},
		{"Homebrew", "/media/fat/games/NES/Micro Mages (World) (Aftermarket).nes", true},
		{"Translations", "/media/fat/games/SNES/Mother 2 (J) [T+Eng1.1].sfc", true},
		{"Translations", "/media/fat/games/SNES/Translations/Mother 2.sfc", true},
		{"Translations", "/media/fat/games/SNES/Mother 2 (Japan).sfc", false},
		{"USA", "/media/fat/games/NES/Zelda (USA, Europe).nes", true},
		{"USA", "/media/fat/games/NES/Zelda (JU).nes", true},
		{"USA", "/media/fat/games/NES/Zelda (Japan).nes", false},
		{"Japan", "/media/fat/games/NES/Zelda (J).nes", true},
		{"Europe", "/media/fat/games/NES/Europe/Zelda.nes", true},
		{"Europe", "/media/fat/games/NES/Zelda (E) [!].nes", true},
		{"Europe", "/media/fat/games/NES/Zelda (USA).nes", false},
		{"Hack", "Hacked Amiga Title", false}, // Amiga titles: no tags, no folders
	}
	for _, c := range cases {
		cat, ok := CategoryByName(c.cat)
		if !ok {
			t.Fatalf("no category %q", c.cat)
		}
		if got := cat.Match(c.game); got != c.want {
			t.Errorf("%s %q = %v, want %v", c.cat, c.game, got, c.want)
		}
	}
}

func TestExcludeCategoriesInApply(t *testing.T) {
	games := []string{
		"/media/fat/games/NES/Hacks/Zelda (USA).nes",
		"/media/fat/games/NES/USA/Zelda (USA).nes",
		"/media/fat/games/NES/USA/Contra (USA) (Beta).nes",
		"/media/fat/games/NES/USA/Metroid (USA).nes",
	}
	r := Apply(games, Filters{ExcludeCats: []string{"Hack", "beta", "NoSuchCategory", ""}})
	want := []string{
		// The hack goes before the duplicates: the original stays.
		"/media/fat/games/NES/USA/Zelda (USA).nes",
		"/media/fat/games/NES/USA/Metroid (USA).nes",
	}
	if !reflect.DeepEqual(r.Games, want) {
		t.Fatalf("got %q, want %q", r.Games, want)
	}
	if got := ExcludeCategories(games, []string{"NoSuchCategory"}); len(got) != len(games) {
		t.Fatalf("an unknown name dropped games: %q", got)
	}
}
