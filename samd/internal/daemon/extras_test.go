package daemon

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
)

type sockLog struct {
	mu   sync.Mutex
	cmds []string
}

func (s *sockLog) all() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	// The controller's "status" questions are left out: they change nothing.
	var out []string
	for _, c := range s.cmds {
		if c != "status" {
			out = append(out, c)
		}
	}
	return strings.Join(out, ",")
}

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
			c.Close()
		}
	}()
	return s
}

func TestBGMAndTTYFollowTheSession(t *testing.T) {
	var bgm *sockLog
	r := newRigWith(t, `corelist="nes,psx,n64"
gametimer="120"
mute="No"
bgm="Yes"
bgmstop="No"
ttyenable="Yes"
skipmessage="No"
`, func(root string) {
		bgm = fakeBGM(t, root+"/tmp/bgm.sock")
		put(t, root, Mister+"/music/bgm.ini", "[bgm]\nplayback = random\nplayincore = no\n")
		put(t, root, "/media/fat/games/PSX/Game.chd", "x")
		// A tty2oled helper stand-in that makes its pipe and logs commands.
		put(t, root, SamDir+"/MiSTer_SAM_tty2oled", `pipe="`+root+TmpDir+`/TTY_cmd_pipe"
rm -f "$pipe"; mkfifo "$pipe"
while read line < "$pipe"; do echo "$line" >> "`+root+`/ttylog"; [ "$line" = stop ] && exit 0; done
`)
	}, nil)
	defer r.shutdown(t)
	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" })
	if c := r.status(t).Core; c != "nes" {
		t.Fatalf("BGM session played %s (n64 and psx are left out)", c)
	}
	if got := bgm.all(); got != "set playincore yes,set playback random,play" {
		t.Fatalf("bgm got %q", got)
	}
	// bgm.sh takes playincore from its ini at every core change: SAM's
	// RAM copy says yes while it runs, and the user's file is untouched.
	iniReal, iniCopy := r.root+Mister+"/music/bgm.ini", r.root+TmpDir+"/bgm.ini"
	if !r.m.Owned(iniReal, iniCopy) {
		t.Fatal("bgm.ini not bound", r.m.Binds)
	}
	if b, _ := os.ReadFile(iniCopy); !strings.Contains(string(b), "playincore = yes") {
		t.Fatalf("bgm.ini copy %q", b)
	}
	if b, _ := os.ReadFile(iniReal); strings.Contains(string(b), "playincore = yes") && !r.m.Mounted(iniReal) {
		t.Fatal("bgm.ini written")
	}
	if m := r.status(t).Music; m == "" {
		t.Fatal("no music in the status")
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
	// The core-only mute, even with mute=No (what the menu's BGM switch
	// sets): the music plays, the game doesn't.
	if r.m.Mounted(r.root + ConfigDir + "/Volume.dat") {
		t.Fatal("global mute with BGM on")
	}
	if !r.m.Mounted(r.root + ConfigDir + "/NES_volume.cfg") {
		t.Fatal("game not muted under BGM", r.m.Binds)
	}
	r.call(t, "stop", "")
	r.waitFor(t, "the end", func() bool { return !r.status(t).Active })
	r.waitFor(t, "bgm stop", func() bool { return strings.HasSuffix(bgm.all(), "set playincore no,stop") })
	if r.m.Mounted(iniReal) {
		t.Fatal("bgm.ini still bound after SAM stopped")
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
	var bgm *sockLog
	r := newRigWith(t, baseIni+`bgm="Yes"
bgmstop="No"
samvideo="Yes"
samvideo_freq="alternate"
`, func(root string) { bgm = fakeBGM(t, root+"/tmp/bgm.sock"); cached(t, root) },
		func(o *Options) { o.Player, o.ArchiveBase = p, srv.URL })
	defer r.shutdown(t)
	r.call(t, "start", "")
	r.waitFor(t, "a video", func() bool { return len(p.files()) == 1 })
	if got := bgm.all(); got != "set playincore yes,set playback random,play,stop" {
		t.Fatalf("before the video: %q", got)
	}
	p.release <- struct{}{}
	r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" && r.status(t).Core != "Video" })
	r.waitFor(t, "music back", func() bool { return strings.HasSuffix(bgm.all(), ",stop,play") })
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
