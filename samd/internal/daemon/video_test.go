package daemon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/video"
)

type fakePlayer struct {
	installed bool
	mu        sync.Mutex
	played    []string
	release   chan struct{}
}

func (p *fakePlayer) Installed() bool { return p.installed }

func (p *fakePlayer) Play(ctx context.Context, file string) error {
	p.mu.Lock()
	p.played = append(p.played, file)
	p.mu.Unlock()
	select {
	case <-p.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *fakePlayer) files() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.played...)
}

func archive(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/"+video.ArchiveItem+"_files.xml"):
			w.Write([]byte(`<files><file name="NES-Mario.mp4"/></files>`))
		case strings.HasSuffix(r.URL.Path, ".mp4"):
			w.Write([]byte("mp4"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// cached puts the test video where a download leaves it, so a test of
// what plays need not wait for a turn after the background download.
func cached(t *testing.T, root string) {
	put(t, root, TmpDir+"/SAMvideos/NES-Mario.mp4", "mp4")
}

// Christoph's home MiSTer, 2026-12-09: the first pick was a 138 MB video
// over slow Wi-Fi, and the session showed a black screen for 15 minutes
// while curl timed out and started over. A video not downloaded yet never
// holds a pick: a game plays, the video downloads behind it, and a later
// video turn plays it.
func TestVideoNeverWaitsForADownload(t *testing.T) {
	gate := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/"+video.ArchiveItem+"_files.xml"):
			w.Write([]byte(`<files><file name="NES-Mario.mp4"/></files>`))
		case strings.HasSuffix(r.URL.Path, ".mp4"):
			<-gate // a slow link
			w.Write([]byte("mp4"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(gate) })
	p := &fakePlayer{installed: true, release: make(chan struct{})}
	r := newRigWith(t, baseIni+`samvideo="Yes"
samvideo_freq="alternate"
`, nil, func(o *Options) { o.Player, o.ArchiveBase = p, srv.URL })
	defer r.shutdown(t)
	r.call(t, "start", "")
	r.waitFor(t, "a game while the video downloads", func() bool { return r.status(t).Core != "" })
	if len(p.files()) != 0 {
		t.Fatal("a video played before it was downloaded")
	}
	gate <- struct{}{}
	r.waitFor(t, "the downloaded file", func() bool {
		_, err := os.Stat(r.root + TmpDir + "/SAMvideos/NES-Mario.mp4")
		return err == nil
	})
	// alternate: the next video turn comes within two picks.
	for i := 0; i < 3 && len(p.files()) == 0; i++ {
		r.call(t, "next", "")
		time.Sleep(300 * time.Millisecond)
	}
	r.waitFor(t, "the video on a later turn", func() bool { return len(p.files()) == 1 })
	r.call(t, "stop", "")
}

const videoIni = baseIni + `samvideo="Yes"
samvideo_freq="only"
samvideo_tvc="Yes"
`

// Videos follow mute= like games (Christoph, 2026-12-09: "we need to be
// able to mute the core").
func TestCommercialThenItsGameMuted(t *testing.T) {
	srv := archive(t)
	p := &fakePlayer{installed: true, release: make(chan struct{})}
	r := newRigWith(t, videoIni, func(root string) {
		put(t, root, SamDir+"/tvc/nes_tvc.json", `{"NES-Mario.avi": "Mario"}`)
		cached(t, root)
	}, func(o *Options) { o.Player, o.ArchiveBase = p, srv.URL })
	defer r.shutdown(t)
	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "the commercial", func() bool { return len(p.files()) == 1 })
	if !strings.HasSuffix(p.files()[0], TmpDir+"/SAMvideos/NES-Mario.mp4") {
		t.Fatalf("played %v", p.files())
	}
	if !r.m.Mounted(r.root + ConfigDir + "/Volume.dat") {
		t.Fatal("not muted during the commercial")
	}
	p.release <- struct{}{}
	r.waitFor(t, "its game", func() bool { s := r.status(t); return s.Core == "nes" && strings.HasSuffix(s.Path, "Mario.nes") })
	r.waitFor(t, "SAM_state", func() bool {
		b, _ := os.ReadFile(r.root + "/tmp/SAM_state")
		return strings.Contains(string(b), "mode=commercials")
	})
	if !r.m.Mounted(r.root + ConfigDir + "/Volume.dat") {
		t.Fatal("game not muted")
	}
	r.call(t, "stop", "")
	r.waitFor(t, "the end", func() bool { return !r.status(t).Active })
	if r.m.Mounted(r.root + ConfigDir + "/Volume.dat") {
		t.Fatal("still muted after stop")
	}
}

func TestStopDuringVideo(t *testing.T) {
	srv := archive(t)
	p := &fakePlayer{installed: true, release: make(chan struct{})}
	r := newRigWith(t, videoIni, func(root string) { cached(t, root) }, func(o *Options) { o.Player, o.ArchiveBase = p, srv.URL })
	defer r.shutdown(t)
	r.call(t, "start", "")
	r.waitFor(t, "a video", func() bool { return len(p.files()) == 1 })
	r.call(t, "stop", "")
	r.waitFor(t, "the end", func() bool { return !r.status(t).Active })
	if cmds := strings.Join(r.cmd.all(), "\n"); !strings.Contains(cmds, "load_core /media/fat/menu.rbf") {
		t.Fatalf("menu not loaded after stopping a video: %s", cmds)
	}
}

func TestVideoWithoutPlayerPlaysGames(t *testing.T) {
	p := &fakePlayer{installed: false}
	r := newRigWith(t, videoIni, nil, func(o *Options) { o.Player = p; o.ArchiveBase = "http://127.0.0.1:1" })
	defer r.shutdown(t)
	r.call(t, "start", "")
	r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" })
	if len(p.files()) != 0 {
		t.Fatal("played a video with no player")
	}
	r.call(t, "stop", "")
}

func TestVideoArchiveUnreachablePlaysGames(t *testing.T) {
	p := &fakePlayer{installed: true}
	r := newRigWith(t, videoIni, nil, func(o *Options) { o.Player = p; o.ArchiveBase = "http://127.0.0.1:1" })
	defer r.shutdown(t)
	r.call(t, "start", "")
	r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" })
	r.call(t, "stop", "")
}

// MiSTer Monitor, 2026-12-10: during a commercial SAM_state still named
// the previous game with its timer run out. Now `status` and SAM_state say
// a commercial plays, which, for what system, and for how long.
func TestCommercialInStatusAndState(t *testing.T) {
	srv := archive(t)
	p := &fakePlayer{installed: true, release: make(chan struct{})}
	mp4, err := os.ReadFile("../video/testdata/tiny.mp4") // 3 s
	if err != nil {
		t.Fatal(err)
	}
	r := newRigWith(t, videoIni, func(root string) {
		put(t, root, SamDir+"/tvc/nes_tvc.json", `{"NES-Mario.avi": "Mario"}`)
		put(t, root, TmpDir+"/SAMvideos/NES-Mario.mp4", string(mp4))
	}, func(o *Options) { o.Player, o.ArchiveBase = p, srv.URL })
	defer r.shutdown(t)
	r.call(t, "start", "")
	r.waitFor(t, "the commercial", func() bool { return len(p.files()) == 1 })
	r.waitFor(t, "its status", func() bool { return r.status(t).Playing == "commercial" })
	s := r.status(t)
	if !s.Active || s.Game != "Mario" || s.Core != "nes" || s.System != "Nintendo Entertainment System" || s.AdGame != "Mario" ||
		s.Length != 3 || s.Remaining < 0 || s.Remaining > 3 || s.Started == 0 || !strings.HasSuffix(s.Path, "/SAMvideos/NES-Mario.mp4") {
		t.Fatalf("%+v", s)
	}
	if s.Next != "game" || s.NextCore != "nes" || s.NextGame != "Mario" || s.NextSystem != "Nintendo Entertainment System" {
		t.Fatalf("up next: %+v", s)
	}
	state, _ := os.ReadFile(r.root + "/tmp/SAM_state")
	for _, want := range []string{"active=yes\n", "playing=commercial\n", "game=Mario\n", "core=nes\n", "system=Nintendo Entertainment System\n",
		"length=3\n", "timer=3\n", "ad_game=Mario\n", "end_time=", "/SAMvideos/NES-Mario.mp4\n"} {
		if !strings.Contains(string(state), want) {
			t.Fatalf("no %q in\n%s", want, state)
		}
	}
	p.release <- struct{}{}
	r.waitFor(t, "its game", func() bool { return r.status(t).Playing == "game" })
	state, _ = os.ReadFile(r.root + "/tmp/SAM_state")
	if s := string(state); !strings.Contains(s, "playing=game\n") || !strings.Contains(s, "rom_path=") || strings.Contains(s, "length=") {
		t.Fatal(s)
	}
	if s := r.status(t); s.Length != 0 || s.AdGame != "" || s.Core != "nes" {
		t.Fatalf("%+v", s)
	}
	r.call(t, "stop", "")
}

// Commercials only (Christoph, 2026-12-17): the MP4 collection's videos
// back to back, never a game, never another container; the first waits
// for its download instead of playing a game.
func TestCommercialsOnly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/"+video.ArchiveItem+"_files.xml"):
			w.Write([]byte(`<files><file name="NES-Mario.mp4"/><file name="NES-Zelda.mp4"/><file name="NES-Old.avi"/></files>`))
		case strings.HasSuffix(r.URL.Path, ".mp4"), strings.HasSuffix(r.URL.Path, ".avi"):
			w.Write([]byte("video"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	p := &fakePlayer{installed: true, release: make(chan struct{})}
	r := newRigWith(t, baseIni+`mode="commercialsonly"
`, nil, func(o *Options) { o.Player, o.ArchiveBase = p, srv.URL })
	defer r.shutdown(t)
	r.call(t, "start", "")
	for i := 1; i <= 4; i++ {
		r.waitFor(t, "a video", func() bool { return len(p.files()) == i })
		s := r.status(t)
		if s.Playing == "game" || s.Playing == "" || s.Mode != "commercialsonly" {
			t.Fatalf("video %d: playing %q in mode %q", i, s.Playing, s.Mode)
		}
		p.release <- struct{}{}
	}
	for _, f := range p.files() {
		if !strings.HasSuffix(f, ".mp4") {
			t.Fatalf("played %s", f)
		}
	}
	if f := p.files(); f[0] == f[1] {
		t.Fatalf("the same video twice in a row: %v", f)
	}
	r.call(t, "stop", "")
}

// Saturday Morning's commercials: only those the lists name for a system
// older than the N64 / PlayStation.
func TestSaturdayCommercials(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/"+video.ArchiveItem+"_files.xml"):
			w.Write([]byte(`<files><file name="NES-Mario.mp4"/><file name="N64-Mario.mp4"/><file name="Unlisted.mp4"/></files>`))
		case strings.HasSuffix(r.URL.Path, ".mp4"):
			w.Write([]byte("video"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	p := &fakePlayer{installed: true, release: make(chan struct{})}
	r := newRigWith(t, baseIni+`mode="saturday"
samvideo_freq="only"
`, func(root string) {
		put(t, root, SamDir+"/tvc/nes_tvc.json", `{"NES-Mario.avi": "Mario"}`)
		put(t, root, SamDir+"/tvc/n64_tvc.json", `{"N64-Mario.avi": "Mario"}`)
		put(t, root, ThemesDir+"/nes_saturday.txt", "Mario\n")
		for _, n := range []string{"NES-Mario.mp4", "N64-Mario.mp4", "Unlisted.mp4"} {
			put(t, root, TmpDir+"/SAMvideos/"+n, "video")
		}
	}, func(o *Options) { o.Player, o.ArchiveBase = p, srv.URL })
	defer r.shutdown(t)
	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	for i := 1; i <= 3; i++ {
		r.waitFor(t, "a video", func() bool { return len(p.files()) == i })
		p.release <- struct{}{}
	}
	for _, f := range p.files() {
		if !strings.HasSuffix(f, "/NES-Mario.mp4") {
			t.Fatalf("played %s", f)
		}
	}
	r.call(t, "stop", "")
}

// Mute/unmute during a commercial flips MiSTer's global mute live without
// interrupting the video, persists across subsequent games and commercials
// within the session, and resets on the next SAM run (ini is never modified).
func TestMuteUnmuteDuringCommercial(t *testing.T) {
	srv := archive(t)
	p := &fakePlayer{installed: true, release: make(chan struct{})}
	r := newRigWith(t, videoIni, func(root string) {
		put(t, root, SamDir+"/tvc/nes_tvc.json", `{"NES-Mario.avi": "Mario"}`)
		cached(t, root)
	}, func(o *Options) { o.Player, o.ArchiveBase = p, srv.URL })
	defer r.shutdown(t)
	vol := r.root + ConfigDir + "/Volume.dat"
	h264Vol := r.root + ConfigDir + "/H264_volume.cfg"

	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "first commercial", func() bool { return len(p.files()) == 1 })
	r.waitFor(t, "muted via Volume.dat", func() bool { return r.status(t).Muted && r.m.Mounted(vol) })
	if r.m.Mounted(h264Vol) {
		t.Fatal("H264_volume.cfg should not be bound; videos use global mute")
	}

	// Unmute live while the commercial is still playing.
	if rep := r.call(t, "unmute", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "unmuted live during commercial", func() bool { return !r.status(t).Muted && !r.m.Mounted(vol) })
	if len(p.files()) != 1 || r.status(t).Playing != "commercial" {
		t.Fatalf("unmute interrupted commercial: files=%v status=%+v", p.files(), r.status(t))
	}

	// Mute live again while the same commercial is still playing.
	if rep := r.call(t, "mute", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "muted live during commercial", func() bool { return r.status(t).Muted && r.m.Mounted(vol) })
	if len(p.files()) != 1 || r.status(t).Playing != "commercial" {
		t.Fatalf("mute interrupted commercial: files=%v status=%+v", p.files(), r.status(t))
	}

	// Unmute again and let the commercial finish into its game.
	if rep := r.call(t, "unmute", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "unmuted again", func() bool { return !r.status(t).Muted && !r.m.Mounted(vol) })
	p.release <- struct{}{}
	r.waitFor(t, "its game unmuted", func() bool { s := r.status(t); return s.Playing == "game" && s.Core == "nes" })
	if r.status(t).Muted || r.m.Mounted(vol) {
		t.Fatal("game re-muted after unmuting during commercial")
	}

	// Advance to the next commercial: BeforeVideo must honor the live session unmute.
	r.call(t, "next", "")
	r.waitFor(t, "second commercial", func() bool { return len(p.files()) == 2 })
	r.waitFor(t, "second commercial playing", func() bool { return r.status(t).Playing == "commercial" })
	if r.status(t).Muted || r.m.Mounted(vol) {
		t.Fatal("BeforeVideo re-muted from ini despite live session unmute")
	}

	// Stop SAM and start a fresh run: the unmute was temporary, so the next run starts muted again.
	r.call(t, "stop", "")
	r.waitFor(t, "stopped", func() bool { return !r.status(t).Active })
	if b, _ := os.ReadFile(r.root + IniPath); !strings.Contains(string(b), `mute="Yes"`) {
		t.Fatal("ini mute setting was modified")
	}
	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "third commercial on new run", func() bool { return len(p.files()) == 3 })
	r.waitFor(t, "new run muted again", func() bool { return r.status(t).Muted && r.m.Mounted(vol) })
	r.call(t, "stop", "")
	r.waitFor(t, "stopped again", func() bool { return !r.status(t).Active })
}

// With music on (core mute for games), commercials still use MiSTer's global
// mute (so mute/unmute flips live on H264), and global mute is lifted when the
// next game launches with per-core mute so music plays cleanly.
func TestCommercialGlobalMuteWithMusic(t *testing.T) {
	srv := archive(t)
	p := &fakePlayer{installed: true, release: make(chan struct{})}
	var root string
	r := newRigWith(t, videoIni+`music="Yes"
`, func(dir string) {
		root = dir
		put(t, root, Mister+"/music/a.mp3", "x")
		put(t, root, SamDir+"/tvc/nes_tvc.json", `{"NES-Mario.avi": "Mario"}`)
		cached(t, root)
	}, func(o *Options) {
		o.Player, o.ArchiveBase = p, srv.URL
		musicLog(root)(o)
	})
	defer r.shutdown(t)
	vol := r.root + ConfigDir + "/Volume.dat"
	h264Vol := r.root + ConfigDir + "/H264_volume.cfg"
	h264Filter := r.root + ConfigDir + "/H264_afilter.cfg"

	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "commercial", func() bool { return len(p.files()) == 1 })
	r.waitFor(t, "global mute during commercial", func() bool { return r.status(t).Muted && r.m.Mounted(vol) })
	if r.m.Mounted(h264Vol) || r.m.Mounted(h264Filter) {
		t.Fatalf("H264 core mute binds should not be used: %v", r.m.Binds)
	}
	// Live unmute and re-mute during the commercial.
	r.call(t, "unmute", "")
	r.waitFor(t, "unmuted live", func() bool { return !r.status(t).Muted && !r.m.Mounted(vol) })
	r.call(t, "mute", "")
	r.waitFor(t, "muted live again", func() bool { return r.status(t).Muted && r.m.Mounted(vol) })

	// Release commercial into its game: game gets per-core mute, global mute lifts for music.
	p.release <- struct{}{}
	r.waitFor(t, "its game", func() bool { return r.status(t).Playing == "game" && r.status(t).Core == "nes" })
	if r.m.Mounted(vol) {
		t.Fatal("global Volume.dat mute stayed mounted after commercial into music+core-muted game")
	}
	r.waitFor(t, "game core-muted", func() bool { return r.m.Mounted(r.root + ConfigDir + "/NES_afilter.cfg") })
	r.call(t, "stop", "")
	r.waitFor(t, "stopped", func() bool { return !r.status(t).Active })
}
