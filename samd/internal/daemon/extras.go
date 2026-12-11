package daemon

import (
	"os"
	"strings"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/extras"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/launch"
)

// sessionExtras runs the add-ons that follow a session: background music
// (music=yes, or the older bgm=yes) and the tty2oled display (ttyenable=yes). Failures are logged
// and never stop SAM.
type sessionExtras struct {
	bgm *extras.Music
	tty *extras.TTY
	log func(format string, a ...any)

	ttyErr string // last tty2oled error logged; repeats stay quiet

	// stopMusic ends the music when this session has none (a reload that
	// turned BGM off: the player outlives a reload).
	stopMusic func()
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

// music is SAM's music player, one for the daemon: it carries on through
// a settings reload, and a new one replaces it only when the playlist or
// the playback changes.
func (d *Daemon) music(playlist string, loop bool) *extras.Music {
	d.mmu.Lock()
	defer d.mmu.Unlock()
	if d.player != nil && d.player.Playlist == playlist && d.player.Loop == loop {
		return d.player
	}
	if d.player != nil {
		d.player.Stop()
	}
	d.player = &extras.Music{
		Dir:      d.j(Mister + "/music"),
		Playlist: playlist,
		Loop:     loop,
		PidFile:  d.j(TmpDir + "/bgm.pid"),
		Wizzo:    d.j("/tmp/bgm.sock"),
		Log:      d.o.Log,
		Command:  d.o.MusicCommand,
	}
	return d.player
}

// bgmSetting is a value from bgm.sh's bgm.ini [bgm] section ("" when
// unset): what a BGM user chose in its menu (playlist none / all / a
// folder; playback random / loop).
func bgmSetting(path, key string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	section := ""
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]") {
			section = strings.ToLower(strings.TrimSpace(l[1 : len(l)-1]))
			continue
		}
		k, val, ok := strings.Cut(l, "=")
		if !ok {
			k, val, ok = strings.Cut(l, ":")
		}
		if ok && section == "bgm" && strings.EqualFold(strings.TrimSpace(k), key) {
			return strings.TrimSpace(val)
		}
	}
	return ""
}

func (d *Daemon) stopMusic() {
	d.mmu.Lock()
	p := d.player
	d.mmu.Unlock()
	if p != nil {
		p.Stop()
	}
}

func (d *Daemon) extras(v ini.Values, bgmOn bool) *sessionExtras {
	e := &sessionExtras{log: d.o.Log, stopMusic: d.stopMusic}
	if bgmOn {
		// A BGM user's own setup (bgm.sh's menu writes bgm.ini) plays on:
		// its playlist when music_playlist is empty, and its playback.
		wizzo := d.j(Mister + "/music/bgm.ini")
		playlist := strings.TrimSpace(v["music_playlist"])
		if playlist == "" {
			playlist = bgmSetting(wizzo, "playlist")
		}
		if strings.EqualFold(playlist, "none") {
			playlist = ""
		}
		loop := strings.EqualFold(bgmSetting(wizzo, "playback"), "loop")
		if _, ok := v["music_loop"]; ok && v["music_loop"] != "" {
			loop = v.Bool("music_loop", false)
		}
		e.bgm = d.music(playlist, loop)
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
			e.log("music: %v", err)
		}
	} else if e.stopMusic != nil {
		e.stopMusic()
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
		title = e.bgm.Playing()
	}
	core := g.TTYCore
	if core == "" {
		core = g.Core
	}
	e.ttyResult(e.tty.Show(g.Pretty, g.Name, core, timer, title))
}

// musicNow is the controller's music line: "" without BGM, else what
// plays, or "on" when nothing is named (paused for a video, between
// tracks).
func (e *sessionExtras) musicNow() string {
	if e.bgm == nil {
		return ""
	}
	if now := e.bgm.Playing(); now != "" {
		return now
	}
	return "on"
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
		e.bgm.Stop()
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
