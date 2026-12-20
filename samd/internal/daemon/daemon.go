// Package daemon is `samd daemon`: one long-lived process that watches the
// controls, runs attract sessions and answers the command socket. It
// replaces main's MCP tmux session, the SAM tmux session and the process
// killing between them: there is one session at most, one way to stop it,
// and one cleanup path.
package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/audio"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/control"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/cores"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/extras"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/index"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/input"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/launch"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mister"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/modes"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mounts"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/picker"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/screen"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/search"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/session"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/video"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/watch"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/zaparoo"
)

// On-device paths. Options.Root is prepended to each for tests.
const (
	Mister     = "/media/fat"
	SamDir     = Mister + "/Scripts/.MiSTer_SAM"
	IniPath    = Mister + "/Scripts/MiSTer_SAM.ini"
	Gamelists  = SamDir + "/SAM_Gamelists"
	Rated      = SamDir + "/SAM_Rated"
	Bestof     = SamDir + "/SAM_Bestof"
	Seasonal   = SamDir + "/SAM_Seasonal"
	ThemesDir  = SamDir + "/SAM_Themes"
	SessionDir = "/tmp/.SAM_List"
	TmpDir     = "/tmp/.SAM_tmp"
	// PlayedPath keeps what played lately over a samd restart; outside
	// TmpDir, which the bash side clears.
	PlayedPath       = "/tmp/.SAM_played.json"
	PlayedVideosPath = "/tmp/.SAM_played_videos.json"
	ConfigDir        = Mister + "/config"
	Socket           = TmpDir + "/samd.sock"
)

// StopWait is how long a stop command waits for the session to clean up.
const StopWait = 25 * time.Second

// Options configures a daemon. Zero values are the real device.
type Options struct {
	Root    string
	Version string
	Log     func(format string, a ...any)
	Cmd     mister.Commander // default /dev/MiSTer_cmd
	Mount   mounts.Mounter   // default real bind mounts
	// MusicCommand, when set, replaces the music players (tests).
	MusicCommand func(track string) []string
	// Zaparoo, when set, gets a favorite added in SAM too (nil in tests).
	Zaparoo   *zaparoo.Client
	Keys      launch.Keys // default mbc
	NoWatcher bool        // tests: no input devices
	MenuWait  time.Duration
	Gamelists string // game list folder; default SAM_Gamelists (tests on a live MiSTer use /tmp)
	// LaunchVerify is how long a launch waits for Main to restart into the
	// core; default 15s with the real command FIFO, off with a test Cmd.
	LaunchVerify time.Duration
	// Main finds MiSTer Main in /proc (default <Root>/proc): core loads,
	// the menu and the idle check all go by it, never /tmp/CORENAME.
	Main func() mister.MainState
	// IO reads a process's bytes read: a launch waits until Main has loaded
	// the game. Default with the real command FIFO.
	IO func(pid int) (int64, bool)

	Player      Player // SAM video player; default the H264 core's
	ArchiveBase string // tests: archive.org download base URL

	Screen         screen.Source                       // tests: frames; default the scaler
	StaticDetector func(screen.Source) screen.Detector // tests: timings
}

// Daemon owns the socket, the watcher and the current session.
type Daemon struct {
	o Options

	mu  sync.Mutex
	cur *session.Session
	// lastSession is when the last session ended (SAM's game left the
	// screen), for the watcher's Covered.
	lastSession time.Time
	// failed is why the last session ended on an error, until a game
	// launches again; failedAt when (status: stopped_error).
	failed   string
	failedAt time.Time
	done     chan struct{} // closed when cur has ended and cleaned up
	events   chan session.Event
	wg       sync.WaitGroup
	ctx      context.Context

	catalog *search.Catalog

	reload atomic.Bool // the ini changed; rebuild the session after this game

	// The next session, built and its first game picked while the idle
	// countdown ran (prepare); used by the next start whose settings are
	// still the ones it was built with (its fingerprint).
	pmu        sync.Mutex // held by prepare's build, and by a start: one build at a time
	prepared   *session.Session
	preparedFP string

	history session.History // games launched, for "prev"; outlives sessions
	played  *picker.Played  // games and cores played lately, for norepeat across sessions

	wmu       sync.Mutex // the idle watcher, restarted when its settings change
	watcher   *watch.Watcher
	tvcRecent *video.Recent // commercials played, across sessions and restarts

	mmu       sync.Mutex // the music player, which outlives a settings reload
	player    *extras.Music
	vmu       sync.Mutex // the volume the controller set last (volume.go)
	vol       int
	volAt     time.Time
	watchKey  string
	watchStop context.CancelFunc
	watchDone chan struct{}

	scrOnce sync.Once
	scr     screen.Source
}

func New(o Options) *Daemon {
	if o.Log == nil {
		o.Log = func(string, ...any) {}
	}
	if o.Cmd == nil {
		o.Cmd = mister.Cmd{Path: o.Root + mister.DefaultCmdPath}
		if o.LaunchVerify == 0 {
			o.LaunchVerify = 15 * time.Second
		}
		if o.IO == nil {
			o.IO = mister.Proc{Root: o.Root}.ReadBytes
		}
	}
	if o.Mount == nil {
		o.Mount = mounts.Linux{}
	}
	if o.Keys == nil {
		o.Keys = launch.Mbc{Path: o.Root + SamDir + "/mbc"}
	}
	if o.Gamelists == "" {
		o.Gamelists = o.Root + Gamelists
	}
	if o.Main == nil {
		o.Main = mister.Proc{Root: o.Root}.State
	}
	return &Daemon{
		o:         o,
		catalog:   &search.Catalog{Dir: o.Gamelists},
		played:    picker.LoadPlayed(o.Root + PlayedPath),
		tvcRecent: video.LoadRecent(o.Root + PlayedVideosPath),
	}
}

func (d *Daemon) j(p string) string { return d.o.Root + p }

// guarded runs a session, turning a panic in it into an error that ends
// the session, with the stack in the log: samd and its idle watcher carry
// on and start SAM again, where a panic used to end samd and attract mode
// with it until the next boot.
func (d *Daemon) guarded(run func() (session.Ending, error)) (end session.Ending, err error) {
	defer func() {
		if r := recover(); r != nil {
			d.o.Log("internal error, SAM stops: %v\n%s", r, debug.Stack())
			d.repair()
			end, err = session.EndMenu, fmt.Errorf("internal error: %v", r)
		}
	}()
	return run()
}

// zaparooFavorite marks the game a favorite in Zaparoo Core's library,
// where Zaparoo's Favorites list reads them, and says in the log how it
// went. Without Zaparoo it says so once a favorite and does nothing else.
func (d *Daemon) zaparooFavorite(g launch.Game) {
	if d.o.Zaparoo == nil {
		return
	}
	core, file := g.Core, g.Path
	if g.System != "" && g.File != "" {
		core, file = g.System, g.File
	}
	if file == "" {
		return // an Amiga title: no file to name
	}
	system := index.SystemID(core)
	if core == "ao486" {
		system = "DOS"
	}
	defer func() {
		if r := recover(); r != nil {
			d.o.Log("Zaparoo favorites: internal error: %v\n%s", r, debug.Stack())
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	p, err := d.o.Zaparoo.Favorite(ctx, system, file)
	if errors.Is(err, zaparoo.ErrNotRunning) {
		d.o.Log("Zaparoo favorites: Zaparoo isn't running; kept in %s only", FavoritesDir)
		return
	}
	if err != nil {
		d.o.Log("Zaparoo favorites: %s: %v", g.Name, err)
		return
	}
	d.o.Log("Zaparoo favorites: %s added (%s)", g.Name, p)
}

// Run serves until ctx ends, then stops any session and cleans up. ready,
// if set, is called once the socket accepts commands.
func (d *Daemon) Run(ctx context.Context, ready func()) error {
	d.ctx = ctx
	srv := &control.Server{Path: d.j(Socket), Handle: d.handle}
	if err := srv.Listen(); err != nil {
		return err
	}
	d.repair()
	// A power cut or a kill during a list build leaves its temp file
	// (hidden, never read as a list); no build runs before the first
	// session, so every one there now is a leftover.
	index.CleanTemps(d.o.Gamelists, 0)
	if err := picker.WriteCustomExample(d.o.Gamelists); err != nil {
		d.o.Log("custom list instructions: %v", err)
	}

	inputs := make(chan session.Event, 8)
	if err := session.WatchActivity(ctx, d.j(TmpDir), inputs); err != nil {
		d.o.Log("activity files: %v", err)
	}
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case ev := <-inputs:
				d.deliver(ev)
			}
		}
	}()

	if !d.o.NoWatcher {
		if err := d.startWatcher(ctx); err != nil {
			d.o.Log("watcher: %v", err)
		}
	}
	if ready != nil {
		ready()
	}
	err := srv.Serve(ctx)
	d.wg.Wait()
	return err
}

// repair puts back anything a killed samd left behind: a mute, core mute
// binds and boot ROM binds. They only ever live in /tmp and the mount
// table, so this is safe on every start.
func (d *Daemon) repair() {
	a := d.audio()
	// Say what a crash left behind, so a log shows the repair happened.
	before := d.samMounts()
	if len(before) > 0 || a.Muted() {
		d.o.Log("repairing after an unclean stop: muted %v, mounts %v", a.Muted(), before)
		defer func() { d.o.Log("repair done; SAM mounts left: %v", d.samMounts()) }()
	}
	if err := a.Restore(); err != nil {
		d.o.Log("repairing sound: %v", err)
	}
	if err := d.bootROMs().Show(); err != nil {
		d.o.Log("repairing boot ROMs: %v", err)
	}
	extras.StopLeftover(d.j(TmpDir + "/bgm.pid"))
}

// samMounts lists mount points SAM could have made: config files and boot
// ROMs under /media/fat.
func (d *Daemon) samMounts() []string {
	var out []string
	for _, t := range d.o.Mount.Targets() {
		if strings.HasPrefix(t, d.j(ConfigDir)+"/") || strings.Contains(strings.ToLower(t), "boot") && strings.HasPrefix(t, d.j(Mister)+"/") {
			out = append(out, t)
		}
	}
	return out
}

func (d *Daemon) audio() *audio.Audio {
	return &audio.Audio{ConfigDir: d.j(ConfigDir), TmpDir: d.j(TmpDir), Cmd: d.o.Cmd, Mount: d.o.Mount}
}

func (d *Daemon) bootROMs() mounts.BootROMs {
	return mounts.BootROMs{Root: d.o.Root, Mister: Mister, TmpDir: d.j(TmpDir), Mount: d.o.Mount, Log: d.o.Log}
}

func (d *Daemon) startWatcher(ctx context.Context) error {
	v, err := ini.Load(d.j(IniPath))
	if err != nil {
		return err
	}
	timeout := time.Duration(v.Int("samtimeout", 60)) * time.Second
	menuOnly, mouse := v.Bool("menuonly", true), v.Bool("listenmouse", true)
	ignore := v["ignore_input_devices"]
	key := fmt.Sprint(timeout, menuOnly, mouse, ignore)
	d.wmu.Lock()
	defer d.wmu.Unlock()
	if ctx.Err() != nil {
		return nil // samd is stopping
	}
	if d.watchStop != nil {
		if key == d.watchKey {
			return nil
		}
		// The menu changed when SAM starts: restart the watcher with it.
		d.watchStop()
		<-d.watchDone
		d.o.Log("idle start: after %v, menu only %v", timeout, menuOnly)
	}
	w := watch.New(watch.Config{
		Root:       d.o.Root,
		SamDir:     SamDir,
		Rules:      watch.IdleRules{Timeout: timeout, MenuOnly: menuOnly},
		MouseInput: mouse,
		Ignore:     input.ParseIgnore(ignore),
		Activity:   &watch.Files{Dir: d.j(TmpDir)},
		Log:        d.o.Log,
		Running: func() bool {
			d.mu.Lock()
			defer d.mu.Unlock()
			return d.cur != nil
		},
		// A SAM script on the console older than this is hidden behind
		// the game that ran since: it doesn't hold the idle start.
		Covered: func() time.Time {
			d.mu.Lock()
			defer d.mu.Unlock()
			if d.cur != nil {
				return time.Now()
			}
			return d.lastSession
		},
		Prepare:      d.prepare,
		PrepareAhead: prepareAhead,
		StartSAM: func(context.Context) error {
			err := d.startGame("", "", true)
			if errors.Is(err, errRunning) {
				return nil
			}
			return err
		},
	})
	wctx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	d.watchKey, d.watchStop, d.watchDone, d.watcher = key, stop, done, w
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		defer close(done)
		w.Run(wctx)
	}()
	return nil
}

func (d *Daemon) deliver(ev session.Event) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cur == nil {
		return false
	}
	select {
	case d.events <- ev:
		return true
	default:
		return false // a full queue: the user is mashing buttons
	}
}

var errRunning = errors.New("SAM is already running")

// Start begins a session, or with a core while one runs, plays that core next.
func (d *Daemon) Start(core string) error { return d.StartGame(core, "") }

// StartGame starts SAM on one game (core and path), or plays it next if
// SAM is running. With no path it is Start.
func (d *Daemon) StartGame(core, path string) error { return d.startGame(core, path, false) }

// startGame starts a session; idle marks an idle start (the watcher's),
// where a press during startup counts instead of being dropped.
func (d *Daemon) startGame(core, path string, idle bool) error {
	if core != "" {
		if d.deliver(session.Event{Kind: session.CmdNext, Core: core, Path: path}) {
			return nil
		}
	}
	d.pmu.Lock() // a prepare under way finishes first, and is used
	defer d.pmu.Unlock()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cur != nil {
		return errRunning
	}
	if d.ctx == nil || d.ctx.Err() != nil {
		return errors.New("samd is stopping")
	}
	var s *session.Session
	if core == "" && path == "" && d.prepared != nil && d.preparedFP == d.fingerprint() && !d.reload.Load() {
		s = d.prepared
		d.o.Log("starting with the game picked during the countdown")
	} else {
		var err error
		if s, err = d.build(); err != nil {
			d.prepared = nil
			return err
		}
	}
	d.prepared = nil
	s.SetEarlyInput(idle)
	d.cur = s
	d.done = make(chan struct{})
	done := d.done
	d.events = make(chan session.Event, 8)
	events := d.events
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		defer close(done)
		switch {
		case idle:
			d.o.Log("SAM started (idle)")
		case path != "":
			d.o.Log("SAM started (launch command: %s)", core)
		default:
			d.o.Log("SAM started (start command)")
		}
		end, err := d.guarded(func() (session.Ending, error) { return s.RunGame(d.ctx, events, core, path) })
		// Settings changed while SAM ran: carry on with the new ones from
		// the game that is showing, without a trip to the menu.
		for end == session.EndReload && err == nil && d.ctx.Err() == nil {
			d.mu.Lock()
			next, berr := d.build()
			if berr == nil {
				d.cur = next
			}
			d.mu.Unlock()
			if berr != nil {
				d.o.Log("reloading settings: %v; stopping SAM", berr)
				s.Stop()
				d.repair()
				break
			}
			d.o.Log("settings changed; SAM continues with the new ones")
			core, path := s.Carried()
			s = next
			end, err = d.guarded(func() (session.Ending, error) { return s.RunGame(d.ctx, events, core, path) })
		}
		// The idle clock starts again now, as the old MCP's did: without
		// this the watcher saw the input from before the session and
		// started SAM again the moment it stopped.
		(&watch.Files{Dir: d.j(TmpDir)}).Clear()
		if err != nil {
			d.o.Log("SAM stopped (%s): %v", end, err)
		} else {
			d.o.Log("SAM stopped (%s)", end)
		}
		d.mu.Lock()
		d.cur = nil
		d.lastSession = time.Now()
		if err != nil && d.ctx.Err() == nil {
			d.failed, d.failedAt = err.Error(), time.Now()
		}
		d.mu.Unlock()
	}()
	return nil
}

// prepareAhead is how long before the idle start the next session is
// built and its first game picked.
const prepareAhead = 15 * time.Second

// prepare builds the next session and picks its first game (or
// commercial) while the idle countdown runs, so the start only launches
// it (Christoph, 2026-12-12: "during timeout, SAM should prepare what game
// to run next"). Nothing shows or plays until the start.
func (d *Daemon) prepare() {
	d.pmu.Lock()
	defer d.pmu.Unlock()
	fp := d.fingerprint()
	d.mu.Lock()
	idle := d.cur == nil && d.ctx != nil && d.ctx.Err() == nil
	have := d.prepared != nil && d.preparedFP == fp && !d.reload.Load()
	if !have {
		d.prepared = nil
	}
	d.mu.Unlock()
	if !idle || have {
		return
	}
	// Built outside d.mu, so status and the controller never wait on it;
	// pmu keeps a start from building beside it (build clears reload).
	t0 := time.Now()
	s, err := d.build()
	if err != nil {
		return // the start reports it
	}
	pick, err := s.PickAhead()
	if err != nil {
		return
	}
	d.mu.Lock()
	d.prepared, d.preparedFP = s, fp
	d.mu.Unlock()
	what := pick.Core + " " + path.Base(pick.Path)
	if pick.Video != "" {
		what = "video " + path.Base(pick.Video)
	}
	d.o.Log("next start prepared in %.1f s: %s", time.Since(t0).Seconds(), what)
}

// fingerprint is what a session is built from that can change between
// two starts: the ini (and a pending reload), the roulette overlay and the
// menu's one-session lists.
func (d *Daemon) fingerprint() string {
	var b strings.Builder
	b.WriteString(iniStamp(d.j(IniPath)))
	fmt.Fprintf(&b, "\x00%v\x00", d.reload.Load())
	if r, err := os.ReadFile(d.j(TmpDir + "/gameroulette.ini")); err == nil {
		b.Write(r)
	}
	if ents, err := os.ReadDir(d.j(SessionDir)); err == nil {
		for _, e := range ents {
			if info, err := e.Info(); err == nil {
				fmt.Fprintf(&b, "\x00%s %d %d", e.Name(), info.Size(), info.ModTime().UnixNano())
			}
		}
	}
	return b.String()
}

// applySound puts the sound setting the mute key chose on the game
// showing: the global mute flips at once; a core reads its own volume only
// as it loads, so a core muted or unmuted is loaded again.
func (d *Daemon) applySound(l *launch.Launcher, a *audio.Audio, g launch.Game) {
	mode := l.MuteMode()
	reload := a.CoreMuted() || mode == audio.Core
	var err error
	if mode == audio.Off {
		err = a.Restore()
	} else if mode == audio.Global {
		err = errors.Join(a.Settle(audio.Global), a.MuteGlobal())
	} else if g.MuteTarget != "" {
		err = errors.Join(a.Mute(mode, g.MuteTarget), a.Settle(mode))
	}
	if err != nil {
		d.o.Log("sound: %v", err)
	}
	if reload && g.Cmd != "" {
		if err := l.Relaunch(g); err != nil {
			d.o.Log("reloading %s for its sound: %v", g.Name, err)
		}
	}
}

// applyVideoSound applies the session's live mute state to a playing or
// about-to-play video. Videos always use MiSTer's global mute (never
// H264_volume.cfg) so mute/unmute flips live while h264player runs.
func (d *Daemon) applyVideoSound(l *launch.Launcher, a *audio.Audio) error {
	if l.MuteMode() == audio.Off {
		return a.Restore()
	}
	return errors.Join(a.Settle(audio.Global), a.MuteGlobal())
}

// musicOn is the ini's music setting: music=, or the older bgm=.
func musicOn(v ini.Values) bool {
	if _, ok := v["music"]; ok {
		return v.Bool("music", false)
	}
	return v.Bool("bgm", false)
}

// build reads the ini fresh, as main's sam_start does, and wires a session.
func (d *Daemon) build() (*session.Session, error) {
	d.reload.Store(false)
	built := iniStamp(d.j(IniPath))
	v, err := ini.Load(d.j(IniPath))
	if err != nil {
		return nil, err
	}
	applyMode(v)
	mode := "normal"
	// Game Roulette: the menu leaves a one-session overlay (timer, no input
	// listening, no mute), exactly as main reads it.
	if _, err := os.Stat(d.j(TmpDir + "/gameroulette.ini")); err == nil {
		r, _ := ini.Load(d.j(TmpDir + "/gameroulette.ini"))
		for k, val := range r {
			v[k] = val
		}
		mode = "roulette"
	}
	root := d.o.Root
	sc := index.Scanner{Root: root}
	mglDirs := v.List("mgls_dirs")
	favorites := v.Bool("sam_favorites", false)
	if favorites {
		// Favorites mode: the Favorites script's folder, played as the
		// mgls system (its games are MGLs and links to MRAs)
		mglDirs = favoritesDirs(v)
		found := false
		for _, dir := range mglDirs {
			if st, err := os.Stat(root + dir); err == nil && st.IsDir() {
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("favorites mode: no Favorites folder (%s); add games with the Favorites script first, or set favorites_dir in MiSTer_SAM.ini", strings.Join(mglDirs, ", "))
		}
	}
	b := picker.Builder{Root: root, Scanner: sc, MGLDirs: mglDirs, AmigaSelect: v.Lower("amigaselect", "all"), NeoGeoSets: v.Bool("neogeoromsets", true), Log: d.o.Log}
	store := picker.FileStore{Dir: d.o.Gamelists, Root: b.Root, Sources: b.Sources, Log: d.o.Log}
	corelist, from := picker.SessionCorelistFrom(v, d.j(SessionDir), d.j(Rated))
	var fallback []string
	if favorites {
		// the mode decides the list: a one-off list from the menu doesn't
		corelist, from = []string{"mgls"}, ""
		if mode == "normal" {
			mode = "favorites"
		}
	} else if from != "" {
		// A one-off list from the menu (one core, a category) wins over the
		// ini's corelist until SAM is stopped from the menu or the MiSTer
		// restarts: say so, as it is why a core the ini leaves out plays.
		from = strings.TrimPrefix(from, root)
		d.o.Log("corelist from %s, not the ini (left by the menu or MiSTer_SAM_on.sh <core>; kept until SAM is stopped from there or the MiSTer restarts): %s",
			from, strings.Join(corelist, ","))
		fallback = picker.IniCorelist(v, d.j(Rated))
	}
	sources := picker.SessionSources(d.j(SessionDir), corelist)
	custom := map[string]bool{}
	if !v.Bool("sam_goat_list", false) {
		for _, c := range picker.CustomSources(d.o.Gamelists, corelist, sources,
			func(core string) []string { return d.master(store, b, core) }, d.o.Log) {
			custom[c] = true
		}
	} else {
		text, err := d.readList("sam_goat_list.txt")
		if err != nil {
			return nil, fmt.Errorf("GOAT mode: %w", err)
		}
		corelist, sources = modes.GOAT(text, func(core string) []string { return d.master(store, b, core) })
		mode, fallback = "goat", nil
	}
	fv := v
	if bestofNoAttract(v, mode) {
		// The user asked, switching Best of on, to see the best games that
		// have no attract mode too: the blacklists (SAM's and the static
		// check's) don't apply in this mode, and the static check is off.
		fv = ini.Values{}
		for k, x := range v {
			fv[k] = x
		}
		fv["disable_blacklist"] = "yes"
	}
	filters := picker.FiltersFromIni(fv, d.o.Gamelists, d.j(Rated))
	var bestof *bestofLists
	theme := themeOf(v)
	if mode == "goat" || favorites {
		theme = ""
	}
	if theme == "saturday" {
		// Saturday Morning: the systems older than the N64 and the
		// PlayStation, Game Boy, SNES, Genesis and before (Christoph,
		// 2026-12-17); its commercials too (withVideo).
		corelist = without(corelist, saturdayNewer...)
	}
	if theme != "" {
		// A themed mode (Sports Bar, Time Machine...): each system's list
		// for the theme, played as Best of plays its lists; Time Machine,
		// Same Game and Console Wars pick from them in their own order
		// (below).
		bestof = d.themeLists(theme, corelist, filters)
		if len(bestof.cores) == 0 {
			return nil, fmt.Errorf("%s mode: no %s list for any core of the corelist (Update SAM fetches them)", themeName[theme], theme)
		}
		corelist, mode = bestof.cores, theme
		fallback = nil
	} else if season := seasonOf(v); season != "" && mode != "goat" && !favorites {
		// A seasonal mode (Halloween, Christmas...): the season's hand-picked
		// games of each system, played as Best of plays its lists.
		bestof = d.seasonLists(season, corelist, filters)
		if len(bestof.cores) == 0 && v.Bool("sam_holidays", false) {
			// Holidays: a season none of the systems has a list for plays
			// Best of, as between the seasons
			d.o.Log("holidays mode: no %s list for any core of the corelist; playing Best of", season)
			bestof = d.bestofLists(corelist, filters)
			season = "bestof"
		}
		if len(bestof.cores) == 0 {
			return nil, fmt.Errorf("%s mode: no %s list for any core of the corelist (Update SAM fetches them)", season, season)
		}
		corelist, mode = bestof.cores, season
		fallback = nil
	} else if v.Bool("sam_bestof", false) && mode != "goat" {
		bestof = d.bestofLists(corelist, filters)
		if len(bestof.cores) == 0 {
			return nil, errors.New("best-of mode: no best-of list for any core of the corelist (Update SAM fetches them)")
		}
		corelist, mode = bestof.cores, "bestof"
		fallback = nil
	}
	bgmOn := musicOn(v)
	if bgmOn {
		// As main: N64 and PSX games don't mix with background music.
		corelist = without(corelist, "n64", "psx")
		fallback = without(fallback, "n64", "psx")
	}
	if len(corelist) == 0 {
		return nil, errors.New("the corelist is empty")
	}
	pk := picker.New(picker.Config{
		Corelist:        corelist,
		Norepeat:        v.Bool("norepeat", true),
		CoreWeight:      v.Bool("coreweight", false) || bestof != nil && !bestof.passThrough,
		WeightNoRepeat:  bestof != nil,
		Sources:         sources,
		Custom:          custom,
		Filters:         filters,
		Build:           b.Build,
		Quick:           b.Quick,
		Background:      true,
		BackgroundDelay: 20 * time.Second,
		Store:           store,
		Fallback:        fallback,
		FallbackWhy:     from,
		Exists:          func(p string) bool { _, err := os.Stat(root + p); return err == nil },
		Transform:       bestof.transform(),
		Weight:          bestof.weight(),
		Played:          d.played,
		Log:             d.o.Log,
	})

	muteMode := audio.ParseMode(v["mute"])
	if bgmOn {
		// With music the games are always muted per core, the music never:
		// the global mute would silence the music too. (The menu's music
		// switch sets mute=No, so mute can't decide this.)
		muteMode = audio.Core
	}
	a := d.audio()
	// With music, through the silent filter alone (Main applies it to the
	// core's audio only, before Linux's is mixed in). Not the volume byte:
	// a core without filter support folds its volume into the global one,
	// and the music went quiet for that game. Such a core (rare, old)
	// plays its own sound under the music instead.
	a.FilterOnly = bgmOn
	br := d.bootROMs()
	pathRBF, rbf := map[string]string{}, map[string]string{}
	for _, id := range cores.IDs() {
		if s := strings.TrimSpace(v[id+"pathrbf"]); s != "" {
			pathRBF[id] = s
		} else if s := strings.TrimSpace(v["pathrbf_"+id]); s != "" {
			pathRBF[id] = s
		}
		if s := strings.TrimSpace(v[id+"rbf"]); s != "" {
			rbf[id] = s
		} else if s := strings.TrimSpace(v["rbf_"+id]); s != "" {
			rbf[id] = s
		}
	}
	l := &launch.Launcher{
		Root: root, StateDir: "/tmp", Cmd: d.o.Cmd, Audio: a, Mute: muteMode, Keys: d.o.Keys,
		SkipBIOS:   v.Bool("skipmessage", true),
		SkipTime:   time.Duration(v.Int("skiptime", 10)) * time.Second,
		AmigaPath:  b.AmigaPath(),
		AmigaCore:  d.minimig(),
		PathRBF:    pathRBF,
		RBF:        rbf,
		NeoGeoName: v.Bool("useneogeotitles", true),
		Log:        d.o.Log,
		Verify:     d.o.LaunchVerify,
		Main:       d.o.Main,
	}
	if d.o.LaunchVerify > 0 && d.o.IO != nil {
		l.IO, l.ReadyWait, l.FIFO = d.o.IO, 30*time.Second, d.o.Root+mister.DefaultCmdPath
	}
	state := StateFile{Path: d.j("/tmp/SAM_state")}
	gameTimer := time.Duration(v.Int("gametimer", 120)) * time.Second
	var sp session.Picker = pk
	rnd := rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
	switch theme {
	case "timemachine":
		g, err := d.timeMachine(v, pk, bestof, rnd)
		if err != nil {
			return nil, err
		}
		sp = g
	case "samegame":
		g, err := d.sameGame(pk, bestof, rnd)
		if err != nil {
			return nil, err
		}
		sp = g
	case "consolewars":
		w, err := d.consoleWars(v, pk, corelist, rnd)
		if err != nil {
			return nil, err
		}
		sp = w
	}
	var extend func(session.Event, launch.Game) (time.Duration, bool)
	var skip func(launch.Game)
	var quit func(session.Event, launch.Game) bool
	listenJoy := v.Bool("listenjoy", true)
	if v.Bool("m82", false) {
		m, err := d.m82(v, b, store)
		if err != nil {
			return nil, err
		}
		mode, sp, extend, skip, quit, gameTimer = "m82", m, m.Extend, m.Skip, m.Quit, m.Show
		muteMode = audio.Off
		if v.Bool("m82_muted", false) {
			muteMode = audio.Global
			m.Unmute = a.RestoreGlobal
		}
		l.Mute = muteMode
		// main's bash turned listenjoy off here and left the buttons to its
		// M82 code (and later the MCP's); buttons are what make a kiosk
		// playable, so keep them.
		listenJoy = true
	}
	var playVideo func(context.Context, string) error
	if mode != "m82" {
		if vs, ok := d.withVideo(v, sp, corelist, pk.Playable); ok {
			sp, playVideo = vs.picker, vs.play
			if mode == "normal" {
				// SAM_state names the mode a reader set (Mr. Monitor).
				mode = "video"
				if v.Bool("samvideo_tvc", false) {
					mode = "commercials"
				}
				if strings.EqualFold(strings.TrimSpace(v["mode"]), "commercialsonly") {
					mode = "commercialsonly"
				}
			}
		}
	}
	mutedMode := muteMode
	if mutedMode == audio.Off {
		mutedMode = audio.Global
	}
	hideBoot := v.Bool("disablebootrom", true)
	ext := d.extras(v, bgmOn)
	static := d.staticWatch(v, mode, gameTimer)
	afterVideo := false
	return session.New(session.Config{
		Takeover: d.o.LaunchVerify > 0,
		Picker:   sp, Launcher: l, Cmd: d.o.Cmd, Extend: extend, Skip: skip, Quit: quit, GameTimer: gameTimer, Mode: mode,
		Rating:   picker.Rating(v),
		Music:    ext.musicNow,
		Corelist: sessionCores(mode, pk.Active()),
		Cores: func() []string {
			if mode == "m82" {
				return nil
			}
			return pk.Active()
		},
		Pool: func(core string) (int, int, bool) {
			if mode == "m82" {
				return 0, 0, false
			}
			return pk.Pool(core)
		},
		BeforeMenu: func() {
			// A stop while a game still loads: wait for it a little, not the
			// whole load, so quitting stays quick.
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			l.WaitReady(ctx, 4*time.Second)
		},
		ListenJoy:      listenJoy,
		ListenKeyboard: v.Bool("listenkeyboard", true),
		ListenMouse:    v.Bool("listenmouse", true),
		PlayCurrent:    v.Bool("playcurrentgame", false),
		// M82's Game Select never ignored a game.
		IgnoreWhenSkip: v.Bool("ignore_when_skip", false) && mode != "m82",
		MuteCore:       muteMode == audio.Core,
		// The controller's mute key: sound on, or this session's mute (the
		// global one when the ini has none), until the session ends.
		CoreMuted: func() bool { return l.MuteMode() == audio.Core },
		SoundOn:   func() bool { return l.MuteMode() == audio.Off },
		SetSound: func(on bool) {
			if on {
				l.SetMute(audio.Off)
			} else {
				l.SetMute(mutedMode)
			}
		},
		Sound: func(g launch.Game) { d.applySound(l, a, g) },
		VideoSound: func() {
			if err := d.applyVideoSound(l, a); err != nil {
				d.o.Log("video sound: %v", err)
			}
		},
		Prepare: func() error {
			ext.start()
			// After a reload the old settings' mute and boot ROM binds are
			// still in place: drop what the new ones don't use.
			err := a.Settle(muteMode)
			if hideBoot {
				return errors.Join(err, br.Hide())
			}
			return errors.Join(err, br.Show())
		},
		Restore:       func() error { return errors.Join(a.Restore(), br.Show()) },
		History:       &d.history,
		ClearActivity: d.clearActivity,
		Ignore:        d.ignore,
		Favorite: func(g launch.Game) error {
			p, err := l.Favorite(favoritesDirs(v)[0], g)
			if err == nil {
				d.o.Log("favorite saved: %s", p)
			}
			// Zaparoo's Favorites too (MW, 2026-12-17: the favorites he
			// looked for were Zaparoo's), in the background: Zaparoo may
			// be slow or missing, and the game plays on meanwhile.
			go d.zaparooFavorite(g)
			return err
		},
		OnLaunch: func(g launch.Game) {
			d.played.Add(g.Core, g.LaunchPath())
			d.mu.Lock()
			d.failed = ""
			d.mu.Unlock()
			if err := state.Playing(mode, gameTimer, time.Now(), g, g.TTYCore); err != nil {
				d.o.Log("SAM_state: %v", err)
			}
			if afterVideo {
				afterVideo = false
				ext.resume()
			}
			ext.show(g, gameTimer)
			static.launched(g)
		},
		// The menu says when it changed the ini; an edit by hand (ssh, a
		// script, another tool) is noticed by its content between games.
		Reload: func() bool {
			if d.reload.Load() {
				return true
			}
			if now := iniStamp(d.j(IniPath)); now != built {
				d.o.Log("MiSTer_SAM.ini changed; applying it from the next game")
				return true
			}
			return false
		},
		// Stop watching before the next load changes the picture.
		GameDone: func(launch.Game) { static.stop() },
		OnEnd: func(e session.Ending, g launch.Game) {
			static.stop()
			if e == session.EndReload {
				return // music, display and the roulette overlay carry on
			}
			ext.stop()
			if mode == "roulette" {
				// The overlay is for one session; the next idle start is normal.
				os.Remove(d.j(TmpDir + "/gameroulette.ini"))
			}
			state.Ended(g, e == session.EndPlay || e == session.EndZaparoo)
			if e != session.EndPlay {
				os.WriteFile(d.j("/tmp/ACTIVEGAME"), nil, 0o644)
			}
		},
		// Videos follow the session's live mute state via MiSTer's global
		// mute so mute/unmute flips live while h264player runs.
		Video:       playVideo,
		VideoLength: video.Duration,
		OnVideo: func(st session.Status) {
			if err := state.Video(mode, st); err != nil {
				d.o.Log("SAM_state: %v", err)
			}
		},
		BeforeVideo: func() {
			static.stop()
			afterVideo = true
			ext.pause()
			if err := d.applyVideoSound(l, a); err != nil {
				d.o.Log("before video: %v", err)
			}
		},
		// An AmigaVision launch that never got past the Kickstart screen
		// is loaded once more, then skipped.
		StartCheck: l.Started,
		Main:       d.o.Main,
		MenuWait:   d.o.MenuWait,
		Log:        d.o.Log,
	}), nil
}

// master returns a core's full list, building and storing it if needed.
func (d *Daemon) master(store picker.FileStore, b picker.Builder, core string) []string {
	if l, ok := store.Load(core); ok {
		return l
	}
	// One scan of a core at a time: a background build may be scanning it.
	m := picker.ScanLock(core)
	m.Lock()
	defer m.Unlock()
	if l, ok := store.Load(core); ok {
		return l
	}
	// No list yet: scan the SD card, as main does. This can take a while
	// on a big folder (9522 NES games took 13 s on the device), so say so.
	d.o.Log("%s: no game list yet, scanning for games", core)
	t0 := time.Now()
	l, err := b.Build(core)
	d.o.Log("%s: found %d games in %v", core, len(l), time.Since(t0).Round(100*time.Millisecond))
	if err == nil && len(l) > 0 {
		if err := store.Save(core, l); err != nil {
			d.o.Log("%s: saving the game list: %v", core, err)
		}
	}
	return l
}

// readList reads one of SAM's shipped lists from the game list folder (the
// readList reads a mode list (sam_goat_list.txt, m82_list.txt): a user's
// *_custom.txt wins, then the editable list itself, then *.default.txt (the
// shipped fallback update_all installs without overwriting user edits). Each
// name is checked in d.o.Gamelists (a trial folder) first, then SAM_Gamelists.
func (d *Daemon) readList(name string) (string, error) {
	stem := strings.TrimSuffix(name, ".txt")
	names := []string{name}
	if stem != name {
		names = []string{stem + "_custom.txt", name, stem + ".default.txt"}
	}
	var primaryErr error
	for _, n := range names {
		for _, p := range []string{filepath.Join(d.o.Gamelists, n), d.j(Gamelists + "/" + n)} {
			b, err := os.ReadFile(p)
			if err == nil {
				return string(b), nil
			}
			if n == name && primaryErr == nil {
				primaryErr = err
			}
		}
	}
	return "", primaryErr
}

// m82 builds the kiosk sequence from the full NES list and m82_list.txt.
func (d *Daemon) m82(v ini.Values, b picker.Builder, store picker.FileStore) (*modes.M82, error) {
	text, err := d.readList("m82_list.txt")
	if err != nil {
		return nil, fmt.Errorf("M82 mode: %w", err)
	}
	m, err := modes.BuildM82(d.master(store, b, "nes"), strings.Split(text, "\n"))
	if err != nil {
		return nil, err
	}
	m.PlayTime = time.Duration(v.Int("m82_game_timer", 180)) * time.Second
	return m, nil
}

// minimig finds the Minimig core, as main's find /media/fat/_Computer
// -iname "*minimig*".
func (d *Daemon) minimig() string {
	var found string
	filepath.WalkDir(d.j(Mister+"/_Computer"), func(p string, e fs.DirEntry, err error) error {
		if err == nil && found == "" && strings.Contains(strings.ToLower(e.Name()), "minimig") {
			found = strings.TrimPrefix(p, d.o.Root)
		}
		return nil
	})
	return found
}

func (d *Daemon) clearActivity() {
	for _, f := range []string{"SAM_Joy_Activity", "SAM_Keyboard_Activity", "SAM_Mouse_Activity"} {
		p := filepath.Join(d.j(TmpDir), f)
		if _, err := os.Stat(p); err == nil {
			os.Truncate(p, 0)
		}
	}
}

// ignore adds the game to <core>_excludelist.txt, as main's ignoregame.
func (d *Daemon) ignore(g launch.Game) error {
	target := g.Path
	if target == "" {
		target = g.Name
	}
	f, err := os.OpenFile(filepath.Join(d.o.Gamelists, g.Core+"_excludelist.txt"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(f, target)
	return errors.Join(err, f.Close())
}

// StatusData is the reply to `status`.
type StatusData struct {
	Active    bool   `json:"active"`
	Core      string `json:"core,omitempty"`
	Game      string `json:"game,omitempty"`
	System    string `json:"system,omitempty"` // the core's pretty name
	Path      string `json:"path,omitempty"`
	Started   int64  `json:"started,omitempty"`
	Remaining int    `json:"remaining,omitempty"`
	Paused    bool   `json:"paused,omitempty"`
	// Playing: "game", "commercial" or "video" (while active). For a
	// video, Game is its title, Path the file, Core / System what it
	// advertises (absent when unknown), Length its length in seconds
	// (absent when unknown; then no Remaining either) and AdGame the
	// game the commercial is for.
	Playing string `json:"playing,omitempty"`
	Length  int    `json:"length,omitempty"`
	AdGame  string `json:"ad_game,omitempty"`
	Version string `json:"version"`
	// While no session runs: seconds until SAM starts on its own, or why
	// it won't (IdleNote); IdleIn is absent when there is no watcher.
	IdleIn *int `json:"idle_in,omitempty"`
	// PrevGame / PrevCore: what "prev" goes back to, while there is one.
	PrevGame string `json:"prev_game,omitempty"`
	PrevCore string `json:"prev_core,omitempty"`
	IdleNote string `json:"idle_note,omitempty"`
	// Mode is the session's mode (normal, roulette, goat, m82, video,
	// commercials), or the ini's while no session runs; Rating its rating
	// filter (kids, mature), absent when there is none.
	Mode   string `json:"mode,omitempty"`
	Rating string `json:"rating,omitempty"`
	// Corelist is the cores SAM plays from (after the rating filter): the
	// session's, or the ini's while none runs. Cores, while a session
	// runs, is those still in play: a core with no playable game (none
	// left by the filters, say) drops out the first time it is picked.
	// Both are absent in M82 mode.
	Corelist []string `json:"corelist,omitempty"`
	Cores    []string `json:"cores,omitempty"`
	// CorelistFrom names the one-off list in /tmp/.SAM_List that Corelist
	// comes from instead of the ini's corelist (the menu's "only one
	// core" or a category); absent when it is the ini's.
	CorelistFrom string `json:"corelist_from,omitempty"`
	// Music is the background music (music=yes): what plays, or "on" when
	// the player names nothing; absent without BGM. While no session
	// runs, "on" when the ini turns BGM on.
	Music string `json:"music,omitempty"`
	// Muted: games play muted now (the ini's mute, or the controller's
	// mute key), while a session runs.
	Muted bool `json:"muted,omitempty"`
	// Volume is MiSTer's global volume, 0 (quietest) to 7, absent when
	// unknown; VolumeOff, the global mute (Main's, or SAM's mute=yes). The
	// controller's + and - change the level.
	Volume    *int `json:"volume,omitempty"`
	VolumeOff bool `json:"volume_off,omitempty"`
	// CoreMuted: the session holds each game's own (core) volume at its
	// minimum (mute=core, music on, or the controller's m key).
	CoreMuted bool `json:"core_muted,omitempty"`
	// Next is what plays next, when SAM already knows (nothing is picked
	// ahead for it): while a commercial plays, its game ("game"); while a
	// game plays in commercials mode, the next commercial once it is
	// downloaded ("commercial", NextGame the game it advertises). Absent
	// otherwise.
	// StoppedError: why SAM last stopped on an error (no game could be
	// launched, say), with StoppedAt (Unix seconds), while no session runs
	// and until a game launches again.
	StoppedError string `json:"stopped_error,omitempty"`
	StoppedAt    int64  `json:"stopped_at,omitempty"`
	Next         string `json:"next,omitempty"`
	NextCore     string `json:"next_core,omitempty"`
	NextSystem   string `json:"next_system,omitempty"`
	NextGame     string `json:"next_game,omitempty"`
	// Pool / PoolTotal: while a game plays, how many games of its core
	// the session's filters leave in play, of how many on its list
	// (picker.Pool). Absent when unknown (M82, a video, the first arcade
	// game before its list is built).
	Pool      int `json:"pool,omitempty"`
	PoolTotal int `json:"pool_total,omitempty"`
}

func (d *Daemon) status() StatusData {
	d.mu.Lock()
	s := d.cur
	failed, failedAt := d.failed, d.failedAt
	d.mu.Unlock()
	out := StatusData{Version: d.o.Version}
	if v, off, ok := d.volumeState(); ok {
		out.Volume, out.VolumeOff = &v, off
	}
	if s == nil {
		if failed != "" {
			out.StoppedError, out.StoppedAt = failed, failedAt.Unix()
		}
		out.Mode, out.Rating, out.Corelist = d.iniMode()
		if out.Mode != "m82" && out.Mode != "favorites" {
			out.CorelistFrom = d.corelistFrom()
		}
		if v, err := ini.Load(d.j(IniPath)); err == nil && musicOn(v) {
			out.Music = "on"
		}
		d.wmu.Lock()
		w := d.watcher
		d.wmu.Unlock()
		if w != nil {
			if left, why, ok := w.Idle(); ok {
				sec := int((left + time.Second - 1) / time.Second)
				out.IdleIn, out.IdleNote = &sec, why
			}
		}
		return out
	}
	st := s.Status()
	out.Active = true
	out.Mode, out.Rating, out.Music = s.Mode(), s.Rating(), s.Music()
	out.Muted, out.CoreMuted = !s.SoundOn(), s.CoreMuted()
	out.Corelist, out.Cores = s.Cores()
	if m := out.Mode; m != "m82" && m != "goat" && m != "favorites" {
		out.CorelistFrom = d.corelistFrom()
	}
	if out.Rating == "no" {
		out.Rating = ""
	}
	if st.Active {
		out.Core, out.Game, out.Path, out.System = st.Game.Core, st.Game.Name, st.Game.Path, st.Game.Pretty
		out.Started = st.StartedAt.Unix()
		out.Playing, out.AdGame = st.Playing, st.AdGame
		if st.Timer > 0 {
			out.Remaining = max(0, int(time.Until(st.StartedAt.Add(st.Timer)).Seconds()))
		}
		if st.Playing != "game" && st.Timer > 0 {
			out.Length = int((st.Timer + time.Second/2) / time.Second)
		}
		if st.Paused {
			out.Paused, out.Remaining = true, int(st.Left.Seconds())
		}
		if st.Playing == "game" {
			if n, of, ok := s.Pool(out.Core); ok {
				out.Pool, out.PoolTotal = n, of
			}
		}
		if p, ok := d.history.Previous(); ok {
			out.PrevGame, out.PrevCore = p.Name, p.Core
		}
		switch {
		case st.Playing != "game" && st.NextCore != "":
			out.Next, out.NextCore = "game", st.NextCore
			out.NextGame = strings.TrimSuffix(filepath.Base(st.NextPath), filepath.Ext(st.NextPath))
		case st.Playing == "game":
			if pk, ok := s.Upcoming(); ok {
				out.Next, out.NextCore, out.NextGame = "commercial", pk.VideoCore, pk.VideoGame
			}
		}
		if c, ok := cores.Get(out.NextCore); ok {
			out.NextSystem = c.Pretty
		}
	}
	return out
}

func (d *Daemon) handle(r control.Request) control.Reply {
	switch r.Cmd {
	case "ping", "version":
		return control.OK(map[string]string{"version": d.o.Version})
	case "status":
		return control.OK(d.status())
	case "reload":
		// The menu changed MiSTer_SAM.ini. A running SAM picks it up after
		// the current game; a stopped one reads it at its next start anyway.
		d.mu.Lock()
		running := d.cur != nil
		d.mu.Unlock()
		if running {
			d.reload.Store(true)
		}
		if !d.o.NoWatcher && d.ctx != nil {
			// Restarting the watcher waits for its readers: not on the
			// socket's clock.
			go func() {
				if err := d.startWatcher(d.ctx); err != nil {
					d.o.Log("watcher: %v", err)
				}
			}()
		}
		return control.OK(map[string]bool{"running": running})
	case "start":
		if err := d.Start(r.Core); err != nil {
			return control.Fail("%v", err)
		}
		return control.OK(nil)
	case "launch":
		if r.Core == "" || r.Path == "" {
			return control.Fail("launch needs a core and a game")
		}
		if _, ok := cores.Get(r.Core); !ok {
			return control.Fail("unknown core %q", r.Core)
		}
		if err := d.StartGame(r.Core, r.Path); err != nil {
			return control.Fail("%v", err)
		}
		return control.OK(nil)
	case "find":
		return control.OK(d.catalog.Find(r.Text, 50))
	case "stop":
		// Answer once the session has cleaned up (menu loaded, sound and
		// boot ROMs back), so a script can tidy /tmp right after.
		d.mu.Lock()
		s, done := d.cur, d.done
		d.mu.Unlock()
		if s != nil {
			s.Stop()
			select {
			case <-done:
			case <-time.After(StopWait):
				return control.Fail("SAM is still stopping")
			}
		}
		return control.OK(nil)
	case "prev", "previous", "back":
		d.mu.Lock()
		running := d.cur != nil
		d.mu.Unlock()
		if !running {
			return control.Fail("SAM is not running")
		}
		if _, ok := d.history.Previous(); !ok {
			return control.Fail("no previous game")
		}
		if !d.deliver(session.Event{Kind: session.CmdPrev}) {
			return control.Fail("SAM is not running")
		}
		return control.OK(nil)
	case "volume":
		v, err := d.setVolume(r.Core)
		if err != nil {
			return control.Fail("%v", err)
		}
		return control.OK(map[string]int{"volume": v})
	case "mute", "unmute", "sound":
		// The controller's mute key: "sound" toggles. The session keeps it
		// until it ends; the ini's mute is never changed.
		d.mu.Lock()
		s := d.cur
		d.mu.Unlock()
		if s == nil {
			return control.Fail("SAM is not running")
		}
		on := r.Cmd == "unmute" || r.Cmd == "sound" && !s.SoundOn()
		if !s.SetSound(on) {
			return control.Fail("no sound setting to change")
		}
		d.o.Log("sound %s (the controller)", map[bool]string{true: "on", false: "muted"}[on])
		d.deliver(session.Event{Kind: session.CmdSound})
		return control.OK(map[string]bool{"muted": !on})
	case "next", "skip", "play", "playcurrent", "ignore", "pause", "favorite":
		kind := map[string]session.EventKind{"next": session.CmdNext, "skip": session.CmdNext,
			"play": session.CmdPlay, "playcurrent": session.CmdPlay, "ignore": session.CmdIgnore,
			"pause": session.CmdPause, "favorite": session.CmdFavorite}[r.Cmd]
		if !d.deliver(session.Event{Kind: kind, Core: r.Core}) {
			return control.Fail("SAM is not running")
		}
		return control.OK(nil)
	}
	return control.Fail("unknown command %q", r.Cmd)
}

// iniStamp is the ini's content, compared for equality only (a MiSTer
// without a clock has no time stamp worth comparing).
func iniStamp(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	// The whole content: an ini is a few KB, and a hash would pull in
	// Go's crypto code for nothing.
	return string(b)
}
