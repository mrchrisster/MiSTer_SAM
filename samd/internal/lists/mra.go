package lists

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Arcade orientation lists, in the game list folder: the one SAM ships
// (from the official arcade sets) and the one samd keeps for MRAs it does
// not list. A line is "H name.mra" or "V name.mra" ("-" for an MRA without
// a <rotation> tag, so it is not read again).
const (
	OrientShipped = "arcade_orientation.txt"
	OrientLocal   = "arcade_orientation_local.txt"
)

// OrientTable answers an MRA's orientation from the lists at once. An MRA
// they do not know is read in the background and added to the local list
// (one write when the batch is done); until then it counts as unknown.
type OrientTable struct {
	Dir string
	Log func(format string, a ...any)

	mu      sync.Mutex
	m       map[string]string // file name -> horizontal, vertical or ""
	queue   []string
	queued  map[string]bool
	running bool
	idle    chan struct{} // closed when no scan runs (tests)
}

var (
	tablesMu sync.Mutex
	tables   = map[string]*OrientTable{}
)

// Orientations is the table for a game list folder, loaded once per samd.
func Orientations(dir string) *OrientTable {
	tablesMu.Lock()
	defer tablesMu.Unlock()
	if t := tables[dir]; t != nil {
		return t
	}
	t := &OrientTable{Dir: dir}
	t.load()
	tables[dir] = t
	return t
}

func (t *OrientTable) load() {
	t.m = map[string]string{}
	t.queued = map[string]bool{}
	for _, name := range []string{OrientShipped, OrientLocal} {
		f, err := os.Open(filepath.Join(t.Dir, name))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			l := sc.Text()
			if len(l) < 3 || l[1] != ' ' {
				continue
			}
			switch l[0] {
			case 'H':
				t.m[strings.ToLower(l[2:])] = "horizontal"
			case 'V':
				t.m[strings.ToLower(l[2:])] = "vertical"
			case '-':
				t.m[strings.ToLower(l[2:])] = ""
			}
		}
		f.Close()
	}
}

// Known is how many MRAs the lists hold.
func (t *OrientTable) Known() int { t.mu.Lock(); defer t.mu.Unlock(); return len(t.m) }

// Lookup is an MRA's orientation, or "" if it has no tag or is not known
// yet (it is then queued for the background scan).
func (t *OrientTable) Lookup(game string) string {
	if !strings.EqualFold(filepath.Ext(game), ".mra") {
		return ""
	}
	key := strings.ToLower(filepath.Base(game))
	t.mu.Lock()
	defer t.mu.Unlock()
	if o, ok := t.m[key]; ok {
		return o
	}
	if !t.queued[key] {
		t.queued[key] = true
		t.queue = append(t.queue, game)
		if !t.running {
			t.running = true
			t.idle = make(chan struct{})
			go t.scan()
		}
	}
	return ""
}

// Wait blocks until the background scan is done (tests).
func (t *OrientTable) Wait() {
	t.mu.Lock()
	c := t.idle
	t.mu.Unlock()
	if c != nil {
		<-c
	}
}

func (t *OrientTable) scan() {
	t.mu.Lock()
	idle := t.idle
	t.mu.Unlock()
	defer close(idle)            // after the save: Wait means written
	found := map[string]string{} // file name (as on the card) -> H, V or -
	for {
		t.mu.Lock()
		if len(t.queue) == 0 {
			t.running = false
			t.mu.Unlock()
			break
		}
		game := t.queue[0]
		t.queue = t.queue[1:]
		t.mu.Unlock()

		o, ok := readRotation(game)
		if !ok {
			continue // unreadable now; asked again next time
		}
		t.mu.Lock()
		t.m[strings.ToLower(filepath.Base(game))] = o
		t.mu.Unlock()
		found[filepath.Base(game)] = map[string]string{"horizontal": "H", "vertical": "V", "": "-"}[o]
	}
	if len(found) == 0 {
		return
	}
	lines := make([]string, 0, len(found))
	for name, c := range found {
		lines = append(lines, c+" "+name)
	}
	sort.Strings(lines)
	path := filepath.Join(t.Dir, OrientLocal)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err == nil {
		_, err = f.WriteString(strings.Join(lines, "\n") + "\n")
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}
	if t.Log != nil {
		if err != nil {
			t.Log("arcade orientation: saving %d new MRAs: %v", len(found), err)
		} else {
			t.Log("arcade orientation: %d MRAs not in the shipped list read and saved", len(found))
		}
	}
}

// MRAOrientation reads one MRA's <rotation> tag (no lists, no cache).
func MRAOrientation(game string) string {
	o, _ := readRotation(game)
	return o
}

func readRotation(game string) (string, bool) {
	f, err := os.Open(game)
	if err != nil {
		return "", false
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, 64<<10))
	return rotation(string(b)), true
}

// rotation classifies the text of an MRA's <rotation> tag: "horizontal",
// "vertical (cw)", "vertical (ccw)", or degrees.
func rotation(mra string) string {
	l := strings.ToLower(mra)
	i := strings.Index(l, "<rotation>")
	if i < 0 {
		return ""
	}
	v := l[i+len("<rotation>"):]
	if j := strings.Index(v, "<"); j >= 0 {
		v = v[:j]
	}
	v = strings.TrimSpace(v)
	switch {
	case strings.Contains(v, "vertical"), strings.HasPrefix(v, "90"), strings.HasPrefix(v, "270"):
		return "vertical"
	case strings.Contains(v, "horizontal"), v == "0", v == "180":
		return "horizontal"
	}
	return ""
}
