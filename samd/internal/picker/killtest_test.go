package picker

import (
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/index"
)

// killLists are the two lists the child writes in turn: big enough that a
// kill often lands mid-write.
func killLists() (a, b []string) {
	for i := 0; i < 40000; i++ {
		a = append(a, fmt.Sprintf("/media/fat/games/NES/A %05d - a long title to make the list a few MB.nes", i))
		b = append(b, fmt.Sprintf("/media/fat/games/NES/B %05d - another long title for the second list.nes", i))
	}
	return a, b
}

func killStore(root string) FileStore {
	b := Builder{Root: root, Scanner: index.Scanner{Root: root, Roots: []string{"/media/fat/games"}}}
	return FileStore{Dir: filepath.Join(root, "lists"), Root: root, Sources: b.Sources}
}

// The child: save the two lists in turn until killed.
func TestKillChildWriter(t *testing.T) {
	root := os.Getenv("SAM_KILL_ROOT")
	if root == "" {
		t.Skip("helper for TestKilledMidWriteNeverLeavesAPartialList")
	}
	s := killStore(root)
	a, b := killLists()
	for i := 0; ; i++ {
		l := a
		if i%2 == 1 {
			l = b
		}
		if err := s.Save("nes", l); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			os.WriteFile(filepath.Join(root, "saved"), nil, 0o644)
		}
	}
}

// A power cut, or kill -9, during the background build's write: the list
// read afterwards is one whole list or none (then scanned again), never a
// partial one, and the next start removes the temp files left behind.
func TestKilledMidWriteNeverLeavesAPartialList(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns writers")
	}
	root := t.TempDir()
	touch(t, root, "media/fat/games/NES/x.nes")
	a, b := killLists()
	want := map[string]bool{strings.Join(a, "\n"): true, strings.Join(b, "\n"): true}
	s := killStore(root)
	r := rand.New(rand.NewPCG(7, 7))
	whole, none, leftovers := 0, 0, 0
	for i := 0; i < 20; i++ {
		os.Remove(filepath.Join(root, "saved"))
		cmd := exec.Command(os.Args[0], "-test.run=^TestKillChildWriter$")
		cmd.Env = append(os.Environ(), "SAM_KILL_ROOT="+root)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		for t0 := time.Now(); time.Since(t0) < 30*time.Second; time.Sleep(5 * time.Millisecond) {
			if _, err := os.Stat(filepath.Join(root, "saved")); err == nil {
				break
			}
		}
		time.Sleep(time.Duration(r.IntN(100)) * time.Millisecond)
		cmd.Process.Kill()
		cmd.Wait()
		ents, _ := os.ReadDir(s.Dir)
		for _, e := range ents {
			if strings.Contains(e.Name(), ".tmp") {
				leftovers++
			}
		}
		l, ok := s.Load("nes")
		switch {
		case !ok:
			none++
		case want[strings.Join(l, "\n")]:
			whole++
		default:
			t.Fatalf("kill %d: a partial list was trusted (%d games)", i, len(l))
		}
		index.CleanTemps(s.Dir, 0)
		ents, _ = os.ReadDir(s.Dir)
		for _, e := range ents {
			if strings.Contains(e.Name(), ".tmp") {
				t.Fatalf("kill %d: %s kept after the cleanup", i, e.Name())
			}
		}
	}
	t.Logf("20 kills: %d whole lists, %d none, %d with temp files left", whole, none, leftovers)
	if whole == 0 {
		t.Fatal("no kill left a whole list: the writer never got going")
	}
}
