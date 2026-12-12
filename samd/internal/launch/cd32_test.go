package launch

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/cores"
)

// cd32Cfg is a Minimig config as AmigaVision ships it: binary, with the
// ROM, hard disk and disc paths zero padded inside.
func cd32Cfg(disc string) string {
	field := func(s string) string { return s + strings.Repeat("\x00", 108-len(s)) }
	return strings.Repeat("\x01", 64) + field("../fat/games/AmigaCD32/CD32.rom") +
		field("../fat/games/AmigaCD32/CD32.hdf") + field(disc) + strings.Repeat("\x00", 200)
}

// putCD32 installs one game of the current layout: launcher, config, disc.
func putCD32(t *testing.T, root, name, setname string, disc bool) {
	t.Helper()
	put(t, root, cores.CD32GamesDir+"/"+name+".mgl", "<mistergamedescription>\n\t<rbf>_computer/minimig</rbf>\n\t<setname same_dir=\"1\">"+setname+"</setname>\n</mistergamedescription>\n")
	put(t, root, "/media/fat/config/"+setname+".cfg", cd32Cfg("../fat/games/AmigaCD32/"+name+".chd"))
	if disc {
		put(t, root, "/media/fat/games/AmigaCD32/"+name+".chd", "x")
	}
}

func TestLaunchCD32Current(t *testing.T) {
	l, cmd, keys := newLauncher(t)
	putCD32(t, l.Root, "Alfred Chicken (1993)", "CD32-Alfred Chicken (1993)", true)
	// a long title: the setname is cut short, so it is read, not derived
	putCD32(t, l.Root, "Alien Breed - Tower Assault (1994)", "CD32-Alien Breed - Towe (1994)", true)
	before := read(t, l.Root+"/media/fat/config/CD32-Alfred Chicken (1993).cfg")

	disc := "/media/fat/games/AmigaCD32/Alien Breed - Tower Assault (1994).chd"
	g, err := l.Launch(context.Background(), "amigacd32", disc)
	if err != nil {
		t.Fatal(err)
	}
	l.Wait()
	if cmd.Cmds[0] != "load_core "+cores.CD32GamesDir+"/Alien Breed - Tower Assault (1994).mgl" {
		t.Fatal(cmd.Cmds)
	}
	if g.MuteTarget != "CD32-Alien Breed - Towe (1994)" || g.Path != disc || g.Name != "Alien Breed - Tower Assault (1994)" || g.Core != "amigacd32" {
		t.Fatalf("%+v", g)
	}
	// the silent filter (mute=core, music) goes by the setname: Main names
	// the core's files after it. No Boot key, no patched config, no SAM_Game.mgl
	if len(keys.got()) != 0 {
		t.Fatal("keys pressed:", keys.got())
	}
	if read(t, l.Root+"/media/fat/config/CD32-Alfred Chicken (1993).cfg") != before {
		t.Fatal("AmigaVision's config changed")
	}
	if exists(l.Root+"/tmp/SAM_Game.mgl") || exists(l.Root+amigaCD32Cfg) {
		t.Fatal("wrote a temporary MGL or the legacy config")
	}
	// the disc is the game recorded, for the Monitor's and the Echo's covers
	if got := read(t, l.Root+"/tmp/ACTIVEGAME"); got != disc+"\n" {
		t.Fatalf("ACTIVEGAME %q", got)
	}
	if got := read(t, l.Root+"/tmp/SAM_Game.txt"); got != "Alien Breed - Tower Assault (1994) (amigacd32)\n" {
		t.Fatalf("SAM_Game.txt %q", got)
	}
}

func TestLaunchCD32CurrentWithoutLauncher(t *testing.T) {
	l, cmd, _ := newLauncher(t)
	putCD32(t, l.Root, "Alfred Chicken (1993)", "CD32-Alfred Chicken (1993)", true)
	put(t, l.Root, "/media/fat/games/AmigaCD32/Deep Core (1993).chd", "x")
	_, err := l.Launch(context.Background(), "amigacd32", "/media/fat/games/AmigaCD32/Deep Core (1993).chd")
	if !errors.Is(err, ErrGame) || errors.Is(err, ErrUnavailable) || len(cmd.Cmds) != 0 {
		t.Fatal(err, cmd.Cmds)
	}
}

// The launcher's config loads the disc from the fat path: a copy of the
// disc elsewhere (a USB list) can't boot through it.
func TestLaunchCD32CurrentDiscElsewhere(t *testing.T) {
	l, cmd, _ := newLauncher(t)
	putCD32(t, l.Root, "Alfred Chicken (1993)", "CD32-Alfred Chicken (1993)", false)
	put(t, l.Root, "/media/usb0/games/AmigaCD32/Alfred Chicken (1993).chd", "x")
	_, err := l.Launch(context.Background(), "amigacd32", "/media/usb0/games/AmigaCD32/Alfred Chicken (1993).chd")
	if !errors.Is(err, ErrGame) || !strings.Contains(err.Error(), "/media/fat/games/AmigaCD32/Alfred Chicken (1993).chd, which is missing") || len(cmd.Cmds) != 0 {
		t.Fatal(err, cmd.Cmds)
	}
	// with the disc where the config says, it plays, and that disc is the game
	put(t, l.Root, "/media/fat/games/AmigaCD32/Alfred Chicken (1993).chd", "x")
	g, err := l.Launch(context.Background(), "amigacd32", "/media/usb0/games/AmigaCD32/Alfred Chicken (1993).chd")
	if err != nil || g.Path != "/media/fat/games/AmigaCD32/Alfred Chicken (1993).chd" {
		t.Fatal(err, g.Path)
	}
}

func TestLaunchCD32CurrentMissingConfig(t *testing.T) {
	l, _, _ := newLauncher(t)
	put(t, l.Root, cores.CD32GamesDir+"/Oscar (1993).mgl", `<setname same_dir="1">CD32-Oscar (1993)</setname>`)
	put(t, l.Root, "/media/fat/games/AmigaCD32/Oscar (1993).chd", "x")
	if _, err := l.Launch(context.Background(), "amigacd32", "/media/fat/games/AmigaCD32/Oscar (1993).chd"); !errors.Is(err, ErrGame) {
		t.Fatal(err)
	}
}

// Both layouts installed: the per-game launchers win (the readme: the old
// MGL "will not do anything useful").
func TestLaunchCD32BothLayouts(t *testing.T) {
	l, cmd, keys := newLauncher(t)
	put(t, l.Root, cores.CD32LegacyMGL, "")
	cfg := strings.Repeat("x", 4000)
	put(t, l.Root, amigaCD32Cfg, cfg)
	putCD32(t, l.Root, "Alfred Chicken (1993)", "CD32-Alfred Chicken (1993)", true)
	if _, err := l.Launch(context.Background(), "amigacd32", "/media/fat/games/AmigaCD32/Alfred Chicken (1993).chd"); err != nil {
		t.Fatal(err)
	}
	l.Wait()
	if cmd.Cmds[0] != "load_core "+cores.CD32GamesDir+"/Alfred Chicken (1993).mgl" || len(keys.got()) != 0 || read(t, l.Root+amigaCD32Cfg) != cfg {
		t.Fatal(cmd.Cmds, keys.got())
	}
}

func TestLaunchCD32Neither(t *testing.T) {
	l, cmd, _ := newLauncher(t)
	put(t, l.Root, "/media/fat/games/AmigaCD32/Alfred Chicken (1993).chd", "x")
	_, err := l.Launch(context.Background(), "amigacd32", "/media/fat/games/AmigaCD32/Alfred Chicken (1993).chd")
	if !errors.Is(err, ErrUnavailable) || len(cmd.Cmds) != 0 {
		t.Fatal(err, cmd.Cmds)
	}
}

// An empty launcher folder is not the current layout.
func TestLaunchCD32EmptyLauncherFolderIsLegacy(t *testing.T) {
	l, cmd, _ := newLauncher(t)
	put(t, l.Root, cores.CD32GamesDir+"/ReadMe.txt", "x")
	put(t, l.Root, cores.CD32LegacyMGL, "")
	put(t, l.Root, amigaCD32Cfg, strings.Repeat("x", 4000))
	if _, err := l.Launch(context.Background(), "amigacd32", "/media/fat/games/AmigaCD32/Chaos Engine.chd"); err != nil {
		t.Fatal(err)
	}
	l.Wait()
	if cmd.Cmds[0] != "load_core "+cores.CD32LegacyMGL {
		t.Fatal(cmd.Cmds)
	}
}
