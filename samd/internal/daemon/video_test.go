package daemon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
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
	r := newRigWith(t, videoIni, nil, func(o *Options) { o.Player, o.ArchiveBase = p, srv.URL })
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
