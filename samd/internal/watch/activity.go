// Package watch is SAM's button and idle watcher. It replaces main's
// MiSTer_SAM_MCP script and its per-device Python readers, and talks to the
// bash engine through the same activity files they wrote.
package watch

import (
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Kind is the input source; each has its own activity file.
type Kind int

const (
	Joy Kind = iota
	Keyboard
	Mouse
)

var kindFiles = [...]string{"SAM_Joy_Activity", "SAM_Keyboard_Activity", "SAM_Mouse_Activity"}

func (k Kind) String() string { return [...]string{"controller", "keyboard", "mouse"}[k] }

// Activity records input. Files is what main's engine reads; Memory is for
// dry runs and tests.
type Activity interface {
	Touch(k Kind, text string)
	Last() time.Time // newest input of any kind
	Clear()          // main's input_clear: empty the files, which also counts as now
}

// Files writes main's /tmp/.SAM_tmp/SAM_*_Activity files.
type Files struct {
	Dir string
	mu  sync.Mutex
}

func (f *Files) path(k Kind) string { return filepath.Join(f.Dir, kindFiles[k]) }

func (f *Files) Touch(k Kind, text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	os.MkdirAll(f.Dir, 0o755)
	os.WriteFile(f.path(k), []byte(text), 0o644)
}

func (f *Files) Last() time.Time {
	var last time.Time
	for k := range kindFiles {
		st, err := os.Stat(f.path(Kind(k)))
		if err != nil {
			// main's find -mmin finds nothing for a missing file, so it never
			// starts SAM; treat a missing file as fresh input the same way.
			return time.Now()
		}
		if st.ModTime().After(last) {
			last = st.ModTime()
		}
	}
	return last
}

func (f *Files) Clear() {
	f.mu.Lock()
	defer f.mu.Unlock()
	os.MkdirAll(f.Dir, 0o755)
	for k := range kindFiles {
		os.WriteFile(f.path(Kind(k)), nil, 0o644)
	}
}

// Memory keeps activity in RAM only.
type Memory struct {
	mu   sync.Mutex
	last time.Time
	Now  func() time.Time
}

func (m *Memory) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}
func (m *Memory) Touch(Kind, string) { m.mu.Lock(); m.last = m.now(); m.mu.Unlock() }
func (m *Memory) Clear()             { m.Touch(Joy, "") }
func (m *Memory) Last() time.Time    { m.mu.Lock(); defer m.mu.Unlock(); return m.last }
