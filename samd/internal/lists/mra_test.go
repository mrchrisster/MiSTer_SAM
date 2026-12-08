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
