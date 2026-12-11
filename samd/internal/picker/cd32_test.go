package picker

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/cores"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/index"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
)

func mkFile(t *testing.T, root, p string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(root+p), 0o755)
	if err := os.WriteFile(root+p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func cd32Builder(root string, log *[]string) Builder {
	return Builder{Root: root, Scanner: index.Scanner{Root: root, Roots: []string{"/media/fat/games"}},
		Log: func(f string, a ...any) { *log = append(*log, strings.TrimSpace(sprintf(f, a...))) }}
}

// The current layout: a disc plays only with its own launcher, and a
// launcher only with its disc.
func TestBuildCD32Current(t *testing.T) {
	root := t.TempDir()
	disc := "/media/fat/games/AmigaCD32/"
	for _, n := range []string{"Alfred Chicken (1993)", "Alien Breed - Tower Assault (1994)", "Worms (1995)", "Oscar (1993)"} {
		mkFile(t, root, cores.CD32GamesDir+"/"+n+".mgl")
	}
	for _, n := range []string{"Alfred Chicken (1993)", "Alien Breed - Tower Assault (1994)", "Deep Core (1993)", "Worms - Director's Cut (1995)"} {
		mkFile(t, root, disc+n+".chd")
	}
	mkFile(t, root, disc+"CD32.hdf") // support files are no games
	mkFile(t, root, disc+"CD32.rom")
	var log []string
	got, err := cd32Builder(root, &log).Build("amigacd32")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(got)
	if want := disc + "Alfred Chicken (1993).chd|" + disc + "Alien Breed - Tower Assault (1994).chd"; strings.Join(got, "|") != want {
		t.Fatalf("%v", got)
	}
	all := strings.Join(log, "\n")
	if !strings.Contains(all, "2 discs have no launcher") || !strings.Contains(all, "Deep Core (1993).chd") ||
		!strings.Contains(all, "Worms - Director's Cut (1995).chd") || !strings.Contains(all, "2 of 4 launchers have their disc") {
		t.Fatal(all)
	}
}

func TestBuildCD32LegacyKeepsEveryDisc(t *testing.T) {
	root := t.TempDir()
	mkFile(t, root, cores.CD32LegacyMGL)
	mkFile(t, root, "/media/fat/games/AmigaCD32/Deep Core (1993).chd")
	var log []string
	got, err := cd32Builder(root, &log).Build("amigacd32")
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
}

// Neither layout: the core leaves the session with one reason, and the
// others play on.
func TestBuildCD32NeitherDropsQuietly(t *testing.T) {
	root := t.TempDir()
	mkFile(t, root, "/media/fat/games/AmigaCD32/Deep Core (1993).chd")
	var log, plog []string
	b := cd32Builder(root, &log)
	if _, err := b.Build("amigacd32"); !errors.Is(err, ErrNotInstalled) {
		t.Fatal(err)
	}
	p := testPicker(Config{Corelist: []string{"amigacd32", "nes"}, Build: b.Build,
		Store: MemStore{"nes": games("nes", 3, ".nes")},
		Log:   func(f string, a ...any) { plog = append(plog, sprintf(f, a...)) }})
	for i := 0; i < 4; i++ {
		pk, err := p.Next()
		if err != nil || pk.Core != "nes" {
			t.Fatal(pk, err)
		}
	}
	n := 0
	for _, l := range plog {
		if strings.Contains(l, "not installed") {
			n++
		}
		if strings.Contains(l, "building the game list") {
			t.Fatal("logged as a build failure:", l)
		}
	}
	if n != 1 {
		t.Fatal(plog)
	}
}

// The stored list is scanned again when the layout changes, or a launcher
// is added or removed.
func TestCD32SourcesFollowTheLayout(t *testing.T) {
	root := t.TempDir()
	mkFile(t, root, "/media/fat/games/AmigaCD32/Alfred Chicken (1993).chd")
	var log []string
	b := cd32Builder(root, &log)
	none := b.Sources("amigacd32")
	mkFile(t, root, cores.CD32LegacyMGL)
	legacy := b.Sources("amigacd32")
	mkFile(t, root, cores.CD32GamesDir+"/Alfred Chicken (1993).mgl")
	current := b.Sources("amigacd32")
	if none == legacy || legacy == current || !strings.Contains(current, cores.CD32GamesDir+"\n") {
		t.Fatalf("%q %q %q", none, legacy, current)
	}
	// the launcher folder is stamped: a launcher removed rescans
	fs := FileStore{Dir: filepath.Join(root, "lists"), Root: root, Sources: b.Sources}
	games, _ := b.Build("amigacd32")
	if err := fs.Save("amigacd32", games); err != nil {
		t.Fatal(err)
	}
	if _, ok := fs.Load("amigacd32"); !ok {
		t.Fatal("fresh list not trusted")
	}
	mkFile(t, root, cores.CD32GamesDir+"/Worms (1995).mgl")
	os.Chtimes(root+cores.CD32GamesDir, farFuture, farFuture)
	if _, ok := fs.Load("amigacd32"); ok {
		t.Fatal("a new launcher did not rescan")
	}
}

// A one-off corelist from the menu that leaves nothing playable falls back
// to the ini's corelist instead of stopping SAM.
func TestFallbackCorelist(t *testing.T) {
	var log []string
	p := testPicker(Config{Corelist: []string{"amigacd32"}, Fallback: []string{"amigacd32", "nes"},
		FallbackWhy: "/tmp/.SAM_List/corelist.single",
		Store:       MemStore{"nes": games("nes", 3, ".nes")},
		Log:         func(f string, a ...any) { log = append(log, sprintf(f, a...)) }})
	pk, err := p.Next()
	if err != nil || pk.Core != "nes" {
		t.Fatal(pk, err)
	}
	if a := p.Active(); len(a) != 1 || a[0] != "nes" {
		t.Fatal("dropped core came back:", a)
	}
	if !strings.Contains(strings.Join(log, "\n"), "no core of /tmp/.SAM_List/corelist.single can play (amigacd32: no games found); playing the ini's corelist") {
		t.Fatal(log)
	}
	// without a fallback, as before
	p = testPicker(Config{Corelist: []string{"amigacd32"}})
	if _, err := p.Next(); !errors.Is(err, ErrNoGames) {
		t.Fatal(err)
	}
}

func TestSessionCorelistFrom(t *testing.T) {
	dir := t.TempDir()
	v := ini.Values{"corelist": "nes,snes"}
	if l, from := SessionCorelistFrom(v, dir, dir); from != "" || strings.Join(l, ",") != "nes,snes" {
		t.Fatal(l, from)
	}
	os.WriteFile(filepath.Join(dir, "corelist.single"), []byte("amigacd32\n"), 0o644)
	if l, from := SessionCorelistFrom(v, dir, dir); from != filepath.Join(dir, "corelist.single") || strings.Join(l, ",") != "amigacd32" {
		t.Fatal(l, from)
	}
	if l := IniCorelist(v, dir); strings.Join(l, ",") != "nes,snes" {
		t.Fatal(l)
	}
}

var farFuture = time.Now().Add(48 * time.Hour)

func sprintf(f string, a ...any) string { return fmt.Sprintf(f, a...) }
