package picker

import (
	"archive/zip"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/index"
)

const testRomsets = `<!-- the core's list -->
<romsets>
	<romset name="mslug" altname="Metal Slug - Super Vehicle-001" year="1996"/>
	<romset name="kof98" altname="The King of Fighters '98"/>
	<romset name="burningfh,brningfh" altname="Burning Fight (US)"/>
	<romset name="hidden1" altname="Hidden" hide="1"/>
	<romset name="neogeo" altname="BIOS"/>
	<romset name="lasthope" altname="Last Hope"><file name="x"/></romset>
</romsets>
`

func writeZip(t *testing.T, p string, members ...string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for _, m := range members {
		x, _ := w.Create(m)
		x.Write([]byte("rom"))
	}
	w.Close()
	f.Close()
}

func neoTree(t *testing.T) string {
	root := t.TempDir()
	g := filepath.Join(root, "media/fat/games/NeoGeo")
	os.MkdirAll(g, 0o755)
	os.WriteFile(filepath.Join(g, "romsets.xml"), []byte(testRomsets), 0o644)
	writeZip(t, filepath.Join(g, "mslug.zip"), "201-p1.p1", "201-c1.c1")
	writeZip(t, filepath.Join(g, "neogeo.zip"), "sp-s2.sp1")      // the BIOS
	writeZip(t, filepath.Join(g, "hidden1.zip"), "x.p1")          // hidden by the xml
	writeZip(t, filepath.Join(g, "pacman.zip"), "pacman.6e")      // not a NeoGeo set
	writeZip(t, filepath.Join(g, "Neo Pack.zip"), "Pack/aof.neo") // .neo files in a zip
	os.WriteFile(filepath.Join(g, "alpham2.neo"), []byte("x"), 0o644)
	os.MkdirAll(filepath.Join(g, "Darksoft/kof98"), 0o755) // a folder set, one level down
	os.WriteFile(filepath.Join(g, "Darksoft/kof98/prom"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(g, "Darksoft/kof98/crom0"), []byte("x"), 0o644)
	writeZip(t, filepath.Join(g, "Darksoft/BRNINGFH.zip"), "x.p1") // a second name, any case
	os.MkdirAll(filepath.Join(g, "Other"), 0o755)                  // not a set: walked, empty
	return root
}

func TestNeoGeoRomsets(t *testing.T) {
	root := neoTree(t)
	b := Builder{Root: root, Scanner: index.Scanner{Root: root, Roots: []string{"/media/fat/games"}}}
	build := func() string {
		t.Helper()
		got, err := b.Build("neogeo")
		if err != nil {
			t.Fatal(err)
		}
		sort.Strings(got)
		return strings.Join(got, "|")
	}
	g := "/media/fat/games/NeoGeo/"
	if got, want := build(), g+"Neo Pack.zip/Pack/aof.neo|"+g+"alpham2.neo"; got != want {
		t.Errorf("setting off:\n got %s\nwant %s", got, want)
	}
	off := b.Sources("neogeo")
	b.NeoGeoSets = true
	want := strings.Join([]string{
		g + "Darksoft/BRNINGFH.zip", g + "Darksoft/kof98",
		g + "Neo Pack.zip/Pack/aof.neo", g + "alpham2.neo", g + "mslug.zip",
	}, "|")
	if got := build(); got != want {
		t.Errorf("setting on:\n got %s\nwant %s", got, want)
	}
	if b.Sources("neogeo") == off {
		t.Error("turning neogeoromsets on must change the sources, so stored lists are rebuilt")
	}
}

// Only the NeoGeo system treats a zip as a game: a romset name in another
// system's folder is still only a container.
func TestRomsetZipsOnlyForNeoGeo(t *testing.T) {
	root := neoTree(t)
	writeZip(t, filepath.Join(root, "media/fat/games/NES/mslug.zip"), "readme.txt")
	os.WriteFile(filepath.Join(root, "media/fat/games/NES/romsets.xml"), []byte(testRomsets), 0o644)
	os.WriteFile(filepath.Join(root, "media/fat/games/NES/a.nes"), []byte("x"), 0o644)
	b := Builder{Root: root, NeoGeoSets: true, Scanner: index.Scanner{Root: root, Roots: []string{"/media/fat/games"}}}
	got, err := b.Build("nes")
	if err != nil || strings.Join(got, "|") != "/media/fat/games/NES/a.nes" {
		t.Fatal(got, err)
	}
}

// The home folder's romsets.xml (Main's fallback) is used where a folder
// has none of its own.
func TestNeoGeoHomeRomsets(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "media/fat/games/NEOGEO")
	os.MkdirAll(home, 0o755)
	os.WriteFile(filepath.Join(home, "romsets.xml"), []byte(testRomsets), 0o644)
	writeZip(t, filepath.Join(root, "media/usb0/games/NEOGEO/mslug.zip"), "x.p1")
	b := Builder{Root: root, NeoGeoSets: true, Scanner: index.Scanner{Root: root, Roots: []string{"/media/usb0/games", "/media/fat/games"}}}
	got, err := b.Build("neogeo")
	if err != nil || strings.Join(got, "|") != "/media/usb0/games/NEOGEO/mslug.zip" {
		t.Fatal(got, err)
	}
}

func TestNeoGeoRomsetChecks(t *testing.T) {
	p := testPicker(Config{Corelist: []string{"neogeo"}, Store: MemStore{
		"neogeo": {"/g/NeoGeo/mslug.zip", "/g/NeoGeo/Darksoft/kof98"},
	}})
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		pk, err := p.Next()
		if err != nil {
			t.Fatal(err)
		}
		seen[pk.Path] = true
	}
	if len(seen) != 2 {
		t.Fatal(seen)
	}
	// elsewhere a bare zip still fails the extension check
	p = testPicker(Config{Corelist: []string{"nes"}, Store: MemStore{"nes": {"/g/nes/mslug.zip"}}})
	if _, err := p.Next(); err == nil {
		t.Fatal("a zip is not an NES game")
	}
}
