package picker

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// arcadeRig stores an arcade list built from two MRAs and one core file.
func arcadeRig(t *testing.T) (root string, b Builder, store FileStore, logs func() []string) {
	t.Helper()
	root, b, store = storageRig(t)
	touch(t, root, "media/fat/_Arcade/A.mra")
	touch(t, root, "media/fat/_Arcade/B.mra")
	touch(t, root, "media/fat/_Arcade/cores/A_20261201.rbf")
	var mu sync.Mutex
	var said []string
	store.Log = func(f string, a ...any) { mu.Lock(); said = append(said, fmt.Sprintf(f, a...)); mu.Unlock() }
	l, err := b.Build("arcade")
	if err != nil || len(l) != 2 {
		t.Fatalf("build %v %v", l, err)
	}
	if err := store.Save("arcade", l); err != nil {
		t.Fatal(err)
	}
	// a folder's time stamp has to move: some file systems keep 10 ms
	time.Sleep(20 * time.Millisecond)
	return root, b, store, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), said...) }
}

func changedLines(said []string) int {
	n := 0
	for _, l := range said {
		if strings.Contains(l, "games changed") {
			n++
		}
	}
	return n
}

// One change to _Arcade is scanned once and said once, even with the first
// pick's check and two callers at the same moment (2026-12-13: three
// "games changed ...; scanning" lines for each change).
func TestOneChangeOneScan(t *testing.T) {
	root, b, store, logs := arcadeRig(t)
	touch(t, root, "media/fat/_Arcade/C.mra")
	var mu sync.Mutex
	builds := 0
	build := func(c string) ([]string, error) {
		mu.Lock()
		builds++
		mu.Unlock()
		time.Sleep(50 * time.Millisecond) // the other caller arrives meanwhile
		return b.Build(c)
	}
	p := testPicker(Config{Corelist: []string{"arcade"}, Store: store, Build: build})
	if p.ready("arcade") {
		t.Fatal("a changed list was trusted")
	}
	var wg sync.WaitGroup
	got := make([][]string, 2)
	for i := range got {
		wg.Add(1)
		go func() { defer wg.Done(); got[i] = p.master("arcade") }()
	}
	wg.Wait()
	if builds != 1 {
		t.Fatalf("%d scans for one change", builds)
	}
	for i, l := range got {
		if len(l) != 3 {
			t.Fatalf("caller %d got %v", i, l)
		}
	}
	if n := changedLines(logs()); n != 1 {
		t.Fatalf("said %d times:\n%s", n, strings.Join(logs(), "\n"))
	}
	// the new fingerprint was saved: the next session trusts the list
	if l, ok := store.Load("arcade"); !ok || len(l) != 3 {
		t.Fatalf("after the scan: %v %v", l, ok)
	}
	// and the next change is said again
	time.Sleep(20 * time.Millisecond)
	touch(t, root, "media/fat/_Arcade/D.mra")
	store.Load("arcade")
	if n := changedLines(logs()); n != 2 {
		t.Fatalf("the next change said %d times in all", n)
	}
}

// A core build copied into _Arcade/cores changes no game: no rescan.
func TestArcadeCoreFileDoesNotRescan(t *testing.T) {
	root, _, store, logs := arcadeRig(t)
	touch(t, root, "media/fat/_Arcade/cores/A_20261213.rbf")
	if _, ok := store.Load("arcade"); !ok {
		t.Fatalf("rescan for a core file: %v", logs())
	}
	// a list stamped before this change holds the cores folder: still trusted
	src := store.src("arcade")
	b, _ := os.ReadFile(src)
	old := string(b) + "1 4096 /media/fat/_Arcade/cores\n"
	if err := os.WriteFile(src, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Load("arcade"); !ok {
		t.Fatalf("an old list's cores stamp rescanned: %v", logs())
	}
	// an MRA still does
	touch(t, root, "media/fat/_Arcade/_alternatives/_Pac/Pac (bootleg).mra")
	if _, ok := store.Load("arcade"); ok {
		t.Fatal("a new MRA was missed")
	}
}
