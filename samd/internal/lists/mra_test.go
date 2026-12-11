package lists

import (
	"os"
	"path/filepath"
	"testing"
)

func TestArcadeOrientationFromMRA(t *testing.T) {
	d := t.TempDir()
	w := func(name, rot string) string {
		p := filepath.Join(d, name)
		body := "<misterromdescription><name>x</name>"
		if rot != "" {
			body += "<rotation>" + rot + "</rotation>"
		}
		os.WriteFile(p, []byte(body+"</misterromdescription>"), 0o644)
		return p
	}
	h := w("1942.mra", "vertical (ccw)")
	v := w("Guardian Storm (horizontal, not encrypted).mra", "Horizontal")
	sf := w("Street Fighter II.mra", "horizontal")
	none := w("Unknown.mra", "")
	games := []string{h, v, sf, none}
	r := Apply(games, Filters{Arcade: true, ArcadeOrient: "horizontal", Orientation: MRAOrientation})
	if len(r.Games) != 2 || r.Games[0] != v || r.Games[1] != sf {
		t.Fatalf("horizontal: %v", r.Games)
	}
	r = Apply(games, Filters{Arcade: true, ArcadeOrient: "vertical", Orientation: MRAOrientation})
	if len(r.Games) != 1 || r.Games[0] != h {
		t.Fatalf("vertical: %v", r.Games)
	}
}

func TestOrientTableShippedThenBackground(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, OrientShipped), []byte("# c\nH Known.mra\nV Tall.mra\n"), 0o644)
	known := filepath.Join(d, "arc", "Known.mra") // not on the card: the list answers
	newV := filepath.Join(d, "New.mra")
	os.WriteFile(newV, []byte("<rotation>vertical (cw)</rotation>"), 0o644)
	tb := &OrientTable{Dir: d}
	tb.load()
	if tb.Lookup(known) != "horizontal" || tb.Lookup(filepath.Join(d, "tall.MRA")) != "vertical" {
		t.Fatal("shipped list not used")
	}
	if tb.Lookup(newV) != "" {
		t.Fatal("unknown answered before the scan")
	}
	tb.Wait()
	if tb.Lookup(newV) != "vertical" {
		t.Fatal("scan did not add it")
	}
	b, _ := os.ReadFile(filepath.Join(d, OrientLocal))
	if string(b) != "V New.mra\n" {
		t.Fatalf("local list %q", b)
	}
	tb2 := &OrientTable{Dir: d}
	tb2.load()
	if tb2.Lookup(newV) != "vertical" {
		t.Fatal("local list not loaded")
	}
}
