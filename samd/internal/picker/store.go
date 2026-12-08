package picker

import (
	"os"
	"path/filepath"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/index"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/lists"
)

// FileStore keeps full lists as <core>_gamelist.txt in Dir, main's
// SAM_Gamelists folder. They are written only when a list is (re)built.
type FileStore struct{ Dir string }

func (s FileStore) path(core string) string { return filepath.Join(s.Dir, core+"_gamelist.txt") }

func (s FileStore) Load(core string) ([]string, bool) {
	l := lists.ReadLines(s.path(core))
	return l, l != nil
}

// Save writes the list; a nil list removes it, like main's rm before a rebuild.
func (s FileStore) Save(core string, games []string) error {
	if games == nil {
		err := os.Remove(s.path(core))
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return index.WriteList(s.Dir, core+"_gamelist.txt", games)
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
