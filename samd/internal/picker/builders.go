package picker

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/cores"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/index"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/lists"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/neogeo"
)

// Builder makes the full game list of a core, as main's ensure_list does
// through build_gamelist, build_mra_list, build_mgl_list and
// build_amiga_list.
type Builder struct {
	Root        string // prefix for tests
	Scanner     index.Scanner
	MGLDirs     []string // mgls_dirs from the ini
	AmigaSelect string   // amigaselect: all, games or demos
	NeoGeoSets  bool     // neogeoromsets: list NeoGeo romset zips and folders
	Log         func(format string, a ...any)
}

// ErrNotInstalled means a core's launcher setup is missing on this MiSTer
// (amigacd32 with neither AmigaVision CD32 layout): the core leaves the
// session with this as its one log line.
var ErrNotInstalled = errors.New("not installed")

// Build returns the games for a core. An empty result is not an error. If
// part of the storage could not be read, the games found come back with an
// error matching index.ErrIncomplete.
func (b Builder) Build(core string) ([]string, error) {
	c, ok := cores.Get(core)
	if !ok {
		return nil, os.ErrNotExist
	}
	switch c.Kind() {
	case cores.KindMRA:
		out, err := b.find(mraDir(core), ".mra", true)
		switch core {
		case "arcade":
			out = b.withoutLaserdisc(out)
		case "laserdisc":
			out = b.laserdisc(out)
		}
		return out, err
	case cores.KindOwnMGL:
		var out []string
		var errs []error
		for _, d := range b.mglDirs(core) {
			f, err := b.find(d, ".mgl", false)
			if core == "mgls" {
				// Favorites keeps an arcade favourite as a link to its MRA
				// (/media/fat/_@Favorites/Pac-Man.mra -> _Arcade/...): play
				// those too, but only from the folders the user listed.
				f, err = b.findMGLsAndMRAs(d)
			}
			out = append(out, f...)
			errs = append(errs, err)
		}
		return out, errors.Join(errs...)
	case cores.KindAmiga:
		return b.amiga(), nil
	}
	s, err := index.Lookup(core)
	if err != nil {
		return nil, err
	}
	var out []string
	var errs []error
	for _, folder := range b.Scanner.Folders(s, false) {
		f, err := b.Scanner.Files(s, folder)
		out = append(out, f...)
		errs = append(errs, err)
		if core == "neogeo" && b.NeoGeoSets {
			f, err := b.neoSets(folder)
			out = append(out, f...)
			errs = append(errs, err)
		}
	}
	// main sorts and de-duplicates every generic list (sort -u).
	sort.Strings(out)
	out = uniq(out)
	if c.Disc() {
		out = noZips(out)
	}
	if core == "amigacd32" {
		return b.cd32(out, errors.Join(errs...))
	}
	return out, errors.Join(errs...)
}

// Quick lists the MRAs at the top of _Arcade, without the subfolders
// (_alternatives, _Organized, ...), whose walk takes over a minute: the
// first game of a first launch (Picker's Config.Quick). Other cores: nil.
func (b Builder) Quick(core string) []string {
	if core != "arcade" {
		return nil
	}
	dir := mraDir(core)
	entries, err := b.Scanner.List(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || !e.Type().IsRegular() || !strings.HasSuffix(strings.ToLower(name), ".mra") {
			continue
		}
		out = append(out, path.Join(dir, name))
	}
	return b.withoutLaserdisc(out)
}

func mraDir(core string) string {
	switch core {
	case "stv":
		return "/media/fat/_Arcade/_ST-V"
	case "laserdisc":
		return cores.LaserdiscDir
	}
	return "/media/fat/_Arcade"
}

// withoutLaserdisc leaves the LaserdiscGames core's MRAs out of the arcade
// list: the setup script's launchers are the laserdisc core's games, and
// the official MRAs load no disc (the board runs with nothing to show).
// Only MRAs named after a laserdisc game are read.
func (b Builder) withoutLaserdisc(in []string) []string {
	out := in[:0:0]
	for _, p := range in {
		if cores.InLaserdiscDir(p) {
			continue
		}
		if cores.MaybeLaserdisc(p) {
			if data, err := os.ReadFile(b.Root + p); err == nil && cores.IsLaserdiscMRA(data) {
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

// laserdisc keeps the launchers that can play: a LaserdiscGames MRA that
// loads a disc which is on this MiSTer. A launcher whose disc is gone (the
// game's .tar deleted, its USB drive unplugged) is logged and left out.
func (b Builder) laserdisc(in []string) []string {
	var out []string
	for _, p := range in {
		data, err := os.ReadFile(b.Root + p)
		if err != nil || !cores.IsLaserdiscMRA(data) {
			continue
		}
		root, file, ok := cores.LaserdiscDisc(data)
		if !ok {
			b.logf("laserdisc: %s loads no disc, left out (run laserdisc_setup again)", path.Base(p))
			continue
		}
		found := false
		for _, d := range cores.LaserdiscDiscPaths(root, file) {
			if st, err := os.Stat(b.Root + d); err == nil && !st.IsDir() {
				found = true
				break
			}
		}
		if !found {
			b.logf("laserdisc: %s: disc %s not found, left out", path.Base(p), file)
			continue
		}
		out = append(out, p)
	}
	return out
}

func (b Builder) logf(format string, a ...any) {
	if b.Log != nil {
		b.Log(format, a...)
	}
}

func (b Builder) mglDirs(core string) []string {
	switch core {
	case "ao486":
		return []string{"/media/fat/_DOS Games", "/media/fat/_Computer/_DOS Games", "/media/fat/games/ao486/_DOS", "/media/usb0/games/ao486/_DOS"}
	case "x68k":
		return []string{"/media/fat/_X68000 Games", "/media/fat/_Computer/_X68000 Games"}
	}
	return b.MGLDirs
}

// Sources describes where a core's list comes from: the folders that exist
// right now. A stored list made when a USB drive or network share was not
// mounted yet has a different description, so it is rebuilt instead of
// missing those games for good.
func (b Builder) Sources(core string) string {
	c, ok := cores.Get(core)
	if !ok {
		return ""
	}
	var dirs []string
	switch c.Kind() {
	case cores.KindMRA:
		dirs = []string{mraDir(core)}
	case cores.KindOwnMGL:
		dirs = b.mglDirs(core)
	case cores.KindAmiga:
		dirs = []string{b.AmigaPath()}
	default:
		s, err := index.Lookup(core)
		if err != nil {
			return ""
		}
		dirs = b.Scanner.Folders(s, false)
	}
	var have []string
	for _, d := range dirs {
		if st, err := os.Stat(b.Root + d); d != "" && err == nil && st.IsDir() {
			have = append(have, d)
		}
	}
	text := index.SourcesText(have)
	if core == "neogeo" && b.NeoGeoSets {
		// a different text, so turning neogeoromsets on or off rebuilds
		// the stored list (a line that is no folder is never stamped)
		text += "neogeoromsets\n"
	}
	if c.Kind() == cores.KindAmigaCD32 {
		// the layout too, so a list made for the other layout is scanned
		// again; the launcher folder is stamped like a game folder, so a
		// launcher added or removed rescans as well
		switch cores.DetectCD32(b.Root) {
		case cores.CD32Current:
			text += cores.CD32GamesDir + "\n"
		case cores.CD32Legacy:
			text += "cd32 legacy\n"
		}
	}
	return text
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
// -iname. skipDot leaves out hidden folders and files. Folder reads are
// retried; one that keeps failing is reported, not silently skipped.
func (b Builder) find(dir, ext string, skipDot bool) ([]string, error) {
	var out, problems []string
	var walk func(d string) error
	walk = func(d string) error {
		entries, err := b.Scanner.List(d)
		if err != nil {
			return err
		}
		for _, e := range entries {
			name := e.Name()
			if skipDot && strings.HasPrefix(name, ".") {
				continue
			}
			if e.Type()&fs.ModeSymlink != 0 {
				// main's find -type f skips links. update_all's _Arcade/
				// _Organized is all links to the same MRAs: following them
				// listed Mario Bros. 11 times and weighted the shuffle.
				continue
			}
			p := path.Join(d, name)
			if e.IsDir() && strings.EqualFold(name, "_Organized") {
				continue // the same MRAs again, sorted by genre, year...
			}
			if e.IsDir() {
				if err := walk(p); err != nil {
					problems = append(problems, p)
				}
				continue
			}
			if strings.HasSuffix(strings.ToLower(name), ext) {
				out = append(out, p)
			}
		}
		return nil
	}
	if err := walk(dir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, &index.IncompleteError{Paths: []string{dir}}
	}
	if len(problems) > 0 {
		return out, &index.IncompleteError{Paths: problems}
	}
	return out, nil
}

// findMGLsAndMRAs is find(dir, ".mgl") for mgls_dirs, plus the .mra files in
// them, links included. A link counts only when it ends in .mra and leads to
// a file: Favorites' "cores" link to _Arcade/cores and its core shortcuts
// (links to .rbf files) are not games. The link's own path is kept: Main
// loads it from there and finds the arcade core through the folder's
// "cores" link, as from its own menu.
func (b Builder) findMGLsAndMRAs(dir string) ([]string, error) {
	var out, problems []string
	var walk func(d string) error
	walk = func(d string) error {
		entries, err := b.Scanner.List(d)
		if err != nil {
			return err
		}
		for _, e := range entries {
			name := e.Name()
			p := path.Join(d, name)
			lower := strings.ToLower(name)
			if e.Type()&fs.ModeSymlink != 0 {
				if strings.HasSuffix(lower, ".mra") {
					if st, err := os.Stat(b.Root + p); err == nil && st.Mode().IsRegular() {
						out = append(out, p)
					}
				}
				continue // folders behind links are not walked, as find
			}
			if e.IsDir() {
				if strings.EqualFold(name, "_Organized") {
					continue
				}
				if err := walk(p); err != nil {
					problems = append(problems, p)
				}
				continue
			}
			if strings.HasSuffix(lower, ".mgl") || strings.HasSuffix(lower, ".mra") {
				out = append(out, p)
			}
		}
		return nil
	}
	if err := walk(dir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, &index.IncompleteError{Paths: []string{dir}}
	}
	if len(problems) > 0 {
		return out, &index.IncompleteError{Paths: problems}
	}
	return out, nil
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

// neoSets lists the NeoGeo romsets under a games folder, as Main's file
// browser shows them: a zip or folder whose name is a game in the
// romsets.xml beside it. A folder with no romsets.xml uses its parent's
// (Main would use the home folder's, games/NEOGEO, the same file on most
// setups), so sets kept in subfolders are found. Only the NeoGeo system
// does this: elsewhere a zip is a container of games, and here a zip that
// is not a game romset (the BIOS, a zip of .neo files) is left out.
func (b Builder) neoSets(folder string) ([]string, error) {
	var out, problems []string
	var walk func(d string, inherited neogeo.Sets) error
	walk = func(d string, inherited neogeo.Sets) error {
		entries, err := b.Scanner.List(d)
		if err != nil {
			return err
		}
		sets := neogeo.Parse(b.Root + path.Join(d, "romsets.xml"))
		if sets == nil {
			sets = inherited
		}
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			p := path.Join(d, name)
			isDir := e.IsDir()
			if e.Type()&fs.ModeSymlink != 0 {
				st, err := os.Stat(b.Root + p)
				if err != nil {
					continue
				}
				isDir = st.IsDir()
			}
			isZip := !isDir && strings.HasSuffix(strings.ToLower(name), ".zip")
			if !isDir && !isZip {
				continue
			}
			if _, ok := sets.Lookup(neogeo.SetName(name)); ok {
				out = append(out, p)
				continue // a romset folder holds ROM files, not games
			}
			if isDir {
				if err := walk(p, sets); err != nil {
					problems = append(problems, p)
				}
			}
		}
		return nil
	}
	if err := walk(folder, neogeo.Parse(b.Root+neogeo.HomeXML)); err != nil {
		return nil, err
	}
	if len(problems) > 0 {
		return out, &index.IncompleteError{Paths: problems}
	}
	return out, nil
}

// cd32 keeps the discs this MiSTer's CD32 layout can play. With per-game
// launchers, a disc plays only through its own launcher: discs without one
// are left out (and named once per scan), and so are launchers whose disc
// is missing, by not being in the list at all. The legacy layout plays any
// disc. With neither, the core is not installed.
func (b Builder) cd32(discs []string, err error) ([]string, error) {
	switch cores.DetectCD32(b.Root) {
	case cores.CD32Legacy:
		return discs, err
	case cores.CD32None:
		return nil, fmt.Errorf("AmigaVision CD32 %w (neither %s nor %s)", ErrNotInstalled, cores.CD32GamesDir, cores.CD32LegacyMGL)
	}
	launchers := cores.CD32Launchers(b.Root)
	var out, orphans []string
	paired := map[string]bool{}
	for _, d := range discs {
		if _, ok := launchers[cores.CD32Key(d)]; ok {
			out = append(out, d)
			paired[cores.CD32Key(d)] = true
		} else {
			orphans = append(orphans, path.Base(d))
		}
	}
	if len(orphans) > 0 && b.Log != nil {
		b.Log("amigacd32: %d discs have no launcher in %s and are skipped: %s", len(orphans), cores.CD32GamesDir, strings.Join(orphans, ", "))
	}
	if b.Log != nil {
		b.Log("amigacd32: %d of %d launchers have their disc", len(paired), len(launchers))
	}
	return out, err
}
