package picker

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/index"
)

// FileStore keeps full lists as <core>_gamelist.txt in Dir, main's
// SAM_Gamelists folder. They are written only when a list is (re)built.
//
// A list is only trusted if it is whole (see index.ReadList) and, when
// Sources is set, was built from the folders that exist now: the hidden
// .<core>_gamelist.src beside it records them. A list cut off by a power
// cut, or built before a USB drive was mounted, is rebuilt.
type FileStore struct {
	Dir     string
	Sources func(core string) string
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
		if err != nil || !bytes.Equal(got, []byte(want)) {
			return nil, false
		}
	}
	return l, true
}

// Save writes the list; a nil list removes it, like main's rm before a rebuild.
func (s FileStore) Save(core string, games []string) error {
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
	return index.WriteFileAtomic(s.src(core), []byte(s.Sources(core)))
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
