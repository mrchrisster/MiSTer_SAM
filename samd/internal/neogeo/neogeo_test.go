package neogeo

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParse(t *testing.T) {
	f := filepath.Join(t.TempDir(), "romsets.xml")
	os.WriteFile(f, []byte(`<!-- notes -->
<romsets>
	<romset name="mslug" altname="Metal Slug"/>
	<romset name="burningfh,brningfh" altname="Burning Fight (US)"/>
	<romset name="secret" altname="Secret" hide="1"/>
	<romset name="neogeo" altname="BIOS"/>
	<romset name="bare"/>
	<romset name="lasthope" altname="Last Hope"><file name="x"/></romset>
</romsets>`), 0o644)
	s := Parse(f)
	for name, want := range map[string]string{
		"MSLUG": "Metal Slug", "burningfh": "Burning Fight (US)",
		"brningfh": "Burning Fight (US) (brningfh)", "bare": "bare", "lasthope": "Last Hope",
	} {
		if got, ok := s.Lookup(name); !ok || got.Title != want {
			t.Errorf("%s: %q %v, want %q", name, got.Title, ok, want)
		}
	}
	for _, name := range []string{"secret", "neogeo", "pacman", ""} {
		if _, ok := s.Lookup(name); ok {
			t.Errorf("%s must not be a game", name)
		}
	}
	if Parse(f+".missing") != nil {
		t.Error("a missing file has no sets")
	}
}

func TestPaths(t *testing.T) {
	for p, want := range map[string]bool{
		"/g/NeoGeo/mslug.zip": true, "/g/NeoGeo/kof98": true, "/g/NeoGeo/MSLUG.ZIP": true,
		"/g/NeoGeo/a.neo": false, "/g/NeoGeo/Pack.zip/a.neo": false,
	} {
		if IsSetPath(p) != want {
			t.Errorf("%s: %v", p, !want)
		}
	}
	if SetName("/g/NeoGeo/MSLUG.zip") != "mslug" || SetName("/g/x/kof98") != "kof98" {
		t.Error("SetName")
	}
}
