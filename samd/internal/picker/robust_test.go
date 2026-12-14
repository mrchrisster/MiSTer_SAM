package picker

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/index"
)

func touch(t *testing.T, root, rel string) {
	t.Helper()
	p := filepath.Join(root, rel)
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte("x"), 0o644)
}

func storageRig(t *testing.T) (string, Builder, FileStore) {
	root := t.TempDir()
	b := Builder{Root: root, Scanner: index.Scanner{Root: root, Roots: []string{"/media/usb0/games", "/media/fat/games"}, Backoff: time.Millisecond}}
	fsStore := FileStore{Dir: filepath.Join(root, "lists"), Root: root, Sources: b.Sources}
	return root, b, fsStore
}

func allGames(t *testing.T, p *Picker, core string) map[string]bool {
	t.Helper()
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		pk, err := p.NextOn(core)
		if err != nil {
			t.Fatal(err)
		}
		seen[pk.Path] = true
	}
	return seen
}

// SAM started before the USB drive was mounted: the list is built from the
// SD card only. Once the drive appears, the stored list no longer matches
// the folders that exist and is rebuilt, so USB games are not lost for good.
func TestListRebuiltWhenUSBAppears(t *testing.T) {
	root, b, store := storageRig(t)
	touch(t, root, "media/fat/games/NES/SD.nes")
	p := testPicker(Config{Corelist: []string{"nes"}, Store: store, Build: b.Build})
	if g := allGames(t, p, "nes"); len(g) != 1 {
		t.Fatalf("before mount %v", g)
	}
	touch(t, root, "media/usb0/games/NES/USB.nes")
	if _, ok := store.Load("nes"); ok {
		t.Fatal("stale list trusted after the USB folder appeared")
	}
	p = testPicker(Config{Corelist: []string{"nes"}, Store: store, Build: b.Build})
	if g := allGames(t, p, "nes"); !g["/media/usb0/games/NES/USB.nes"] {
		t.Fatalf("after mount %v", g)
	}
	if l, ok := store.Load("nes"); !ok || len(l) != 2 {
		t.Fatalf("stored %v %v", l, ok)
	}
}

// A list from main has no sources file; it is rebuilt once, then trusted.
func TestListWithoutSourcesIsRebuiltOnce(t *testing.T) {
	root, b, store := storageRig(t)
	touch(t, root, "media/fat/games/NES/A.nes")
	os.MkdirAll(store.Dir, 0o755)
	os.WriteFile(filepath.Join(store.Dir, "nes_gamelist.txt"), []byte("/media/fat/games/NES/A.nes\n"), 0o644)
	if _, ok := store.Load("nes"); ok {
		t.Fatal("trusted a list with unknown sources")
	}
	builds := 0
	build := func(c string) ([]string, error) { builds++; return b.Build(c) }
	for i := 0; i < 3; i++ {
		p := testPicker(Config{Corelist: []string{"nes"}, Store: store, Build: build})
		allGames(t, p, "nes")
	}
	if builds != 1 {
		t.Fatalf("%d builds", builds)
	}
}

// A list cut off by a power cut is not trusted; the next pick rebuilds it.
func TestCutOffListIsRebuilt(t *testing.T) {
	root, b, store := storageRig(t)
	touch(t, root, "media/fat/games/NES/A.nes")
	touch(t, root, "media/fat/games/NES/B.nes")
	store.Save("nes", []string{"/media/fat/games/NES/A.nes", "/media/fat/games/NES/B.nes"})
	os.WriteFile(filepath.Join(store.Dir, "nes_gamelist.txt"), []byte("/media/fat/games/NES/A.nes\n/media/fat/ga"), 0o644)
	p := testPicker(Config{Corelist: []string{"nes"}, Store: store, Build: b.Build})
	if g := allGames(t, p, "nes"); len(g) != 2 {
		t.Fatalf("%v", g)
	}
	if l, ok := store.Load("nes"); !ok || len(l) != 2 {
		t.Fatalf("not repaired: %v", l)
	}
}

// A scan that could not read a folder plays what it found but is not
// stored, so the next session tries again rather than keeping the hole.
func TestIncompleteScanIsNotStored(t *testing.T) {
	root, b, store := storageRig(t)
	touch(t, root, "media/fat/games/NES/A.nes")
	touch(t, root, "media/fat/games/NES/Hacks/B.nes")
	b.Scanner.ReadDir = func(p string) ([]fs.DirEntry, error) {
		if strings.HasSuffix(p, "Hacks") {
			return nil, &fs.PathError{Op: "readdirent", Path: p, Err: syscall.EIO}
		}
		return os.ReadDir(p)
	}
	var logs []string
	p := testPicker(Config{Corelist: []string{"nes"}, Store: store, Build: b.Build,
		Log: func(f string, a ...any) { logs = append(logs, f) }})
	if g := allGames(t, p, "nes"); len(g) != 1 {
		t.Fatalf("%v", g)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "nes_gamelist.txt")); err == nil {
		t.Fatal("stored a list with holes")
	}
	if len(logs) == 0 {
		t.Fatal("not logged")
	}
}

func TestArcadeFolderReadRetried(t *testing.T) {
	root, b, _ := storageRig(t)
	touch(t, root, "media/fat/_Arcade/A.mra")
	touch(t, root, "media/fat/_Arcade/Sub/B.mra")
	fails := 2
	b.Scanner.ReadDir = func(p string) ([]fs.DirEntry, error) {
		if strings.HasSuffix(p, "Sub") && fails > 0 {
			fails--
			return nil, syscall.EIO
		}
		return os.ReadDir(p)
	}
	got, err := b.Build("arcade")
	if err != nil || len(got) != 2 {
		t.Fatalf("%v %v", got, err)
	}
}

// A list samindex wrote (from the menu) is trusted without a second scan.
func TestSamindexListIsTrusted(t *testing.T) {
	root, b, store := storageRig(t)
	touch(t, root, "media/fat/games/NES/A.nes")
	touch(t, root, "media/usb0/games/NES/B.nes")
	var out, errb strings.Builder
	if code := index.Main([]string{"-q", "-s", "nes", "-o", store.Dir}, &out, &errb, b.Scanner, "t"); code != index.ExitGames {
		t.Fatal(code, errb.String())
	}
	if l, ok := store.Load("nes"); !ok || len(l) != 2 {
		t.Fatalf("%v %v", l, ok)
	}
}

// New games are noticed from folder time stamps, without a rescan when
// nothing changed.
func TestNewGamesNoticedByStamps(t *testing.T) {
	root, b, store := storageRig(t)
	touch(t, root, "media/fat/games/NES/USA/A.nes")
	touch(t, root, "media/fat/games/NES/B.zip")
	os.MkdirAll(filepath.Join(root, "media/fat/games/NES/Empty"), 0o755)
	scans := 0
	build := func(core string) ([]string, error) { scans++; return b.Build(core) }
	load := func() []string {
		if l, ok := store.Load("nes"); ok {
			return l
		}
		l, err := build("nes")
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Save("nes", l); err != nil {
			t.Fatal(err)
		}
		return l
	}
	old := time.Now().Add(-time.Hour)
	settle := func() { // file systems keep coarse times: push every stamp into the past
		filepath.Walk(filepath.Join(root, "media"), func(p string, _ os.FileInfo, _ error) error { return os.Chtimes(p, old, old) })
	}
	settle()
	n := len(load())
	if len(load()) != n || scans != 1 {
		t.Fatalf("unchanged folders rescanned: %d scans", scans)
	}
	touch(t, root, "media/fat/games/NES/USA/C.nes") // a game in a known folder
	if len(load()) != n+1 || scans != 2 {
		t.Fatalf("new game missed: %d scans", scans)
	}
	settle()
	load()
	scans = 0
	touch(t, root, "media/fat/games/NES/Empty/D.nes") // a folder that had no games
	load()
	if scans != 1 {
		t.Fatalf("game in a folder that was empty missed: %d scans", scans)
	}
}

// A games folder can link into a network share (issue #275's setup:
// games/NES/Network -> /media/fat/cifs/nes). At boot the share may not be
// mounted yet, so the link is broken or its target is an empty mount point
// when the list is built. Once the share is up the list must be rebuilt:
// the folder holding the link does not change, so only the link's own
// target can tell.
func TestListRebuiltWhenLinkedShareAppears(t *testing.T) {
	for _, mountPointExists := range []bool{false, true} {
		root, b, store := storageRig(t)
		touch(t, root, "media/fat/games/NES/SD.nes")
		share := filepath.Join(root, "media/fat/cifs/nes")
		if mountPointExists {
			os.MkdirAll(share, 0o755)
		} else {
			os.MkdirAll(filepath.Dir(share), 0o755)
		}
		if err := os.Symlink(share, filepath.Join(root, "media/fat/games/NES/Network")); err != nil {
			t.Fatal(err)
		}
		l, err := b.Build("nes")
		if err != nil || len(l) != 1 {
			t.Fatalf("before mount %v %v", l, err)
		}
		if err := store.Save("nes", l); err != nil {
			t.Fatal(err)
		}
		if _, ok := store.Load("nes"); !ok {
			t.Fatal("unchanged list not trusted")
		}
		touch(t, root, "media/fat/cifs/nes/Net.nes") // the share is mounted
		if _, ok := store.Load("nes"); ok {
			t.Fatalf("mount point existed %v: list kept after the linked share appeared", mountPointExists)
		}
		l, _ = b.Build("nes")
		if len(l) != 2 {
			t.Fatalf("after mount %v", l)
		}
		store.Save("nes", l)
		// A later boot where the share is late again: the list loses its
		// games, and must get them back once the share is up.
		os.RemoveAll(share)
		if _, ok := store.Load("nes"); ok {
			t.Fatal("list kept after the linked share went away")
		}
		l, _ = b.Build("nes")
		store.Save("nes", l)
		touch(t, root, "media/fat/cifs/nes/Net.nes")
		if _, ok := store.Load("nes"); ok {
			t.Fatalf("mount point existed %v: list kept after the share came back", mountPointExists)
		}
	}
}
