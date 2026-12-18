package watch

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/input"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mister"
)

// Config is everything the watcher needs. Paths are on the MiSTer; Root
// lets tests use a fake tree.
type Config struct {
	Root     string
	SamDir   string // /media/fat/Scripts/.MiSTer_SAM
	OnScript string // /media/fat/Scripts/MiSTer_SAM_on.sh
	Rules    IdleRules
	Poll     time.Duration // pad poll interval; default 50 ms
	Rescan   time.Duration // wait after a hotplug before rescanning; default 1 s
	Tick     time.Duration // idle check interval; default 1 s
	DryRun   bool          // log only: write nothing and never start SAM
	Activity Activity
	Log      func(format string, args ...any)
	StartSAM func(ctx context.Context) error // default runs OnScript start
	// Prepare, when set, is called once PrepareAhead before an idle start
	// (and again after input restarts the countdown): it gets the next
	// session ready, so the start itself is quick.
	Prepare      func()
	PrepareAhead time.Duration
	Running      func() bool             // SAM is running or starting: not idle
	Covered      func() time.Time        // when a session last ran (now while one does)
	MouseInput   bool                    // watch /dev/input/mice
	Ignore       input.Ignore            // devices never read: light guns, ignore_input_devices
	Main         func() mister.MainState // default <Root>/proc
}

// Watcher owns every reader. All of them stop when Run's context ends.
type Watcher struct {
	cfg      Config
	p        input.Paths
	mappings input.Mappings
	custom   bool                    // sam_controllers.custom.json exists
	allPads  map[input.Action]string // the menu's setup for every gamepad (custom "all")
	keys     map[string]string       // keyboard key name -> activity text

	mu       sync.Mutex
	lastSent map[Kind]time.Time
	starting bool
	idle     IdleState // the idle loop's last look, for Idle
	idleSeen bool
	prepared time.Time // the countdown (by its last activity) Prepare ran for

	gone atomic.Int32 // readers that lost their device since the last scan
}

func New(cfg Config) *Watcher {
	if cfg.Poll == 0 {
		cfg.Poll = 50 * time.Millisecond
	}
	if cfg.Rescan == 0 {
		cfg.Rescan = time.Second
	}
	if cfg.Tick == 0 {
		cfg.Tick = time.Second
	}
	if cfg.Log == nil {
		cfg.Log = func(string, ...any) {}
	}
	if cfg.Main == nil {
		cfg.Main = mister.Proc{Root: cfg.Root}.State
	}
	w := &Watcher{cfg: cfg, p: input.Paths{Root: cfg.Root}, lastSent: map[Kind]time.Time{}}
	if cfg.StartSAM == nil {
		w.cfg.StartSAM = w.runOnScript
	}
	return w
}

// Run watches until ctx is cancelled, then waits for every reader to stop.
func (w *Watcher) Run(ctx context.Context) error {
	if !w.cfg.DryRun {
		w.cfg.Activity.Clear()
	}

	var wg sync.WaitGroup
	defer wg.Wait()

	changes := make(chan struct{}, 1)
	if err := w.watchHotplug(ctx, &wg, changes); err != nil {
		w.cfg.Log("hotplug watch unavailable: %v", err)
	}
	wg.Add(1)
	go func() { defer wg.Done(); w.customChanges(ctx, changes) }()
	wg.Add(1)
	go func() { defer wg.Done(); w.remoteLog(ctx) }()
	wg.Add(1)
	go func() { defer wg.Done(); w.idleLoop(ctx) }()

	for {
		devCtx, stop := context.WithCancel(ctx)
		var devWG sync.WaitGroup
		cur := w.startDevices(devCtx, &devWG)
		for {
			select {
			case <-ctx.Done():
				stop()
				devWG.Wait()
				return nil
			case <-changes:
			}
			// Let the device settle, as main did, and fold a burst of
			// events into one rescan.
			select {
			case <-ctx.Done():
			case <-time.After(w.cfg.Rescan):
			}
			drain(changes)
			// Every core load adds and removes Main's own virtual inputs;
			// keep the readers unless a controller or keyboard came or went.
			if ctx.Err() != nil || w.gone.Load() > 0 || w.signature() != cur {
				break
			}
		}
		stop()
		devWG.Wait()
		if ctx.Err() != nil {
			return nil
		}
		w.cfg.Log("input devices changed, rescanning")
	}
}

// loadMappings reads the controller maps again: every scan, so buttons
// set in the menu (sam_controllers.custom.json) count without a restart.
func (w *Watcher) loadMappings() {
	var err error
	w.mappings, err = input.LoadMappings(w.p.J(w.cfg.SamDir))
	w.custom = input.HasCustom(w.p.J(w.cfg.SamDir))
	w.keys = input.LoadKeys(w.p.J(w.cfg.SamDir))
	w.allPads = input.LoadAllPads(w.p.J(w.cfg.SamDir))
	if err != nil {
		w.cfg.Log("controller maps: %v (using defaults)", err)
	}
}

// customStamp is the custom map file's size and time, "" when there is none.
func (w *Watcher) customStamp() string {
	st, err := os.Stat(w.p.J(w.cfg.SamDir + "/sam_controllers.custom.json"))
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d@%d", st.Size(), st.ModTime().UnixNano())
}

// customChanges asks for a rescan when the custom map file changes (the
// menu's "Set up gamepad buttons" writes it). A look every 2 s costs nothing.
func (w *Watcher) customChanges(ctx context.Context, changes chan<- struct{}) {
	last := w.customStamp()
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if now := w.customStamp(); now != last {
			last = now
			select {
			case changes <- struct{}{}:
			default:
			}
		}
	}
}

// signature names the controllers and keyboards the watcher would read,
// and the custom map file's stamp.
func (w *Watcher) signature() string {
	devs, _ := w.p.LoadDevices()
	var b strings.Builder
	b.WriteString(w.customStamp() + ";")
	for _, pad := range input.Pads(devs, w.cfg.Ignore) {
		fmt.Fprintf(&b, "%s=%s;", pad.Node, pad.Device.ID())
	}
	for _, node := range w.p.KeyboardHidraw(devs, w.cfg.Ignore) {
		fmt.Fprintf(&b, "%s;", node)
	}
	if w.cfg.MouseInput {
		for _, node := range input.Mice(devs, w.cfg.Ignore) {
			fmt.Fprintf(&b, "%s;", node)
		}
	}
	return b.String()
}

func drain(c chan struct{}) {
	for {
		select {
		case <-c:
		default:
			return
		}
	}
}

func (w *Watcher) startDevices(ctx context.Context, wg *sync.WaitGroup) string {
	w.gone.Store(0)
	w.loadMappings()
	sig := w.signature()
	devs, err := w.p.LoadDevices()
	if err != nil {
		w.cfg.Log("reading input devices: %v", err)
	}
	for _, d := range devs {
		if w.cfg.Ignore.Skips(d) && !d.Virtual() {
			why := "ignore_input_devices"
			if !w.cfg.Ignore.Listed(d) {
				why = "light gun"
			}
			w.cfg.Log("ignoring %q (%s, %s)", d.Name, d.ID(), why)
		}
	}
	for _, pad := range input.Pads(devs, w.cfg.Ignore) {
		pad := pad
		m := w.mappings.For(pad.Device.ID())
		// The user's own custom file wins; otherwise the buttons the pad is
		// defined with in MiSTer's menu (Start, Select) win over the
		// shipped table and its default guess.
		own := w.custom && w.mappings.Has(pad.Device.ID())
		wg.Add(1)
		go func() { defer wg.Done(); w.pad(ctx, pad, m, own) }()
	}
	for _, node := range w.p.KeyboardHidraw(devs, w.cfg.Ignore) {
		node := node
		w.cfg.Log("watching keyboard %s", node)
		wg.Add(1)
		go func() { defer wg.Done(); w.rawReader(ctx, node, Keyboard, "Button pushed", 300*time.Millisecond) }()
	}
	if w.cfg.MouseInput {
		for _, node := range input.Mice(devs, w.cfg.Ignore) {
			node := node
			wg.Add(1)
			go func() {
				defer wg.Done()
				w.rawReader(ctx, node, Mouse, "Mouse moved", 400*time.Millisecond)
			}()
		}
	}
	return sig
}

// pad polls one joystick's snapshot until it disappears or ctx ends.
func (w *Watcher) pad(ctx context.Context, pad input.Pad, m input.Mapping, own bool) {
	node := w.p.J(pad.Node)
	names := input.ControlNames(node)
	if names == nil {
		names = &input.Names{}
	}
	names.MiSTer = input.MisterLabels(w.p.Root, pad.Device)
	if !own {
		if mm, ok := input.WithMiSTer(m, names); ok {
			m = mm
		}
		// The menu's setup for all gamepads wins over MiSTer's Start and
		// Select; a pad's own entry wins over both.
		if mm, ok := input.WithLabels(m, names, w.allPads); ok {
			m = mm
		}
	} else if mm, ok := input.FillLabels(m, names, w.allPads); ok {
		// A pad's own entry keeps its buttons, and gets the functions it
		// has none for (Mute, Favorite...) from the setup for all gamepads.
		m = mm
	}
	w.cfg.Log("watching controller %s %q (%s, map %q)", pad.Node, pad.Device.Name, pad.Device.ID(), m.Name)
	det := &input.Detector{Mapping: m, Names: names}
	t := time.NewTicker(w.cfg.Poll)
	defer t.Stop()
	for {
		s, err := input.ReadSnapshot(node)
		if errors.Is(err, input.ErrGone) {
			w.cfg.Log("controller %s disconnected", pad.Node)
			w.gone.Add(1)
			return
		}
		if err == nil {
			if a := det.Feed(s); a != input.ActNone {
				w.report(Joy, a.ActivityText(), fmt.Sprintf("%s %s [%s]", pad.Node, a, det.Last))
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// The keyboard's SAM keys (w.keys, from input.LoadKeys): by default the
// SAM controller's, on the MiSTer's own keyboard while SAM shows a game
// (2026-12, asked by users): Enter or P plays the game, N skips, B goes
// back, I ignores the game for good and skips, M mutes or unmutes, F adds
// the game to Favorites; the menu's Controls can
// change them (the custom file's "keyboard" entry). Any other key is "any
// other button" (Space does not pause: asked 2026-12-17).

// rawReader treats any data from a hidraw node or the mouse as activity.
// Closing the file on cancel unblocks the read.
func (w *Watcher) rawReader(ctx context.Context, node string, k Kind, text string, every time.Duration) {
	f, err := os.OpenFile(w.p.J(node), os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		w.cfg.Log("%s %s: %v", k, node, err)
		return
	}
	stop := context.AfterFunc(ctx, func() { f.Close() })
	defer stop()
	defer f.Close()
	buf := make([]byte, 256)
	var held []byte
	var layout *input.KeyLayout
	if k == Keyboard {
		// Where this keyboard's reports carry its keys (report ids, n-key
		// rollover); nil: the 8-byte boot report is assumed.
		layout = input.ReadKeyLayout(w.p.J("/sys/class/hidraw/" + filepath.Base(node) + "/device/report_descriptor"))
	}
	for {
		n, err := f.Read(buf)
		if n > 0 {
			what := node
			if k == Keyboard {
				var key string
				if layout != nil {
					key, held = layout.NewKey(buf[:n], held)
				} else {
					key, held = input.NewKey(buf[:n], held)
				}
				if key == "" {
					// a release, or a report that is not a boot keyboard's
					if held != nil {
						continue
					}
				} else {
					what += " [" + key + "]"
				}
				if t := w.keys[key]; t != "" {
					// A named key acts at once, whatever came just before.
					w.report(k, t, what)
					continue
				}
			}
			w.reportEvery(k, text, what, every)
		}
		if err != nil {
			if ctx.Err() == nil && !errors.Is(err, os.ErrClosed) {
				w.cfg.Log("%s %s stopped: %v", k, node, err)
				w.gone.Add(1)
			}
			return
		}
	}
}

func (w *Watcher) reportEvery(k Kind, text, what string, every time.Duration) {
	w.mu.Lock()
	recent := time.Since(w.lastSent[k]) < every
	w.mu.Unlock()
	if !recent {
		w.report(k, text, what)
	}
}

func (w *Watcher) report(k Kind, text, what string) {
	w.mu.Lock()
	w.lastSent[k] = time.Now()
	w.mu.Unlock()
	w.cfg.Log("input: %s %s", k, what)
	w.cfg.Activity.Touch(k, text)
}

// remoteLog follows /tmp/remote.log, which MiSTer Remote writes for presses
// sent over the network, and counts each "kbd" entry as a key press. A burst
// within a second counts once. The log can be replaced or truncated at any
// time.
func (w *Watcher) remoteLog(ctx context.Context) {
	path := w.p.J("/tmp/remote.log")
	var f *os.File
	var r *bufio.Reader
	defer func() {
		if f != nil {
			f.Close()
		}
	}()
	wait := func(d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(d):
			return true
		}
	}
	for {
		if f == nil {
			var err error
			if f, err = os.Open(path); err != nil {
				f = nil
				if !wait(time.Second) {
					return
				}
				continue
			}
			f.Seek(0, io.SeekEnd)
			r = bufio.NewReader(f)
		}
		line, err := r.ReadString('\n')
		if err == nil {
			if strings.Contains(line, "kbd") {
				w.report(Keyboard, "Button pushed", "MiSTer Remote")
				if !wait(time.Second) {
					return
				}
				f.Seek(0, io.SeekEnd)
				r.Reset(f)
			}
			continue
		}
		// At the end: reopen if replaced, rewind if truncated.
		cur, err1 := os.Stat(path)
		opened, err2 := f.Stat()
		pos, _ := f.Seek(0, io.SeekCurrent)
		switch {
		case err1 != nil || err2 != nil || !os.SameFile(cur, opened):
			f.Close()
			f = nil
		case cur.Size() < pos-int64(r.Buffered()):
			f.Seek(0, io.SeekStart)
			r.Reset(f)
		default:
			if len(line) > 0 {
				// Keep a partial line until the rest arrives.
				f.Seek(-int64(len(line)), io.SeekCurrent)
				r.Reset(f)
			}
		}
		if !wait(500 * time.Millisecond) {
			return
		}
	}
}

// Idle says how long until SAM starts on its own, from the idle loop's
// last look (at most a tick old), or why it won't; ok is false before the
// first look.
func (w *Watcher) Idle() (left time.Duration, why string, ok bool) {
	w.mu.Lock()
	s, seen := w.idle, w.idleSeen
	w.mu.Unlock()
	if !seen {
		return 0, "", false
	}
	// input since the last look restarts the clock
	if last := w.cfg.Activity.Last(); last.After(s.LastActivity) {
		s.LastActivity = last
	}
	s.Now = time.Now()
	left, why = IdleLeft(s, w.cfg.Rules)
	if why == "" {
		// The idle start waits for these; say so rather than count down
		// to a start that won't come.
		if p, pid := blockingProcess(w.p.J("/proc"), os.Getpid(), w.coveredAt()); p != "" {
			return 0, blockingWhy(p, pid), true
		}
	}
	return left, why, true
}

// coveredAt is the last time something else took the screen from a script
// on the console: a SAM session (now while one runs) or a core load, which
// starts a new Main (the menu after a game included). Main's start time
// needs no memory, so it holds across a samd restart (an update) too.
func (w *Watcher) coveredAt() time.Time {
	var at time.Time
	if w.cfg.Covered != nil {
		at = w.cfg.Covered()
	}
	if w.cfg.Main != nil {
		if since := w.cfg.Main().Since; since.After(at) {
			at = since
		}
	}
	return at
}

// idleLoop starts SAM after samtimeout without input, like main's MCP.
func (w *Watcher) idleLoop(ctx context.Context) {
	// The idle clock starts now: a watcher (re)started while the MiSTer
	// sits in the menu waits samtimeout like everyone else, rather than
	// starting SAM before it has read the first button.
	w.cfg.Activity.Clear()
	t := time.NewTicker(w.cfg.Tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		m := w.cfg.Main()
		s := IdleState{Now: time.Now(), LastActivity: w.cfg.Activity.Last(),
			Main: m.PID != 0, Menu: m.Menu(), CoreSince: m.Since}
		w.mu.Lock()
		w.idle, w.idleSeen = s, true
		w.mu.Unlock()
		if !ShouldStart(s, w.cfg.Rules) {
			w.maybePrepare(s)
			continue
		}
		w.mu.Lock()
		busy := w.starting
		w.mu.Unlock()
		if busy || w.cfg.Running != nil && w.cfg.Running() {
			continue
		}
		if w.cfg.DryRun {
			w.cfg.Log("idle for %s: would start SAM now (dry run)", w.cfg.Rules.Timeout)
			w.cfg.Activity.Clear()
			continue
		}
		w.cfg.Activity.Clear()
		if p, pid := blockingProcess(w.p.J("/proc"), os.Getpid(), w.coveredAt()); p != "" {
			w.cfg.Log("idle, but not starting SAM while this runs (pid %d): %s", pid, p)
			continue
		}
		w.cfg.Log("no activity for %s, starting SAM", w.cfg.Rules.Timeout)
		w.mu.Lock()
		w.starting = true
		w.mu.Unlock()
		go func() {
			if err := w.cfg.StartSAM(ctx); err != nil {
				w.cfg.Log("starting SAM: %v", err)
			}
			w.cfg.Activity.Clear()
			w.mu.Lock()
			w.starting = false
			w.mu.Unlock()
		}()
	}
}

// maybePrepare calls Prepare once a countdown gets within PrepareAhead of
// its start; input that restarts the countdown arms it again.
func (w *Watcher) maybePrepare(s IdleState) {
	if w.cfg.Prepare == nil || w.cfg.DryRun {
		return
	}
	left, why := IdleLeft(s, w.cfg.Rules)
	if why != "" || left > w.cfg.PrepareAhead {
		w.prepared = time.Time{}
		return
	}
	if w.prepared.Equal(s.LastActivity) {
		return
	}
	w.mu.Lock()
	busy := w.starting
	w.mu.Unlock()
	if busy || w.cfg.Running != nil && w.cfg.Running() {
		return
	}
	if p, _ := blockingProcess(w.p.J("/proc"), os.Getpid(), w.coveredAt()); p != "" {
		return
	}
	w.prepared = s.LastActivity
	w.cfg.Prepare()
}

func (w *Watcher) runOnScript(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, w.cfg.OnScript, "start")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
