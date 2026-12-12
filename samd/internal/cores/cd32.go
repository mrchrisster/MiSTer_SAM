package cores

import (
	"os"
	"path"
	"strings"
)

// Amiga CD32 comes in two AmigaVision layouts.
//
// The current one (the AmigaVision CD32 package, 2026.05.20 and later) has
// one launcher per game in CD32GamesDir: <Name (Year)>.mgl starts Minimig
// with its own setname (CD32-<Name (Year)>, cut short for long titles), and
// config/<setname>.cfg names the ROM, the hard disk files and the disc,
// games/AmigaCD32/<Name (Year)>.chd. A launcher and its disc pair by file
// name; the game boots with no input.
//
// The legacy one has a single CD32LegacyMGL, with the disc patched into
// config/AmigaCD32.cfg and the Amiga's Boot button pressed (main's way).
// The package's readme says that MGL "will not do anything useful" with the
// current layout, so the current one wins when both are installed.
const (
	CD32GamesDir  = "/media/fat/_Console/_Amiga CD32 Games"
	CD32LegacyMGL = "/media/fat/_Console/Amiga CD32.mgl"
)

// CD32Layout says which CD32 setup a MiSTer has.
type CD32Layout int

const (
	CD32None    CD32Layout = iota // neither: amigacd32 can't play here
	CD32Legacy                    // _Console/Amiga CD32.mgl
	CD32Current                   // _Console/_Amiga CD32 Games/*.mgl
)

func (l CD32Layout) String() string {
	return [...]string{"none", "legacy", "per-game launchers"}[l]
}

// DetectCD32 looks at root (a path prefix for tests; "" on a MiSTer): the
// launcher folder with at least one MGL in it, else the legacy MGL.
func DetectCD32(root string) CD32Layout {
	if len(CD32Launchers(root)) > 0 {
		return CD32Current
	}
	if st, err := os.Stat(root + CD32LegacyMGL); err == nil && !st.IsDir() {
		return CD32Legacy
	}
	return CD32None
}

// CD32Launchers maps a lower-case game name (the MGL's stem) to its
// launcher's path, for every MGL in CD32GamesDir.
func CD32Launchers(root string) map[string]string {
	ents, err := os.ReadDir(root + CD32GamesDir)
	if err != nil {
		return nil
	}
	out := map[string]string{}
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || strings.HasPrefix(n, ".") || !strings.EqualFold(path.Ext(n), ".mgl") {
			continue
		}
		out[strings.ToLower(strings.TrimSuffix(n, path.Ext(n)))] = path.Join(CD32GamesDir, n)
	}
	return out
}

// CD32Key is the name a disc pairs with its launcher by: the file name
// without its extension, any case.
func CD32Key(disc string) string {
	b := path.Base(disc)
	return strings.ToLower(strings.TrimSuffix(b, path.Ext(b)))
}
