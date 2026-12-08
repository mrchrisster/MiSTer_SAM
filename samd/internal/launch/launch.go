// Package launch starts a picked game on MiSTer, as main's load_core does:
// it writes /tmp/SAM_Game.mgl (or uses the game's own MRA/MGL), mutes,
// records the game for other tools and sends load_core to Main. The BIOS
// skip key presses run in the background until the session cancels them.
package launch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/audio"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/cores"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mister"
)

// ErrUnavailable means the core cannot run on this MiSTer (missing pack or
// config); the caller drops it from the corelist, as main does.
var ErrUnavailable = errors.New("core unavailable")

// ErrNotLoaded means Main took load_core but never restarted into the new
// core: Main is hung or ignoring commands. The device run found Main stuck
// at 100% CPU while SAM kept "launching" games into it all night.
var ErrNotLoaded = errors.New("Main did not load the core")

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
	agsBoot    string
}

// Launcher holds what load_core reads from the ini and the system.
type Launcher struct {
	Root       string // path prefix for tests
	StateDir   string // /tmp: SAM_Game.mgl, SAM_Game.txt, SAM_Games.log, ACTIVEGAME
	Cmd        mister.Commander
	Audio      *audio.Audio // nil: never mute
	Mute       audio.Mode
	Keys       Keys
	SkipBIOS   bool          // ini skipmessage
	SkipTime   time.Duration // ini skiptime
	AmigaPath  string        // MegaAGS/AmigaVision folder
	AmigaCore  string        // minimig rbf, used when _Computer/Amiga.mgl is missing
	NeoGeoName bool          // ini useneogeotitles
	Now        func() time.Time
	Sleep      func(ctx context.Context, d time.Duration) bool
	Log        func(format string, a ...any)

	// Verify, when set, is how long to wait after load_core for Main to
	// restart. Main re-execs itself for every core and rewrites
	// /tmp/CORENAME on start, so a newer CORENAME means the load happened.
	Verify   time.Duration
	CoreName string // default <Root>/tmp/CORENAME
	// MainPID, if set, finds Main's pid. Main re-executes itself for every
	// core, so a new pid (seen twice, past the fork in between) proves the
	// load sooner than CORENAME, which Main writes only once the core's
	// BIOS and ROMs are up.
	MainPID func() int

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
	setnameRe = regexp.MustCompile(`<setname>([^<]*)</setname>`)
	rbfRe     = regexp.MustCompile(`<rbf>([^<]+)</rbf>`)
	notAlnum  = regexp.MustCompile(`[^[:alnum:]]`)
	cntrl     = regexp.MustCompile(`[[:cntrl:]]`)
)

// Prepare works out the game and the command without side effects on Main.
func (l *Launcher) Prepare(core, path string) (Game, error) {
	c, ok := cores.Get(core)
	if !ok {
		return Game{}, fmt.Errorf("launch: unknown core %q", core)
	}
	g := Game{Core: c.ID, Pretty: c.Pretty, Path: path}
	switch c.Kind() {
	case cores.KindMRA:
		g.Path = cntrl.ReplaceAllString(path, "")
		data, err := os.ReadFile(l.Root + g.Path)
		if err != nil {
			return g, fmt.Errorf("launch: MRA: %w", err)
		}
		g.Name = strings.TrimSuffix(filepath.Base(g.Path), ".mra")
		if m := setnameRe.FindSubmatch(data); m != nil {
			g.TTYCore = notAlnum.ReplaceAllString(string(m[1]), "")
		}
		g.MuteTarget = g.TTYCore
		if g.MuteTarget == "" {
			g.MuteTarget = g.Name
		}
		g.Cmd = "load_core " + g.Path
	case cores.KindOwnMGL:
		if !exists(l.Root + path) {
			return g, fmt.Errorf("launch: %s: %w", path, os.ErrNotExist)
		}
		g.Name = stem(path)
		g.TTYCore, g.MuteTarget = c.ID, c.ID
		if c.ID == "mgls" {
			data, _ := os.ReadFile(l.Root + path)
			if m := rbfRe.FindSubmatch(data); m != nil {
				rbf := filepath.Base(strings.TrimSpace(string(m[1])))
				rbf, _, _ = strings.Cut(rbf, ".")
				g.TTYCore, g.MuteTarget = rbf, rbf
			}
		} else {
			g.Name = strings.ReplaceAll(g.Name, "_", " ")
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
		mgl := "/media/fat/_Console/Amiga CD32.mgl"
		if !exists(l.Root + mgl) {
			return g, fmt.Errorf("launch: %s missing: %w", mgl, ErrUnavailable)
		}
		if !exists(l.Root + amigaCD32Cfg) {
			return g, fmt.Errorf("launch: %s missing: %w", amigaCD32Cfg, ErrUnavailable)
		}
		g.Name = stem(path)
		g.TTYCore, g.MuteTarget = c.TTYPic, "amigacd32"
		g.Cmd = "load_core " + mgl
	default:
		g.Name = stem(path)
		if c.ID == "neogeo" && l.NeoGeoName {
			if t := NeoGeoTitle(path); t != "" {
				g.Name = t
			}
		}
		g.TTYCore, g.MuteTarget = c.TTYPic, c.LaunchName
		g.Cmd = "load_core " + l.StateDir + "/SAM_Game.mgl"
		if l.StateDir == "" {
			g.Cmd = "load_core /tmp/SAM_Game.mgl"
		}
	}
	return g, nil
}

const amigaCD32Cfg = "/media/fat/config/AmigaCD32.cfg"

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

// Launch starts the game. Background key presses stop when ctx ends; call
// Wait before exiting.
func (l *Launcher) Launch(ctx context.Context, core, path string) (Game, error) {
	g, err := l.Prepare(core, path)
	if err != nil {
		return g, err
	}
	if err := l.stage(g); err != nil {
		return g, err
	}
	if l.Audio != nil && l.Mute != audio.Off && g.MuteTarget != "" {
		if err := l.Audio.Mute(l.Mute, g.MuteTarget); err != nil {
			l.logf("mute %s: %v", g.MuteTarget, err)
		}
	}
	l.record(g)
	before := l.coreNameTime()
	beforePID := 0
	if l.MainPID != nil {
		beforePID = l.MainPID()
	}
	if err := l.Cmd.Send(g.Cmd); err != nil {
		return g, err
	}
	if err := l.verify(ctx, before, beforePID); err != nil {
		return g, err
	}
	l.afterLaunch(ctx, g)
	return g, nil
}

func (l *Launcher) coreNamePath() string {
	if l.CoreName != "" {
		return l.CoreName
	}
	return l.Root + "/tmp/CORENAME"
}

func (l *Launcher) coreNameTime() time.Time {
	st, err := os.Stat(l.coreNamePath())
	if err != nil {
		return time.Time{}
	}
	return st.ModTime()
}

// verify waits until Main has restarted: a new Main pid seen on two polls
// in a row, or CORENAME rewritten since before.
func (l *Launcher) verify(ctx context.Context, before time.Time, beforePID int) error {
	if l.Verify <= 0 {
		return nil
	}
	const step = 250 * time.Millisecond
	seen := 0
	for waited := time.Duration(0); ; waited += step {
		if t := l.coreNameTime(); !t.IsZero() && t.After(before) {
			return nil
		}
		if l.MainPID != nil && beforePID != 0 {
			pid := l.MainPID()
			switch {
			case pid == 0 || pid == beforePID:
				seen = 0
			case pid == seen:
				return nil
			default:
				seen = pid
			}
		}
		if waited >= l.Verify {
			return fmt.Errorf("%w within %v", ErrNotLoaded, l.Verify)
		}
		if !l.sleep(ctx, step) {
			return ctx.Err()
		}
	}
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
	c, _ := cores.Get(g.Core)
	switch c.Kind() {
	case cores.KindROM:
		mgl := l.state("SAM_Game.mgl")
		if st, err := os.Stat(mgl); err == nil && st.Size() > 0 {
			os.Rename(mgl, l.state("SAM_game.previous.mgl"))
		}
		return writeFile(mgl, []byte(c.MGL(g.Path)))
	case cores.KindOwnMGL:
		if g.Core == "mgls" {
			data, err := os.ReadFile(l.Root + g.Path)
			if err != nil {
				return err
			}
			return writeFile(l.state("SAM_Game.mgl"), data)
		}
	case cores.KindAmiga:
		return l.writeAgsBoot(g.agsBoot)
	case cores.KindAmigaCD32:
		return patchCD32(l.Root+amigaCD32Cfg, g.Path)
	}
	return nil
}

func (l *Launcher) writeAgsBoot(title string) error {
	dir := l.Root + l.AmigaPath + "/shared"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "ags_boot"), []byte(title+"\n"), 0o644)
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
	target := g.Path
	if target == "" {
		target = g.Name
	}
	if f, err := os.OpenFile(l.state("SAM_Games.log"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644); err == nil {
		fmt.Fprintf(f, "%s - %s - %s\n", l.now().Format("15:04:05"), g.Core, target)
		f.Close()
	}
	writeFile(l.state("SAM_Game.txt"), []byte(fmt.Sprintf("%s (%s)\n", g.Name, g.Core)))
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
				l.logf("skip key %02X: %v", k, err)
				return
			}
		}
	}()
}

// Wait blocks until background key presses have finished or been cancelled.
func (l *Launcher) Wait() { l.wg.Wait() }
