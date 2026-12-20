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

func TestForMGL(t *testing.T) {
	for _, c := range []struct{ rbf, set, file, want string }{
		{"_Console/NES", "", "../../../../../media/fat/games/NES/Duck Hunt.nes", "nes"},
		{"_Console/NES_20240101.rbf", "", "", "nes"},
		{"_Console/NESZapper", "", "/media/fat/games/NES/Duck Hunt.nes", "nes"}, // by extension
		{"_Console/NESZapper", "", "", "nes"},                                   // by its name's start
		{"_Console/NES", "", "x.fds", "fds"},
		{"_Console/GAMEBOY", "GBC", "x.gbc", "gbc"},
		{"_Console/GAMEBOY", "", "x.gbc", "gbc"},
		{"_Console/GAMEBOY", "", "x.gb", "gb"},
		{"_Console/SMS", "GameGear", "", "gg"},
		{"_Console/SMS", "", "", "sms"},
		{"_Console/ATARI7800", "", "x.a26", "atari2600"},
		{"_Console/TurboGrafx16", "", "x.chd", "tgfx16cd"},
		{"_Console/MegaDrive", "", "", "genesis"},
		{"_Computer/ao486", "", "", "ao486"},
		{"_Console/SomethingNew_20250101.rbf", "", "", "somethingnew"},
		{"", "", "", ""},
	} {
		if got := ForMGL(c.rbf, c.set, c.file); got != c.want {
			t.Errorf("ForMGL(%q, %q, %q) = %q, want %q", c.rbf, c.set, c.file, got, c.want)
		}
	}
}

func TestWithRBF(t *testing.T) {
	sat, ok := Get("saturn")
	if !ok {
		t.Fatal("saturn missing")
	}
	for _, tc := range []struct {
		name       string
		pathRBF    string
		rbf        string
		wantRBF    string
		wantLaunch string
	}{
		{"unchanged", "", "", "<rbf>_Console/SATURN</rbf>", "SATURN"},
		{"folder only", "_Unstable", "", "<rbf>_Unstable/SATURN</rbf>", "SATURN"},
		{"folder with /media/fat prefix", "/media/fat/_Unstable/", "", "<rbf>_Unstable/SATURN</rbf>", "SATURN"},
		{"full .rbf in pathrbf", "/media/fat/_Unstable/Saturn_Dual_20250501.rbf", "", "<rbf>_Unstable/Saturn_Dual_20250501</rbf>", "Saturn_Dual"},
		{"core name only in rbf", "", "Saturn_Dual", "<rbf>_Console/Saturn_Dual</rbf>", "Saturn_Dual"},
		{"folder and core combined", "_Unstable", "Saturn_Dual.rbf", "<rbf>_Unstable/Saturn_Dual</rbf>", "Saturn_Dual"},
		{"folder/core in rbf overrides pathrbf", "_Other", "_Unstable/Saturn_Dual_20260101.rbf", "<rbf>_Unstable/Saturn_Dual_20260101</rbf>", "Saturn_Dual"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := sat.WithRBF(tc.pathRBF, tc.rbf)
			mgl := got.MGL("/media/fat/games/Saturn/Nights.chd")
			if !strings.Contains(mgl, tc.wantRBF) {
				t.Errorf("MGL missing %s:\n%s", tc.wantRBF, mgl)
			}
			if got.LaunchName != tc.wantLaunch {
				t.Errorf("LaunchName = %q, want %q", got.LaunchName, tc.wantLaunch)
			}
		})
	}
	gba, ok := Get("gba")
	if !ok {
		t.Fatal("gba missing")
	}
	acc := gba.WithRBF("_Unstable", "GBA_accuracy")
	mgl := acc.MGL("/media/fat/games/GBA/Game.gba")
	if !strings.Contains(mgl, `<rbf>_Unstable/GBA_accuracy</rbf>`) || !strings.Contains(mgl, `index="1"`) {
		t.Errorf("GBA_accuracy MGL should use index=1:\n%s", mgl)
	}
}
