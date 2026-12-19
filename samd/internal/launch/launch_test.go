package launch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/audio"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/cores"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mister"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mounts"
)

type keyLog struct {
	mu   sync.Mutex
	keys []byte
}

func (k *keyLog) Press(ctx context.Context, c byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.keys = append(k.keys, c)
	return nil
}

func (k *keyLog) got() []byte {
	k.mu.Lock()
	defer k.mu.Unlock()
	return append([]byte(nil), k.keys...)
}

func put(t *testing.T, root, p string, data string) {
	t.Helper()
	full := root + p
	os.MkdirAll(filepath.Dir(full), 0o755)
	if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func newLauncher(t *testing.T) (*Launcher, *mister.Recorder, *keyLog) {
	root := t.TempDir()
	cmd := &mister.Recorder{}
	keys := &keyLog{}
	l := &Launcher{
		Root: root, StateDir: "/tmp", Cmd: cmd, Keys: keys,
		SkipBIOS: true, SkipTime: 10 * time.Second,
		Now:   func() time.Time { return time.Date(2026, 12, 8, 7, 5, 9, 0, time.UTC) },
		Sleep: func(ctx context.Context, d time.Duration) bool { return ctx.Err() == nil },
	}
	os.MkdirAll(root+"/tmp", 0o755)
	return l, cmd, keys
}

func TestLaunchROM(t *testing.T) {
	l, cmd, keys := newLauncher(t)
	rom := "/media/fat/games/NES/Super & Co.nes"
	put(t, l.Root, l.StateDir+"/SAM_Game.mgl", "old")
	g, err := l.Launch(context.Background(), "nes", rom)
	if err != nil {
		t.Fatal(err)
	}
	l.Wait()
	nes, _ := cores.Get("nes")
	if read(t, l.Root+"/tmp/SAM_Game.mgl") != nes.MGL(rom) {
		t.Fatal("MGL differs from the core table's")
	}
	if read(t, l.Root+"/tmp/SAM_game.previous.mgl") != "old" {
		t.Fatal("previous MGL not kept")
	}
	if strings.Join(cmd.Cmds, "|") != "load_core /tmp/SAM_Game.mgl" {
		t.Fatal(cmd.Cmds)
	}
	if g.Name != "Super & Co" || g.MuteTarget != "NES" {
		t.Fatalf("%+v", g)
	}
	if read(t, l.Root+"/tmp/SAM_Games.log") != "07:05:09 - nes - "+rom+"\n" ||
		read(t, l.Root+"/tmp/SAM_Game.txt") != "Super & Co (nes)\n" ||
		read(t, l.Root+"/tmp/ACTIVEGAME") != rom+"\n" {
		t.Fatal("state files")
	}
	if nes.SkipBIOS {
		if string(keys.got()) != string(seqDefault) {
			t.Fatalf("keys %x", keys.got())
		}
	} else if len(keys.got()) != 0 {
		t.Fatalf("keys %x", keys.got())
	}
}

func TestSkipSequences(t *testing.T) {
	l, _, _ := newLauncher(t)
	cases := map[string][]byte{"intellivision": seqIntellivision, "ao486": seqAO486, "amigacd32": seqCD32}
	for core, want := range cases {
		c, _ := cores.Get(core)
		_, seq := l.Skip(Game{Core: core})
		if core == "intellivision" && !c.SkipBIOS {
			continue
		}
		if string(seq) != string(want) {
			t.Errorf("%s: %x", core, seq)
		}
	}
	l.SkipBIOS = false
	if _, seq := l.Skip(Game{Core: "intellivision"}); seq != nil {
		t.Fatal("skipmessage=no still pressed keys")
	}
	if _, seq := l.Skip(Game{Core: "ao486"}); seq == nil {
		t.Fatal("ao486 menu keys are always sent, as on main")
	}
}

func TestSkipCancelled(t *testing.T) {
	l, _, keys := newLauncher(t)
	ctx, cancel := context.WithCancel(context.Background())
	l.Sleep = nil // real timers
	l.SkipTime = time.Hour
	if _, err := l.Launch(ctx, "ao486", mkMGL(t, l, "/media/fat/_DOS Games/Doom_II.mgl")); err != nil {
		t.Fatal(err)
	}
	cancel()
	l.Wait()
	if len(keys.got()) != 0 {
		t.Fatal("keys pressed after cancel")
	}
}

func mkMGL(t *testing.T, l *Launcher, p string) string {
	put(t, l.Root, p, "<mistergamedescription><rbf>_Computer/ao486</rbf></mistergamedescription>")
	return p
}

func TestLaunchOwnMGL(t *testing.T) {
	l, cmd, _ := newLauncher(t)
	g, err := l.Launch(context.Background(), "ao486", mkMGL(t, l, "/media/fat/_DOS Games/Doom_II.mgl"))
	if err != nil {
		t.Fatal(err)
	}
	l.Wait()
	if g.Name != "Doom II" || cmd.Cmds[0] != "load_core /media/fat/_DOS Games/Doom_II.mgl" {
		t.Fatalf("%+v %v", g, cmd.Cmds)
	}
	p := "/media/fat/_MGL/Sonic.mgl"
	put(t, l.Root, p, "<mistergamedescription>\n <rbf>_Console/Genesis_20240101.rbf</rbf>\n</mistergamedescription>")
	g, err = l.Launch(context.Background(), "mgls", p)
	if err != nil {
		t.Fatal(err)
	}
	if g.TTYCore != "Genesis_20240101" || g.MuteTarget != "Genesis" || read(t, l.Root+"/tmp/SAM_Game.mgl") != read(t, l.Root+p) {
		t.Fatalf("%+v", g)
	}
	// Main's name for the core, which names its config files.
	x := "/media/fat/_Computer/X68000/Bosconian.mgl"
	put(t, l.Root, x, "<mistergamedescription><rbf>_Computer/X68000</rbf></mistergamedescription>")
	if g, err = l.Launch(context.Background(), "x68k", x); err != nil || g.MuteTarget != "X68000" {
		t.Fatalf("%+v %v", g, err)
	}
	// An MGL's setname renames the core in Main, config files and all.
	put(t, l.Root, x, `<mistergamedescription><rbf>_Computer/X68000</rbf><setname same_dir="1">X68K-Genpei_Toumaden</setname></mistergamedescription>`)
	if g, err = l.Launch(context.Background(), "x68k", x); err != nil || g.MuteTarget != "X68K-Genpei_Toumaden" {
		t.Fatalf("%+v %v", g, err)
	}
	if _, err := l.Launch(context.Background(), "x68k", "/nope.mgl"); err == nil {
		t.Fatal("missing MGL launched")
	}
}

func TestLaunchArcade(t *testing.T) {
	l, cmd, _ := newLauncher(t)
	p := "/media/fat/_Arcade/Pac-Man (Midway).mra"
	put(t, l.Root, p, "<misterromdescription>\n  <setname>pac-man</setname>\n</misterromdescription>")
	g, err := l.Launch(context.Background(), "arcade", p+"\r")
	if err != nil {
		t.Fatal(err)
	}
	if g.Name != "Pac-Man (Midway)" || g.TTYCore != "pacman" || g.MuteTarget != "pacman" || cmd.Cmds[0] != "load_core "+p {
		t.Fatalf("%+v %v", g, cmd.Cmds)
	}
}

// An arcade favourite in mgls_dirs: the Favorites script's link to an MRA
// loads through the link, as from Main's menu, with nothing staged.
func TestLaunchMGLsArcadeFavourite(t *testing.T) {
	l, cmd, _ := newLauncher(t)
	put(t, l.Root, "/media/fat/_Arcade/Pac-Man (Midway).mra", "<misterromdescription>\n  <setname>pac-man</setname>\n</misterromdescription>")
	fav := "/media/fat/_@Favorites/Pac-Man (Midway).mra"
	if err := os.MkdirAll(filepath.Dir(l.Root+fav), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../_Arcade/Pac-Man (Midway).mra", l.Root+fav); err != nil {
		t.Fatal(err)
	}
	g, err := l.Launch(context.Background(), "mgls", fav)
	if err != nil {
		t.Fatal(err)
	}
	if g.Core != "mgls" || g.Name != "Pac-Man (Midway)" || g.TTYCore != "pacman" || g.MuteTarget != "pacman" || cmd.Cmds[0] != "load_core "+fav {
		t.Fatalf("%+v %v", g, cmd.Cmds)
	}
	// logged as an arcade game, as if SAM had played the MRA itself
	if log := read(t, l.Root+"/tmp/SAM_Games.log"); log != "07:05:09 - arcade - "+fav+"\n" || g.Pretty != "MiSTer Arcade" {
		t.Fatalf("%q %q", log, g.Pretty)
	}
	if _, err := os.Stat(l.Root + "/tmp/SAM_Game.mgl"); err == nil {
		t.Fatal("an MRA favourite staged SAM_Game.mgl")
	}
}

// An MGL played as mgls is logged as SAM would log the game itself: its
// core and its own file, for the Monitor's and the Echo's covers.
func TestLaunchMGLsLogsTheGame(t *testing.T) {
	rom := "/media/fat/games/NES/Duck Hunt & Co.nes"
	for _, c := range []struct {
		name, mgl, core, pretty, logged string
	}{
		{"Duck Hunt", `<mistergamedescription><rbf>_Console/NESZapper</rbf><file delay="2" type="f" index="1" path="../../../../../media/fat/games/NES/Duck Hunt &amp; Co.nes"/></mistergamedescription>`,
			"nes", "Nintendo Entertainment System", rom},
		{"Absolute", `<mistergamedescription><rbf>_Console/NES_20240101.rbf</rbf><file delay="2" type="f" index="1" path="` + "/media/fat/games/NES/Duck Hunt &amp; Co.nes" + `"/></mistergamedescription>`,
			"nes", "Nintendo Entertainment System", rom},
		{"Bare", `<mistergamedescription><rbf>_Console/NES</rbf><file delay="2" type="f" index="1" path="Duck Hunt &amp; Co.nes"/></mistergamedescription>`,
			"nes", "Nintendo Entertainment System", rom},
		{"USB", `<mistergamedescription><rbf>_Console/NES</rbf><file delay="2" type="f" index="1" path="Zapper.nes"/></mistergamedescription>`,
			"nes", "Nintendo Entertainment System", "/media/usb0/games/NES/Zapper.nes"},
		{"Zipped", `<mistergamedescription><rbf>_Console/NES</rbf><file delay="2" type="f" index="1" path="../../../../../media/fat/games/NES/@NES2.0 2022.zip/1 US - A-F/Duck Hunt (World).nes"/></mistergamedescription>`,
			"nes", "Nintendo Entertainment System", "/media/fat/games/NES/@NES2.0 2022.zip/1 US - A-F/Duck Hunt (World).nes"},
		{"Zipped bare", `<mistergamedescription><rbf>_Console/NES</rbf><file delay="2" type="f" index="1" path="@NES2.0 2022.zip/1 US - A-F/Duck Hunt (World).nes"/></mistergamedescription>`,
			"nes", "Nintendo Entertainment System", "/media/fat/games/NES/@NES2.0 2022.zip/1 US - A-F/Duck Hunt (World).nes"},
		{"Zip gone", `<mistergamedescription><rbf>_Console/NES</rbf><file delay="2" type="f" index="1" path="../../../../../media/fat/games/NES/Gone.zip/Duck Hunt (World).nes"/></mistergamedescription>`,
			"nes", "Nintendo Entertainment System", ""},
		{"Gone", `<mistergamedescription><rbf>_Console/NES</rbf><file delay="2" type="f" index="1" path="../../../../../media/fat/games/NES/Gone.nes"/></mistergamedescription>`,
			"nes", "Nintendo Entertainment System", ""},
		{"Core only", `<mistergamedescription><rbf>_Console/MegaDrive</rbf></mistergamedescription>`,
			"genesis", "Sega Genesis / Megadrive", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			l, _, _ := newLauncher(t)
			put(t, l.Root, rom, "x")
			put(t, l.Root, "/media/usb0/games/NES/Zapper.nes", "x")
			put(t, l.Root, "/media/fat/games/NES/@NES2.0 2022.zip", "PK")
			p := "/media/fat/_@Favorites/" + c.name + ".mgl"
			put(t, l.Root, p, c.mgl)
			g, err := l.Launch(context.Background(), "mgls", p)
			if err != nil {
				t.Fatal(err)
			}
			want := c.logged
			if want == "" {
				want = p
			}
			if log := read(t, l.Root+"/tmp/SAM_Games.log"); log != "07:05:09 - "+c.core+" - "+want+"\n" {
				t.Errorf("SAM_Games.log %q", log)
			}
			if a := read(t, l.Root+"/tmp/ACTIVEGAME"); a != want+"\n" {
				t.Errorf("ACTIVEGAME %q", a)
			}
			if txt := read(t, l.Root+"/tmp/SAM_Game.txt"); txt != c.name+" ("+c.core+")\n" {
				t.Errorf("SAM_Game.txt %q", txt)
			}
			if g.Core != "mgls" || g.Path != p || g.Name != c.name {
				t.Errorf("the category and the MGL changed: %+v", g)
			}
			if c.pretty != "" && g.Pretty != c.pretty {
				t.Errorf("Pretty %q", g.Pretty)
			}
		})
	}
}

// A laserdisc launcher loads like any MRA; its setname has an attribute.
func TestLaunchLaserdisc(t *testing.T) {
	l, cmd, _ := newLauncher(t)
	p := "/media/fat/_Arcade/_Laserdisc Games/Dragon's Lair.mra"
	put(t, l.Root, p, `<misterromdescription>
  <setname same_dir="1">dlair</setname>
  <rbf>LaserdiscGames</rbf>
  <file type="s" index="0" delay="1" root="games" path="LaserdiscGames/lair.tar"/>
</misterromdescription>`)
	g, err := l.Launch(context.Background(), "laserdisc", p)
	if err != nil {
		t.Fatal(err)
	}
	if g.Name != "Dragon's Lair" || g.Pretty != "Laserdisc Arcade" || g.MuteTarget != "dlair" || cmd.Cmds[0] != "load_core "+p {
		t.Fatalf("%+v %v", g, cmd.Cmds)
	}
}

func TestLaunchAmiga(t *testing.T) {
	l, cmd, _ := newLauncher(t)
	l.AmigaPath = "/media/fat/games/Amiga"
	if _, err := l.Prepare("amiga", "Lotus"); err == nil {
		t.Fatal("launched without MegaAGS")
	}
	put(t, l.Root, l.AmigaPath+"/MegaAGS.hdf", "")
	put(t, l.Root, "/media/fat/_Computer/Amiga.mgl", "")
	g, err := l.Launch(context.Background(), "amiga", "Demo: State of the Art")
	if err != nil {
		t.Fatal(err)
	}
	if read(t, l.Root+l.AmigaPath+"/shared/ags_boot") != "State of the Art\n" ||
		cmd.Cmds[0] != "load_core /media/fat/_Computer/Amiga.mgl" || g.MuteTarget != "Amiga" ||
		read(t, l.Root+"/tmp/ACTIVEGAME") != "Demo: State of the Art\n" {
		t.Fatalf("%+v %v", g, cmd.Cmds)
	}
	os.Remove(l.Root + l.AmigaPath + "/shared/ags_boot")
	if err := l.Relaunch(g); err != nil || read(t, l.Root+l.AmigaPath+"/shared/ags_boot") != "State of the Art\n" {
		t.Fatal("relaunch did not rewrite ags_boot", err)
	}
}

func TestLaunchCD32(t *testing.T) {
	l, cmd, keys := newLauncher(t)
	put(t, l.Root, "/media/fat/_Console/Amiga CD32.mgl", "")
	cfg := strings.Repeat("x", 4000)
	put(t, l.Root, amigaCD32Cfg, cfg)
	rom := "/media/fat/games/AmigaCD32/Chaos Engine.chd"
	if _, err := l.Launch(context.Background(), "amigacd32", rom); err != nil {
		t.Fatal(err)
	}
	l.Wait()
	got := read(t, l.Root+amigaCD32Cfg)
	want := "../fat/games/AmigaCD32/Chaos Engine.chd"
	field := want + strings.Repeat("\x00", 108-len(want))
	if len(got) != 4000 || got[3100:3208] != field || got[:3100] != cfg[:3100] || got[3208:] != cfg[3208:] {
		t.Fatal("cfg patch wrong")
	}
	if cmd.Cmds[0] != "load_core /media/fat/_Console/Amiga CD32.mgl" || string(keys.got()) != string(seqCD32) {
		t.Fatal(cmd.Cmds, keys.got())
	}
}

func TestNeoGeoTitle(t *testing.T) {
	if NeoGeoTitle("/media/fat/games/NeoGeo/2020bba.neo") != "2020 Super Baseball (set 2)" {
		t.Fatal(NeoGeoTitle("/media/fat/games/NeoGeo/2020bba.neo"))
	}
	if NeoGeoTitle("/media/fat/games/NeoGeo/zip/2020bbh.zip/x.neo") != "2020 Super Baseball (set 3)" {
		t.Fatal("longest match")
	}
	l, _, _ := newLauncher(t)
	l.NeoGeoName = true
	g, _ := l.Prepare("neogeo", "/media/fat/games/NeoGeo/alpham2.neo")
	if g.Name != "Alpha Mission II" {
		t.Fatal(g.Name)
	}
}

func TestLaunchMutes(t *testing.T) {
	l, cmd, _ := newLauncher(t)
	cfg := filepath.Join(l.Root, "config")
	os.MkdirAll(cfg, 0o755)
	os.WriteFile(filepath.Join(cfg, "Volume.dat"), []byte{0x05}, 0o644)
	m := mounts.NewFake()
	l.Audio = &audio.Audio{ConfigDir: cfg, TmpDir: filepath.Join(l.Root, "samtmp"), Cmd: cmd, Mount: m}
	l.Mute = audio.Core
	if _, err := l.Launch(context.Background(), "snes", "/media/fat/games/SNES/a.sfc"); err != nil {
		t.Fatal(err)
	}
	if !m.Mounted(filepath.Join(cfg, "SNES_volume.cfg")) {
		t.Fatal(m.Binds)
	}
	l.Mute = audio.Global
	cmd.Cmds = nil
	l.Launch(context.Background(), "snes", "/media/fat/games/SNES/b.sfc")
	if !m.Mounted(filepath.Join(cfg, "Volume.dat")) {
		t.Fatal(m.Binds)
	}
	// The mute goes out before load_core, so the game never starts loud.
	if strings.Join(cmd.Cmds, "|") != "volume mute|load_core /tmp/SAM_Game.mgl" {
		t.Fatal(cmd.Cmds)
	}
}

func TestUnknownCore(t *testing.T) {
	l, _, _ := newLauncher(t)
	if _, err := l.Launch(context.Background(), "nope", "/x"); err == nil {
		t.Fatal("unknown core")
	}
}

// mainSim is Main: on load_core it restarts as a new process (a fork that
// lives a moment, then the new Main), unless it is hung.
type mainSim struct {
	mu    sync.Mutex
	pid   int
	fork  int // a passing fork's pid, shown once
	hung  bool
	looks int
}

func (m *mainSim) Send(cmd string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.hung {
		m.fork = m.pid + 1
		m.pid += 2
	}
	return nil // the FIFO took it either way
}

func (m *mainSim) Main() mister.MainState {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.looks++
	if m.fork != 0 {
		// The old Main and the new one overlap for a moment.
		m.fork = 0
		return mister.MainState{PID: m.pid, Count: 2}
	}
	return mister.MainState{PID: m.pid, Count: 1}
}

func TestLaunchVerify(t *testing.T) {
	l, _, _ := newLauncher(t)
	sim := &mainSim{pid: 100}
	l.Cmd, l.Verify, l.Main = sim, time.Second, sim.Main
	if _, err := l.Launch(context.Background(), "nes", "/media/fat/games/NES/a.nes"); err != nil {
		t.Fatalf("Main restarted, yet: %v", err)
	}
	// Same core again: same arguments, new pid.
	if _, err := l.Launch(context.Background(), "nes", "/media/fat/games/NES/b.nes"); err != nil {
		t.Fatalf("same core twice: %v", err)
	}
	sim.hung = true
	if _, err := l.Launch(context.Background(), "nes", "/media/fat/games/NES/c.nes"); !errors.Is(err, ErrNotLoaded) {
		t.Fatalf("hung Main: %v", err)
	}
	// A cancelled session doesn't wait out the timeout.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := l.Launch(ctx, "nes", "/media/fat/games/NES/c.nes"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled: %v", err)
	}
}

// The fork between the old Main and the new one must not count as the load:
// the new pid has to be seen twice.
func TestLaunchVerifySkipsTheFork(t *testing.T) {
	l, _, _ := newLauncher(t)
	sim := &mainSim{pid: 100}
	l.Cmd, l.Verify, l.Main = sim, time.Second, sim.Main
	if _, err := l.Launch(context.Background(), "nes", "/media/fat/games/NES/a.nes"); err != nil {
		t.Fatal(err)
	}
	// looks: before the send, the fork, the new Main twice.
	if sim.looks < 4 { // before, the overlap, the new Main twice
		t.Fatalf("accepted after %d looks", sim.looks)
	}
}

// A launch returns only once Main has loaded the game: its FIFO made again,
// then its reading done. A load_core sent while Main still loads hung it.
func TestWaitReadyForTheLoad(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "MiSTer_cmd")
	os.WriteFile(fifo, nil, 0o644)
	var mu sync.Mutex
	ticks := int64(0)
	busy := true
	l := &Launcher{
		FIFO: fifo,
		Main: func() mister.MainState { return mister.MainState{PID: 7, Count: 1} },
		IO: func(int) (int64, bool) {
			mu.Lock()
			defer mu.Unlock()
			if busy {
				ticks += 1 << 20
			}
			return ticks, true
		},
		ReadyWait: 10 * time.Second,
		Sleep:     func(ctx context.Context, d time.Duration) bool { time.Sleep(d / 20); return ctx.Err() == nil },
	}
	l.lastIno = mister.FIFOInode(fifo)
	go func() {
		time.Sleep(50 * time.Millisecond)
		os.WriteFile(fifo+".new", nil, 0o644) // a new inode, made while the old one exists
		os.Rename(fifo+".new", fifo)
		time.Sleep(300 * time.Millisecond)
		mu.Lock()
		busy = false
		mu.Unlock()
	}()
	start := time.Now()
	l.WaitReady(context.Background(), l.ReadyWait)
	if d := time.Since(start); d < 300*time.Millisecond || d > 5*time.Second {
		t.Fatalf("ready after %v", d)
	}
	if l.lastIno != 0 {
		t.Fatal("still pending")
	}
	// nothing pending: no wait
	start = time.Now()
	l.WaitReady(context.Background(), l.ReadyWait)
	if time.Since(start) > 10*time.Millisecond {
		t.Fatal("waited with nothing pending")
	}
}

// The device run: samd launch amiga "Hägar the Horrible (OCS)[en]" from a
// shell passed UTF-8, and AGS, which matches its Latin-1 listings byte for
// byte, stayed in its menu.
func TestLatin1AgsTitle(t *testing.T) {
	for in, want := range map[string]string{
		"Hägar the Horrible (OCS)[en]":    "H\xe4gar the Horrible (OCS)[en]",
		"H\xe4gar the Horrible (OCS)[en]": "H\xe4gar the Horrible (OCS)[en]",
		"Pinball Fantasies (AGA)[en]":     "Pinball Fantasies (AGA)[en]",
		"Picsou – Chasseur":               "Picsou – Chasseur",
	} {
		if got := latin1(in); got != want {
			t.Errorf("latin1(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNeoGeoRomsetLaunch(t *testing.T) {
	l, cmd, _ := newLauncher(t)
	l.NeoGeoName = true
	g := l.Root + "/media/fat/games/NeoGeo"
	os.MkdirAll(g, 0o755)
	os.WriteFile(g+"/romsets.xml", []byte(`<romsets><romset name="mslug" altname="Metal Slug - Super Vehicle-001"/><romset name="burningfh,brningfh" altname="Burning Fight (US)"/><romset name="zzznew" altname="A New Homebrew"/></romsets>`), 0o644)
	os.WriteFile(g+"/mslug.zip", []byte("x"), 0o644)
	if _, err := l.Launch(context.Background(), "neogeo", "/media/fat/games/NeoGeo/mslug.zip"); err != nil {
		t.Fatal(err)
	}
	mgl, _ := os.ReadFile(l.Root + "/tmp/SAM_Game.mgl")
	if !strings.Contains(string(mgl), `<rbf>_Console/NEOGEO</rbf>`) || !strings.Contains(string(mgl), `path="../../../../../media/fat/games/NeoGeo/mslug.zip"`) {
		t.Fatal(string(mgl))
	}
	if len(cmd.Cmds) == 0 || cmd.Cmds[0] != "load_core /tmp/SAM_Game.mgl" {
		t.Fatal(cmd.Cmds)
	}
	for path, want := range map[string]string{
		"/media/fat/games/NeoGeo/mslug.zip":            "Metal Slug - Super Vehicle-001", // romsets.xml first
		"/media/fat/games/NeoGeo/brningfh.zip":         "Burning Fight (US) (brningfh)",  // a later name, as Main shows it
		"/media/fat/games/NeoGeo/zzznew":               "A New Homebrew",                 // a folder set the table lacks
		"/media/fat/games/NeoGeo/Pack.zip/alpham2.neo": "Alpha Mission II",               // .neo: the built-in table
	} {
		pg, _ := l.Prepare("neogeo", path)
		if pg.Name != want {
			t.Errorf("%s: %q, want %q", path, pg.Name, want)
		}
	}
}

// SAM's MGL renames the GAMEBOY core to GBC: Main's config files follow.
func TestLaunchSetNameMuteTarget(t *testing.T) {
	l, _, _ := newLauncher(t)
	g, err := l.Launch(context.Background(), "gbc", "/media/fat/games/GAMEBOY/Tetris DX.gbc")
	l.Wait()
	if err != nil || g.MuteTarget != "GBC" {
		t.Fatalf("%+v %v", g, err)
	}
}

// Per-core RBF overrides from MiSTer_SAM.ini (<core>pathrbf / <core>rbf) control
// the <rbf> written into SAM_Game.mgl and the mute target for custom core names.
func TestLaunchCustomRBF(t *testing.T) {
	l, _, _ := newLauncher(t)
	l.PathRBF = map[string]string{"saturn": "_Unstable"}
	l.RBF = map[string]string{"saturn": "Saturn_Dual_20250501.rbf"}
	g, err := l.Launch(context.Background(), "saturn", "/media/fat/games/Saturn/Nights.chd")
	l.Wait()
	if err != nil {
		t.Fatal(err)
	}
	mgl := read(t, l.Root+"/tmp/SAM_Game.mgl")
	if !strings.Contains(mgl, "<rbf>_Unstable/Saturn_Dual_20250501</rbf>") {
		t.Fatalf("unexpected MGL:\n%s", mgl)
	}
	if g.MuteTarget != "Saturn_Dual" {
		t.Fatalf("MuteTarget = %q, want Saturn_Dual", g.MuteTarget)
	}
}
