package cores

import (
	"os"
	"strings"
	"testing"
)

// testdata/main_mgl.txt is main's own MGL output for every generic core,
// produced by running main's tables and MGL code (see the commit message).
func TestMGLMatchesMain(t *testing.T) {
	b, err := os.ReadFile("testdata/main_mgl.txt")
	if err != nil {
		t.Fatal(err)
	}
	blocks := strings.Split(string(b), "== ")[1:]
	if len(blocks) < 30 {
		t.Fatalf("only %d golden MGLs", len(blocks))
	}
	for _, blk := range blocks {
		head, want, _ := strings.Cut(blk, "\n")
		id, rom, _ := strings.Cut(head, " ")
		c, ok := Get(id)
		if !ok {
			t.Errorf("%s: unknown core", id)
			continue
		}
		if c.Kind() != KindROM {
			t.Errorf("%s: kind %v", id, c.Kind())
		}
		if got := c.MGL(rom); got != want {
			t.Errorf("%s %s:\ngot\n%s\nwant\n%s", id, rom, got, want)
		}
	}
}

func TestKindsAndExtensions(t *testing.T) {
	kinds := map[string]Kind{"arcade": KindMRA, "stv": KindMRA, "ao486": KindOwnMGL, "x68k": KindOwnMGL, "mgls": KindOwnMGL, "amiga": KindAmiga, "amigacd32": KindAmigaCD32, "nes": KindROM, "3do": KindROM}
	for id, k := range kinds {
		c, ok := Get(id)
		if !ok || c.Kind() != k {
			t.Errorf("%s: %v %v", id, ok, c.Kind())
		}
	}
	nes, _ := Get("NES ")
	if !nes.HasExt("/x/Mario.NES") || nes.HasExt("/x/readme.txt") {
		t.Error("nes extensions")
	}
	psx, _ := Get("psx")
	if !psx.Disc() || nes.Disc() {
		t.Error("disc cores")
	}
	amiga, _ := Get("amiga")
	if !amiga.HasExt("anything") {
		t.Error("a core without an extension list accepts any name")
	}
}

func TestEveryMainCorelistCoreIsKnown(t *testing.T) {
	for _, id := range strings.Split("amiga,3do,amigacd32,ao486,arcade,atari2600,atari5200,atari7800,atarilynx,c64,cdi,coco2,colecovision,intellivision,fds,gb,gbc,gba,genesis,gg,jaguar,megacd,n64,neogeo,neogeocd,nes,s32x,saturn,sgb,sms,snes,stv,tgfx16,tgfx16cd,vectrex,wonderswan,wonderswancolor,psx,x68k,mgls", ",") {
		if _, ok := Get(id); !ok {
			t.Errorf("%s missing", id)
		}
	}
}
