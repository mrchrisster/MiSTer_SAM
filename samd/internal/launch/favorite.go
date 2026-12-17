package launch

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/cores"
)

// ErrFavorite says a game is already in Favorites.
var ErrFavorite = errors.New("already in Favorites")

// Favorite adds the game on screen to the Favorites folder dir (the
// Favorites script's /media/fat/_@Favorites, which Favorites mode plays),
// as that script keeps them: a game as an .mgl named after it, an arcade
// game as a link to its MRA (a copy where the card takes no links). Asked
// 2026-12-17: a button that favorites the game while SAM keeps going. It
// returns the file written. An Amiga game picked by its title (MegaAGS /
// AmigaVision) has no file to keep and is refused.
func (l *Launcher) Favorite(dir string, g Game) (string, error) {
	c, ok := cores.Get(g.Core)
	if !ok {
		return "", errors.New("unknown core " + g.Core)
	}
	name := favName(g.Name)
	if name == "" {
		return "", errors.New("no name to save it under")
	}
	abs := func(p string) string { return l.Root + p }
	isMRA := strings.HasSuffix(strings.ToLower(g.Path), ".mra")
	var mgl []byte
	switch {
	case c.Kind() == cores.KindMRA || isMRA:
		return l.favLink(dir, name+".mra", g.Path)
	case c.Kind() == cores.KindROM:
		mgl = []byte(c.MGL(g.Path))
	case c.Kind() == cores.KindOwnMGL:
		if inDir(g.Path, dir) {
			return g.Path, ErrFavorite
		}
		b, err := os.ReadFile(abs(g.Path))
		if err != nil {
			return "", err
		}
		mgl = b
	case c.Kind() == cores.KindAmigaCD32 && g.cd32MGL != "":
		b, err := os.ReadFile(abs(g.cd32MGL))
		if err != nil {
			return "", err
		}
		mgl = b
	default:
		return "", errors.New(g.Pretty + " games can't be kept in Favorites")
	}
	p := dir + "/" + name + ".mgl"
	if exists(abs(p)) {
		return p, ErrFavorite
	}
	return p, writeFile(abs(p), mgl)
}

// favLink links dir/file to target, or copies it where links fail.
func (l *Launcher) favLink(dir, file, target string) (string, error) {
	p := dir + "/" + file
	if _, err := os.Lstat(l.Root + p); err == nil {
		return p, ErrFavorite
	}
	if err := os.MkdirAll(l.Root+dir, 0o755); err != nil {
		return "", err
	}
	if os.Symlink(target, l.Root+p) == nil {
		return p, nil
	}
	b, err := os.ReadFile(l.Root + target)
	if err != nil {
		return "", err
	}
	return p, writeFile(l.Root+p, b)
}

// favName makes a game's name a file name: no slashes or characters
// exFAT refuses.
func favName(n string) string {
	n = strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '-'
		}
		if r < 0x20 {
			return -1
		}
		return r
	}, n)
	return strings.TrimSpace(n)
}

func inDir(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && !strings.HasPrefix(rel, "..")
}
