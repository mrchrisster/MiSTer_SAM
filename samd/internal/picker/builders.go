package picker

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/cores"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/index"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/lists"
)

// Builder makes the full game list of a core, as main's ensure_list does
// through build_gamelist, build_mra_list, build_mgl_list and
// build_amiga_list.
type Builder struct {
	Root        string // prefix for tests
	Scanner     index.Scanner
	MGLDirs     []string // mgls_dirs from the ini
	AmigaSelect string   // amigaselect: all, games or demos
}

// Build returns the games for a core. An empty result is not an error.
func (b Builder) Build(core string) ([]string, error) {
	c, ok := cores.Get(core)
	if !ok {
		return nil, os.ErrNotExist
	}
	switch c.Kind() {
	case cores.KindMRA:
		dir := "/media/fat/_Arcade"
		if core == "stv" {
			dir = "/media/fat/_Arcade/_ST-V"
		}
		return b.find(dir, ".mra", true), nil
	case cores.KindOwnMGL:
		var dirs []string
		switch core {
		case "ao486":
			dirs = []string{"/media/fat/_DOS Games", "/media/fat/_Computer/_DOS Games", "/media/fat/games/ao486/_DOS", "/media/usb0/games/ao486/_DOS"}
		case "x68k":
			dirs = []string{"/media/fat/_X68000 Games", "/media/fat/_Computer/_X68000 Games"}
		default:
			dirs = b.MGLDirs
		}
		var out []string
		for _, d := range dirs {
			out = append(out, b.find(d, ".mgl", false)...)
		}
		return out, nil
	case cores.KindAmiga:
		return b.amiga(), nil
	}
	s, err := index.Lookup(core)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, folder := range b.Scanner.Folders(s, false) {
		f, err := b.Scanner.Files(s, folder)
		if err != nil {
			continue
		}
		out = append(out, f...)
	}
	// main sorts and de-duplicates every generic list (sort -u).
	sort.Strings(out)
	out = uniq(out)
	if c.Disc() {
		out = noZips(out)
	}
	return out, nil
}

func uniq(in []string) []string {
	var out []string
	for i, s := range in {
		if i == 0 || s != in[i-1] {
			out = append(out, s)
		}
	}
	return out
}

func noZips(in []string) []string {
	var out []string
	for _, s := range in {
		if !strings.Contains(strings.ToLower(s), ".zip") {
			out = append(out, s)
		}
	}
	return out
}

// find lists files with ext under dir, case-insensitively, like main's find
// -iname. skipDot leaves out hidden folders and files.
func (b Builder) find(dir, ext string, skipDot bool) []string {
	var out []string
	root := b.Root + dir
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if skipDot && p != root && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() && strings.HasSuffix(strings.ToLower(d.Name()), ext) {
			out = append(out, strings.TrimPrefix(p, b.Root))
		}
		return nil
	})
	return out
}

// AmigaPath is where MegaAGS or AmigaVision lives (samindex -s amiga -d).
func (b Builder) AmigaPath() string {
	s, err := index.Lookup("amiga")
	if err != nil {
		return ""
	}
	if f := b.Scanner.Folders(s, true); len(f) > 0 {
		return f[0]
	}
	return ""
}

// amiga reads MegaAGS's listings: demos prefixed "Demo: ", then games.
func (b Builder) amiga() []string {
	dir := b.AmigaPath()
	if dir == "" {
		return nil
	}
	games := lists.ReadLines(b.Root + dir + "/listings/games.txt")
	if games == nil {
		return nil
	}
	sel := strings.ToLower(b.AmigaSelect)
	if sel == "" {
		sel = "all"
	}
	var out []string
	if sel == "demos" || sel == "all" {
		for _, d := range lists.ReadLines(b.Root + dir + "/listings/demos.txt") {
			out = append(out, "Demo: "+d)
		}
	}
	if sel == "games" || sel == "all" {
		out = append(out, games...)
	}
	return out
}
