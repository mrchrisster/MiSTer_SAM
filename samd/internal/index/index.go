// Package index builds SAM's game lists. It replaces the samindex binary
// main ships (a 2024 build of mrext) and the Python scanner on the test
// branch. Systems, folders and extensions come from the Zaparoo MiSTer
// catalog (the same pinned data SAM uses for MGL slots); sam_compat.json
// maps SAM's short core names onto it and narrows each core to real ROM
// extensions.
package index

import (
	"archive/zip"
	"bytes"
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
	"time"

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
//
// Every directory and zip read is retried before it is given up on, and a
// read that still fails makes the scan incomplete instead of silently
// leaving games out. The old samindex ignored these errors, so a slow or
// briefly failing card or USB drive produced a short list that looked
// complete; running it a second time "fixed" it.
type Scanner struct {
	Root  string
	Roots []string // storage roots in priority order; default sam_compat.json's

	// Test hooks; nil means the real filesystem.
	ReadDir func(path string) ([]fs.DirEntry, error)
	ListZip func(path string) ([]string, error)

	Retries int           // extra attempts per read; default 3
	Backoff time.Duration // first retry delay, doubling; default 200ms
}

// IncompleteError lists the folders and zips that could not be read.
// Files returns it together with every game it did find.
type IncompleteError struct{ Paths []string }

func (e *IncompleteError) Error() string {
	return fmt.Sprintf("could not read %d path(s), first %s", len(e.Paths), e.Paths[0])
}

// ErrIncomplete matches an *IncompleteError with errors.Is.
var ErrIncomplete = errors.New("scan incomplete")

func (e *IncompleteError) Is(target error) bool { return target == ErrIncomplete }

func (sc Scanner) retry(f func() error) error {
	tries, wait := sc.Retries, sc.Backoff
	if tries == 0 {
		tries = 3
	}
	if wait == 0 {
		wait = 200 * time.Millisecond
	}
	err := f()
	for i := 0; i < tries && err != nil && !permanent(err); i++ {
		time.Sleep(wait)
		wait *= 2
		err = f()
	}
	return err
}

// permanent errors won't go away by asking again.
func permanent(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, zip.ErrFormat) ||
		errors.Is(err, zip.ErrAlgorithm) || errors.Is(err, zip.ErrChecksum)
}

func (sc Scanner) readDir(p string) ([]fs.DirEntry, error) {
	var out []fs.DirEntry
	err := sc.retry(func() error {
		var err error
		if sc.ReadDir != nil {
			out, err = sc.ReadDir(p)
		} else {
			out, err = os.ReadDir(p)
		}
		return err
	})
	return out, err
}

// List reads a folder with the same retries the scan uses.
func (sc Scanner) List(dir string) ([]fs.DirEntry, error) { return sc.readDir(sc.Root + dir) }

func (sc Scanner) listZip(p string) ([]string, error) {
	var out []string
	err := sc.retry(func() error {
		var err error
		if sc.ListZip != nil {
			out, err = sc.ListZip(p)
		} else {
			out, err = zipMembers(p)
		}
		return err
	})
	return out, err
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
// matching members of zip files, as "/path/Games.zip/inner/Game.nes", in
// the same order as a depth-first walk of sorted names. Symlinked folders
// are followed once; broken links and damaged zips are skipped. If a folder
// or zip cannot be read even after retries, the games found are returned
// with an *IncompleteError.
func (sc Scanner) Files(s System, folder string) ([]string, error) {
	var out, problems []string
	visited := map[string]bool{}
	var walk func(real, shown string) error
	walk = func(real, shown string) error {
		key, err := filepath.EvalSymlinks(real)
		if err != nil {
			key = real
		}
		if visited[key] {
			return nil
		}
		visited[key] = true
		entries, err := sc.readDir(real)
		if err != nil {
			return err
		}
		for _, e := range entries {
			name := e.Name()
			full, disp := filepath.Join(real, name), filepath.Join(shown, name)
			isDir := e.IsDir()
			if e.Type()&fs.ModeSymlink != 0 {
				st, err := os.Stat(full)
				if err != nil {
					continue // broken link
				}
				isDir = st.IsDir()
			}
			if isDir {
				if strings.HasPrefix(name, ".") {
					continue
				}
				if err := walk(full, disp); err != nil {
					problems = append(problems, strings.TrimPrefix(full, sc.Root))
				}
				continue
			}
			if strings.HasSuffix(strings.ToLower(name), ".zip") {
				if strings.HasPrefix(name, ".") {
					continue
				}
				members, err := sc.listZip(full)
				if err != nil {
					if !permanent(err) {
						problems = append(problems, strings.TrimPrefix(full, sc.Root))
					}
					continue
				}
				for _, m := range members {
					if s.match(m) {
						out = append(out, strings.TrimPrefix(filepath.Join(disp, m), sc.Root))
					}
				}
				continue
			}
			if s.match(full) {
				out = append(out, strings.TrimPrefix(disp, sc.Root))
			}
		}
		return nil
	}
	if err := walk(sc.Root+folder, sc.Root+folder); err != nil {
		return nil, err
	}
	if len(problems) > 0 {
		return out, &IncompleteError{Paths: problems}
	}
	return out, nil
}

// zipMembers reads only the zip's central directory.
func zipMembers(path string) ([]string, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	var out []string
	for _, f := range r.File {
		if !strings.HasSuffix(f.Name, "/") {
			out = append(out, f.Name)
		}
	}
	return out, nil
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
// folder, synced before and after the rename, so neither a full disk nor a
// power cut can leave a cut-off list where SAM will read it. Readers see
// either the old list or the new one, never a mix.
func WriteList(dir, name string, files []string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, tempPrefix(name)+"*")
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
	_ = os.Chmod(tmp.Name(), 0o644) // exFAT ignores modes and may refuse
	if err := os.Rename(tmp.Name(), filepath.Join(dir, name)); err != nil {
		return err
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync() // make the rename itself durable
		d.Close()
	}
	return nil
}

func tempPrefix(name string) string { return "." + name + ".tmp-" }

// ReadList reads a list written by WriteList (or by main's samindex) and
// reports whether it can be trusted. A list is rejected if it is empty, does
// not end in a newline, or holds NUL bytes: what a power cut during a
// non-atomic write leaves on a FAT card. A rejected list is rebuilt.
func ReadList(path string) ([]string, bool) {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 || data[len(data)-1] != '\n' || bytes.IndexByte(data, 0) >= 0 {
		return nil, false
	}
	var out []string
	for _, l := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if l = strings.TrimRight(l, "\r"); l != "" {
			out = append(out, l)
		}
	}
	return out, len(out) > 0
}

// CleanTemps removes temporary lists left in dir by a run that was killed
// or lost power. Files younger than age are kept: another run may own them.
func CleanTemps(dir string, age time.Duration) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		n := e.Name()
		if !strings.HasPrefix(n, ".") || !strings.Contains(n, "_gamelist.txt.") && !strings.HasSuffix(n, "_gamelist.src.tmp") {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > age {
			os.Remove(filepath.Join(dir, n))
		}
	}
}

// SourcesFile is the hidden file beside a list that records which folders
// it was built from; see picker.FileStore.
func SourcesFile(listName string) string { return "." + strings.TrimSuffix(listName, ".txt") + ".src" }

// SourcesText is the content of a sources file for these folders.
func SourcesText(folders []string) string { return strings.Join(folders, "\n") + "\n" }

// WriteFileAtomic replaces p through a synced temp file and a rename,
// and syncs the folder so the rename survives a power cut.
func WriteFileAtomic(p string, data []byte) error {
	tmp := p + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		os.Remove(tmp)
		return err
	}
	if d, err := os.Open(filepath.Dir(p)); err == nil {
		_ = d.Sync()
		d.Close()
	}
	return nil
}

// SystemID is the Zaparoo system ID of a SAM core ("nes" -> "NES",
// "neogeo" -> "NeoGeo"), as Zaparoo Core names it in its library; "" when
// the catalog has none.
func SystemID(samID string) string {
	lower := strings.ToLower(samID)
	catID := samID
	if alias, ok := sam.Aliases[lower]; ok {
		if alias == nil {
			return ""
		}
		catID = *alias
	}
	if c, err := catalog.Lookup(catID); err == nil {
		return c.ID
	}
	return ""
}
