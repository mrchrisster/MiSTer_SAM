package daemon

import (
	"sync"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/extras"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/launch"
)

// sessionExtras runs the add-ons that follow a session: background music
// (bgm=yes) and the tty2oled display (ttyenable=yes). Failures are logged
// and never stop SAM.
type sessionExtras struct {
	bgm *extras.BGM
	tty *extras.TTY
	log func(format string, a ...any)

	ttyErr string // last tty2oled error logged; repeats stay quiet

	// release takes SAM's bgm.ini copy away when this session has no
	// music (a reload that turned BGM off).
	release func() error

	mu      sync.Mutex // the controller's music line, asked at most every 2 s
	music   string
	musicAt time.Time
}

// bgmIni is the player's settings file and SAM's RAM copy of it.
func (d *Daemon) bgmIni() (real, copy string) {
	return d.j(Mister + "/music/bgm.ini"), d.j(TmpDir + "/bgm.ini")
}

// releaseBGMIni takes away a bgm.ini copy a session left bound.
func (d *Daemon) releaseBGMIni() error {
	real, copy := d.bgmIni()
	return extras.BGM{Ini: real, IniCopy: copy, Mount: d.o.Mount}.Release()
}

// ttyResult logs a tty2oled failure once, not on every game, and says
// when the display answers again.
func (e *sessionExtras) ttyResult(err error) {
	switch {
	case err == nil && e.ttyErr != "":
		e.ttyErr = ""
		e.log("tty2oled: working again")
	case err != nil && err.Error() != e.ttyErr:
		e.ttyErr = err.Error()
		e.log("tty2oled: %v (further identical errors not logged)", err)
	}
}

func (d *Daemon) extras(v ini.Values, bgmOn bool) *sessionExtras {
	e := &sessionExtras{log: d.o.Log, release: d.releaseBGMIni}
	if bgmOn {
		real, copy := d.bgmIni()
		e.bgm = &extras.BGM{
			Ini:     real,
			IniCopy: copy,
			Mount:   d.o.Mount,
			Script:  d.j(Mister + "/Scripts/bgm.sh"),
			Socket:  d.j("/tmp/bgm.sock"),
			LogFile: d.j("/tmp/bgm.log"),
			StopAll: v.Bool("bgmstop", true),
			Wait:    300 * time.Millisecond,
		}
	}
	if v.Bool("ttyenable", false) {
		e.tty = &extras.TTY{
			Script:    d.j(SamDir + "/MiSTer_SAM_tty2oled"),
			Info:      d.j(TmpDir + "/tty_currentinfo"),
			Pipe:      d.j(TmpDir + "/TTY_cmd_pipe"),
			SleepFile: d.j("/tmp/tty2oled_sleep"),
			Pause:     v.Int("ttyupdate_pause", 10),
			Cleanup:   v.Bool("ttyname_cleanup", false),
		}
	}
	return e
}

func (e *sessionExtras) start() {
	if e.bgm != nil {
		if err := e.bgm.Start(); err != nil {
			e.log("BGM: %v", err)
		}
	} else if e.release != nil {
		if err := e.release(); err != nil {
			e.log("BGM: %v", err)
		}
	}
	if e.tty != nil {
		e.ttyResult(e.tty.Start())
	}
}

func (e *sessionExtras) show(g launch.Game, timer time.Duration) {
	if e.tty == nil {
		return
	}
	title := ""
	if e.bgm != nil {
		title = e.bgm.Title()
	}
	core := g.TTYCore
	if core == "" {
		core = g.Core
	}
	e.ttyResult(e.tty.Show(g.Pretty, g.Name, core, timer, title))
}

// musicNow is the controller's music line: "" without BGM, else what
// plays, or "on" when the player names nothing (paused for a video, or
// between tracks).
func (e *sessionExtras) musicNow() string {
	if e.bgm == nil {
		return ""
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if time.Since(e.musicAt) >= 2*time.Second {
		e.music, e.musicAt = e.bgm.Playing(), time.Now()
	}
	if e.music == "" {
		return "on"
	}
	return e.music
}

func (e *sessionExtras) pause() {
	if e.bgm != nil {
		e.bgm.Pause()
	}
}

func (e *sessionExtras) resume() {
	if e.bgm != nil {
		e.bgm.Resume()
	}
}

func (e *sessionExtras) stop() {
	if e.bgm != nil {
		if err := e.bgm.Stop(); err != nil {
			e.log("BGM: %v", err)
		}
	}
	if e.tty != nil {
		e.tty.Exit()
	}
}

func without(l []string, drop ...string) []string {
	var out []string
outer:
	for _, x := range l {
		for _, d := range drop {
			if x == d {
				continue outer
			}
		}
		out = append(out, x)
	}
	return out
}
