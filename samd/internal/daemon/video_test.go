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
		case strings.HasSuffix(r.URL.Path, "-mp4_files.xml"):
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
		case strings.HasSuffix(r.URL.Path, "-mp4_files.xml"):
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

// Christoph re-encoded every commercial to 640x480 MP4 (2026-12-10): that
// item alone is listed, and the older ones (1280x960 MP4s, XviD AVIs) are
// not even asked for while it answers.
func TestArchiveNewItemOnly(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path)
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/640x480-retro-game-commercials_files.xml"):
			w.Write([]byte(`<files><file name="NES-Mario.mp4" source="original"><width>640</width><height>480</height></file></files>`))
		case strings.HasSuffix(r.URL.Path, "_files.xml"):
			w.Write([]byte(`<files><file name="NES-Zelda.avi" source="original"/></files>`))
		case strings.HasSuffix(r.URL.Path, ".mp4"):
			w.Write([]byte("mp4"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	p := &fakePlayer{installed: true, release: make(chan struct{})}
	r := newRigWith(t, baseIni+`samvideo="Yes"
samvideo_freq="only"
`, func(root string) { cached(t, root) }, func(o *Options) { o.Player, o.ArchiveBase = p, srv.URL })
	defer r.shutdown(t)
	r.call(t, "start", "")
	r.waitFor(t, "a video", func() bool { return len(p.files()) == 1 })
	r.call(t, "stop", "")
	mu.Lock()
	defer mu.Unlock()
	for _, a := range asked {
		if strings.Contains(a, "videogame_commercials") || strings.HasSuffix(a, ".avi") {
			t.Fatalf("asked the older items: %v", asked)
		}
	}
}
