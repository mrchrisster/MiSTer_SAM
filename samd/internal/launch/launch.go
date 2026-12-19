// Package launch starts a picked game on MiSTer, as main's load_core does:
// it writes /tmp/SAM_Game.mgl (or uses the game's own MRA/MGL), mutes,
// records the game for other tools and sends load_core to Main. The BIOS
// skip key presses run in the background until the session cancels them.
package launch

import (
	"context"
	"errors"
	"fmt"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/neogeo"
	"html"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/audio"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/cores"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/index"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mister"
)

// ErrUnavailable means the core cannot run on this MiSTer (missing pack or
// config); the caller drops it from the corelist, as main does.
var ErrUnavailable = errors.New("core unavailable")

// ErrGame means this one game cannot be launched here (a CD32 disc with
// no launcher of its own); the caller leaves it out and picks another.
var ErrGame = errors.New("game unavailable")

// ErrNotLoaded means Main took load_core but never restarted into the new
// core: Main is hung or ignoring commands. The device run found Main stuck
// at 100% CPU while SAM kept "launching" games into it all night.
var ErrNotLoaded = errors.New("Main did not load the core")

// ErrMainHung is ErrNotLoaded with Main never restarting and the command
// still unread in its FIFO: it is stuck, and every further command waits.
var ErrMainHung = fmt.Errorf("%w: MiSTer Main is not responding (it does not read its commands; restart the MiSTer)", ErrNotLoaded)

// Keys presses keyboard keys on MiSTer by scan code (main's mbc raw_seq :XX).
type Keys interface {
	Press(ctx context.Context, code byte) error
}

// Mbc presses keys through the mbc helper SAM ships.
type Mbc struct{ Path string }

func (m Mbc) Press(ctx context.Context, code byte) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, m.Path, "raw_seq", fmt.Sprintf(":%02X", code)).Run()
}

// Game is what was launched; hooks (tty2oled, BGM, the monitor) read it.
type Game struct {
	Core       string // SAM core id
	Pretty     string // core display name
	Name       string // game display name
	Path       string // ROM, MRA or MGL path; empty for Amiga
	TTYCore    string // tty2oled picture name
	MuteTarget string // the <name>_volume.cfg stem for mute=core
	Cmd        string // the command sent to Main
	MainPID    int    // the Main that loaded it, when the launch was checked
	// System and File are what the game is, for the game log (SAM_Games.log,
	// SAM_Game.txt, ACTIVEGAME) that the Monitor and the Echo find covers
	// by: the core it runs on and its own file. Empty: Core and Path. Set
	// for mgls, whose Core is SAM's category and whose Path is the MGL.
	System  string
	File    string
	agsBoot string
	// ags_current as it was before ags_boot was written (agsStamp; "" when
	// missing): AmigaVision rewrites it as it boots the game (Started).
	agsBefore string
	pick      string // the path Launch was given (Amiga: the title)
	cd32MGL   string // the game's own AmigaVision CD32 launcher
}

// Launcher holds what load_core reads from the ini and the system.
type Launcher struct {
	Root       string // path prefix for tests
	StateDir   string // /tmp: SAM_Game.mgl, SAM_Game.txt, SAM_Games.log, ACTIVEGAME
	Cmd        mister.Commander
	Audio      *audio.Audio // nil: never mute
	Mute       audio.Mode
	Keys       Keys
	SkipBIOS   bool              // ini skipmessage
	SkipTime   time.Duration     // ini skiptime
	AmigaPath  string            // MegaAGS/AmigaVision folder
	AmigaCore  string            // minimig rbf, used when _Computer/Amiga.mgl is missing
	PathRBF    map[string]string // ini <core>pathrbf / pathrbf_<core> overrides
	RBF        map[string]string // ini <core>rbf / rbf_<core> overrides
	AgsWait    time.Duration     // Started's wait for AmigaVision; default AgsWait
	NeoGeoName bool              // ini useneogeotitles
	Now        func() time.Time
	Sleep      func(ctx context.Context, d time.Duration) bool
	Log        func(format string, a ...any)

	// Verify, when set, is how long to wait after load_core for Main to
	// restart. Main re-executes itself (a double fork) for every core, so a
	// new Main pid, seen on two looks in a row (past the forks in between),
	// proves the load. /tmp/CORENAME is not used: Main writes it only after
	// the core's BIOS and ROMs are loaded, seconds late on big games.
	Verify time.Duration
	Main   func() mister.MainState // required with Verify

	// After the restart, Main still loads the game: the MGL's file after
	// its delay, a NeoGeo set or a CD image. A load_core sent
	// then hung Main on the device (next pressed twice in a second). So a
	// launch returns, and the menu is sent, only once Main is ready: its
	// FIFO made again (its main loop runs), the MGL delay past, and its
	// down. Up to ReadyWait (default 30 s).
	FIFO string // default /dev/MiSTer_cmd
	// reading done (rchar). Main's CPU says nothing: its loop spins at
	// 100 % of a core even idle on the menu.
	IO        func(pid int) (int64, bool) // Main's bytes read; nil: not checked
	ReadyWait time.Duration
	lastIno   uint64 // the FIFO the last load_core went into; 0: Main ready
	readyMu   sync.Mutex
	muteMu    sync.Mutex

	wg sync.WaitGroup
}

func (l *Launcher) state(name string) string {
	dir := l.StateDir
	if dir == "" {
		dir = "/tmp"
	}
	return filepath.Join(l.Root+dir, name)
}

func (l *Launcher) logf(format string, a ...any) {
	if l.Log != nil {
		l.Log(format, a...)
	}
}

func (l *Launcher) sleep(ctx context.Context, d time.Duration) bool {
	if l.Sleep != nil {
		return l.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (l *Launcher) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func stem(p string) string {
	b := filepath.Base(p)
	return strings.TrimSuffix(b, filepath.Ext(b))
}

var (
	rbfRe   = regexp.MustCompile(`<rbf>([^<]+)</rbf>`)
	rbfDate = regexp.MustCompile(`_\d{8}$`)
	// <setname same_dir="1">X</setname> too
	mglSetname = regexp.MustCompile(`<setname[^>]*>([^<]*)</setname>`)
	notAlnum   = regexp.MustCompile(`[^[:alnum:]]`)
	cntrl      = regexp.MustCompile(`[[:cntrl:]]`)
)

// core looks up a SAM core with any per-core RBF overrides from the ini applied.
func (l *Launcher) core(id string) (cores.Core, bool) {
	c, ok := cores.Get(id)
	if !ok {
		return c, false
	}
	return c.WithRBF(l.PathRBF[c.ID], l.RBF[c.ID]), true
}

// Prepare works out the game and the command without side effects on Main.
func (l *Launcher) Prepare(core, path string) (Game, error) {
	c, ok := l.core(core)
	if !ok {
		return Game{}, fmt.Errorf("launch: unknown core %q", core)
	}
	g := Game{Core: c.ID, Pretty: c.Pretty, Path: path, pick: path}
	switch c.Kind() {
	case cores.KindMRA:
		return l.prepareMRA(g, path)
	case cores.KindOwnMGL:
		if c.ID == "mgls" && strings.HasSuffix(strings.ToLower(path), ".mra") {
			// an arcade favourite (a link to an MRA) in mgls_dirs: loaded
			// as Main's menu loads it, through the link
			g, err := l.prepareMRA(g, path)
			g.System, g.Pretty = "arcade", arcadePretty()
			return g, err
		}
		if !exists(l.Root + path) {
			return g, fmt.Errorf("launch: %s: %w", path, os.ErrNotExist)
		}
		g.Name = stem(path)
		// The mute target is Main's name for the core (its config files'
		// stem): X68000, not x68k.
		g.TTYCore, g.MuteTarget = c.ID, c.LaunchName
		if g.MuteTarget == "" {
			g.MuteTarget = c.ID
		}
		data, _ := os.ReadFile(l.Root + path)
		if c.ID == "mgls" {
			if m := rbfRe.FindSubmatch(data); m != nil {
				rbf := filepath.Base(strings.TrimSpace(string(m[1])))
				rbf, _, _ = strings.Cut(rbf, ".")
				// Genesis_20240101.rbf is the core Genesis.
				g.TTYCore, g.MuteTarget = rbf, rbfDate.ReplaceAllString(rbf, "")
			}
		}
		// An MGL's setname renames the core in Main (X68K-Genpei_Toumaden),
		// and with it the core's config files.
		if m := mglSetname.FindSubmatch(data); m != nil {
			if set := strings.TrimSpace(string(m[1])); set != "" {
				g.MuteTarget = set
			}
		}
		if c.ID != "mgls" {
			g.Name = strings.ReplaceAll(g.Name, "_", " ")
		} else {
			l.mglGame(&g, data)
		}
		g.Cmd = "load_core " + path
	case cores.KindAmiga:
		if !exists(l.Root+l.AmigaPath+"/MegaAGS.hdf") && !exists(l.Root+l.AmigaPath+"/AmigaVision.hdf") {
			return g, fmt.Errorf("launch: MegaAGS/AmigaVision not found: %w", ErrUnavailable)
		}
		if path == "" {
			return g, fmt.Errorf("launch: no Amiga game")
		}
		g.Name, g.Path = path, ""
		g.agsBoot = strings.ReplaceAll(path, "Demo: ", "")
		g.TTYCore, g.MuteTarget = "Minimig", "Minimig"
		if mgl := "/media/fat/_Computer/Amiga.mgl"; exists(l.Root + mgl) {
			g.Cmd, g.MuteTarget = "load_core "+mgl, "Amiga"
		} else if l.AmigaCore != "" {
			g.Cmd = "load_core " + l.AmigaCore
		} else {
			return g, fmt.Errorf("launch: no Minimig core: %w", ErrUnavailable)
		}
	case cores.KindAmigaCD32:
		g.Name = stem(path)
		g.TTYCore = c.TTYPic
		switch cores.DetectCD32(l.Root) {
		case cores.CD32Current:
			return l.prepareCD32(g)
		case cores.CD32None:
			return g, fmt.Errorf("launch: AmigaVision CD32 not installed (neither %s nor %s): %w", cores.CD32GamesDir, cores.CD32LegacyMGL, ErrUnavailable)
		}
		// legacy: as main, the disc patched into AmigaCD32.cfg
		if !exists(l.Root + amigaCD32Cfg) {
			return g, fmt.Errorf("launch: %s missing: %w", amigaCD32Cfg, ErrUnavailable)
		}
		g.MuteTarget = "amigacd32"
		g.Cmd = "load_core " + cores.CD32LegacyMGL
	default:
		g.Name = stem(path)
		if c.ID == "neogeo" && l.NeoGeoName {
			if neogeo.IsSetPath(path) {
				// a romset zip or folder: the title Main's browser shows
				if set, ok := neogeo.For(l.Root, path).Lookup(neogeo.SetName(path)); ok {
					g.Name = set.Title
				}
			}
			if g.Name == stem(path) {
				if t := NeoGeoTitle(path); t != "" {
					g.Name = t
				}
			}
		}
		// SAM's MGL renames the core to its SetName (GBC on the GAMEBOY
		// core), and Main names the config files after it.
		g.TTYCore, g.MuteTarget = c.TTYPic, c.LaunchName
		if c.SetName != "" {
			g.MuteTarget = c.SetName
		}
		g.Cmd = "load_core " + l.StateDir + "/SAM_Game.mgl"
		if l.StateDir == "" {
			g.Cmd = "load_core /tmp/SAM_Game.mgl"
		}
	}
	return g, nil
}

// prepareMRA loads an arcade game's .mra directly.
func (l *Launcher) prepareMRA(g Game, path string) (Game, error) {
	g.Path = cntrl.ReplaceAllString(path, "")
	data, err := os.ReadFile(l.Root + g.Path)
	if err != nil {
		return g, fmt.Errorf("launch: MRA: %w", err)
	}
	g.Name = strings.TrimSuffix(filepath.Base(g.Path), filepath.Ext(g.Path))
	// <setname same_dir="1">dlair</setname> (the LaserdiscGames
	// MRAs) names the core in Main as a bare <setname> does.
	if m := mglSetname.FindSubmatch(data); m != nil {
		g.TTYCore = notAlnum.ReplaceAllString(string(m[1]), "")
	}
	g.MuteTarget = g.TTYCore
	if g.MuteTarget == "" {
		g.MuteTarget = g.Name
	}
	g.Cmd = "load_core " + g.Path
	return g, nil
}

var (
	mglFile = regexp.MustCompile(`<file\b[^>]*?\bpath\s*=\s*"([^"]*)"`)
)

func arcadePretty() string {
	c, _ := cores.Get("arcade")
	return c.Pretty
}

// mglGame works out what an mgls MGL plays, as if SAM had launched the game
// itself: the core from its <rbf> (System, and Pretty for the status and
// log), the game's own file from its <file path> (File). Main reads a
// relative path from the core's games folder, so "../../../../../media/
// fat/games/NES/x.nes" (SAM's and Favorites' form) is that absolute path,
// and a bare "x.nes" is looked up in the core's game folders on every
// drive. A file that can't be found leaves the MGL's own path; an MGL with
// no <file> (a core or a DOS launcher) only gets its core.
func (l *Launcher) mglGame(g *Game, data []byte) {
	rbf := ""
	if m := rbfRe.FindSubmatch(data); m != nil {
		rbf = string(m[1])
	}
	set := ""
	if m := mglSetname.FindSubmatch(data); m != nil {
		set = strings.TrimSpace(string(m[1]))
	}
	file := ""
	if m := mglFile.FindSubmatch(data); m != nil {
		file = strings.TrimSpace(html.UnescapeString(string(m[1])))
	}
	g.System = cores.ForMGL(rbf, set, file)
	if c, ok := cores.Get(g.System); ok {
		g.Pretty = c.Pretty
	}
	if file == "" {
		return
	}
	isFile := func(p string) bool {
		// a game inside a zip (".../@NES 2022.zip/1 US/Duck Hunt.nes"), as
		// the core's own game lists log it: the zip must be a file
		if i := strings.Index(strings.ToLower(p), ".zip/"); i >= 0 {
			p = p[:i+4]
		}
		st, err := os.Stat(l.Root + p)
		return err == nil && !st.IsDir()
	}
	var tries []string
	switch {
	case strings.HasPrefix(file, "/"):
		tries = []string{path.Clean(file)}
	case strings.HasPrefix(file, "../"):
		// from any games folder: enough ../ reach the root
		tries = []string{path.Clean("/media/fat/games/" + rbfHome(rbf) + "/" + file)}
	default:
		if s, err := index.Lookup(g.System); err == nil {
			for _, d := range (index.Scanner{Root: l.Root}).Folders(s, false) {
				tries = append(tries, path.Join(d, file))
			}
		}
		tries = append(tries, path.Join("/media/fat/games", rbfHome(rbf), file))
	}
	for _, p := range tries {
		if isFile(p) {
			g.File = p
			return
		}
	}
	l.logf("%s: %s not found, logged as the MGL", g.Path, file)
}

// rbfHome is the games folder Main gives a core file with no other name
// for it: the file's name without folder and date.
func rbfHome(rbf string) string {
	b := strings.TrimSpace(rbf)
	if i := strings.LastIndexAny(b, `/\`); i >= 0 {
		b = b[i+1:]
	}
	b = strings.TrimSuffix(strings.TrimSuffix(b, ".rbf"), ".RBF")
	return rbfDate.ReplaceAllString(b, "")
}

const amigaCD32Cfg = "/media/fat/config/AmigaCD32.cfg"

// cd32Disc finds the disc path in a Minimig config: "../fat/games/
// AmigaCD32/X.chd", relative to /media/fat, so /media/fat/games/....
var cd32Disc = regexp.MustCompile(`(?i)\.\./[^\x00]+?\.(?:chd|cue|iso)`)

// prepareCD32 launches a disc through its own AmigaVision launcher, as the
// MiSTer menu does: load_core on the MGL, whose setname picks the config
// that names the disc. Nothing of AmigaVision's is written, and no key is
// pressed: the game boots by itself. The game recorded stays the disc
// (ACTIVEGAME, status), which the Monitor and the Echo find covers by.
func (l *Launcher) prepareCD32(g Game) (Game, error) {
	mgl, ok := cores.CD32Launchers(l.Root)[cores.CD32Key(g.Path)]
	if !ok {
		return g, fmt.Errorf("launch: no launcher %s/%s.mgl for this disc: %w", cores.CD32GamesDir, stem(g.Path), ErrGame)
	}
	data, err := os.ReadFile(l.Root + mgl)
	if err != nil {
		return g, fmt.Errorf("launch: %w: %w", err, ErrGame)
	}
	// The setname renames the core (CD32-Alien Breed - Towe (1994): cut
	// short, so read, never derived) and names its config and volume files.
	set := ""
	if m := mglSetname.FindSubmatch(data); m != nil {
		set = strings.TrimSpace(string(m[1]))
	}
	if set == "" {
		return g, fmt.Errorf("launch: %s has no setname: %w", mgl, ErrGame)
	}
	cfg := "/media/fat/config/" + set + ".cfg"
	conf, err := os.ReadFile(l.Root + cfg)
	if err != nil {
		return g, fmt.Errorf("launch: %s missing for %s: %w", cfg, mgl, ErrGame)
	}
	// The disc the launcher really loads must be there: a list holding a
	// copy elsewhere (USB) would boot the launcher into an empty drive.
	if m := cd32Disc.Find(conf); m != nil {
		disc := "/media/" + strings.TrimPrefix(string(m), "../")
		if !exists(l.Root + disc) {
			return g, fmt.Errorf("launch: %s loads %s, which is missing: %w", mgl, disc, ErrGame)
		}
		g.Path = disc
	}
	g.cd32MGL = mgl
	g.MuteTarget = set
	g.Cmd = "load_core " + mgl
	return g, nil
}

// NeoGeoTitle returns the English title for a Neo Geo set: an exact set
// name match on the file or folder name first, then the longest set name
// contained in the path (main took whichever matched first in hash order).
func NeoGeoTitle(path string) string {
	if t, ok := neoGeoTitles[strings.ToLower(stem(path))]; ok {
		return t
	}
	best := ""
	for k := range neoGeoTitles {
		if len(k) > len(best) && strings.Contains(path, k) {
			best = k
		}
	}
	return neoGeoTitles[best]
}

// MuteMode is the mute the next launch applies; SetMute changes it while
// a session runs (the controller's mute key).
func (l *Launcher) MuteMode() audio.Mode {
	l.muteMu.Lock()
	defer l.muteMu.Unlock()
	return l.Mute
}

func (l *Launcher) SetMute(m audio.Mode) {
	l.muteMu.Lock()
	l.Mute = m
	l.muteMu.Unlock()
}

// Launch starts the game. Background key presses stop when ctx ends; call
// Wait before exiting.
func (l *Launcher) Launch(ctx context.Context, core, path string) (Game, error) {
	g, err := l.Prepare(core, path)
	if err != nil {
		return g, err
	}
	if g.agsBoot != "" {
		g.agsBefore = l.agsStamp()
		if g.agsBefore == "" {
			// Deleted since samd last saw it: AmigaVision removes it for a
			// title it can't boot. Compare with what it was then, or a reload
			// after such a launch (or the next Amiga game) can't tell.
			g.agsBefore = agsLastSeen(l.Root + l.AmigaPath)
		}
	}
	if err := l.stage(g); err != nil {
		return g, err
	}
	if l.Audio != nil {
		mode := l.MuteMode()
		if mode == audio.Global {
			if err := l.Audio.MuteGlobal(); err != nil {
				l.logf("mute global: %v", err)
			}
		} else if mode != audio.Off && g.MuteTarget != "" {
			if err := l.Audio.Mute(mode, g.MuteTarget); err != nil {
				l.logf("mute %s: %v", g.MuteTarget, err)
			}
		}
		if err := l.Audio.Settle(mode); err != nil {
			l.logf("settle sound: %v", err)
		}
	}
	l.record(g)
	beforePID := 0
	if l.Main != nil {
		beforePID = l.Main().PID
	}
	ino := mister.FIFOInode(l.fifo())
	if err := l.Cmd.Send(g.Cmd); err != nil {
		return g, err
	}
	l.readyMu.Lock()
	l.lastIno = ino
	l.readyMu.Unlock()
	pid, err := l.verify(ctx, beforePID)
	if err != nil {
		return g, err
	}
	g.MainPID = pid
	if pid != 0 {
		l.WaitReady(ctx, l.ReadyWait)
	}
	l.afterLaunch(ctx, g)
	return g, nil
}

// verify waits until Main has restarted: one live Main, with a new pid,
// seen on two polls in a row (the old Main and the new one overlap while
// the core loads). It returns the new pid. With no Main found before the
// load there is nothing to compare and the load is trusted.
func (l *Launcher) verify(ctx context.Context, beforePID int) (int, error) {
	if l.Verify <= 0 || l.Main == nil || beforePID == 0 {
		return 0, nil
	}
	const step = 250 * time.Millisecond
	seen := 0
	for waited := time.Duration(0); ; waited += step {
		switch m := l.Main(); {
		case !m.Settled() || m.PID == beforePID:
			seen = 0
		case m.PID == seen:
			return m.PID, nil
		default:
			seen = m.PID
		}
		if waited >= l.Verify {
			if l.hung(beforePID) {
				return 0, ErrMainHung
			}
			return 0, fmt.Errorf("%w within %v", ErrNotLoaded, l.Verify)
		}
		if !l.sleep(ctx, step) {
			return 0, ctx.Err()
		}
	}
}

// hung: the Main we sent load_core to is still the one running and has
// not read its FIFO: a healthy Main reads a command at once.
func (l *Launcher) hung(pid int) bool {
	if l.IO == nil || l.Main().PID != pid {
		return false
	}
	return mister.FIFOPending(l.fifo()) > 0
}

func (l *Launcher) fifo() string {
	if l.FIFO != "" {
		return l.FIFO
	}
	return l.Root + mister.DefaultCmdPath
}

// WaitReady waits until the Main the last launch started has finished
// loading (see ReadyWait), at most max; at once if nothing is pending.
func (l *Launcher) WaitReady(ctx context.Context, max time.Duration) {
	l.readyMu.Lock()
	ino := l.lastIno
	l.readyMu.Unlock()
	if ino == 0 || l.Main == nil || max <= 0 {
		return
	}
	const step = 250 * time.Millisecond
	start := time.Now()
	left := func() bool { return time.Since(start) < max }
	// the new Main's main loop: it makes its own FIFO
	for left() {
		if n := mister.FIFOInode(l.fifo()); n != 0 && n != ino {
			break
		}
		if !l.sleep(ctx, step) {
			return
		}
	}
	// the MGL's file comes after its delay (2 s at most in the core table)
	if !l.sleep(ctx, 2*time.Second) {
		return
	}
	// then the file loads: wait until Main reads under 128 KB in half a
	// second, twice: on the device loads read 350 KB to 7.5 MB a half
	// second, idle and a playing CD core 56 KB at most
	if l.IO != nil {
		calm := 0
		for left() && calm < 2 {
			pid := l.Main().PID
			a, ok1 := l.IO(pid)
			if !l.sleep(ctx, 500*time.Millisecond) {
				return
			}
			b, ok2 := l.IO(pid)
			if !ok1 || !ok2 || b-a < 128<<10 {
				calm++
			} else {
				calm = 0
			}
		}
	}
	if !left() {
		l.logf("Main still busy loading after %v; going on", max)
	}
	l.readyMu.Lock()
	if l.lastIno == ino {
		l.lastIno = 0
	}
	l.readyMu.Unlock()
}

// LaunchPath is what Launch was given for this game, to launch it again:
// the file, or an Amiga game's title.
func (g Game) LaunchPath() string {
	if g.pick != "" {
		return g.pick
	}
	return g.Path
}

// ErrNotStarted means the core loaded but the game never came up: an
// AmigaVision launch whose Amiga stayed on the Kickstart "insert disk"
// screen (Dec 13, Carrier Command: the hard drive not found, intermittent;
// the floppy animation there keeps the static screen check from seeing it).
var ErrNotStarted = errors.New("did not start")

// AgsWait is how long Started gives AmigaVision to start the game after the
// launch returned (Main restarted and ready). On the device it wrote
// ags_current 4 s and 13 s after load_core.
const AgsWait = 20 * time.Second

// Started waits until a launched game has really started, as far as samd
// can tell, and returns ErrNotStarted if it did not. Only AmigaVision says
// so: it rewrites games/Amiga/shared/ags_current with the title it boots,
// so an ags_current unchanged since before ags_boot was written means the
// Amiga never got to AmigaVision. A deleted one is no start either: AmigaVision
// removes it when it can't boot the title (seen on the device, Dec 14), and
// may do so on its way to writing the new one, so it is waited for.
// Any other game, and a setup where
// ags_current never appears (nothing to go by), pass at once or at the
// deadline. A cancelled ctx (the game's turn ended) passes too.
func (l *Launcher) Started(ctx context.Context, g Game) error {
	if g.agsBoot == "" {
		return nil
	}
	wait := l.AgsWait
	if wait <= 0 {
		wait = AgsWait
	}
	deadline := l.now().Add(wait)
	for {
		now := l.agsStamp()
		if now != "" && now != g.agsBefore {
			return nil
		}
		if !l.now().Before(deadline) {
			if now == "" && g.agsBefore == "" {
				// Never written, before or since: this AmigaVision (or
				// MegaAGS) may not write it at all.
				l.logf("amiga: no %s/shared/ags_current; can't tell whether %s started", l.AmigaPath, g.Name)
				return nil
			}
			return fmt.Errorf("amiga: AmigaVision did not start %s: %w", g.Name, ErrNotStarted)
		}
		if !l.sleep(ctx, time.Second) {
			return nil
		}
	}
}

// agsStamp is ags_current's modification time and size, "" when missing.
// Compared for equality only: a MiSTer without a clock module runs in 1970
// until NTP sets the time, so "newer than ags_boot" could be wrong.
func (l *Launcher) agsStamp() string {
	st, err := os.Stat(filepath.Join(l.Root+l.AmigaPath, "shared", "ags_current"))
	if err != nil {
		return ""
	}
	stamp := fmt.Sprintf("%d %d", st.ModTime().UnixNano(), st.Size())
	agsMu.Lock()
	agsSeen[l.Root+l.AmigaPath] = stamp
	agsMu.Unlock()
	return stamp
}

// agsSeen is the last ags_current stamp seen, per AmigaVision folder, for the
// daemon's whole run (a launcher lives one session).
var (
	agsMu   sync.Mutex
	agsSeen = map[string]string{}
)

func agsLastSeen(dir string) string {
	agsMu.Lock()
	defer agsMu.Unlock()
	return agsSeen[dir]
}

// Relaunch loads the same game again, used when the user plays a game that
// was muted per core: the core has to reload to pick up its real volume.
func (l *Launcher) Relaunch(g Game) error {
	if g.agsBoot != "" {
		if err := l.writeAgsBoot(g.agsBoot); err != nil {
			return err
		}
	}
	return l.Cmd.Send(g.Cmd)
}

// stage writes what Main will read before load_core is sent.
func (l *Launcher) stage(g Game) error {
	c, _ := l.core(g.Core)
	switch c.Kind() {
	case cores.KindROM:
		mgl := l.state("SAM_Game.mgl")
		if st, err := os.Stat(mgl); err == nil && st.Size() > 0 {
			os.Rename(mgl, l.state("SAM_game.previous.mgl"))
		}
		return writeFile(mgl, []byte(c.MGL(g.Path)))
	case cores.KindOwnMGL:
		if g.Core == "mgls" && !strings.HasSuffix(strings.ToLower(g.Path), ".mra") {
			data, err := os.ReadFile(l.Root + g.Path)
			if err != nil {
				return err
			}
			return writeFile(l.state("SAM_Game.mgl"), data)
		}
	case cores.KindAmiga:
		return l.writeAgsBoot(g.agsBoot)
	case cores.KindAmigaCD32:
		if g.cd32MGL != "" {
			return nil // the launcher's own config names the disc
		}
		return patchCD32(l.Root+amigaCD32Cfg, g.Path)
	}
	return nil
}

func (l *Launcher) writeAgsBoot(title string) error {
	dir := l.Root + l.AmigaPath + "/shared"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "ags_boot"), []byte(latin1(title)+"\n"), 0o644)
}

// latin1 turns a title typed or passed as UTF-8 ("Hägar", from a shell or
// a script) into the Latin-1 bytes of AmigaVision's listings, which AGS
// matches byte for byte. A title read from the listings is not valid UTF-8
// where it has accents, and passes unchanged, as does plain ASCII and
// anything outside Latin-1.
func latin1(s string) string {
	if !utf8.ValidString(s) {
		return s
	}
	b := make([]byte, 0, len(s))
	for _, r := range s {
		if r > 0xff {
			return s
		}
		b = append(b, byte(r))
	}
	return string(b)
}

// patchCD32 puts the disc path into AmigaCD32.cfg: 108 bytes at offset 3100,
// relative to /media, zero padded, as main's dd commands do.
func patchCD32(cfg, rompath string) error {
	p := strings.TrimPrefix(strings.TrimPrefix(rompath, "/media"), "/")
	if !strings.HasPrefix(p, "../") {
		p = "../" + p
	}
	if len(p) > 108 {
		return fmt.Errorf("launch: CD32 path longer than 108 bytes: %s", p)
	}
	field := make([]byte, 108)
	copy(field, p)
	f, err := os.OpenFile(cfg, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	if _, err := f.WriteAt(field, 3100); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// writeFile replaces p through a temp file, so Main never reads half an MGL.
func writeFile(p string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// record writes the files PlayLog, Zaparoo and SAM's own tools read.
func (l *Launcher) record(g Game) {
	target, core := g.Path, g.Core
	if g.File != "" {
		target = g.File
	}
	if g.System != "" {
		core = g.System
	}
	if target == "" {
		target = g.Name
	}
	if f, err := os.OpenFile(l.state("SAM_Games.log"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644); err == nil {
		fmt.Fprintf(f, "%s - %s - %s\n", l.now().Format("15:04:05"), core, target)
		f.Close()
	}
	writeFile(l.state("SAM_Game.txt"), []byte(fmt.Sprintf("%s (%s)\n", g.Name, core)))
	writeFile(l.state("ACTIVEGAME"), []byte(target+"\n"))
}

// Key sequences, from main's skipmessage, skipmessage_ao486 and the CD32
// post-launch hook.
var (
	seqDefault       = []byte{0x31, 0x31}                               // N twice
	seqIntellivision = []byte{0x1C, 0x02, 0x1C, 0x02, 0x1C, 0x03, 0x1C} // Enter/1/2
	seqAO486         = []byte{0x02, 0x22, 0x1C, 0x19, 0x32, 0x3B}       // 1 G Enter P M F1
	seqCD32          = []byte{0x30}                                     // B
)

// Skip returns the keys pressed after launch and the wait before the first.
func (l *Launcher) Skip(g Game) (time.Duration, []byte) {
	c, _ := cores.Get(g.Core)
	switch {
	case g.Core == "ao486":
		return l.SkipTime, seqAO486
	case g.Core == "amigacd32" && g.cd32MGL != "":
		return 0, nil // a per-game launcher boots the disc by itself
	case g.Core == "amigacd32":
		return 10 * time.Second, seqCD32
	case !l.SkipBIOS || !c.SkipBIOS:
		return 0, nil
	case g.Core == "intellivision":
		return l.SkipTime, seqIntellivision
	}
	return l.SkipTime, seqDefault
}

func (l *Launcher) afterLaunch(ctx context.Context, g Game) {
	wait, seq := l.Skip(g)
	if len(seq) == 0 || l.Keys == nil {
		return
	}
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		if !l.sleep(ctx, wait) {
			return
		}
		for i, k := range seq {
			if i > 0 && !l.sleep(ctx, time.Second) {
				return
			}
			if err := l.Keys.Press(ctx, k); err != nil {
				if ctx.Err() != nil {
					return // the game ended first (stop, next, takeover)
				}
				l.logf("skip key %02X: %v", k, err)
				return
			}
		}
	}()
}

// Wait blocks until background key presses have finished or been cancelled.
func (l *Launcher) Wait() { l.wg.Wait() }
