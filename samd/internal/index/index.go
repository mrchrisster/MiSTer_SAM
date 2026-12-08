// Package index builds SAM's game lists. It replaces the samindex binary
// main ships (a 2024 build of mrext) and the Python scanner on the test
// branch. Systems, folders and extensions come from the Zaparoo MiSTer
// catalog (the same pinned data SAM uses for MGL slots); sam_compat.json
// maps SAM's short core names onto it and narrows each core to real ROM
// extensions.
package index

import (
	"archive/zip"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/ZaparooProject/zaparoo-core/mister/catalog"
)

//go:embed sam_compat.json
var compatJSON []byte

type compat struct {
	Aliases      map[string]*string  `json:"aliases"`
	Extensions   map[string][]string `json:"extensions"`
	LaunchGroups map[string]string   `json:"launch_groups"`
	StorageRoots []string            `json:"storage_roots"`
}

var sam = func() compat {
	var c compat
	if err := json.Unmarshal(compatJSON, &c); err != nil {
		panic(err)
	}
	return c
}()

// System is one list samindex can build.
type System struct {
	SamID      string   // short name used in file names, such as "nes"
	Folders    []string // folder names under each storage root
	Extensions []string // lowercase, with the dot
}

// ListName is the file the list is written to, as main expects.
func (s System) ListName() string { return s.SamID + "_gamelist.txt" }

// Lookup resolves a SAM core name ("nes", "sms") or a catalog ID ("NES").
func Lookup(id string) (System, error) {
	lower := strings.ToLower(id)
	samID := lower
	catID := id
	if alias, ok := sam.Aliases[lower]; ok {
		if alias == nil {
			return System{}, fmt.Errorf("%s has no game folder to index", id)
		}
		catID = *alias
	} else if s, ok := samIDFor(id); ok {
		samID = s
	}
	var core *catalog.Core
	var err error
	if g, ok := sam.LaunchGroups[samID]; ok {
		var c catalog.Core
		c, err = catalog.GetGroup(g)
		core = &c
	} else {
		core, err = catalog.Lookup(catID)
	}
	if err != nil {
		return System{}, err
	}
	exts := sam.Extensions[samID]
	if exts == nil {
		exts = core.Extensions
	}
	var clean []string
	for _, e := range exts {
		if e = strings.ToLower(e); e != ".mgl" || samID == "ao486" || samID == "x68k" || samID == "mgls" {
			clean = append(clean, e)
		}
	}
	return System{SamID: samID, Folders: core.Folders, Extensions: clean}, nil
}

// samIDFor finds the SAM name for a catalog ID.
func samIDFor(catID string) (string, bool) {
	for s, c := range sam.Aliases {
		if c != nil && strings.EqualFold(*c, catID) && s != "stv" {
			return s, true
		}
	}
	return "", false
}

// All lists every catalog system, named the SAM way where SAM has a name.
func All() []System {
	var out []System
	for _, c := range catalog.All() {
		s, err := Lookup(c.ID)
		if err == nil {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SamID < out[j].SamID })
	return out
}

// Scanner finds folders and files. Root is prepended to every path for tests.
type Scanner struct {
	Root  string
	Roots []string // storage roots in priority order; default sam_compat.json's
}

func (sc Scanner) roots() []string {
	if sc.Roots != nil {
		return sc.Roots
	}
	return sam.StorageRoots
}

// findFolder returns path if it exists, otherwise a folder that differs
// only in the case of its last component, as mrext does.
func findFolder(path string) (string, bool) {
	if st, err := os.Stat(path); err == nil {
		return path, st.IsDir()
	}
	parent, name := filepath.Split(strings.TrimRight(path, "/"))
	entries, err := os.ReadDir(parent)
	if err != nil {
		return "", false
	}
	for _, e := range entries {
		if len(e.Name()) == len(name) && strings.EqualFold(e.Name(), name) {
			p := filepath.Join(parent, e.Name())
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				return p, true
			}
		}
	}
	return "", false
}

// Folders returns the system's folders on every storage root, in priority
// order. With active, only the first one.
func (sc Scanner) Folders(s System, active bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, root := range sc.roots() {
		r, ok := findFolder(sc.Root + root)
		if !ok {
			continue
		}
		for _, f := range s.Folders {
			p, ok := findFolder(filepath.Join(r, f))
			if !ok || seen[p] {
				continue
			}
			seen[p] = true
			out = append(out, strings.TrimPrefix(p, sc.Root))
			if active {
				return out
			}
		}
	}
	return out
}

// bootROM matches the BIOS files some cores keep next to their games,
// such as Intellivision's boot0.rom and Vectrex's boot2.rom.
var bootROM = regexp.MustCompile(`(?i)^boot[0-9]*\.rom$`)

func (s System) match(path string) bool {
	base := filepath.Base(path)
	if strings.HasPrefix(base, ".") || bootROM.MatchString(base) {
		return false
	}
	lower := strings.ToLower(path)
	for _, e := range s.Extensions {
		if strings.HasSuffix(lower, e) {
			return true
		}
	}
	return false
}

// Files lists the games in one folder: files with a matching extension and
// matching members of zip files, as "/path/Games.zip/inner/Game.nes".
// Symlinked folders are followed once; broken links are skipped.
func (sc Scanner) Files(s System, folder string) ([]string, error) {
	var out []string
	visited := map[string]bool{}
	var walk func(real, display string) error
	walk = func(real, display string) error {
		return filepath.WalkDir(real, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if path == real {
					return err
				}
				return nil // unreadable entry: skip it, keep the rest
			}
			rel, _ := filepath.Rel(real, path)
			shown := filepath.Join(display, rel)
			if d.IsDir() {
				if path != real && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				key, _ := filepath.EvalSymlinks(path)
				if visited[key] {
					return filepath.SkipDir
				}
				visited[key] = true
				return nil
			}
			if d.Type()&fs.ModeSymlink != 0 {
				target, err := filepath.EvalSymlinks(path)
				if err != nil {
					return nil
				}
				st, err := os.Stat(target)
				if err != nil {
					return nil
				}
				if st.IsDir() {
					return walk(target, shown)
				}
			}
			if strings.HasSuffix(strings.ToLower(path), ".zip") {
				for _, m := range zipMembers(path) {
					if s.match(m) {
						out = append(out, strings.TrimPrefix(filepath.Join(shown, m), sc.Root))
					}
				}
				return nil
			}
			if s.match(path) {
				out = append(out, strings.TrimPrefix(shown, sc.Root))
			}
			return nil
		})
	}
	if err := walk(sc.Root+folder, sc.Root+folder); err != nil {
		return nil, err
	}
	return out, nil
}

// zipMembers reads only the zip's central directory. A damaged zip is
// skipped, as before.
func zipMembers(path string) []string {
	r, err := zip.OpenReader(path)
	if err != nil {
		return nil
	}
	defer r.Close()
	var out []string
	for _, f := range r.File {
		if !strings.HasSuffix(f.Name, "/") {
			out = append(out, f.Name)
		}
	}
	return out
}

// UniqueNames keeps the first file of each base name (-nodupes).
func UniqueNames(files []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range files {
		b := filepath.Base(f)
		if !seen[b] {
			seen[b] = true
			out = append(out, f)
		}
	}
	return out
}

// WriteList writes files to dir/name through a temporary file in the same
// folder, so a full disk can never leave a cut-off list behind.
func WriteList(dir, name string, files []string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+name+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	var b strings.Builder
	for _, f := range files {
		b.WriteString(f)
		b.WriteByte('\n')
	}
	_, err = tmp.WriteString(b.String())
	err = errors.Join(err, tmp.Sync(), tmp.Close())
	if err != nil {
		return fmt.Errorf("writing %s: %w", name, err)
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, name))
}
