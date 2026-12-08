package cores

import (
	"testing"

	"github.com/ZaparooProject/zaparoo-core/mister/catalog"
)

// samToCatalog names the catalog entry each generic core launches through.
var samToCatalog = map[string]string{
	"3do": "3DO", "atari2600": "Atari2600", "atari5200": "Atari5200", "atari7800": "Atari7800",
	"atarilynx": "AtariLynx", "c64": "C64", "cdi": "CDI", "coco2": "CoCo2", "colecovision": "ColecoVision",
	"intellivision": "Intellivision", "fds": "FDS", "gb": "Gameboy", "gbc": "GameboyColor", "gba": "GBA",
	"genesis": "Genesis", "gg": "GameGear", "jaguar": "Jaguar", "megacd": "MegaCD", "n64": "Nintendo64",
	"neogeo": "NeoGeo", "neogeocd": "NeoGeoCD", "nes": "NES", "s32x": "Sega32X", "saturn": "Saturn",
	"sgb": "SuperGameboy", "sms": "MasterSystem", "snes": "SNES", "tgfx16": "TurboGrafx16",
	"tgfx16cd": "TurboGrafx16CD", "psx": "PSX", "vectrex": "Vectrex", "wonderswan": "WonderSwan",
	"wonderswancolor": "WonderSwanColor",
}

// The slot index and type of every generic core must match the Zaparoo
// catalog, which tracks what current MiSTer Main accepts.
func TestSlotsMatchZaparooCatalog(t *testing.T) {
	for id, catID := range samToCatalog {
		c, _ := Get(id)
		cc, err := catalog.Get(catID)
		if g, ok := map[string]string{"tgfx16": "TGFX16", "sms": "SMS"}[id]; ok {
			var gc catalog.Core
			gc, err = catalog.GetGroup(g)
			cc = &gc
		}
		if err != nil {
			t.Errorf("%s: %v", catID, err)
			continue
		}
		for _, ext := range c.Exts {
			def, err := catalog.PathToMGLDef(cc, "/x/game"+ext)
			if err != nil {
				t.Errorf("%s %s: %v", id, ext, err)
				continue
			}
			if id == "psx" && ext == ".exe" {
				continue // main keeps the .chd slot for .exe, as the test branch did
			}
			index := c.Index
			if id == "tgfx16" && ext == ".sgx" {
				index = 1 // see Core.MGL
			}
			if def.Index != index || def.Method != c.Type {
				t.Errorf("%s %s: SAM index %d type %s, catalog index %d method %s", id, ext, c.Index, c.Type, def.Index, def.Method)
			}
		}
	}
}
