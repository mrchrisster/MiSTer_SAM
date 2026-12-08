package index

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// flaky fails reads of paths containing bad, failsLeft times each, with EIO,
// the way a busy SD card or a USB drive that is spinning up answers.
type flaky struct {
	mu        sync.Mutex
	bad       string
	failsLeft map[string]int
	perPath   int // -1: always fail
}

func (f *flaky) fail(p string) bool {
	if !strings.Contains(p, f.bad) {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.perPath < 0 {
		return true
	}
	if f.failsLeft == nil {
		f.failsLeft = map[string]int{}
	}
	n, seen := f.failsLeft[p]
	if !seen {
		n = f.perPath
	}
	if n == 0 {
		return false
	}
	f.failsLeft[p] = n - 1
	return true
}

func (f *flaky) readDir(p string) ([]fs.DirEntry, error) {
	if f.fail(p) {
		return nil, &fs.PathError{Op: "readdirent", Path: p, Err: syscall.EIO}
	}
	return os.ReadDir(p)
}

func (f *flaky) listZip(p string) ([]string, error) {
	if f.fail(p) {
		return nil, &fs.PathError{Op: "read", Path: p, Err: syscall.EIO}
	}
	return zipMembers(p)
}

func flakyTree(t *testing.T, perPath int) (tree, Scanner) {
	tr, sc := newTree(t)
	tr.file("media/fat/games/NES/A.nes")
	tr.file("media/fat/games/NES/Hacks/B.nes")
	tr.file("media/fat/games/NES/Hacks/C.nes")
	tr.zip("media/fat/games/NES/Hacks/Pack.zip", "D.nes")
	f := &flaky{bad: "Hacks", perPath: perPath}
	sc.ReadDir, sc.ListZip = f.readDir, f.listZip
	sc.Backoff = time.Millisecond
	return tr, sc
}

// The reported bug: a first run misses games, a second run finds them. A
// folder whose read fails once used to vanish from the list without a word.
// Now the read is retried and one run finds everything.
func TestTransientReadErrorsFindEverythingInOneRun(t *testing.T) {
	_, sc := flakyTree(t, 2)
	s, _ := Lookup("nes")
	got, err := sc.Files(s, "/media/fat/games/NES")
	if err != nil {
		t.Fatal(err)
	}
	want := "/media/fat/games/NES/A.nes /media/fat/games/NES/Hacks/B.nes /media/fat/games/NES/Hacks/C.nes /media/fat/games/NES/Hacks/Pack.zip/D.nes"
	if strings.Join(got, " ") != want {
		t.Fatalf("got %v", got)
	}
}

func TestPersistentReadErrorIsReported(t *testing.T) {
	_, sc := flakyTree(t, -1)
	s, _ := Lookup("nes")
	got, err := sc.Files(s, "/media/fat/games/NES")
	var inc *IncompleteError
	if !errors.As(err, &inc) || !errors.Is(err, ErrIncomplete) || inc.Paths[0] != "/media/fat/games/NES/Hacks" {
		t.Fatalf("err %v", err)
	}
	if strings.Join(got, " ") != "/media/fat/games/NES/A.nes" {
		t.Fatalf("partial result %v", got)
	}
}

func TestIncompleteScanKeepsTheGoodList(t *testing.T) {
	tr, sc := flakyTree(t, -1)
	out := filepath.Join(tr.root, "lists")
	good := "/media/fat/games/NES/A.nes\n/media/fat/games/NES/Hacks/B.nes\n"
	os.MkdirAll(out, 0o755)
	os.WriteFile(filepath.Join(out, "nes_gamelist.txt"), []byte(good), 0o644)
	code, _, errs := run(sc, "-q", "-s", "nes", "-o", out)
	if code != ExitGames || !strings.Contains(errs, "kept the previous list") {
		t.Fatalf("code %d stderr %q", code, errs)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "nes_gamelist.txt")); string(b) != good {
		t.Fatalf("list replaced by a partial one: %q", b)
	}
	// With no list yet, the partial list is written so SAM has something.
	os.Remove(filepath.Join(out, "nes_gamelist.txt"))
	run(sc, "-q", "-s", "nes", "-o", out)
	if l, ok := ReadList(filepath.Join(out, "nes_gamelist.txt")); !ok || len(l) != 1 {
		t.Fatalf("partial first list %v", l)
	}
}

func TestDamagedZipIsSkippedNotRetried(t *testing.T) {
	tr, sc := newTree(t)
	tr.file("media/fat/games/NES/A.nes")
	os.WriteFile(filepath.Join(tr.root, "media/fat/games/NES/Bad.zip"), []byte("PK not really"), 0o644)
	var calls atomic.Int32
	sc.ListZip = func(p string) ([]string, error) { calls.Add(1); return zipMembers(p) }
	s, _ := Lookup("nes")
	got, err := sc.Files(s, "/media/fat/games/NES")
	if err != nil || len(got) != 1 || calls.Load() != 1 {
		t.Fatalf("got %v err %v calls %d", got, err, calls.Load())
	}
}

func TestBrokenLinkDoesNotDropTheFolder(t *testing.T) {
	// The old samindex aborted the whole folder on a broken symlink.
	tr, sc := newTree(t)
	tr.file("media/fat/games/NES/A.nes")
	os.Symlink(filepath.Join(tr.root, "gone"), filepath.Join(tr.root, "media/fat/games/NES/USB games"))
	tr.file("media/fat/games/NES/Z.nes")
	s, _ := Lookup("nes")
	got, err := sc.Files(s, "/media/fat/games/NES")
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v err %v", got, err)
	}
}

func TestSymlinkLoopEnds(t *testing.T) {
	tr, sc := newTree(t)
	tr.file("media/fat/games/NES/A.nes")
	os.Symlink(filepath.Join(tr.root, "media/fat/games/NES"), filepath.Join(tr.root, "media/fat/games/NES/loop"))
	s, _ := Lookup("nes")
	got, err := sc.Files(s, "/media/fat/games/NES")
	if err != nil || len(got) != 1 {
		t.Fatalf("got %v err %v", got, err)
	}
}

// Power cut during a write: what can be left behind is a temp file and, on
// a FAT card written in place by older tools, a cut-off list (no final
// newline, or a tail of NUL bytes). Neither may be trusted, and the next
// run cleans up.
func TestPowerLossLeftovers(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "nes_gamelist.txt")
	for name, data := range map[string]string{
		"cut mid-line":  "/media/fat/games/NES/A.nes\n/media/fat/ga",
		"zero tail":     "/media/fat/games/NES/A.nes\n\x00\x00\x00\x00",
		"empty":         "",
		"only newlines": "\n\n",
	} {
		os.WriteFile(p, []byte(data), 0o644)
		if l, ok := ReadList(p); ok {
			t.Errorf("%s: trusted %v", name, l)
		}
	}
	os.WriteFile(p, []byte("a\r\nb\n"), 0o644)
	if l, ok := ReadList(p); !ok || strings.Join(l, ",") != "a,b" {
		t.Errorf("good list %v", l)
	}
	stale := filepath.Join(dir, ".nes_gamelist.txt.tmp-123")
	fresh := filepath.Join(dir, ".snes_gamelist.txt.tmp-456")
	old := filepath.Join(dir, ".gb_gamelist.txt.987") // the earlier temp name
	for _, f := range []string{stale, fresh, old} {
		os.WriteFile(f, []byte("half"), 0o644)
	}
	past := time.Now().Add(-time.Hour)
	os.Chtimes(stale, past, past)
	os.Chtimes(old, past, past)
	CleanTemps(dir, 10*time.Minute)
	if _, err := os.Stat(stale); err == nil {
		t.Error("stale temp kept")
	}
	if _, err := os.Stat(old); err == nil {
		t.Error("old-style temp kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Error("a running index's temp was removed")
	}
}

// Readers never see a half-written list, however often it is replaced:
// the race main had when the background builder and the session wrote and
// copied the same list at once.
func TestReadersNeverSeeAPartialList(t *testing.T) {
	dir := t.TempDir()
	var games []string
	for i := 0; i < 5000; i++ {
		games = append(games, filepath.Join("/media/fat/games/NES", strings.Repeat("x", i%40)+".nes"))
	}
	if err := WriteList(dir, "nes_gamelist.txt", games); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	var bad atomic.Int32
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				if l, ok := ReadList(filepath.Join(dir, "nes_gamelist.txt")); !ok || len(l) != len(games) {
					bad.Add(1)
				}
			}
		}()
	}
	for i := 0; i < 50; i++ {
		if err := WriteList(dir, "nes_gamelist.txt", games); err != nil {
			t.Fatal(err)
		}
	}
	close(stop)
	wg.Wait()
	if bad.Load() != 0 {
		t.Fatalf("%d partial reads", bad.Load())
	}
}
