package index

import (
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
)

// StampSep ends the folder part of a sources file; the stamps follow.
const StampSep = "--\n"

// SourcesWithStamps is a sources file's content: the source folders, then
// every folder the games are in (and their parents up to a source folder)
// and every zip they come from, with its time stamp. Adding, removing or
// renaming a game changes its folder's time stamp, so a stored list can be
// checked with a few hundred stat calls instead of a rescan.
func SourcesWithStamps(root, sources string, games []string) string {
	roots := strings.Split(strings.TrimSpace(sources), "\n")
	want := map[string]bool{}
	isRoot := map[string]bool{}
	for _, r := range roots {
		if r != "" {
			want[r], isRoot[r] = true, true
		}
	}
	for _, g := range games {
		dir := path.Dir(g)
		if i := strings.Index(strings.ToLower(g), ".zip/"); i >= 0 {
			want[g[:i+4]] = true
			dir = path.Dir(g[:i+4])
		}
		// the folder and its parents up to a source folder: a new
		// subfolder changes its parent's time stamp
		for d := dir; d != "/" && d != "." && !want[d]; d = path.Dir(d) {
			want[d] = true
			if isRoot[d] {
				break
			}
		}
	}
	// and the subfolders of those: one with no games yet (a folder made
	// while setting up) gets its time stamp changed when games arrive
	absent := map[string]bool{}
	dirs := make([]string, 0, len(want))
	for p := range want {
		if !strings.HasSuffix(strings.ToLower(p), ".zip") {
			dirs = append(dirs, p)
		}
	}
	for _, d := range dirs {
		ents, err := os.ReadDir(root + d)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if coreWrites(e.Name()) {
				continue
			}
			if e.IsDir() {
				want[path.Join(d, e.Name())] = true
				continue
			}
			// A linked folder is stamped through its target, and a link
			// whose target is missing (a share not mounted yet at boot:
			// issue #275's games/NES/Network -> /media/fat/cifs/nes) is
			// recorded as absent. Neither changes the folder holding the
			// link when the share comes up, so without these the list
			// built before the mount would be kept for good.
			if e.Type()&os.ModeSymlink != 0 {
				p := path.Join(d, e.Name())
				if st, err := os.Stat(root + p); err != nil {
					absent[p] = true
				} else if st.IsDir() {
					want[p] = true
				}
			}
		}
	}
	var lines []string
	for p := range want {
		if st, err := os.Stat(root + p); err == nil {
			lines = append(lines, stampLine(st, p))
		}
	}
	for p := range absent {
		lines = append(lines, absentLine+p+"\n")
	}
	sort.Strings(lines)
	return sources + StampSep + strings.Join(lines, "")
}

// coreWrites names folders a core writes into while it plays (the Amiga
// core's shared folder gets ags_current and Amiga_vadjust.dat): stamping
// one would rescan after every game. Games are never in them.
func coreWrites(name string) bool {
	switch strings.ToLower(name) {
	case "shared", "saves", "savestates", "screenshots":
		return true
	}
	return false
}

// stampLine is compared for equality only, never as older or newer: a
// MiSTer without a clock module starts in 1970 until NTP sets the time, so
// a time stamp says that something changed, not when. The size is kept as
// well (a folder grows as entries are added on FAT, exFAT and ext4).
func stampLine(st os.FileInfo, p string) string {
	return strconv.FormatInt(st.ModTime().UnixNano(), 10) + " " + strconv.FormatInt(st.Size(), 10) + " " + p + "\n"
}

// absentLine starts the line of a linked folder whose target was missing
// when the list was built; its target appearing means the list is rebuilt.
const absentLine = "- - "

// StampsHold checks every stamped folder and zip; one changed or gone
// means the list is rebuilt.
func StampsHold(root, stamps string) bool { return StampChanged(root, stamps) == "" }

// StampChanged names the first stamped folder or zip that changed or is
// gone, with the old and new stamp, or "" if none did.
func StampChanged(root, stamps string) string {
	for _, l := range strings.Split(stamps, "\n") {
		if l == "" {
			continue
		}
		parts := strings.SplitN(l, " ", 3)
		if len(parts) != 3 {
			return "a damaged stamp line"
		}
		// Lists stamped before coreWrites existed hold /Amiga/shared: it
		// changes with every Amiga game, so it is not a reason to rescan.
		if coreWrites(path.Base(parts[2])) {
			continue
		}
		st, err := os.Stat(root + parts[2])
		if parts[0]+" "+parts[1]+" " == absentLine {
			if err == nil {
				return parts[2] + " appeared"
			}
			continue
		}
		if err != nil {
			return parts[2] + " is gone"
		}
		if now := stampLine(st, parts[2]); now != l+"\n" {
			return parts[2] + " (was " + parts[0] + " " + parts[1] + ", now " + strings.Join(strings.SplitN(now, " ", 3)[:2], " ") + ")"
		}
	}
	return ""
}
