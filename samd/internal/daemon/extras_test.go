package daemon

import (
	"errors"
	"fmt"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type sockLog struct {
	mu   sync.Mutex
	cmds []string
}

func (s *sockLog) all() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.cmds, ",")
}

// fakeBGM stands in for wizzo's bgm.sh socket, not playing.
func fakeBGM(t *testing.T, path string) *sockLog {
	os.MkdirAll(path[:strings.LastIndex(path, "/")], 0o755)
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	s := &sockLog{}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			b := make([]byte, 4096)
			n, _ := c.Read(b)
			s.mu.Lock()
			s.cmds = append(s.cmds, string(b[:n]))
			s.mu.Unlock()
			if string(b[:n]) == "status" {
				c.Write([]byte("no\trandom\tnone\t"))
			}
			c.Close()
		}
	}()
	return s
}

// musicLog makes samd's music player a stand-in that logs each track and
// plays it for a minute.
func musicLog(root string) func(*Options) {
	return func(o *Options) {
		o.MusicCommand = func(track string) []string {
			return []string{"sh", "-c", `echo "$1" >> "$2"; exec sleep 60`, "sh", track, root + "/musiclog"}
		}
	}
}

func played(root string) int {
	b, _ := os.ReadFile(root + "/musiclog")
	return strings.Count(string(b), "\n")
}

func TestBGMAndTTYFollowTheSession(t *testing.T) {
	var bgm *sockLog
	var root string
	r := newRigWith(t, `corelist="nes,psx,n64"
gametimer="120"
mute="No"
bgm="Yes"
ttyenable="Yes"
skipmessage="No"
`, func(dir string) {
		root = dir
		bgm = fakeBGM(t, root+"/tmp/bgm.sock")
		put(t, root, Mister+"/music/bgm.ini", "[bgm]\nplayback = random\nplayincore = no\n")
		put(t, root, Mister+"/music/Take On Me.mp3", "x")
		put(t, root, "/media/fat/games/PSX/Game.chd", "x")
		// A tty2oled helper stand-in that makes its pipe and logs commands.
		put(t, root, SamDir+"/MiSTer_SAM_tty2oled", `pipe="`+root+TmpDir+`/TTY_cmd_pipe"
rm -f "$pipe"; mkfifo "$pipe"
while read line < "$pipe"; do echo "$line" >> "`+root+`/ttylog"; [ "$line" = stop ] && exit 0; done
`)
	}, func(o *Options) { musicLog(root)(o) })
	defer r.shutdown(t)
	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" })
	if c := r.status(t).Core; c != "nes" {
		t.Fatalf("BGM session played %s (n64 and psx are left out)", c)
	}
	// SAM plays the music itself; wizzo's bgm.sh, not playing, is only
	// asked, and its ini is never touched.
	r.waitFor(t, "the music", func() bool { return played(root) == 1 && r.status(t).Music == "Take On Me" })
	if got := bgm.all(); got != "status" {
		t.Fatalf("sent to bgm.sh: %q", got)
	}
	if r.m.Mounted(root + Mister + "/music/bgm.ini") {
		t.Fatal("bgm.ini bound")
	}
	if _, err := os.Stat(r.root + "/tmp/tty2oled_sleep"); err != nil {
		t.Fatal("tty2oled sleep file not made")
	}
	r.waitFor(t, "tty2oled info", func() bool {
		b, _ := os.ReadFile(r.root + TmpDir + "/tty_currentinfo")
		return strings.Contains(string(b), "[core]='NES'")
	})
	r.waitFor(t, "tty2oled display_info", func() bool {
		b, _ := os.ReadFile(r.root + "/ttylog")
		return string(b) == "display_info\n"
	})
	// The core-only mute, even with mute=No (what the menu's music switch
	// sets): the music plays, the game doesn't.
	if r.m.Mounted(r.root + ConfigDir + "/Volume.dat") {
		t.Fatal("global mute with music on")
	}
	// Through the silent filter alone: the core volume would take the
	// music down too on a core without filter support.
	if !r.m.Mounted(r.root+ConfigDir+"/NES_afilter.cfg") || r.m.Mounted(r.root+ConfigDir+"/NES_volume.cfg") {
		t.Fatal("game not muted by its filter under music", r.m.Binds)
	}
	r.call(t, "stop", "")
	r.waitFor(t, "the end", func() bool { return !r.status(t).Active })
	r.waitFor(t, "the music stopped", func() bool { _, err := os.Stat(root + TmpDir + "/bgm.pid"); return os.IsNotExist(err) })
	if got := bgm.all(); got != "status" {
		t.Fatalf("sent to bgm.sh: %q", got)
	}
	if b, _ := os.ReadFile(root + Mister + "/music/bgm.ini"); string(b) != "[bgm]\nplayback = random\nplayincore = no\n" {
		t.Fatalf("bgm.ini changed: %q", b)
	}
	r.waitFor(t, "tty2oled stop", func() bool {
		b, _ := os.ReadFile(r.root + "/ttylog")
		return string(b) == "display_info\nstop\n"
	})
	if _, err := os.Stat(r.root + "/tmp/tty2oled_sleep"); !os.IsNotExist(err) {
		t.Fatal("tty2oled sleep file left")
	}
}

func TestBGMPausesForVideos(t *testing.T) {
	srv := archive(t)
	p := &fakePlayer{installed: true, release: make(chan struct{})}
	var root string
	r := newRigWith(t, baseIni+`bgm="Yes"
samvideo="Yes"
samvideo_freq="alternate"
`, func(dir string) { root = dir; put(t, root, Mister+"/music/a.mp3", "x"); cached(t, root) },
		func(o *Options) { o.Player, o.ArchiveBase = p, srv.URL; musicLog(root)(o) })
	defer r.shutdown(t)
	r.call(t, "start", "")
	r.waitFor(t, "a video", func() bool { return len(p.files()) == 1 })
	// The music started with the session and paused for the video.
	r.waitFor(t, "paused for the video", func() bool { return played(root) <= 1 && r.status(t).Music == "on" })
	n := played(root)
	p.release <- struct{}{}
	r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" && r.status(t).Core != "Video" })
	r.waitFor(t, "music back", func() bool { return played(root) == n+1 && r.status(t).Music == "a" })
	r.call(t, "stop", "")
	r.waitFor(t, "the end", func() bool { return !r.status(t).Active })
}

// The device run logged the same tty2oled pipe error for every game.
func TestTTYErrorLoggedOnce(t *testing.T) {
	var got []string
	e := &sessionExtras{log: func(f string, a ...any) { got = append(got, fmt.Sprintf(f, a...)) }}
	nx := errors.New("open /tmp/.SAM_tmp/TTY_cmd_pipe: no such device or address")
	e.ttyResult(nx)
	e.ttyResult(nx)
	e.ttyResult(nx)
	e.ttyResult(nil)
	e.ttyResult(nil)
	e.ttyResult(nx)
	if len(got) != 3 || !strings.Contains(got[1], "working again") {
		t.Fatalf("%q", got)
	}
}

func TestMusicKey(t *testing.T) {
	for in, want := range map[string]bool{
		`bgm="Yes"`: true, `music="Yes"`: true, `music="No"` + "\n" + `bgm="Yes"`: false,
		`bgm="No"`: false, ``: false,
	} {
		v := ini.Values{}
		for _, l := range strings.Split(in, "\n") {
			if k, val, ok := strings.Cut(l, "="); ok {
				v[k] = strings.Trim(val, `"`)
			}
		}
		if got := musicOn(v); got != want {
			t.Errorf("%q: %v", in, got)
		}
	}
}

// The controller's mute key: global mute flips at once; a core-muted game
// is loaded again with its sound; the session keeps the choice, the ini is
// never changed.
func TestMuteKey(t *testing.T) {
	r := newRig(t, baseIni)
	defer r.shutdown(t)
	if rep := r.call(t, "sound", ""); rep.OK {
		t.Fatal("sound with no session")
	}
	r.call(t, "start", "")
	r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" })
	vol := r.root + ConfigDir + "/Volume.dat"
	r.waitFor(t, "muted", func() bool { return r.status(t).Muted && r.m.Mounted(vol) })
	if rep := r.call(t, "sound", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "sound on", func() bool { return !r.status(t).Muted && !r.m.Mounted(vol) })
	// The next game keeps its sound.
	r.call(t, "next", "")
	r.waitFor(t, "a second game", func() bool {
		n := 0
		for _, c := range r.cmd.all() {
			if strings.HasPrefix(c, "load_core") {
				n++
			}
		}
		return n >= 2
	})
	time.Sleep(200 * time.Millisecond)
	if r.m.Mounted(vol) || r.status(t).Muted {
		t.Fatal("muted again on the next game")
	}
	r.call(t, "mute", "")
	r.waitFor(t, "muted again", func() bool { return r.status(t).Muted && r.m.Mounted(vol) })
	if b, _ := os.ReadFile(r.root + IniPath); !strings.Contains(string(b), `mute="Yes"`) {
		t.Fatal("ini changed")
	}
}

func TestMuteKeyCore(t *testing.T) {
	var root string
	r := newRigWith(t, baseIni+`music="Yes"
`, func(dir string) { root = dir; put(t, root, Mister+"/music/a.mp3", "x") },
		func(o *Options) { musicLog(root)(o) })
	defer r.shutdown(t)
	r.call(t, "start", "")
	r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" })
	cfg := func() bool {
		for _, dst := range r.m.Targets() {
			if strings.HasSuffix(dst, "_afilter.cfg") {
				return true
			}
		}
		return false
	}
	r.waitFor(t, "core muted", func() bool { return r.status(t).Muted && cfg() })
	loads := func() int {
		n := 0
		for _, c := range r.cmd.all() {
			if strings.HasPrefix(c, "load_core") {
				n++
			}
		}
		return n
	}
	before := loads()
	r.call(t, "unmute", "")
	r.waitFor(t, "sound on, game reloaded", func() bool { return !r.status(t).Muted && !cfg() && loads() == before+1 })
}

func TestBGMSetting(t *testing.T) {
	dir := t.TempDir()
	for text, want := range map[string]string{
		"[bgm]\nplayback = random\nplaylist = none\n":  "none",
		"[bgm]\nplaylist = all\n":                      "all",
		"[bgm]\nplaylist = synthwave\nstartup = yes\n": "synthwave",
		"[other]\nplaylist = x\n":                      "",
	} {
		p := dir + "/bgm.ini"
		os.WriteFile(p, []byte(text), 0o644)
		if got := bgmSetting(p, "playlist"); got != want {
			t.Errorf("%q: %q", text, got)
		}
	}
	if got := bgmSetting(dir+"/none.ini", "playlist"); got != "" {
		t.Errorf("no file: %q", got)
	}
}

// + and - in the controller: MiSTer_cmd "volume N" (0 quietest, 7 loudest),
// from the level in Volume.dat (attenuation 5 = level 2).
func TestVolumeKeys(t *testing.T) {
	r := newRig(t, baseIni)
	defer r.shutdown(t)
	if v := r.status(t).Volume; v == nil || *v != 2 {
		t.Fatalf("volume %v", v)
	}
	r.call(t, "volume", "up")
	r.call(t, "volume", "up")
	if v := r.status(t).Volume; v == nil || *v != 4 {
		t.Fatalf("after up, up: %v", v)
	}
	for i := 0; i < 6; i++ {
		r.call(t, "volume", "down")
	}
	cmds := strings.Join(r.cmd.all(), ",")
	if !strings.HasSuffix(cmds, "volume 3,volume 4,volume 3,volume 2,volume 1,volume 0,volume 0,volume 0") {
		t.Fatalf("sent %s", cmds)
	}
	if rep := r.call(t, "volume", "loud"); rep.OK {
		t.Fatal("volume loud accepted")
	}
}
