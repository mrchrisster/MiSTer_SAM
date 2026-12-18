package session

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/launch"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mister"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/picker"
)

type fakePicker struct {
	mu       sync.Mutex
	n        int
	cores    []string
	dropped  []string
	excluded []string
	fail     error
}

func (p *fakePicker) Next() (picker.Pick, error) { return p.NextOn("") }
func (p *fakePicker) NextOn(core string) (picker.Pick, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fail != nil {
		return picker.Pick{}, p.fail
	}
	if core == "" {
		core = p.cores[p.n%len(p.cores)]
	}
	p.n++
	return picker.Pick{Core: core, Path: fmt.Sprintf("/games/%s/%d.rom", core, p.n)}, nil
}
func (p *fakePicker) Drop(core string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.dropped = append(p.dropped, core)
	var keep []string
	for _, c := range p.cores {
		if c != core {
			keep = append(keep, c)
		}
	}
	p.cores = keep
	if len(keep) == 0 {
		p.fail = errors.New("none left")
	}
}
func (p *fakePicker) Exclude(core, game string) { p.excluded = append(p.excluded, game) }

type fakeLauncher struct {
	mu        sync.Mutex
	launched  []string
	paths     []string
	relaunch  int
	failCore  map[string]error
	launchedC chan launch.Game
	hang      chan struct{} // set: Launch waits like a hung Main, until ctx ends
	during    func(n int)   // called inside the nth Launch (from 1), as the game loads
}

func (l *fakeLauncher) Launch(ctx context.Context, core, path string) (launch.Game, error) {
	if l.hang != nil {
		close(l.hang)
		<-ctx.Done()
		return launch.Game{}, ctx.Err()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.failCore[core]; err != nil {
		return launch.Game{}, err
	}
	g := launch.Game{Core: core, Path: path, Name: path, Cmd: "load_core x"}
	l.launched = append(l.launched, core)
	l.paths = append(l.paths, path)
	if l.during != nil {
		l.during(len(l.launched))
	}
	if l.launchedC != nil {
		l.launchedC <- g
	}
	return g, nil
}
func (l *fakeLauncher) Relaunch(g launch.Game) error { l.relaunch++; return nil }
func (l *fakeLauncher) Wait()                        {}

type rig struct {
	s        *Session
	p        *fakePicker
	l        *fakeLauncher
	cmd      *mister.Recorder
	events   chan Event
	restored int
	ended    []Ending
	main     *fakeMain
	counting chan struct{} // a game's countdown started
}

// fakeMain is MiSTer Main in /proc: a load_core restarts it with a new pid
// on that core, unless it is busy (hung).
type fakeMain struct {
	mu   sync.Mutex
	st   mister.MainState
	hung bool
	lose bool // the next load lands while Main restarts into the game
	gone bool // the FIFO the last command went into was replaced
}

func (m *fakeMain) Main() mister.MainState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.st
}

func (m *fakeMain) set(st mister.MainState) { m.mu.Lock(); m.st = st; m.mu.Unlock() }

func (m *fakeMain) load(cmd string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.hung || !strings.HasPrefix(cmd, "load_core ") {
		return
	}
	m.gone = false
	if m.lose {
		m.lose, m.gone = false, true
		m.st = mister.MainState{PID: m.st.PID + 2, Count: 1, Args: m.st.Args}
		return
	}
	m.st = mister.MainState{PID: m.st.PID + 2, Count: 1, Args: []string{"/media/fat/MiSTer", strings.TrimPrefix(cmd, "load_core ")}}
}

func newRig(cores ...string) *rig {
	r := &rig{
		p:      &fakePicker{cores: cores},
		l:      &fakeLauncher{launchedC: make(chan launch.Game, 100)},
		cmd:    &mister.Recorder{},
		events: make(chan Event, 10),
		main:   &fakeMain{st: mister.MainState{PID: 100, Count: 1, Args: []string{"/media/fat/MiSTer", "/media/fat/_Console/NES.rbf"}}},
	}
	r.counting = make(chan struct{}, 100)
	r.cmd.OnSend = r.main.load
	r.cmd.Lost = func() bool { r.main.mu.Lock(); defer r.main.mu.Unlock(); return r.main.gone }
	r.s = New(Config{
		Picker: r.p, Launcher: r.l, Cmd: r.cmd, GameTimer: time.Hour,
		ListenJoy: true, ListenKeyboard: true, ListenMouse: false,
		Restore:  func() error { r.restored++; return nil },
		OnEnd:    func(e Ending, g launch.Game) { r.ended = append(r.ended, e) },
		Main:     r.main.Main,
		MenuWait: 200 * time.Millisecond,
	})
	r.s.counting = func() {
		select {
		case r.counting <- struct{}{}:
		default:
		}
	}
	return r
}

type result struct {
	end Ending
	err error
}

func (r *rig) start(ctx context.Context, first string) chan result {
	done := make(chan result, 1)
	go func() {
		e, err := r.s.Run(ctx, r.events, first)
		done <- result{e, err}
	}()
	return done
}

func (r *rig) waitLaunch(t *testing.T) launch.Game {
	t.Helper()
	select {
	case g := <-r.l.launchedC:
		return g
	case <-time.After(2 * time.Second):
		t.Fatal("no launch")
	}
	return launch.Game{}
}

// waitGame is waitLaunch, then waits until the session counts the game
// down. Use it before an input on the session's first game: an input that
// lands before the countdown is that game's stale one and is dropped.
func (r *rig) waitGame(t *testing.T) launch.Game {
	t.Helper()
	g := r.waitLaunch(t)
	select {
	case <-r.counting:
	case <-time.After(2 * time.Second):
		t.Fatal("no countdown")
	}
	return g
}

func (r *rig) finish(t *testing.T, done chan result) result {
	t.Helper()
	select {
	case res := <-done:
		return res
	case <-time.After(2 * time.Second):
		t.Fatal("session did not end")
	}
	return result{}
}

func TestStartButtonKeepsTheGame(t *testing.T) {
	r := newRig("nes", "snes")
	done := r.start(context.Background(), "")
	r.waitGame(t)
	r.events <- Event{Kind: InputStart}
	res := r.finish(t, done)
	if res.end != EndPlay || r.restored != 1 || len(r.cmd.Cmds) != 0 || r.l.relaunch != 0 {
		t.Fatalf("%+v restored %d cmds %v", res, r.restored, r.cmd.Cmds)
	}
	if r.s.Status().Active {
		t.Fatal("status still active")
	}
}

func TestOtherButtonGoesToMenuUnlessPlayCurrent(t *testing.T) {
	r := newRig("nes")
	done := r.start(context.Background(), "")
	r.waitGame(t)
	r.events <- Event{Kind: InputOther}
	if res := r.finish(t, done); res.end != EndMenu || strings.Join(r.cmd.Cmds, ",") != "load_core /media/fat/menu.rbf" {
		t.Fatalf("%+v %v", res, r.cmd.Cmds)
	}

	r = newRig("nes")
	r.s.cfg.PlayCurrent = true
	r.s.cfg.MuteCore = true
	done = r.start(context.Background(), "")
	r.waitGame(t)
	r.events <- Event{Kind: InputKeyboard}
	if res := r.finish(t, done); res.end != EndPlay || r.l.relaunch != 1 {
		t.Fatalf("%+v relaunch %d", res, r.l.relaunch)
	}
}

// The menu is asked for once: a second load_core would only restart it
// again once Main gets to its pipe (it reads it after a big game is up).
func TestMenuLoadedOnce(t *testing.T) {
	r := newRig("nes")
	done := r.start(context.Background(), "")
	r.waitLaunch(t)
	r.main.hung = true // Main busy: the menu never comes up in time
	r.events <- Event{Kind: CmdStop}
	r.finish(t, done)
	if len(r.cmd.Cmds) != 1 || r.restored != 1 {
		t.Fatalf("cmds %v restored %d", r.cmd.Cmds, r.restored)
	}
}

// A stop that lands while Main restarts into the game goes into the old
// Main's FIFO and is lost: the menu is asked for again, once.
func TestStopDuringRestartResendsMenu(t *testing.T) {
	r := newRig("nes")
	done := r.start(context.Background(), "")
	r.waitLaunch(t)
	r.main.mu.Lock()
	r.main.lose = true
	r.main.mu.Unlock()
	r.events <- Event{Kind: CmdStop}
	r.finish(t, done)
	if len(r.cmd.Cmds) != 2 || !r.main.Main().Menu() {
		t.Fatalf("cmds %v main %+v", r.cmd.Cmds, r.main.Main())
	}
}

func TestNextSkipsAndNextOnCore(t *testing.T) {
	r := newRig("nes", "snes")
	r.s.cfg.IgnoreWhenSkip = true
	done := r.start(context.Background(), "gb")
	if g := r.waitGame(t); g.Core != "gb" {
		t.Fatalf("first core %s", g.Core)
	}
	r.events <- Event{Kind: InputNext}
	g := r.waitLaunch(t)
	if len(r.p.excluded) != 1 {
		t.Fatal("ignore_when_skip did not exclude")
	}
	r.events <- Event{Kind: CmdNext, Core: "psx"}
	if g = r.waitLaunch(t); g.Core != "psx" {
		t.Fatalf("next on psx gave %s", g.Core)
	}
	r.events <- Event{Kind: CmdStop}
	r.finish(t, done)
}

func TestDisabledInputIgnored(t *testing.T) {
	r := newRig("nes")
	done := r.start(context.Background(), "")
	r.waitLaunch(t)
	r.events <- Event{Kind: InputMouse} // listenmouse off
	time.Sleep(50 * time.Millisecond)
	select {
	case <-done:
		t.Fatal("mouse ended the session")
	default:
	}
	r.events <- Event{Kind: CmdPlay}
	if res := r.finish(t, done); res.end != EndPlay {
		t.Fatal(res)
	}
}

func TestTimerAdvances(t *testing.T) {
	r := newRig("nes", "snes")
	r.s.cfg.GameTimer = 30 * time.Millisecond
	done := r.start(context.Background(), "")
	for i := 0; i < 3; i++ {
		r.waitLaunch(t)
	}
	r.events <- Event{Kind: CmdStop}
	r.finish(t, done)
}

func TestStaleInputDroppedButCommandsKept(t *testing.T) {
	r := newRig("nes")
	r.events <- Event{Kind: InputOther} // before the game appeared
	r.events <- Event{Kind: CmdPlay}
	done := r.start(context.Background(), "")
	r.waitLaunch(t)
	if res := r.finish(t, done); res.end != EndPlay {
		t.Fatalf("%+v", res)
	}
}

// samd stopping (an update) leaves no attract game on screen: one menu
// command, no waiting; the device run left NeoGeo CD playing after one.
func TestShutdownLoadsTheMenuOnce(t *testing.T) {
	r := newRig("nes")
	ctx, cancel := context.WithCancel(context.Background())
	done := r.start(ctx, "")
	r.waitLaunch(t)
	cancel()
	if res := r.finish(t, done); res.end != EndShutdown || r.restored != 1 || len(r.cmd.Cmds) != 1 || !strings.Contains(r.cmd.Cmds[0], "menu.rbf") {
		t.Fatalf("%+v %d %v", res, r.restored, r.cmd.Cmds)
	}
}

func TestUnavailableCoreDroppedAndOthersPlay(t *testing.T) {
	r := newRig("amiga", "nes")
	r.l.failCore = map[string]error{"amiga": launch.ErrUnavailable}
	done := r.start(context.Background(), "")
	if g := r.waitLaunch(t); g.Core != "nes" || r.p.dropped[0] != "amiga" {
		t.Fatalf("%v %v", g, r.p.dropped)
	}
	r.events <- Event{Kind: CmdStop}
	r.finish(t, done)
}

func TestNothingToPlayEndsCleanly(t *testing.T) {
	r := newRig("nes")
	r.l.failCore = map[string]error{"nes": errors.New("cmd fifo gone")}
	res := r.finish(t, r.start(context.Background(), ""))
	if res.end != EndError || !errors.Is(res.err, ErrNothingToPlay) || r.restored != 1 || len(r.ended) != 1 {
		t.Fatalf("%+v restored %d", res, r.restored)
	}
}

func TestZaparooLeavesTheCoreAlone(t *testing.T) {
	r := newRig("nes")
	r.s.cfg.ListenJoy = false // zaparoo counts even with joy off
	done := r.start(context.Background(), "")
	r.waitLaunch(t)
	r.events <- Event{Kind: InputZaparoo}
	if res := r.finish(t, done); res.end != EndZaparoo || len(r.cmd.Cmds) != 0 || r.restored != 1 {
		t.Fatalf("%+v", res)
	}
}

func TestStopJumpsTheQueue(t *testing.T) {
	r := newRig("nes")
	r.s.cfg.GameTimer = time.Hour
	done := r.start(context.Background(), "")
	r.waitLaunch(t)
	r.s.Stop()
	r.s.Stop() // twice is fine
	if res := r.finish(t, done); res.end != EndMenu {
		t.Fatalf("%+v", res)
	}
	// Stop before the first game: nothing launches.
	r = newRig("nes")
	r.s.Stop()
	if res := r.finish(t, r.start(context.Background(), "")); res.end != EndMenu || len(r.l.launched) != 0 {
		t.Fatalf("%+v %v", res, r.l.launched)
	}
}

type videoPicker struct {
	picks []picker.Pick
	i     int
}

func (v *videoPicker) Next() (picker.Pick, error) {
	p := v.picks[v.i%len(v.picks)]
	v.i++
	return p, nil
}
func (v *videoPicker) NextOn(string) (picker.Pick, error) { return v.Next() }
func (v *videoPicker) Drop(string)                        {}
func (v *videoPicker) Exclude(string, string)             {}

func videoRig(picks ...picker.Pick) (*rig, chan string, chan struct{}) {
	r := newRig("nes")
	started := make(chan string, 10)
	release := make(chan struct{})
	r.s.cfg.Picker = &videoPicker{picks: picks}
	r.s.cfg.Video = func(ctx context.Context, file string) error {
		started <- file
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-release:
			return nil
		}
	}
	return r, started, release
}

func TestCommercialThenItsGame(t *testing.T) {
	r, started, release := videoRig(picker.Pick{Core: "nes", Path: "/g/Zelda.nes", Video: "zelda.mp4"})
	done := r.start(context.Background(), "")
	if f := <-started; f != "zelda.mp4" {
		t.Fatal(f)
	}
	release <- struct{}{} // the commercial ends
	if g := r.waitLaunch(t); g.Path != "/g/Zelda.nes" {
		t.Fatal(g)
	}
	r.events <- Event{Kind: CmdStop}
	r.finish(t, done)
}

func TestStartDuringCommercialPlaysTheGame(t *testing.T) {
	r, started, _ := videoRig(picker.Pick{Core: "nes", Path: "/g/Zelda.nes", Video: "zelda.mp4"})
	done := r.start(context.Background(), "")
	<-started
	r.events <- Event{Kind: InputStart}
	r.waitLaunch(t)
	if res := r.finish(t, done); res.end != EndPlay {
		t.Fatalf("%+v", res)
	}
}

func TestNextSkipsVideoAndStopEndsIt(t *testing.T) {
	r, started, _ := videoRig(picker.Pick{Video: "a.mp4"}, picker.Pick{Video: "b.mp4"})
	done := r.start(context.Background(), "")
	<-started
	r.events <- Event{Kind: CmdNext}
	if f := <-started; f != "b.mp4" {
		t.Fatal(f)
	}
	r.events <- Event{Kind: InputOther}
	if res := r.finish(t, done); res.end != EndMenu || len(r.l.launched) != 0 {
		t.Fatalf("%+v %v", res, r.l.launched)
	}
}

// A stop while Main is being checked (load_core sent, CORENAME not yet
// rewritten) ends the session at once instead of after the launch timeout.
func TestStopDuringLaunchCheck(t *testing.T) {
	r := newRig("nes")
	r.l.hang = make(chan struct{})
	done := r.start(context.Background(), "")
	<-r.l.hang
	r.s.Stop()
	if res := r.finish(t, done); res.end == EndError || res.err != nil || r.restored != 1 {
		t.Fatalf("%+v restored %d", res, r.restored)
	}
}

// The device run loaded the menu by hand while SAM played; SAM went on
// "playing" with the sound muted. A new Main, seen twice, ends the session
// and leaves the new core alone; a fork that shows once does not.
func TestCoreLoadedElsewhere(t *testing.T) {
	r := newRig("nes")
	r.s.cfg.Takeover = true
	r.s.cfg.CoreCheck = 40 * time.Millisecond
	done := r.start(context.Background(), "")
	r.waitLaunch(t)
	time.Sleep(60 * time.Millisecond)
	base := r.main.Main()
	r.main.set(mister.MainState{PID: base.PID + 1, Count: 1, Args: base.Args}) // a fork
	time.Sleep(5 * time.Millisecond)
	r.main.set(base)
	time.Sleep(120 * time.Millisecond)
	select {
	case <-done:
		t.Fatal("a passing fork ended the session")
	default:
	}
	// A load under way (two Mains) never counts, however long it shows.
	r.main.set(mister.MainState{PID: 900, Count: 2, Args: base.Args})
	time.Sleep(120 * time.Millisecond)
	select {
	case <-done:
		t.Fatal("an unsettled Main ended the session")
	default:
	}
	r.main.set(mister.MainState{PID: 900, Count: 1, Args: []string{"/media/fat/MiSTer", "/media/fat/menu.rbf"}})
	res := r.finish(t, done)
	if res.end != EndZaparoo || len(r.cmd.Cmds) != 0 || r.restored != 1 {
		t.Fatalf("%+v cmds %v restored %d", res, r.cmd.Cmds, r.restored)
	}
}

// An idle start the user interrupts (a press while lists build and the
// first game loads) acts on that game, as the MCP's pending action did:
// here any button ends SAM at the menu. Later games still drop stale input.
func TestEarlyInputOnIdleStart(t *testing.T) {
	r := newRig("nes")
	r.s.cfg.EarlyInput = true
	r.events <- Event{Kind: InputOther}
	done := r.start(context.Background(), "")
	r.waitLaunch(t)
	if res := r.finish(t, done); res.end != EndMenu {
		t.Fatalf("%+v", res)
	}
}

// Christoph: a big arcade game (Darkstalkers) takes a while to load, and a
// press meanwhile must end SAM (main ignored it). From the second game on,
// input during the load counts; the first game of a menu start still drops
// it (the key that chose Start).
func TestInputDuringLoadCounts(t *testing.T) {
	r := newRig("nes")
	r.l.during = func(n int) {
		if n == 2 {
			r.events <- Event{Kind: InputOther}
		}
	}
	done := r.start(context.Background(), "")
	r.waitLaunch(t)
	r.events <- Event{Kind: CmdNext}
	r.waitLaunch(t)
	if res := r.finish(t, done); res.end != EndMenu {
		t.Fatalf("%+v", res)
	}
}

// A hung Main reads no commands: the session ends at once and sends no
// menu (it would only sit unread for MenuWait).
func TestHungMainGetsNoMenu(t *testing.T) {
	r := newRig("nes", "snes")
	r.l.failCore = map[string]error{"nes": launch.ErrMainHung, "snes": launch.ErrMainHung}
	res := r.finish(t, r.start(context.Background(), "nes"))
	if res.end != EndError || !errors.Is(res.err, launch.ErrMainHung) || len(r.cmd.Cmds) != 0 || r.restored != 1 {
		t.Fatalf("%+v cmds %v restored %d", res, r.cmd.Cmds, r.restored)
	}
}

func TestVideoTitle(t *testing.T) {
	for _, c := range [][3]string{
		{"/tmp/.SAM_tmp/SAMvideos/GB-Tetris_2.mov", "Tetris 2", "GB commercial"},
		{"/x/Arcade- Gauntlet Atari commercial.avi", "Gauntlet Atari", "Arcade commercial"},
		{"/x/Nintendo Power Pad for NES (1988) TV Commercial.mp4", "Nintendo Power Pad for NES (1988)", "Commercial"},
		{"/x/my holiday.mkv", "my holiday", "Video"},
		{"/x/TurboDuo-Promotional Video - SimEarth.avi", "Promotional Video - SimEarth", "TurboDuo commercial"},
		{"/x/7-UP, Spot Promotion commercial.mp4", "7-UP, Spot Promotion", "Commercial"},
		{"/x/32X-Doom.mp4", "Doom", "32X commercial"},
	} {
		if title, label := VideoTitle(c[0]); title != c[1] || label != c[2] {
			t.Errorf("%s: %q %q", c[0], title, label)
		}
	}
}

// During a commercial the status says so: its title, file, system, length
// (the Monitor reads it through `status` and SAM_state).
func TestCommercialStatus(t *testing.T) {
	r, started, release := videoRig(picker.Pick{Core: "n64", Path: "/g/MP3.z64",
		Video: "/tmp/N64-Mario Party 3 Rest in Pieces.mp4", VideoCore: "n64", VideoGame: "Mario Party 3"})
	var got Status
	seen := make(chan struct{}, 1)
	r.s.cfg.VideoLength = func(string) (time.Duration, bool) { return 16 * time.Second, true }
	r.s.cfg.OnVideo = func(st Status) { got = st; seen <- struct{}{} }
	done := r.start(context.Background(), "")
	<-started
	<-seen
	st := r.s.Status()
	if st.Playing != "commercial" || st.Game.Name != "Mario Party 3 Rest in Pieces" || st.Game.Core != "n64" ||
		st.Game.Pretty != "Nintendo N64" || st.Timer != 16*time.Second || st.AdGame != "Mario Party 3" ||
		st.Game.Path != "/tmp/N64-Mario Party 3 Rest in Pieces.mp4" || st.StartedAt.IsZero() || got != st {
		t.Fatalf("%+v / %+v", st, got)
	}
	release <- struct{}{}
	if g := r.waitGame(t); g.Path != "/g/MP3.z64" || r.s.Status().Playing != "game" {
		t.Fatal(g, r.s.Status())
	}
	r.events <- Event{Kind: CmdStop}
	r.finish(t, done)
}

func TestVideoStatus(t *testing.T) {
	for _, c := range []struct {
		pick                     picker.Pick
		length                   time.Duration
		playing, name, sys, core string
	}{
		{picker.Pick{Video: "/v/N64-Mario Party 3 Rest in Pieces.avi"}, 0, "commercial", "Mario Party 3 Rest in Pieces", "N64", ""},
		{picker.Pick{Video: "/v/x.mp4", VideoCore: "snes", VideoGame: "X"}, time.Minute, "commercial", "x", "Super Nintendo", "snes"},
		{picker.Pick{Video: "/v/My holiday.mp4"}, 0, "video", "My holiday", "", ""},
	} {
		st := VideoStatus(c.pick, func(string) (time.Duration, bool) { return c.length, c.length > 0 })
		if st.Playing != c.playing || st.Game.Name != c.name || st.Game.Pretty != c.sys || st.Game.Core != c.core || st.Timer != c.length {
			t.Errorf("%v: %+v", c.pick, st)
		}
	}
}

// One system that keeps failing to launch (not "unavailable": Main never
// loads it, say) leaves the session; the others play on and SAM keeps
// running (a CD32 failure stopped SAM, 2026-12-11).
func TestFailingCoreDroppedAndSessionGoesOn(t *testing.T) {
	r := newRig("amigacd32", "nes")
	r.l.failCore = map[string]error{"amigacd32": fmt.Errorf("launch: %w within 10s", launch.ErrNotLoaded)}
	done := r.start(context.Background(), "")
	if g := r.waitLaunch(t); g.Core != "nes" {
		t.Fatal(g)
	}
	r.events <- Event{Kind: CmdNext}
	if g := r.waitLaunch(t); g.Core != "nes" {
		t.Fatal(g)
	}
	r.p.mu.Lock()
	dropped := append([]string(nil), r.p.dropped...)
	r.p.mu.Unlock()
	if len(dropped) != 1 || dropped[0] != "amigacd32" {
		t.Fatal("dropped", dropped)
	}
	r.events <- Event{Kind: CmdNext}
	if g := r.waitLaunch(t); g.Core != "nes" {
		t.Fatal(g)
	}
	r.events <- Event{Kind: CmdStop}
	if res := r.finish(t, done); res.end == EndError {
		t.Fatalf("%+v", res)
	}
}

// A game that can't launch here (a CD32 disc with no launcher) is left out;
// its core stays, and it does not count as Main failing.
func TestUnavailableGameExcluded(t *testing.T) {
	r := newRig("amigacd32", "nes")
	r.l.failCore = map[string]error{"amigacd32": fmt.Errorf("launch: no launcher: %w", launch.ErrGame)}
	r.s.cfg.LaunchFailed = 1
	done := r.start(context.Background(), "")
	if g := r.waitLaunch(t); g.Core != "nes" {
		t.Fatal(g)
	}
	if len(r.p.excluded) != 1 || len(r.p.dropped) != 0 {
		t.Fatal(r.p.excluded, r.p.dropped)
	}
	r.events <- Event{Kind: CmdStop}
	r.finish(t, done)
}

// A mode's input hook (M82) sees Start and a press made while the game
// loaded, so neither ends the session; Next tells the mode it skipped.
func TestModeInputKeepsTheSession(t *testing.T) {
	r := newRig("nes")
	// The hooks run on the session's goroutine: guard what they record.
	var mu sync.Mutex
	var seen []EventKind
	var skipped []string
	snap := func() ([]EventKind, []string) {
		mu.Lock()
		defer mu.Unlock()
		return append([]EventKind(nil), seen...), append([]string(nil), skipped...)
	}
	// until waits for the session to have handled what was sent; a fixed
	// sleep failed on a loaded CI runner.
	until := func(what string, ok func(seen []EventKind, skipped []string) bool) {
		t.Helper()
		for end := time.Now().Add(2 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			if sn, sk := snap(); ok(sn, sk) {
				return
			} else if time.Now().After(end) {
				t.Fatalf("%s: mode saw %v, skip hook got %v", what, sn, sk)
			}
		}
	}
	r.s.cfg.Extend = func(ev Event, g launch.Game) (time.Duration, bool) {
		mu.Lock()
		seen = append(seen, ev.Kind)
		mu.Unlock()
		return time.Hour, true
	}
	r.s.cfg.Skip = func(g launch.Game) {
		mu.Lock()
		skipped = append(skipped, g.Path)
		mu.Unlock()
	}
	r.l.during = func(n int) {
		if n == 2 { // a press while the second game loads
			r.events <- Event{Kind: InputOther}
		}
	}
	done := r.start(context.Background(), "")
	g := r.waitGame(t)
	r.events <- Event{Kind: InputStart}
	r.events <- Event{Kind: InputOther}
	until("Start and a press", func(sn []EventKind, _ []string) bool { return len(sn) >= 2 })
	select {
	case res := <-done:
		t.Fatalf("a button ended the session: %+v", res)
	default:
	}
	if sn, _ := snap(); len(sn) != 2 || sn[0] != InputStart {
		t.Fatalf("mode saw %v", sn)
	}
	// A press made while the next game loads goes to the mode too.
	r.events <- Event{Kind: InputNext}
	r.waitLaunch(t)
	until("a press during the load", func(sn []EventKind, sk []string) bool { return len(sn) >= 3 && len(sk) >= 1 })
	select {
	case res := <-done:
		t.Fatalf("input during load ended the session: %+v", res)
	default:
	}
	sn, sk := snap()
	if len(sk) != 1 || sk[0] != g.Path {
		t.Fatalf("skip hook got %v", sk)
	}
	if len(sn) != 3 {
		t.Fatalf("mode saw %v", sn)
	}
	r.events <- Event{Kind: CmdStop}
	r.finish(t, done)
}
