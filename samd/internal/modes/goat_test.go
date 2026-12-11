package modes

import (
	"strings"
	"testing"
)

func TestGOAT(t *testing.T) {
	text := "[NEOGEO]\r\ngarou\n\nkof98\nmissing\n[SNES]\nsuper metroid\n[GB]\nnothing here\n"
	lists := map[string][]string{
		"neogeo": {"/g/NeoGeo/garoup.neo", "/g/NeoGeo/garou.neo", "/g/NeoGeo/kof98.neo"},
		"snes":   {"/g/SNES/Super Metroid (USA).sfc"},
		"gb":     {"/g/GB/Tetris.gb"},
	}
	cores, src := GOAT(text, func(c string) []string { return lists[c] })
	if strings.Join(cores, ",") != "neogeo,snes" {
		t.Fatal(cores)
	}
	if strings.Join(src["neogeo"], ",") != "/g/NeoGeo/garoup.neo,/g/NeoGeo/kof98.neo" || len(src["snes"]) != 1 {
		t.Fatal(src)
	}
}
