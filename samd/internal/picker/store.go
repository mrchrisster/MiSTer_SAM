package picker

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/index"
)

// FileStore keeps full lists as <core>_gamelist.txt in Dir, main's
// SAM_Gamelists folder. They are written only when a list is (re)built.
//
// A list is only trusted if it is whole (see index.ReadList) and, when
// Sources is set, was built from the folders that exist now: the hidden
// .<core>_gamelist.src beside it records them. A list cut off by a power
// cut, or built before a USB drive was mounted, is rebuilt.
//
// The description also lists every folder the games are in (and their
// parents up to the source folder) and every zip they come from, with its
// time stamp. Adding, removing or renaming a game changes its folder's time
// stamp, so Load notices new games with a few hundred stat calls instead of
// a rescan, and only that core is scanned again.
type FileStore struct {
	Dir     string
	Root    string // prefix for the paths stamped (tests)
	Sources func(core string) string
	Log     func(format string, a ...any) // why a list is scanned again
}

// staleSaid holds, per list, the reason last logged for not trusting it.
// Load is a check, called by more than one caller for one change (the first
// pick's ready check, then the background build before and after it takes
// the core's lock): the log said "games changed ...; scanning" three times
// for one scan, which read as three scans (2026-12-13). The reason is said
// once until the list is saved again or the reason changes.
var staleSaid sync.Map // path -> string

func (s FileStore) stale(core, format string, a ...any) {
	if s.Log == nil {
		return
	}
	msg := fmt.Sprintf(format, a...)
	if old, ok := staleSaid.Swap(s.path(core), msg); ok && old == msg {
		return
	}
	s.Log("%s", msg)
}

func (s FileStore) path(core string) string { return filepath.Join(s.Dir, core+"_gamelist.txt") }
func (s FileStore) src(core string) string {
	return filepath.Join(s.Dir, index.SourcesFile(core+"_gamelist.txt"))
}

func (s FileStore) Load(core string) ([]string, bool) {
	l, ok := index.ReadList(s.path(core))
	if !ok {
		return nil, false
	}
	if s.Sources != nil {
		want := s.Sources(core)
		got, err := os.ReadFile(s.src(core))
		if err != nil {
			return nil, false
		}
		head, stamps, ok := bytes.Cut(got, []byte(index.StampSep))
		switch {
		case !ok:
			s.stale(core, "%s: the list has no folder stamps yet; scanning once", core)
			return nil, false
		case !bytes.Equal(head, []byte(want)):
			s.stale(core, "%s: the game folders present changed; scanning", core)
			return nil, false
		}
		if why := index.StampChanged(s.Root, string(stamps)); why != "" {
			s.stale(core, "%s: games changed (%s); scanning", core, why)
			return nil, false
		}
	}
	return l, true
}

// Save writes the list; a nil list removes it, like main's rm before a rebuild.
func (s FileStore) Save(core string, games []string) error {
	staleSaid.Delete(s.path(core))
	if games == nil {
		err := errors.Join(rmMissingOK(s.path(core)), rmMissingOK(s.src(core)))
		return err
	}
	if err := index.WriteList(s.Dir, core+"_gamelist.txt", games); err != nil {
		return err
	}
	if s.Sources == nil {
		return nil
	}
	// Written after the list: a power cut in between leaves an old or
	// missing description, which only causes one more rebuild.
	return index.WriteFileAtomic(s.src(core), []byte(index.SourcesWithStamps(s.Root, s.Sources(core), games)))
}

func rmMissingOK(p string) error {
	err := os.Remove(p)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// MemStore is a Store in memory, for tests and dry runs.
type MemStore map[string][]string

func (m MemStore) Load(core string) ([]string, bool) { l, ok := m[core]; return l, ok }
func (m MemStore) Save(core string, games []string) error {
	if games == nil {
		delete(m, core)
	} else {
		m[core] = games
	}
	return nil
}
