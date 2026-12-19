// Package session is SAM's attract loop: pick a game, launch it, count
// down, and react to input and commands. It replaces main's loop_core,
// run_countdown_timer, handle_joy_activity and play_or_exit, and is the
// only place a session ends, so audio and boot ROMs are always put back the
// same way whatever stopped it.
package session

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/cores"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/launch"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mister"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/picker"
)

// Event is something that can end or change the countdown.
type Event struct {
	Kind EventKind
	Core string // KindNext: play this core next ("next on snes")
	Path string // KindNext with Core: play this game next (search)
	// Key: a key on a keyboard sent it (Enter, N, B, I, Space on the
	// MiSTer's own keyboard): it counts only with listenkeyboard on.
	Key bool
	// Pad: a pad's ignore button sent it: it counts only with listenjoy on.
	Pad bool
	// Toggle: CmdSound from a pad's or the keyboard's mute button: the
	// session turns the sound on or off itself (the socket's mute changed
	// the setting before it sent CmdSound).
	Toggle bool
}

type EventKind int

const (
	// Input, as main's activity files report it.
	InputStart    EventKind = iota // the mapped Start button: play this game
	InputNext                      // the mapped Next button: skip
	InputOther                     // any other button or stick
	InputKeyboard                  // a key
	InputMouse                     // mouse movement or a click
	InputZaparoo                   // an NFC tap: Zaparoo launches its own game
	InputPrev                      // the mapped Prev button (sam_controllers.json "prev"): the game before
	// Commands, from the socket.
	CmdNext   // skip to the next game
	CmdPlay   // keep playing this game and end SAM
	CmdStop   // end SAM and go to the menu
	CmdIgnore // never show this game again, then skip
	CmdPause  // stop or restart the game timer (the controller's space)
	CmdPrev   // go back to the game before this one
	CmdSound  // the controller's mute key: apply the sound setting to the game showing
	// CmdFavorite: add the game showing to Favorites; it keeps playing.
	CmdFavorite
	// CoreChanged: something other than SAM loaded a core (the user from
	// the OSD, a script, MiSTer Remote). SAM steps aside and leaves it.
	CoreChanged
)

func (k EventKind) String() string {
	return [...]string{"start button", "next button", "controller", "keyboard", "mouse", "zaparoo", "prev button",
		"next", "play", "stop", "ignore", "pause", "previous game", "sound", "favorite", "core loaded by something else"}[k]
}

// Ending says how a session ended.
type Ending int

const (
	EndMenu     Ending = iota // stopped: back to MiSTer's menu
	EndPlay                   // the user kept the current game
	EndZaparoo                // Zaparoo or something else took over: leave the core alone
	EndShutdown               // samd itself is stopping
	EndError                  // no game could be launched
	EndReload                 // settings changed: the daemon starts a new session, no menu, sound stays muted
)

func (e Ending) String() string {
	return [...]string{"menu", "play", "taken over", "shutdown", "error", "reload"}[e]
}

// Picker is picker.Picker's session API.
type Picker interface {
	Next() (picker.Pick, error)
	NextOn(core string) (picker.Pick, error)
	Drop(core string)
	Exclude(core, game string)
}

// Launcher is launch.Launcher's session API.
type Launcher interface {
	Launch(ctx context.Context, core, path string) (launch.Game, error)
	Relaunch(g launch.Game) error
	Wait()
}

// Config is what a session needs. Zero hooks are skipped.
type Config struct {
	Picker    Picker
	Launcher  Launcher
	Cmd       mister.Commander
	GameTimer time.Duration
	Mode      string // normal, roulette, m82, samvideo (for SAM_state)
	Rating    string // kids, mature or no: shown by the controller
	// Corelist is the cores the session was built with (after the rating
	// filter); Cores, when set, says which are still in play. Shown by
	// the controller.
	Corelist []string
	Cores    func() []string
	// Pool, when set, is a core's game pool: the games the filters leave
	// in play and the games on its list before them; ok false until the
	// core's list has been filtered this session.
	Pool func(core string) (inPlay, total int, ok bool)
	// Music, when set, is the background music's state for the controller:
	// what plays, or "on" when the player names nothing.
	Music func() string

	ListenJoy, ListenKeyboard, ListenMouse bool
	PlayCurrent                            bool // ini playcurrentgame: any input keeps the game
	IgnoreWhenSkip                         bool // ini ignore_when_skip
	MuteCore                               bool // mute=core: a kept game is reloaded to get its sound back
	// CoreMuted, when set, replaces MuteCore (the controller's mute key
	// changes it during a session).
	CoreMuted func() bool
	// Sound applies the sound setting, which the mute key just changed, to
	// the game showing (CmdSound). VideoSound applies it while a video plays.
	Sound      func(g launch.Game)
	VideoSound func()
	// SoundOn and SetSound read and change the sound setting (the mute
	// key); the next launch follows it, CmdSound applies it at once.
	SoundOn  func() bool
	SetSound func(on bool)

	Prepare       func() error              // before the first game: boot ROMs, crash repair
	Restore       func() error              // sound and boot ROMs back; must be safe to repeat
	ClearActivity func()                    // main's activity_reset
	Ignore        func(launch.Game) error   // add the game to its core's exclude list
	Favorite      func(launch.Game) error   // add the game to Favorites (CmdFavorite)
	OnLaunch      func(launch.Game)         // hooks: tty2oled, SAM_state, the monitor
	OnEnd         func(Ending, launch.Game) // hooks: tty2oled, BGM, SAM_state
	// GameDone hears that a game's turn is over, before the next launch
	// changes the picture (the static screen watch stops there).
	GameDone func(g launch.Game)
	// History records every game launched; "previous game" goes back
	// through it. Nil: no history, and a prev event is ignored.
	History *History

	// Extend lets a mode keep the game on input that would otherwise end
	// the session (M82: a button press on a game gives the player
	// m82_game_timer to play it). It returns true to keep counting down,
	// with the new time left, or 0 to leave the timer as it is.
	Extend func(ev Event, g launch.Game) (time.Duration, bool)
	// Skip tells the mode that Next (the button or the command) left g, before
	// the next pick (M82: Game Select goes past the menu to the next game).
	Skip func(g launch.Game)
	// Quit says that a player's input ends the session to the menu, before
	// Extend sees it (M82: Start on the M82 menu ROM).
	Quit func(ev Event, g launch.Game) bool

	// Video plays a pick's video (SAM video, TV commercials) and returns
	// when it ends or ctx is cancelled. BeforeVideo runs first (sound on).
	Video       func(ctx context.Context, file string) error
	BeforeVideo func()
	// VideoLength reads a video file's length (ok false: unknown). It
	// sets Status.Timer while the video plays.
	VideoLength func(file string) (time.Duration, bool)
	// OnVideo runs as a video starts, with its Status (the state file).
	OnVideo func(Status)

	MenuPath string // default /media/fat/menu.rbf
	// BeforeMenu waits, briefly, for a game that is still loading.
	BeforeMenu func()
	// Main finds MiSTer Main in /proc (default the real one). Main
	// re-executes itself for every core load, so a new pid is a load;
	// /tmp/CORENAME is not used, it lags by seconds on big games.
	Main func() mister.MainState
	// Takeover: while a game plays, look at Main every CoreCheck (default
	// 2s); a new Main seen twice in a row means someone else loaded a core
	// or the menu.
	Takeover  bool
	CoreCheck time.Duration
	// Reload, when it reports true between games, ends the session with
	// EndReload so the daemon can rebuild it from the changed ini.
	Reload func() bool
	// EarlyInput: input during the session's first launch counts. Off, it
	// is dropped (the key that picked Start in the menu); later games
	// always act on input that came while they loaded.
	EarlyInput   bool
	MenuWait     time.Duration // how long Main may take to restart on the menu; default 20s
	LaunchFailed int           // consecutive launch failures before giving up; default 3
	// CoreFailed is how many failed launches in a row drop a core for the
	// session (default 2), so one core that fails (say Main never restarts
	// into it) never ends the session while others play.
	CoreFailed int
	// StartCheck, when set, runs beside each game's countdown and returns
	// an error if the game loaded but never started (launch.Started: an
	// AmigaVision launch stuck on the Kickstart screen). The game is then
	// launched once more; a second failure skips it, and CoreFailed games
	// of one core skipped so in a row drop that core for the session.
	StartCheck func(ctx context.Context, g launch.Game) error

	Now func() time.Time
	Log func(format string, a ...any)
}

// Status is a snapshot for `samd status` and the monitor.
type Status struct {
	Active    bool
	Game      launch.Game
	StartedAt time.Time
	Timer     time.Duration
	Paused    bool          // the timer is stopped; Left is what remains
	Left      time.Duration // with Paused
	// Playing is "game", or for a video "commercial" (a TV commercial:
	// in the commercial lists, or its file name says so) or "video".
	// While a video plays, Game.Name is its title from the file name,
	// Game.Path the file, Game.Core / Game.Pretty the system it is for
	// (empty when unknown), Timer its length (0 when unknown), and
	// AdGame the game it advertises, from the commercial lists.
	Playing string
	AdGame  string
	// NextCore / NextPath: while a commercial plays, the game that plays
	// after it (absent for a video on its own).
	NextCore, NextPath string
}

// Session runs one attract session.
type Session struct {
	cfg Config

	mu     sync.Mutex
	status Status
	hung   bool // Main stopped reading its commands: send it nothing more

	stopOnce sync.Once
	stop     chan struct{}

	carryCore, carryPath string // see Carried

	ahead *picker.Pick // PickAhead's pick, launched first

	coreFails map[string]int // failed launches in a row, per core (launchNext's goroutine only)

	// counting, if set, is called as a game's countdown starts: the tests
	// wait for it before an input, because on the session's first game an
	// input that lands before then is the stale one dropInput drops.
	counting func()

	// startFails: games skipped by StartCheck in a row, per core (Run's goroutine only)
	startFails map[string]int
}

func New(cfg Config) *Session {
	if cfg.MenuPath == "" {
		cfg.MenuPath = "/media/fat/menu.rbf"
	}
	if cfg.Main == nil {
		cfg.Main = mister.Proc{}.State
	}
	if cfg.MenuWait == 0 {
		// Main reads the command only once the game it is loading is up:
		// a big arcade set takes a while.
		cfg.MenuWait = 20 * time.Second
	}
	if cfg.LaunchFailed == 0 {
		cfg.LaunchFailed = 3
	}
	if cfg.CoreFailed == 0 {
		cfg.CoreFailed = 2
	}
	if cfg.CoreCheck == 0 {
		cfg.CoreCheck = 2 * time.Second
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Log == nil {
		cfg.Log = func(string, ...any) {}
	}
	if cfg.GameTimer <= 0 {
		cfg.GameTimer = 2 * time.Minute
	}
	return &Session{cfg: cfg, stop: make(chan struct{})}
}

// SetEarlyInput sets Config.EarlyInput before Run.
func (s *Session) SetEarlyInput(on bool) { s.cfg.EarlyInput = on }

// Stop ends the session and goes to the menu. It jumps every queued event
// and works while a game is still being picked or launched.
func (s *Session) Stop() { s.stopOnce.Do(func() { close(s.stop) }) }

func (s *Session) stopped() bool {
	select {
	case <-s.stop:
		return true
	default:
		return false
	}
}

// Status returns what is playing now.
func (s *Session) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// Mode and Rating are the session's mode and rating filter, as built.
func (s *Session) Mode() string   { return s.cfg.Mode }
func (s *Session) Rating() string { return s.cfg.Rating }

// SoundOn reports whether games play with sound now.
func (s *Session) SoundOn() bool {
	if s.cfg.SoundOn == nil {
		return true
	}
	return s.cfg.SoundOn()
}

// CoreMuted reports whether games are muted through their own (core)
// volume now.
func (s *Session) CoreMuted() bool {
	if s.cfg.CoreMuted != nil {
		return s.cfg.CoreMuted()
	}
	return s.cfg.MuteCore
}

// SetSound changes the sound setting for the rest of the session; it
// reports false when the session has none to change.
func (s *Session) SetSound(on bool) bool {
	if s.cfg.SetSound == nil {
		return false
	}
	s.cfg.SetSound(on)
	return true
}

// Music is the background music's state, "" when the session has none.
func (s *Session) Music() string {
	if s.cfg.Music == nil {
		return ""
	}
	return s.cfg.Music()
}

// Upcoming is what the picker already knows comes next, when it does: in
// commercials mode, the next commercial once it is downloaded. Nothing is
// picked ahead for this.
func (s *Session) Upcoming() (picker.Pick, bool) {
	if u, ok := s.cfg.Picker.(interface{ Upcoming() (picker.Pick, bool) }); ok {
		return u.Upcoming()
	}
	return picker.Pick{}, false
}

// Cores is the session's corelist and the cores of it still in play.
func (s *Session) Cores() (corelist, active []string) {
	if s.cfg.Cores != nil {
		active = s.cfg.Cores()
	}
	return s.cfg.Corelist, active
}

// Pool is a core's game pool (Config.Pool); ok false when unknown.
func (s *Session) Pool(core string) (inPlay, total int, ok bool) {
	if s.cfg.Pool == nil || core == "" {
		return 0, 0, false
	}
	return s.cfg.Pool(core)
}

func (s *Session) setStatus(st Status) {
	s.mu.Lock()
	s.status = st
	s.mu.Unlock()
}

// Carried is the game a session that ended with EndReload was about to
// launch (core and path; both empty for a random pick). The session with
// the new settings starts with it, so a pick is not lost to the reload.
func (s *Session) Carried() (core, path string) { return s.carryCore, s.carryPath }

// PickAhead picks the session's first game (or commercial) before it
// runs, while the idle countdown is still going, so the start launches it
// at once. Call it before RunGame, never during.
func (s *Session) PickAhead() (picker.Pick, error) {
	pick, err := s.cfg.Picker.Next()
	if err != nil {
		return picker.Pick{}, err
	}
	s.ahead = &pick
	return pick, nil
}

// ErrNothingToPlay ends a session that could not launch any game.
var ErrNothingToPlay = errors.New("no game could be launched")

// Run plays games until an event or ctx ends the session. first, if set,
// is the core of the first game. Run always cleans up before it returns.
func (s *Session) Run(ctx context.Context, events <-chan Event, first string) (Ending, error) {
	return s.RunGame(ctx, events, first, "")
}

// RunGame is Run starting with one game (core and path), as the search
// does; with no path it is Run.
func (s *Session) RunGame(ctx context.Context, events <-chan Event, first, firstPath string) (Ending, error) {
	var game launch.Game
	ending, err := EndShutdown, error(nil)
	defer func() {
		s.finish(ending, game)
		s.setStatus(Status{})
	}()
	if s.cfg.Prepare != nil {
		if err := s.cfg.Prepare(); err != nil {
			s.cfg.Log("prepare: %v", err)
		}
	}
	next, nextPath := first, firstPath
	launchedOnce := false
	for {
		var gameCtx context.Context
		var cancelGame context.CancelFunc
		if s.stopped() {
			ending = EndMenu
			return ending, nil
		}
		if game.Cmd != "" && s.cfg.Reload != nil && s.cfg.Reload() {
			// The game asked for (a search pick, a launch command, the
			// next core) goes over to the session with the new settings.
			s.carryCore, s.carryPath = next, nextPath
			ending = EndReload
			return ending, nil
		}
		var pending *Event
		game, gameCtx, cancelGame, pending, err = s.launchNext(ctx, next, nextPath, events)
		if err == nil && cancelGame == nil {
			// A video ended the session before any game started.
			end, _, _ := s.react(*pending, game)
			if end < 0 || end == EndPlay {
				end = EndMenu
			}
			ending = end
			return ending, nil
		}
		if err != nil {
			ending = EndError
			if ctx.Err() != nil {
				ending, err = EndShutdown, nil
			}
			return ending, err
		}
		next, nextPath = "", ""
		// Input while the game loaded counts: a big arcade set takes a
		// while, and a user who wants out then must not be ignored (main
		// dropped it; the MCP kept it). Only on the session's first game
		// started from the menu is it dropped: that is the key that chose
		// Start (main's activity_reset).
		var ev Event
		var ok bool
		if launchedOnce || s.cfg.EarlyInput {
			ev, ok = s.firstEvent(events)
		} else {
			ev, ok = s.dropInput(events)
		}
		launchedOnce = true
		if pending != nil {
			ev, ok = *pending, true
		}
		timer := s.cfg.GameTimer
		if ok && !s.stopped() {
			// A mode's input (M82: a button pressed while the game
			// loaded) is handled as in the countdown, not as an ending.
			if s.modeQuits(ev, game) {
				ev = Event{Kind: CmdStop}
			} else if left, keep := s.modeInput(ev, game); keep {
				ok = false
				if left > 0 {
					timer = left
					s.setTimer(left)
				}
			}
		}
		if s.stopped() {
			ev, ok = Event{Kind: CmdStop}, true
		} else if !ok {
			ev, ok = s.countdown(gameCtx, events, game, timer)
		}
		if s.cfg.GameDone != nil {
			s.cfg.GameDone(game)
		}
		cancelGame()
		s.cfg.Launcher.Wait()
		if !ok {
			if ctx.Err() != nil {
				ending = EndShutdown
				return ending, nil
			}
			continue // the timer ran out
		}
		if ev.Path != "" {
			s.cfg.Log("launch %s: %s", ev.Core, ev.Path)
		} else {
			s.cfg.Log("%s", ev.Kind)
		}
		switch end, core, path := s.react(ev, game); {
		case end >= 0:
			ending = end
			return ending, nil
		default:
			next, nextPath = core, path
		}
	}
}

// launchNext picks and launches until a game starts. Each game gets its
// own context, cancelled when the game's time ends, which stops its BIOS
// skip key presses. A pick's video plays first; an event during it that
// ends the session comes back as pending (with no game context if no game
// was launched).
func (s *Session) launchNext(ctx context.Context, core, path string, events <-chan Event) (launch.Game, context.Context, context.CancelFunc, *Event, error) {
	failures, gameFails := 0, 0
	for {
		if err := ctx.Err(); err != nil {
			return launch.Game{}, nil, nil, nil, err
		}
		if s.stopped() {
			return launch.Game{}, nil, nil, &Event{Kind: CmdStop}, nil
		}
		var pick picker.Pick
		var err error
		if core != "" && path != "" {
			// One chosen game (search); if it fails, the normal rotation.
			pick = picker.Pick{Core: core, Path: path}
			path = ""
		} else if core != "" {
			pick, err = s.cfg.Picker.NextOn(core)
			if err != nil {
				s.cfg.Log("%s: %v; picking any core", core, err)
				core = ""
				continue
			}
		} else if s.ahead != nil {
			pick, s.ahead = *s.ahead, nil
		} else if pick, err = s.cfg.Picker.Next(); err != nil {
			return launch.Game{}, nil, nil, nil, fmt.Errorf("%w: %v", ErrNothingToPlay, err)
		}
		core = ""
		var pending *Event
		if pick.Video != "" && s.cfg.Video != nil {
			ev, ok := s.playVideo(ctx, pick, events)
			if ctx.Err() != nil {
				return launch.Game{}, nil, nil, nil, ctx.Err()
			}
			if ok {
				switch {
				case ev.Kind == InputNext || ev.Kind == CmdNext:
					// skip the video, on to its game
				case (ev.Kind == InputStart || ev.Kind == CmdPlay) && pick.Core != "":
					pending = &ev // play the advertised game
				default:
					return launch.Game{}, nil, nil, &ev, nil
				}
			}
			if pick.Core == "" {
				continue // a video on its own
			}
		}
		gctx, cancel := context.WithCancel(ctx)
		// A stop must not wait out the launch check (Main restarting).
		go func() {
			select {
			case <-s.stop:
				cancel()
			case <-gctx.Done():
			}
		}()
		game, err := s.cfg.Launcher.Launch(gctx, pick.Core, pick.Path)
		if err == nil {
			delete(s.coreFails, pick.Core)
			st := Status{Active: true, Game: game, StartedAt: s.cfg.Now(), Timer: s.cfg.GameTimer, Playing: "game"}
			s.setStatus(st)
			s.cfg.History.Push(game)
			if s.cfg.ClearActivity != nil {
				s.cfg.ClearActivity()
			}
			if s.cfg.OnLaunch != nil {
				s.cfg.OnLaunch(game)
			}
			s.cfg.Log("playing %s: %s", game.Pretty, game.Name)
			return game, gctx, cancel, pending, nil
		}
		cancel()
		s.cfg.Launcher.Wait()
		if s.stopped() {
			continue
		}
		s.cfg.Log("%s: launching %s: %v", pick.Core, pick.Path, err)
		if errors.Is(err, launch.ErrUnavailable) {
			s.dropCore(pick.Core, err)
			continue
		}
		if errors.Is(err, launch.ErrGame) {
			// This game only (a CD32 disc without its launcher): leave it
			// out and pick again, not counted against Main.
			s.cfg.Picker.Exclude(pick.Core, pick.Path)
			if gameFails++; gameFails >= 20 {
				s.dropCore(pick.Core, err)
				gameFails = 0
			}
			continue
		}
		if errors.Is(err, launch.ErrMainHung) {
			// Another load_core would hang behind the first: stop here,
			// and send no menu either (it would only wait 20 s unread).
			s.mu.Lock()
			s.hung = true
			s.mu.Unlock()
			return launch.Game{}, nil, nil, nil, fmt.Errorf("%w: %w", ErrNothingToPlay, err)
		}
		if s.coreFails == nil {
			s.coreFails = map[string]int{}
		}
		if s.coreFails[pick.Core]++; s.coreFails[pick.Core] >= s.cfg.CoreFailed {
			// One system failing must not end SAM: it leaves the session
			// and the others play on.
			s.cfg.Log("%s: %d launches in a row failed; leaving it out for this session", pick.Core, s.coreFails[pick.Core])
			s.dropCore(pick.Core, err)
		}
		if failures++; failures >= s.cfg.LaunchFailed {
			return launch.Game{}, nil, nil, nil, fmt.Errorf("%w: %d launches failed, last: %v", ErrNothingToPlay, failures, err)
		}
	}
}

// dropCore takes a core out of the session; the picker keeps why, for the
// error when no core is left.
func (s *Session) dropCore(core string, why error) {
	if d, ok := s.cfg.Picker.(interface{ DropBecause(string, error) }); ok {
		d.DropBecause(core, why)
	} else {
		s.cfg.Picker.Drop(core)
	}
}

// playVideo plays one video, ending early on an event that matters.
func (s *Session) playVideo(ctx context.Context, pick picker.Pick, events <-chan Event) (Event, bool) {
	file := pick.Video
	if s.cfg.BeforeVideo != nil {
		s.cfg.BeforeVideo()
	}
	st := VideoStatus(pick, s.cfg.VideoLength)
	vctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	st.StartedAt = s.cfg.Now()
	go func() { done <- s.cfg.Video(vctx, file) }()
	s.setStatus(st)
	if s.cfg.OnVideo != nil {
		s.cfg.OnVideo(st)
	}
	_, label := VideoTitle(file)
	s.cfg.Log("playing video %s: %s", label, st.Game.Name)
	var ev Event
	ok := false
wait:
	for {
		select {
		case err := <-done:
			if err != nil {
				s.cfg.Log("video %s: %v", file, err)
			}
			return Event{}, false
		case <-s.stop:
			ev, ok = Event{Kind: CmdStop}, true
			break wait
		case <-ctx.Done():
			break wait
		case e := <-events:
			// The mute button flips the video's global mute at once, and the
			// session keeps the choice for the games and videos after.
			if e.Kind == CmdSound && s.listening(e) {
				s.toggleSound(e)
				if s.cfg.VideoSound != nil {
					s.cfg.VideoSound()
				}
			}
			// Pause and "previous game" mean nothing to a video.
			if s.listening(e) && !e.Kind.local() && !e.Kind.prev() {
				ev, ok = e, true
				break wait
			}
		}
	}
	cancel()
	<-done
	return ev, ok
}

// countdown waits for the game's time to run out (ok false) or for an event
// that matters (ok true). Input the user turned off in the ini is ignored.
func (s *Session) countdown(ctx context.Context, events <-chan Event, g launch.Game, timer time.Duration) (Event, bool) {
	if s.counting != nil {
		s.counting()
	}
	t := time.NewTimer(timer)
	defer t.Stop()
	var check <-chan time.Time
	// The Main SAM loaded this game with (from the launch check), or the
	// one running now.
	basePID, newPID := g.MainPID, 0
	if s.cfg.Takeover {
		if basePID == 0 {
			if m := s.cfg.Main(); m.Settled() {
				basePID = m.PID
			}
		}
		tk := time.NewTicker(s.cfg.CoreCheck)
		defer tk.Stop()
		check = tk.C
	}
	var started <-chan error
	checkStart := func(g launch.Game) {
		if s.cfg.StartCheck == nil {
			return
		}
		ch := make(chan error, 1)
		go func() { ch <- s.cfg.StartCheck(ctx, g) }()
		started = ch
	}
	checkStart(g)
	reloaded := false
	for {
		select {
		case <-s.stop:
			return Event{Kind: CmdStop}, true
		default:
		}
		select {
		case <-s.stop:
			return Event{Kind: CmdStop}, true
		case <-ctx.Done():
			return Event{}, false
		case <-t.C:
			return Event{}, false
		case err := <-started:
			started = nil
			if err == nil {
				delete(s.startFails, g.Core)
				continue
			}
			if ctx.Err() != nil || s.stopped() {
				continue // the next pass ends the countdown
			}
			s.cfg.Log("%v", err)
			if !reloaded {
				reloaded = true
				ng, ok := s.reloadGame(ctx, g, timer)
				if !ok {
					continue // stopped or the game's turn ended
				}
				if ng.Cmd == "" {
					return Event{Kind: CmdNext}, true // the reload failed: next game
				}
				g = ng
				basePID, newPID = g.MainPID, 0
				if !t.Stop() {
					select {
					case <-t.C:
					default:
					}
				}
				t.Reset(timer)
				checkStart(g)
				continue
			}
			if s.startFails == nil {
				s.startFails = map[string]int{}
			}
			s.startFails[g.Core]++
			s.cfg.Log("%s: did not start after a reload either; skipping it", g.Name)
			if s.startFails[g.Core] >= s.cfg.CoreFailed {
				s.cfg.Log("%s: %d games in a row did not start; leaving it out for this session", g.Core, s.startFails[g.Core])
				s.dropCore(g.Core, err)
				delete(s.startFails, g.Core)
			}
			return Event{Kind: CmdNext}, true
		case <-check:
			// A new Main seen on two checks in a row: a core load SAM
			// didn't make. One look is not enough: the fork in between.
			m := s.cfg.Main()
			switch {
			case !m.Settled():
				// A load under way (or no Main): look again next time.
			case basePID == 0:
				basePID = m.PID
			case m.PID == basePID:
				newPID = 0
			case m.PID == newPID:
				s.cfg.Log("MiSTer restarted into %s (pid %d, was %d)", m.Core(), m.PID, basePID)
				return Event{Kind: CoreChanged}, true
			default:
				newPID = m.PID
			}
		case ev := <-events:
			if !s.listening(ev) {
				continue
			}
			if ev.Kind == CmdFavorite {
				s.favorite(g)
				continue
			}
			if ev.Kind == CmdSound {
				s.toggleSound(ev)
				if s.cfg.Sound != nil {
					s.cfg.Sound(g)
				}
				continue
			}
			if ev.Kind == CmdPause {
				s.mu.Lock()
				st := s.status
				if st.Paused {
					// Resume with what was left.
					st.Paused, st.StartedAt, st.Timer = false, s.cfg.Now(), st.Left
					t.Reset(st.Left)
					s.cfg.Log("resumed, %v left", st.Left.Round(time.Second))
				} else {
					left := st.Timer - s.cfg.Now().Sub(st.StartedAt)
					if left < time.Second {
						left = time.Second
					}
					if !t.Stop() {
						select {
						case <-t.C:
						default:
						}
					}
					st.Paused, st.Left = true, left
					s.cfg.Log("paused, %v left", left.Round(time.Second))
				}
				s.status = st
				s.mu.Unlock()
				continue
			}
			if s.modeQuits(ev, g) {
				return Event{Kind: CmdStop}, true
			}
			if left, keep := s.modeInput(ev, g); keep {
				if left <= 0 {
					continue // input that changes nothing
				}
				if !t.Stop() {
					select {
					case <-t.C:
					default:
					}
				}
				t.Reset(left)
				s.setTimer(left)
				continue
			}
			if !s.usable(ev) {
				continue
			}
			return ev, true
		}
	}
}

// reloadGame launches a game that did not start once more, the same way
// (an Amiga game: ags_boot written again, the core loaded again), with a
// fresh game time. ok false: stopped or the turn ended meanwhile; a Game
// with no Cmd: the launch failed (logged).
func (s *Session) reloadGame(ctx context.Context, g launch.Game, timer time.Duration) (launch.Game, bool) {
	s.cfg.Log("%s: loading it again", g.Name)
	if s.cfg.GameDone != nil {
		s.cfg.GameDone(g) // the static screen watch: the picture starts over
	}
	ng, err := s.cfg.Launcher.Launch(ctx, g.Core, g.LaunchPath())
	if ctx.Err() != nil || s.stopped() {
		return launch.Game{}, false
	}
	if err != nil {
		s.cfg.Log("%s: launching %s again: %v", g.Core, g.Name, err)
		return launch.Game{}, true
	}
	s.mu.Lock()
	st := s.status
	st.Game, st.StartedAt, st.Timer, st.Paused, st.Left = ng, s.cfg.Now(), timer, false, 0
	s.status = st
	s.mu.Unlock()
	if s.cfg.ClearActivity != nil {
		s.cfg.ClearActivity()
	}
	if s.cfg.OnLaunch != nil {
		s.cfg.OnLaunch(ng)
	}
	return ng, true
}

// modeInput hands a player's input to the mode's Extend hook (M82): every
// button but Next, a key or the mouse. keep true means the mode took it and
// the game stays, for left more if left > 0.
func (s *Session) modeInput(ev Event, g launch.Game) (time.Duration, bool) {
	if !s.modeTakes(ev.Kind) {
		return 0, false
	}
	return s.cfg.Extend(ev, g)
}

// modeQuits asks the mode's Quit hook whether this input ends the session
// to the menu (M82: Start on the M82 menu ROM).
func (s *Session) modeQuits(ev Event, g launch.Game) bool {
	return s.cfg.Quit != nil && s.listening(ev) && s.cfg.Quit(ev, g)
}

func (s *Session) modeTakes(k EventKind) bool {
	switch k {
	case InputStart, InputOther, InputKeyboard, InputMouse, InputPrev:
		return s.cfg.Extend != nil
	}
	return false
}

// setTimer restarts the status's countdown at left.
func (s *Session) setTimer(left time.Duration) {
	s.mu.Lock()
	s.status.StartedAt, s.status.Timer = s.cfg.Now(), left
	s.mu.Unlock()
}

func (s *Session) listening(ev Event) bool {
	k := ev.Kind
	if ev.Key {
		return s.cfg.ListenKeyboard
	}
	if ev.Pad {
		return s.cfg.ListenJoy
	}
	switch k {
	case InputStart, InputNext, InputOther, InputZaparoo, InputPrev:
		return s.cfg.ListenJoy || k == InputZaparoo
	case InputKeyboard:
		return s.cfg.ListenKeyboard
	case InputMouse:
		return s.cfg.ListenMouse
	}
	return true // commands always count
}

// react maps an event to the session's next step, as handle_joy_activity
// and parse_cmd do: an ending (>= 0), or -1 to play the next game (on core
// if set, that game if path is set too).
func (s *Session) react(ev Event, g launch.Game) (Ending, string, string) {
	switch ev.Kind {
	case InputStart, CmdPlay:
		return EndPlay, "", ""
	case InputZaparoo, CoreChanged:
		return EndZaparoo, "", ""
	case CmdStop:
		return EndMenu, "", ""
	case InputNext, CmdNext, CmdIgnore:
		if ev.Kind == CmdIgnore || ev.Kind == InputNext && s.cfg.IgnoreWhenSkip {
			s.ignore(g)
		}
		if ev.Core == "" {
			if ev.Kind != CmdIgnore && s.cfg.Skip != nil {
				s.cfg.Skip(g)
			}
			return -1, "", ""
		}
		return -1, ev.Core, ev.Path
	case InputPrev, CmdPrev:
		if p, ok := s.cfg.History.Back(); ok {
			s.cfg.Log("back to %s: %s", p.Pretty, p.Name)
			return -1, p.Core, p.Path
		}
		return -1, "", "" // not reached: usable() drops it first
	}
	// Any other input: keep the game if the user asked for that.
	if s.cfg.PlayCurrent {
		return EndPlay, "", ""
	}
	return EndMenu, "", ""
}

// toggleSound turns the sound on or off for a pad's or the keyboard's mute
// button; a socket's mute already did.
func (s *Session) toggleSound(ev Event) {
	if !ev.Toggle {
		return
	}
	on := !s.SoundOn()
	if s.SetSound(on) {
		s.cfg.Log("sound %s (mute button)", map[bool]string{true: "on", false: "muted"}[on])
	}
}

func (k EventKind) prev() bool { return k == InputPrev || k == CmdPrev }

// local events change the game showing, never which game: the timer
// (pause) and the sound.
func (k EventKind) local() bool { return k == CmdPause || k == CmdSound || k == CmdFavorite }

// favorite adds the game showing to Favorites, for the favorite button.
func (s *Session) favorite(g launch.Game) {
	if s.cfg.Favorite == nil {
		return
	}
	if err := s.cfg.Favorite(g); err != nil {
		s.cfg.Log("Favorites: %s: %v", g.Name, err)
	} else {
		s.cfg.Log("%s added to Favorites", g.Name)
	}
}

// usable drops a "previous game" with no game to go back to: the game on
// screen keeps playing, as if nothing was pressed.
func (s *Session) usable(ev Event) bool {
	if !ev.Kind.prev() {
		return true
	}
	if _, ok := s.cfg.History.Previous(); ok {
		return true
	}
	s.cfg.Log("%s: no game to go back to", ev.Kind)
	return false
}

func (s *Session) ignore(g launch.Game) {
	target := g.Path
	if target == "" {
		target = g.Name
	}
	s.cfg.Picker.Exclude(g.Core, target)
	if s.cfg.Ignore == nil {
		return
	}
	if err := s.cfg.Ignore(g); err != nil {
		s.cfg.Log("ignoring %s: %v", g.Name, err)
	} else {
		s.cfg.Log("%s won't be shown again", g.Name)
	}
}

// finish is the single cleanup path.
func (s *Session) finish(end Ending, g launch.Game) {
	restore := func() {
		if s.cfg.Restore != nil {
			if err := s.cfg.Restore(); err != nil {
				s.cfg.Log("restoring sound: %v", err)
			}
		}
	}
	switch end {
	case EndPlay:
		restore()
		muteCore := s.cfg.MuteCore
		if s.cfg.CoreMuted != nil {
			muteCore = s.cfg.CoreMuted()
		}
		if muteCore && g.Cmd != "" {
			// The core read its muted volume.cfg at load: load it again.
			if err := s.cfg.Launcher.Relaunch(g); err != nil {
				s.cfg.Log("reloading %s: %v", g.Name, err)
			}
		}
	case EndMenu, EndError:
		s.mu.Lock()
		hung := s.hung
		s.mu.Unlock()
		if hung {
			restore()
			break
		}
		// Menu first, sound second, so the game never plays loud on its way out.
		s.loadMenu()
		restore()
	case EndReload:
		// The next session takes over this game's mute and boot ROM binds.
	case EndShutdown:
		// samd is stopping (an update, an uninstall, a reboot): leave no
		// attract game on screen with SAM gone, but never hold up the stop.
		// One menu command, waited for at most two seconds, no checks.
		s.mu.Lock()
		hung := s.hung
		s.mu.Unlock()
		if g.Cmd != "" && !hung {
			sent := make(chan struct{})
			go func() {
				defer close(sent)
				if err := s.cfg.Cmd.Send("load_core " + s.cfg.MenuPath); err != nil {
					s.cfg.Log("loading the menu: %v", err)
				}
			}()
			select {
			case <-sent:
			case <-time.After(2 * time.Second):
				s.cfg.Log("loading the menu: Main did not take the command")
			}
		}
		restore()
	default:
		restore()
	}
	if s.cfg.OnEnd != nil {
		s.cfg.OnEnd(end, g)
	}
	s.cfg.Log("session ended: %s", end)
}

func (s *Session) loadMenu() {
	if s.cfg.BeforeMenu != nil {
		s.cfg.BeforeMenu() // a game still loading: a load_core now can hang Main
	}
	before := s.cfg.Main()
	if err := s.cfg.Cmd.Send("load_core " + s.cfg.MenuPath); err != nil {
		s.cfg.Log("loading the menu: %v", err)
		return
	}
	if before.PID == 0 {
		return // no Main to watch; the command is in its pipe
	}
	// Once, normally: a second load_core would restart the menu again. Main
	// reads the command when the game it is busy loading is up. But a stop
	// that lands while Main restarts into a game writes into the old Main's
	// FIFO, which the new Main replaces: then, and only then, send again.
	r, _ := s.cfg.Cmd.(mister.Replacer)
	sends := 1
	deadline := time.Now().Add(s.cfg.MenuWait)
	for time.Now().Before(deadline) {
		m := s.cfg.Main()
		if m.Settled() && m.PID != before.PID && m.Menu() {
			return
		}
		if r != nil && sends < 3 && m.Settled() && !m.Menu() && r.Replaced() {
			s.cfg.Log("the menu command was lost while Main restarted into %s; sending it again", m.Core())
			if err := s.cfg.Cmd.Send("load_core " + s.cfg.MenuPath); err != nil {
				s.cfg.Log("loading the menu: %v", err)
				return
			}
			sends++
			deadline = time.Now().Add(s.cfg.MenuWait)
		}
		time.Sleep(100 * time.Millisecond)
	}
	s.cfg.Log("the menu did not load within %v", s.cfg.MenuWait)
}

// dropInput empties the queue of input events and returns the first
// command found in it, if any.
// firstEvent returns the first queued event the session listens to.
func (s *Session) firstEvent(events <-chan Event) (Event, bool) {
	for {
		select {
		case ev := <-events:
			if !ev.Kind.local() && s.listening(ev) && (s.modeTakes(ev.Kind) || s.usable(ev)) {
				return ev, true
			}
		default:
			return Event{}, false
		}
	}
}

func (s *Session) dropInput(events <-chan Event) (Event, bool) {
	for {
		select {
		case ev := <-events:
			// Commands and a Zaparoo tap are never stale.
			if ev.Kind >= CmdNext && !ev.Key && !ev.Pad && !ev.Kind.local() && s.usable(ev) || ev.Kind == InputZaparoo {
				return ev, true
			}
		default:
			return Event{}, false
		}
	}
}

// VideoStatus describes a video pick for the status and state file
// (StartedAt left for the caller). length may be nil.
func VideoStatus(pick picker.Pick, length func(string) (time.Duration, bool)) Status {
	title, label := VideoTitle(pick.Video)
	st := Status{Active: true, Playing: "video", AdGame: pick.VideoGame,
		Game: launch.Game{Name: title, Path: pick.Video, Core: pick.VideoCore}}
	if pick.VideoCore != "" || label != "Video" {
		st.Playing = "commercial"
	}
	st.NextCore, st.NextPath = pick.Core, pick.Path
	if c, ok := cores.Get(pick.VideoCore); ok {
		st.Game.Pretty = c.Pretty
	} else if sys, ok := strings.CutSuffix(label, " commercial"); ok {
		st.Game.Pretty = sys // the file name's prefix: "N64", "Arcade"
	}
	if length != nil {
		if d, ok := length(pick.Video); ok {
			st.Timer = d
		}
	}
	return st
}

// VideoTitle turns a video file's name into words for the controller and
// the log, as main's SAM showed them: "GB-Tetris_2.mov" -> "Tetris 2",
// "GB commercial"; "Arcade- Gauntlet Atari commercial.avi" -> "Gauntlet
// Atari", "Arcade commercial". A name without a system prefix is a "Video".
func VideoTitle(file string) (title, label string) {
	name := filepath.Base(file)
	name = strings.TrimSuffix(name, filepath.Ext(name))
	name = strings.Join(strings.Fields(strings.ReplaceAll(name, "_", " ")), " ")
	label = "Video"
	if pre, rest, ok := strings.Cut(name, "-"); ok {
		pre, rest = strings.TrimSpace(pre), strings.TrimSpace(rest)
		// A system name has a letter ("N64", "32X"); "7-UP, Spot..." has
		// no system prefix (the office MiSTer's test, 2026-12-18).
		if pre != "" && rest != "" && len(pre) <= 12 && !strings.Contains(pre, " ") && strings.IndexFunc(pre, unicode.IsLetter) >= 0 {
			label, name = pre+" commercial", rest
		}
	}
	for _, w := range []string{" TV Commercial", " TV commercial", " commercial", " Commercial"} {
		if t := strings.TrimSuffix(name, w); t != name && t != "" {
			name = t
			if label == "Video" {
				label = "Commercial"
			}
			break
		}
	}
	return name, label
}
