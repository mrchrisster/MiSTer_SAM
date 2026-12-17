package launch

import (
	"errors"
	"os"
	"testing"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/cores"
)

func TestFavorite(t *testing.T) {
	l, _, _ := newLauncher(t)
	dir := "/media/fat/_@Favorites"
	rom := "/media/fat/games/NES/Super & Co.nes"
	put(t, l.Root, rom, "rom")
	g, err := l.Prepare("nes", rom)
	if err != nil {
		t.Fatal(err)
	}
	p, err := l.Favorite(dir, g)
	if err != nil || p != dir+"/Super & Co.mgl" {
		t.Fatal(p, err)
	}
	nes, _ := cores.Get("nes")
	if read(t, l.Root+p) != nes.MGL(rom) {
		t.Fatal("the favorite's MGL differs from the one SAM loads")
	}
	if _, err := l.Favorite(dir, g); !errors.Is(err, ErrFavorite) {
		t.Fatal("a second press:", err)
	}
	// A game played from Favorites is one already.
	g2, err := l.Prepare("mgls", p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Favorite(dir, g2); !errors.Is(err, ErrFavorite) {
		t.Fatal("a game from Favorites:", err)
	}
	// An arcade game: a link to its MRA.
	mra := "/media/fat/_Arcade/Pac-Man.mra"
	put(t, l.Root, mra, "<misterromdescription><setname>pacman</setname></misterromdescription>")
	a, err := l.Prepare("arcade", mra)
	if err != nil {
		t.Fatal(err)
	}
	p, err = l.Favorite(dir, a)
	if err != nil || p != dir+"/Pac-Man.mra" {
		t.Fatal(p, err)
	}
	if target, err := os.Readlink(l.Root + p); err != nil || target != mra {
		t.Fatal("arcade favorite:", target, err)
	}
	if favName(`A/B: "C"?`) != "A-B- -C--" {
		t.Error(favName(`A/B: "C"?`))
	}
}
