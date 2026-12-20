package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/control"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mister"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mounts"
)

type syncRec struct {
	mu     sync.Mutex
	cmds   []string
	onSend func(string) // tests: act like Main
}

func (r *syncRec) Send(c string) error {
	r.mu.Lock()
	r.cmds = append(r.cmds, c)
	r.mu.Unlock()
	if r.onSend != nil {
		r.onSend(c)
	}
	return nil
}

func (r *syncRec) all() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.cmds...)
}

type keysNone struct{}

func (keysNone) Press(context.Context, byte) error { return nil }

func put(t *testing.T, root, p, data string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(root+p), 0o755)
	if err := os.WriteFile(root+p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

type rig struct {
	root string
	cmd  *syncRec
	m    *mounts.Fake
	sock string
	d    *Daemon
	stop context.CancelFunc
	done chan error
}

func newRig(t *testing.T, iniText string) *rig { return newRigWith(t, iniText, nil, nil) }

func newRigWith(t *testing.T, iniText string, setup func(root string), opt func(*Options)) *rig {
	root := t.TempDir()
	if setup != nil {
		setup(root)
	}
	put(t, root, IniPath, iniText)
	put(t, root, "/media/fat/games/NES/Mario.nes", "x")
	put(t, root, "/media/fat/games/NES/Zelda.nes", "x")
	put(t, root, "/media/fat/games/SNES/Mario World.sfc", "x")
	put(t, root, ConfigDir+"/Volume.dat", "\x05")
	put(t, root, "/media/fat/Bootrom/x.rom", "x")
	r := &rig{root: root, cmd: &syncRec{}, m: mounts.NewFake(), sock: root + Socket}
	o := Options{Root: root, Version: "test", Cmd: r.cmd, Mount: r.m, Keys: keysNone{}, NoWatcher: true,
		MenuWait: 20 * time.Millisecond,
		Log:      func(f string, a ...any) { t.Logf(f, a...) }}
	if opt != nil {
		opt(&o)
	}
	d := New(o)
	r.d = d
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan struct{})
	r.stop, r.done = cancel, make(chan error, 1)
	go func() { r.done <- d.Run(ctx, func() { close(ready) }) }()
	select {
	case <-ready:
	case err := <-r.done:
		t.Fatal(err)
	}
	return r
}

func (r *rig) call(t *testing.T, cmd, core string) control.Reply {
	t.Helper()
	rep, err := control.Call(r.sock, control.Request{Cmd: cmd, Core: core}, 0)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func (r *rig) status(t *testing.T) StatusData {
	var s StatusData
	json.Unmarshal(r.call(t, "status", "").Data, &s)
	return s
}

func (r *rig) waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func (r *rig) shutdown(t *testing.T) {
	r.stop()
	if err := <-r.done; err != nil {
		t.Fatal(err)
	}
}

const baseIni = `corelist="nes,snes"
gametimer="120"
mute="Yes"
disablebootrom="Yes"
skipmessage="No"
`

func TestStartNextStop(t *testing.T) {
	r := newRig(t, baseIni)
	defer r.shutdown(t)
	if rep := r.call(t, "next", ""); rep.OK {
		t.Fatal("next with nothing running succeeded")
	}
	if rep := r.call(t, "start", "nes"); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "a game", func() bool { return r.status(t).Core == "nes" })
	vol := r.root + ConfigDir + "/Volume.dat"
	if !r.m.Mounted(vol) || !r.m.Mounted(r.root+"/media/fat/Bootrom") {
		t.Fatal("not muted or boot ROMs not hidden", r.m.Binds)
	}
	if rep := r.call(t, "start", ""); rep.OK || !strings.Contains(rep.Error, "already") {
		t.Fatalf("%+v", rep)
	}
	first := r.status(t).Path
	r.call(t, "next", "snes")
	r.waitFor(t, "snes", func() bool { return r.status(t).Core == "snes" })
	if r.status(t).Path == first {
		t.Fatal("same game")
	}
	// SAM_state is written just after the status shows the game.
	r.waitFor(t, "the snes game in SAM_state", func() bool {
		state, _ := os.ReadFile(r.root + "/tmp/SAM_state")
		return strings.Contains(string(state), "active=yes") && strings.Contains(string(state), "core=snes") && strings.Contains(string(state), "mode=normal")
	})
	r.call(t, "stop", "")
	r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
	if len(r.m.Binds) != 0 {
		t.Fatal("binds left after stop", r.m.Binds)
	}
	cmds := strings.Join(r.cmd.all(), "|")
	if !strings.Contains(cmds, "load_core /media/fat/menu.rbf") || !strings.HasSuffix(cmds, "volume unmute") {
		t.Fatalf("cmds %s", cmds)
	}
	if b, _ := os.ReadFile(r.root + "/tmp/ACTIVEGAME"); len(b) != 0 {
		t.Fatal("ACTIVEGAME not cleared")
	}
}

func TestButtonsThroughActivityFiles(t *testing.T) {
	r := newRig(t, baseIni)
	defer r.shutdown(t)
	r.call(t, "start", "")
	r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" })
	time.Sleep(50 * time.Millisecond) // past the post-launch reset
	put(t, r.root, TmpDir+"/SAM_Joy_Activity", "Start")
	r.waitFor(t, "play", func() bool { return !r.status(t).Active })
	for _, c := range r.cmd.all() {
		if strings.Contains(c, "menu.rbf") {
			t.Fatal("start button went to the menu")
		}
	}
	state, _ := os.ReadFile(r.root + "/tmp/SAM_state")
	if !strings.Contains(string(state), "game_kept=yes") {
		t.Fatalf("state %s", state)
	}
}

func TestShutdownMidSessionRestores(t *testing.T) {
	r := newRig(t, baseIni)
	r.call(t, "start", "")
	r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" })
	r.shutdown(t)
	if len(r.m.Binds) != 0 {
		t.Fatal("binds left", r.m.Binds)
	}
	if _, err := os.Stat(r.sock); err == nil {
		t.Fatal("socket left")
	}
}

// A samd killed mid-session leaves a mute bind and a record; the next
// samd repairs them before answering anything.
func TestCrashRepairOnStart(t *testing.T) {
	r := newRig(t, baseIni)
	r.call(t, "start", "")
	r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" })
	binds := r.m // simulate SIGKILL: keep the mount table, lose the process
	saved := map[string]string{}
	for k, v := range binds.Binds {
		saved[k] = v
	}
	r.shutdown(t)
	for k, v := range saved {
		binds.Binds[k] = v
		binds.Order = append(binds.Order, k)
	}
	os.WriteFile(r.root+TmpDir+"/volume-restore", []byte("path="+r.root+ConfigDir+"/Volume.dat\nbyte=05\n"), 0o644)

	var logMu sync.Mutex
	var logged []string
	logf := func(f string, a ...any) { logMu.Lock(); logged = append(logged, fmt.Sprintf(f, a...)); logMu.Unlock() }
	d := New(Options{Root: r.root, Cmd: r.cmd, Mount: binds, Keys: keysNone{}, NoWatcher: true, Log: logf})
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx, func() { close(ready) }) }()
	<-ready
	if len(binds.Binds) != 0 {
		t.Fatal("not repaired", binds.Binds)
	}
	logMu.Lock()
	all := strings.Join(logged, "\n")
	logMu.Unlock()
	if !strings.Contains(all, "repairing after an unclean stop: muted true") || !strings.Contains(all, "Volume.dat") || !strings.Contains(all, "repair done; SAM mounts left: []") {
		t.Fatalf("repair not logged:\n%s", all)
	}
	cancel()
	<-done
}

func TestSecondDaemonRefused(t *testing.T) {
	r := newRig(t, baseIni)
	defer r.shutdown(t)
	d := New(Options{Root: r.root, Cmd: r.cmd, Mount: r.m, NoWatcher: true})
	if err := d.Run(context.Background(), nil); err == nil {
		t.Fatal("second daemon ran")
	}
}

func TestRouletteOverlay(t *testing.T) {
	r := newRig(t, baseIni)
	defer r.shutdown(t)
	put(t, r.root, TmpDir+"/gameroulette.ini", "gametimer=300\nmute=no\nlistenmouse=No\nlistenkeyboard=No\nlistenjoy=No\n")
	r.call(t, "start", "")
	r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" })
	if rem := r.status(t).Remaining; rem < 290 || rem > 300 {
		t.Fatalf("remaining %d", rem)
	}
	if r.m.Mounted(r.root + ConfigDir + "/Volume.dat") {
		t.Fatal("roulette muted")
	}
	// SAM_state is written just after the status shows the game.
	r.waitFor(t, "mode=roulette in SAM_state", func() bool {
		state, _ := os.ReadFile(r.root + "/tmp/SAM_state")
		return strings.Contains(string(state), "mode=roulette")
	})
	time.Sleep(50 * time.Millisecond)
	put(t, r.root, TmpDir+"/SAM_Joy_Activity", "Button pushed") // listenjoy=No: ignored
	time.Sleep(200 * time.Millisecond)
	if !r.status(t).Active {
		t.Fatal("a button stopped roulette")
	}
	r.call(t, "stop", "")
	if _, err := os.Stat(r.root + TmpDir + "/gameroulette.ini"); !os.IsNotExist(err) {
		t.Fatal("roulette overlay outlived its session")
	}
	r.call(t, "start", "")
	r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" })
	if rem := r.status(t).Remaining; rem > 120 {
		t.Fatalf("next session still roulette: remaining %d", rem)
	}
	r.call(t, "stop", "")
}

func TestM82Kiosk(t *testing.T) {
	r := newRig(t, baseIni+"m82=\"Yes\"\nm82_muted=\"Yes\"\nm82_game_timer=\"300\"\n")
	defer r.shutdown(t)
	put(t, r.root, "/media/fat/games/NES/M82 Game Selectable Working Product Display (USA).nes", "x")
	put(t, r.root, Gamelists+"/m82_list.txt", "Zelda\nMario\n")
	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "the M82 menu", func() bool { return strings.Contains(r.status(t).Path, "M82 Game") })
	if rem := r.status(t).Remaining; rem > 21 {
		t.Fatalf("menu shows for %d s", rem)
	}
	vol := r.root + ConfigDir + "/Volume.dat"
	if !r.m.Mounted(vol) {
		t.Fatal("m82_muted did not mute")
	}
	r.call(t, "next", "")
	r.waitFor(t, "Zelda", func() bool { return strings.Contains(r.status(t).Path, "Zelda") })
	time.Sleep(50 * time.Millisecond)
	put(t, r.root, TmpDir+"/SAM_Joy_Activity", "Button pushed")
	r.waitFor(t, "hand-over", func() bool { return r.status(t).Remaining > 250 })
	if r.m.Mounted(vol) {
		t.Fatal("still muted after the player took over")
	}
	if !r.status(t).Active || !strings.Contains(r.status(t).Path, "Zelda") {
		t.Fatal("the button ended the kiosk")
	}
	r.call(t, "stop", "")
	r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
}

func TestGOATMode(t *testing.T) {
	r := newRig(t, baseIni+"sam_goat_list=\"Yes\"\n")
	defer r.shutdown(t)
	put(t, r.root, Gamelists+"/sam_goat_list.txt", "[SNES]\nmario world\n[GB]\ntetris\n")
	r.call(t, "start", "")
	for i := 0; i < 3; i++ {
		r.waitFor(t, "the GOAT game", func() bool { return strings.HasSuffix(r.status(t).Path, "Mario World.sfc") })
		r.call(t, "next", "")
		time.Sleep(30 * time.Millisecond)
	}
	ini, _ := os.ReadFile(r.root + IniPath)
	if strings.Contains(string(ini), "corelist=\"snes\"") {
		t.Fatal("GOAT rewrote the ini")
	}
	r.call(t, "stop", "")
	r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
}

func TestGOATCustomAndDefaultList(t *testing.T) {
	r := newRig(t, baseIni+"mode=\"goat\"\n")
	defer r.shutdown(t)
	// Without sam_goat_list.txt, sam_goat_list.default.txt is used.
	put(t, r.root, Gamelists+"/sam_goat_list.default.txt", "[NES]\nzelda\n")
	r.call(t, "start", "")
	r.waitFor(t, "default GOAT game", func() bool { return strings.HasSuffix(r.status(t).Path, "Zelda.nes") })
	r.call(t, "stop", "")
	r.waitFor(t, "stop", func() bool { return !r.status(t).Active })

	// sam_goat_list_custom.txt wins over both sam_goat_list.txt and .default.txt.
	put(t, r.root, Gamelists+"/sam_goat_list.txt", "[NES]\nzelda\n")
	put(t, r.root, Gamelists+"/sam_goat_list_custom.txt", "[SNES]\nmario world\n")
	r.call(t, "start", "")
	r.waitFor(t, "custom GOAT game", func() bool { return strings.HasSuffix(r.status(t).Path, "Mario World.sfc") })
	r.call(t, "stop", "")
	r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
}

// Best-of mode plays only the games on each core's best-of list, from the
// ini's corelist; a core with no list sits out and a custom list wins.
func TestBestOfMode(t *testing.T) {
	r := newRig(t, `corelist="nes,snes,gb"
gametimer="120"
mute="Yes"
disablebootrom="Yes"
skipmessage="No"
mode="bestof"
`)
	defer r.shutdown(t)
	put(t, r.root, "/media/fat/games/NES/Zelda (USA) (Beta).nes", "x")
	put(t, r.root, Bestof+"/nes_bestof.txt", "# NES\nZelda\nNot Owned\n")
	put(t, r.root, Bestof+"/snes_bestof.txt", "Mario World\n")
	put(t, r.root, Bestof+"/snes_bestof_custom.txt", "Nothing I Have\n")
	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	for i := 0; i < 4; i++ {
		r.waitFor(t, "the best-of game", func() bool { return strings.HasSuffix(r.status(t).Path, "NES/Zelda.nes") })
		if m := r.status(t).Mode; m != "bestof" {
			t.Fatal(m)
		}
		r.call(t, "next", "")
		time.Sleep(30 * time.Millisecond)
	}
	r.call(t, "stop", "")
	r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
}

// A seasonal mode plays only each core's list for that season
// (SAM_Seasonal/<core>_<season>.txt), a custom list winning, as Best of
// plays its lists; the best-of lists play no part.
func TestSeasonalMode(t *testing.T) {
	for _, season := range Seasons {
		t.Run(season, func(t *testing.T) {
			r := newRig(t, `corelist="nes,snes,gb"
gametimer="120"
mute="Yes"
disablebootrom="Yes"
skipmessage="No"
mode="`+season+`"
`)
			defer r.shutdown(t)
			put(t, r.root, Bestof+"/snes_bestof.txt", "Mario World\n")
			put(t, r.root, Seasonal+"/nes_"+season+".txt", "# NES\nZelda\nNot Owned\n")
			put(t, r.root, Seasonal+"/snes_"+season+".txt", "Mario World\n")
			put(t, r.root, Seasonal+"/snes_"+season+"_custom.txt", "Nothing I Have\n")
			if rep := r.call(t, "start", ""); !rep.OK {
				t.Fatal(rep.Error)
			}
			for i := 0; i < 4; i++ {
				r.waitFor(t, "the "+season+" game", func() bool { return strings.HasSuffix(r.status(t).Path, "NES/Zelda.nes") })
				if m := r.status(t).Mode; m != season {
					t.Fatal(m)
				}
				r.call(t, "next", "")
				time.Sleep(30 * time.Millisecond)
			}
			r.call(t, "stop", "")
			r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
		})
	}
}

// With no list for any core of the corelist a seasonal mode says so.
func TestSeasonalModeNoList(t *testing.T) {
	r := newRig(t, `corelist="nes"
gametimer="120"
mute="Yes"
mode="halloween"
`)
	defer r.shutdown(t)
	if rep := r.call(t, "start", ""); rep.OK || !strings.Contains(rep.Error, "halloween") {
		t.Fatalf("%+v", rep)
	}
}

// Favorites mode plays the Favorites script's folder (its MGLs and its
// links to MRAs) as the mgls system, whatever the corelist, mgls_dirs or a
// one-off list from the menu say; with no folder it says what to do.
func TestFavoritesMode(t *testing.T) {
	ini := `corelist="nes,snes"
gametimer="120"
mute="Yes"
disablebootrom="Yes"
skipmessage="No"
mgls_dirs="/media/fat/_MGLs"
mode="favorites"
`
	r := newRig(t, ini)
	defer r.shutdown(t)
	if rep := r.call(t, "start", ""); rep.OK || !strings.Contains(rep.Error, "_@Favorites") {
		t.Fatalf("no Favorites folder: %+v", rep)
	}
	put(t, r.root, "/media/fat/games/NES/Zelda.nes", "x")
	put(t, r.root, "/media/fat/games/SNES/Mario.sfc", "x")
	put(t, r.root, "/media/fat/_MGLs/Other.mgl", "<mistergamedescription><rbf>_Console/NES</rbf></mistergamedescription>")
	put(t, r.root, FavoritesDir+"/Zelda.mgl", `<mistergamedescription><rbf>_Console/NES</rbf><file delay="2" type="f" index="1" path="../../../../../media/fat/games/NES/Zelda.nes"/></mistergamedescription>`)
	put(t, r.root, SessionDir+"/corelist", "snes\n") // a one-off list from the menu
	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	for i := 0; i < 3; i++ {
		r.waitFor(t, "the favourite", func() bool { return r.status(t).Path == FavoritesDir+"/Zelda.mgl" })
		if st := r.status(t); st.Mode != "favorites" || st.Core != "mgls" || st.System != "Nintendo Entertainment System" {
			t.Fatalf("%+v", st)
		}
		r.call(t, "next", "")
		time.Sleep(30 * time.Millisecond)
	}
	r.call(t, "stop", "")
	r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
	if st := r.status(t); st.Mode != "favorites" || strings.Join(st.Corelist, ",") != "mgls" {
		t.Fatalf("stopped: mode %s corelist %v", st.Mode, st.Corelist)
	}
}

// stop answers only after the session has cleaned up, so a script can
// tidy /tmp right after it.
func TestStopWaitsForCleanup(t *testing.T) {
	r := newRig(t, baseIni)
	defer r.shutdown(t)
	r.call(t, "start", "")
	r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" })
	if rep := r.call(t, "stop", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	if r.status(t).Active || r.m.Mounted(r.root+ConfigDir+"/Volume.dat") || r.m.Mounted(r.root+"/media/fat/Bootrom") {
		t.Fatal("stop answered before the cleanup", r.m.Binds)
	}
	if rep := r.call(t, "stop", ""); !rep.OK {
		t.Fatal("stop with nothing running should be fine:", rep.Error)
	}
}

// Category include: the menu filters the full lists into /tmp/.SAM_List
// and writes the cores that kept games to its corelist; SAM plays only
// those games until the lists are reset.
func TestCategoryIncludeFromSessionLists(t *testing.T) {
	r := newRig(t, baseIni)
	defer r.shutdown(t)
	put(t, r.root, SessionDir+"/corelist", "nes\n")
	put(t, r.root, SessionDir+"/nes_gamelist.txt", "/media/fat/games/NES/Zelda.nes\n")
	r.call(t, "start", "")
	for i := 0; i < 4; i++ {
		r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" })
		if s := r.status(t); s.Core != "nes" || !strings.HasSuffix(s.Path, "Zelda.nes") {
			t.Fatalf("played %s %s outside the category", s.Core, s.Path)
		}
		r.call(t, "next", "")
		time.Sleep(30 * time.Millisecond)
	}
	r.call(t, "stop", "")
}

func TestFindAndLaunch(t *testing.T) {
	r := newRig(t, baseIni)
	defer r.shutdown(t)
	put(t, r.root, Gamelists+"/nes_gamelist.txt", "/media/fat/games/NES/Mario.nes\n/media/fat/games/NES/Zelda.nes\n")
	put(t, r.root, Gamelists+"/snes_gamelist.txt", "/media/fat/games/SNES/Mario World.sfc\n")
	rep, err := control.Call(r.sock, control.Request{Cmd: "find", Text: "mario"}, 0)
	if err != nil || !rep.OK {
		t.Fatal(err, rep.Error)
	}
	var res []struct{ Core, Name, Path string }
	json.Unmarshal(rep.Data, &res)
	if len(res) != 2 || res[0].Name != "Mario" || res[1].Core != "snes" {
		t.Fatalf("%+v", res)
	}
	// Not running: launch starts SAM on that game.
	if rep, _ := control.Call(r.sock, control.Request{Cmd: "launch", Core: "snes", Path: res[1].Path}, 0); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "the chosen game", func() bool { return r.status(t).Path == res[1].Path })
	// Running: launch plays it next.
	control.Call(r.sock, control.Request{Cmd: "launch", Core: "nes", Path: "/media/fat/games/NES/Zelda.nes"}, 0)
	r.waitFor(t, "the next chosen game", func() bool { return strings.HasSuffix(r.status(t).Path, "Zelda.nes") })
	if rep, _ := control.Call(r.sock, control.Request{Cmd: "launch", Core: "nope", Path: "x"}, 0); rep.OK {
		t.Fatal("unknown core accepted")
	}
	r.call(t, "stop", "")
}

func TestPauseFreezesTheTimer(t *testing.T) {
	r := newRig(t, strings.Replace(baseIni, `gametimer="120"`, `gametimer="2"`, 1))
	defer r.shutdown(t)
	r.call(t, "start", "nes")
	r.waitFor(t, "a game", func() bool { return r.status(t).Path != "" })
	first := r.status(t).Path
	if rep := r.call(t, "pause", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "paused", func() bool { return r.status(t).Paused })
	time.Sleep(2500 * time.Millisecond) // longer than the game timer
	if s := r.status(t); s.Path != first || !s.Paused {
		t.Fatalf("the timer ran while paused: %+v", s)
	}
	r.call(t, "pause", "") // resume
	r.waitFor(t, "resumed", func() bool { return !r.status(t).Paused })
	deadline := time.Now().Add(4 * time.Second)
	for r.status(t).Path == first && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if r.status(t).Path == first {
		t.Fatal("the timer did not run again after resuming")
	}
	r.call(t, "stop", "")
}

// Christoph: settings must be changeable in the menu while SAM runs. The
// menu sends reload after writing the ini; SAM goes on with the new
// settings from the next game, with no trip to the menu and no unmute.
func TestReloadWhileRunning(t *testing.T) {
	r := newRig(t, strings.Replace(baseIni, `corelist="nes,snes"`, `corelist="nes"`, 1))
	defer r.shutdown(t)
	if rep := r.call(t, "reload", ""); !rep.OK || string(rep.Data) != `{"running":false}` {
		t.Fatalf("reload while stopped: %+v", rep)
	}
	r.call(t, "start", "")
	r.waitFor(t, "a game", func() bool { return r.status(t).Core == "nes" })
	put(t, r.root, IniPath, baseIni+`corelist="snes"`+"\n")
	if rep := r.call(t, "reload", ""); !rep.OK || string(rep.Data) != `{"running":true}` {
		t.Fatalf("%+v", rep)
	}
	if r.status(t).Core != "nes" {
		t.Fatal("reload cut the current game short")
	}
	r.call(t, "next", "")
	r.waitFor(t, "a game from the new corelist", func() bool { return r.status(t).Core == "snes" })
	for _, c := range r.cmd.all() {
		if strings.Contains(c, "menu.rbf") || c == "volume unmute" {
			t.Fatalf("reload went through the menu or unmuted: %v", r.cmd.all())
		}
	}
	if len(r.m.Binds) == 0 {
		t.Fatal("mute released by the reload")
	}
	r.call(t, "stop", "")
	if len(r.m.Binds) != 0 {
		t.Fatal("binds left after stop", r.m.Binds)
	}
}

// The device run: a setting changed while SAM played, then a game picked
// (the controller's search, samd launch). The pick is the game that plays
// once the new settings apply, not a random one.
func TestReloadKeepsLaunchPick(t *testing.T) {
	r := newRig(t, strings.Replace(baseIni, `corelist="nes,snes"`, `corelist="nes"`, 1))
	defer r.shutdown(t)
	r.call(t, "start", "")
	r.waitFor(t, "a game", func() bool { return r.status(t).Core == "nes" })
	put(t, r.root, IniPath, baseIni+`corelist="nes"`+"\n")
	rep, err := control.Call(r.sock, control.Request{Cmd: "launch", Core: "snes", Path: "/media/fat/games/SNES/Mario World.sfc"}, 0)
	if err != nil || !rep.OK {
		t.Fatal(err, rep)
	}
	r.waitFor(t, "the picked game", func() bool { return strings.Contains(r.status(t).Path, "Mario World") })
	r.call(t, "stop", "")
}

// The device run turned mute off in the menu while SAM played; Volume.dat
// stayed bound through the reload. The new session drops the old mute.
func TestReloadMuteOff(t *testing.T) {
	r := newRig(t, baseIni)
	defer r.shutdown(t)
	r.call(t, "start", "")
	r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" })
	if !r.m.Mounted(r.root + ConfigDir + "/Volume.dat") {
		t.Fatal("not muted to begin with")
	}
	put(t, r.root, IniPath, strings.Replace(baseIni, `mute="Yes"`, `mute="No"`, 1))
	r.call(t, "reload", "")
	loads := func() int {
		n := 0
		for _, c := range r.cmd.all() {
			if strings.HasPrefix(c, "load_core ") {
				n++
			}
		}
		return n
	}
	before := loads()
	r.call(t, "next", "")
	r.waitFor(t, "the next game", func() bool { return loads() > before && r.status(t).Core != "" })
	if r.m.Mounted(r.root + ConfigDir + "/Volume.dat") {
		t.Fatal("still muted after mute was turned off")
	}
}

// An ini edited by hand (no reload from the menu) applies from the next
// game: the device run changed corelist over ssh and the session kept the old one.
func TestHandEditedIniApplies(t *testing.T) {
	r := newRig(t, baseIni)
	defer r.shutdown(t)
	r.call(t, "start", "")
	r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" })
	if !r.m.Mounted(r.root + ConfigDir + "/Volume.dat") {
		t.Fatal("not muted to begin with")
	}
	put(t, r.root, IniPath, strings.Replace(baseIni, `mute="Yes"`, `mute="No"`, 1))
	loads := func() int {
		n := 0
		for _, c := range r.cmd.all() {
			if strings.HasPrefix(c, "load_core ") {
				n++
			}
		}
		return n
	}
	before := loads()
	r.call(t, "next", "")
	r.waitFor(t, "the next game", func() bool { return loads() > before && r.status(t).Core != "" })
	if r.m.Mounted(r.root + ConfigDir + "/Volume.dat") {
		t.Fatal("still muted after mute was turned off")
	}
}

// devMain is Main as the device showed it: on load_core the old Main and
// the new one overlap for a few looks, then the new one runs alone.
type devMain struct {
	mu      sync.Mutex
	st      mister.MainState
	overlap int
}

func (m *devMain) Main() mister.MainState {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.st
	if m.overlap > 0 {
		m.overlap--
		st.Count = 2
	}
	return st
}

func (m *devMain) load(cmd string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rbf, ok := strings.CutPrefix(cmd, "load_core "); ok {
		m.st = mister.MainState{PID: m.st.PID + 3, Count: 1, Args: []string{"/media/fat/MiSTer", rbf}}
		m.overlap = 3
	}
}

// The device run: games kept ending as "taken over" right after they
// started. With samd checking Main itself, a session plays game after game,
// is never taken over by its own loads, and loads the menu once at stop.
func TestAttractWithRealisticMain(t *testing.T) {
	m := &devMain{st: mister.MainState{PID: 100, Count: 1, Args: []string{"/media/fat/MiSTer"}}}
	rec := &syncRec{onSend: m.load}
	r := newRigWith(t, strings.Replace(baseIni, `gametimer="120"`, `gametimer="1"`, 1), nil, func(o *Options) {
		o.Cmd, o.Main, o.LaunchVerify, o.MenuWait = rec, m.Main, 3*time.Second, 3*time.Second
	})
	r.cmd = rec
	defer r.shutdown(t)
	r.call(t, "start", "")
	loads := func() (n int) {
		for _, c := range rec.all() {
			if strings.HasPrefix(c, "load_core /tmp") {
				n++
			}
		}
		return n
	}
	for deadline := time.Now().Add(20 * time.Second); loads() < 4; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d games in 20 s", loads())
		}
	}
	if !r.status(t).Active {
		t.Fatal("SAM stopped on its own")
	}
	r.call(t, "stop", "")
	menu := 0
	for _, c := range rec.all() {
		if strings.Contains(c, "menu.rbf") {
			menu++
		}
	}
	if menu != 1 || !m.Main().Menu() {
		t.Fatalf("menu loads %d, Main %+v", menu, m.Main())
	}
}

func TestPrevGoesBackToTheGameBefore(t *testing.T) {
	r := newRig(t, baseIni)
	defer r.shutdown(t)
	if rep := r.call(t, "prev", ""); rep.OK {
		t.Fatal("prev with nothing running succeeded")
	}
	r.call(t, "start", "nes")
	r.waitFor(t, "a game", func() bool { return r.status(t).Core == "nes" })
	if rep := r.call(t, "prev", ""); rep.OK || !strings.Contains(rep.Error, "no previous") {
		t.Fatalf("prev on the first game: %+v", rep)
	}
	first := r.status(t)
	r.call(t, "next", "snes")
	r.waitFor(t, "snes", func() bool { return r.status(t).Core == "snes" })
	if st := r.status(t); st.PrevGame != first.Game || st.PrevCore != "nes" {
		t.Fatalf("status prev %q %q, want %q nes", st.PrevGame, st.PrevCore, first.Game)
	}
	if rep := r.call(t, "back", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "the first game again", func() bool { return r.status(t).Path == first.Path })
	if st := r.status(t); st.PrevGame != "" {
		t.Fatalf("still a previous game: %q", st.PrevGame)
	}
	r.call(t, "stop", "")
}

// M82 as the bash SAM ran it (ai_docs/m82.md): Start is just another
// button on a game (it hands the game over, it does not end SAM), other
// presses on the menu ROM do nothing, and Next (Game Select) on a game goes straight
// to the next game, past the menu ROM, without ignoring the game.
func TestM82StartAndGameSelect(t *testing.T) {
	r := newRig(t, baseIni+"mode=\"m82\"\nignore_when_skip=\"Yes\"\nm82_game_timer=\"300\"\n")
	defer r.shutdown(t)
	put(t, r.root, "/media/fat/games/NES/M82 Game Selectable Working Product Display (USA).nes", "x")
	put(t, r.root, Gamelists+"/m82_list.txt", "Zelda\nMario\n")
	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "the M82 menu", func() bool { return strings.Contains(r.status(t).Path, "M82 Game") })
	time.Sleep(50 * time.Millisecond)
	put(t, r.root, TmpDir+"/SAM_Joy_Activity", "Button pushed")
	time.Sleep(100 * time.Millisecond)
	if st := r.status(t); !st.Active || !strings.Contains(st.Path, "M82 Game") || st.Remaining > 21 {
		t.Fatalf("a button on the M82 menu changed something: %+v", st)
	}
	r.call(t, "next", "")
	r.waitFor(t, "Zelda", func() bool { return strings.Contains(r.status(t).Path, "Zelda") })
	time.Sleep(50 * time.Millisecond)
	put(t, r.root, TmpDir+"/SAM_Joy_Activity", "Start")
	r.waitFor(t, "hand-over", func() bool { return r.status(t).Remaining > 250 })
	if st := r.status(t); !st.Active || !strings.Contains(st.Path, "Zelda") {
		t.Fatal("Start ended the kiosk")
	}
	for _, c := range r.cmd.all() {
		if strings.Contains(c, "menu.rbf") {
			t.Fatal("Start went to the menu")
		}
	}
	put(t, r.root, TmpDir+"/SAM_Joy_Activity", "Next")
	r.waitFor(t, "Mario, past the menu ROM", func() bool { return strings.Contains(r.status(t).Path, "Mario") })
	// From the last game it wraps to the first, still past the menu; Zelda
	// comes back, so Game Select did not ignore it (ignore_when_skip=Yes).
	put(t, r.root, TmpDir+"/SAM_Joy_Activity", "Next")
	r.waitFor(t, "Zelda again", func() bool { return strings.Contains(r.status(t).Path, "Zelda") })
	r.call(t, "stop", "")
	r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
}

type logRec struct {
	mu    sync.Mutex
	lines []string
}

func (l *logRec) log(t *testing.T) func(string, ...any) {
	return func(f string, a ...any) {
		l.mu.Lock()
		l.lines = append(l.lines, fmt.Sprintf(f, a...))
		l.mu.Unlock()
		t.Logf(f, a...)
	}
}

func (l *logRec) has(s string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, x := range l.lines {
		if strings.Contains(x, s) {
			return x
		}
	}
	return ""
}

// The countdown's prepare picks the first game; the start launches it
// without building again.
func TestStartUsesThePreparedGame(t *testing.T) {
	lr := &logRec{}
	r := newRigWith(t, baseIni, nil, func(o *Options) { o.Log = lr.log(t) })
	defer r.shutdown(t)
	r.d.prepare()
	line := lr.has("next start prepared")
	if line == "" {
		t.Fatal("nothing prepared")
	}
	r.d.prepare() // same settings: kept, not built again
	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" })
	if lr.has("starting with the game picked during the countdown") == "" {
		t.Fatal("the prepared session was not used")
	}
	st := r.status(t)
	if !strings.Contains(line, st.Core+" "+filepath.Base(st.Path)) {
		t.Fatalf("prepared %q, played %s %s", line, st.Core, st.Path)
	}
}

// Settings changed after the prepare: the start builds with the new ones.
func TestPreparedGameDroppedWhenTheIniChanges(t *testing.T) {
	lr := &logRec{}
	r := newRigWith(t, baseIni, nil, func(o *Options) { o.Log = lr.log(t) })
	defer r.shutdown(t)
	r.d.prepare()
	put(t, r.root, IniPath, strings.Replace(baseIni, `corelist="nes,snes"`, `corelist="snes"`, 1))
	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "a game", func() bool { return r.status(t).Core != "" })
	if c := r.status(t).Core; c != "snes" {
		t.Fatalf("played %s with corelist snes", c)
	}
	if lr.has("starting with the game picked") != "" {
		t.Fatal("used a session built with the old settings")
	}
}

// Start on the M82 menu ROM quits the kiosk to MiSTer's menu (decided
// 2026-12-12): the one way out from a pad.
func TestM82StartOnMenuQuits(t *testing.T) {
	r := newRig(t, baseIni+"mode=\"m82\"\n")
	defer r.shutdown(t)
	put(t, r.root, "/media/fat/games/NES/M82 Game Selectable Working Product Display (USA).nes", "x")
	put(t, r.root, Gamelists+"/m82_list.txt", "Zelda\n")
	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "the M82 menu", func() bool { return strings.Contains(r.status(t).Path, "M82 Game") })
	time.Sleep(50 * time.Millisecond)
	put(t, r.root, TmpDir+"/SAM_Joy_Activity", "Start")
	r.waitFor(t, "the kiosk to end", func() bool { return !r.status(t).Active })
	if !strings.Contains(strings.Join(r.cmd.all(), "|"), "load_core /media/fat/menu.rbf") {
		t.Fatalf("no menu: %v", r.cmd.all())
	}
	state, _ := os.ReadFile(r.root + "/tmp/SAM_state")
	if strings.Contains(string(state), "game_kept=yes") {
		t.Fatal("kept the M82 menu ROM running")
	}
}

// Best of: the blacklists filter the lists (Zelda here) unless the user
// asked for the games without an attract mode (bestof_noattract).
func TestBestOfBlacklist(t *testing.T) {
	for _, noAttract := range []bool{false, true} {
		t.Run(fmt.Sprint("noattract=", noAttract), func(t *testing.T) {
			r := newRig(t, `corelist="nes"
gametimer="120"
mute="Yes"
disablebootrom="Yes"
skipmessage="No"
mode="bestof"
`+fmt.Sprintf("bestof_noattract=%q\n", map[bool]string{false: "No", true: "Yes"}[noAttract]))
			defer r.shutdown(t)
			put(t, r.root, Bestof+"/nes_bestof.txt", "Zelda\nMario\n")
			// The chosen copy is blacklisted: the title drops out, never
			// the Europe copy instead.
			put(t, r.root, "/media/fat/games/NES/Zelda (USA).nes", "x")
			put(t, r.root, "/media/fat/games/NES/Zelda (Europe).nes", "x")
			put(t, r.root, Gamelists+"/nes_blacklist_custom.txt", "Zelda\nZelda (USA)\n")
			if rep := r.call(t, "start", ""); !rep.OK {
				t.Fatal(rep.Error)
			}
			zelda := false
			for i := 0; i < 8; i++ {
				r.waitFor(t, "a game", func() bool { return r.status(t).Path != "" })
				zelda = zelda || strings.Contains(r.status(t).Path, "/Zelda")
				r.call(t, "next", "")
				time.Sleep(30 * time.Millisecond)
			}
			r.call(t, "stop", "")
			r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
			if zelda != noAttract {
				t.Fatalf("blacklisted Zelda played: %v, want %v", zelda, noAttract)
			}
		})
	}
}

// Custom per-core RBF settings in MiSTer_SAM.ini (<core>pathrbf / <core>rbf)
// flow into /tmp/SAM_Game.mgl.
func TestCustomRBFFromIni(t *testing.T) {
	r := newRig(t, `corelist="nes"
gametimer="120"
mute="No"
disablebootrom="No"
skipmessage="No"
nespathrbf="_Unstable"
nesrbf="NES_Custom"
`)
	defer r.shutdown(t)
	if rep := r.call(t, "start", ""); !rep.OK {
		t.Fatal(rep.Error)
	}
	r.waitFor(t, "nes game", func() bool { return r.status(t).Core == "nes" })
	b, err := os.ReadFile(r.root + "/tmp/SAM_Game.mgl")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "<rbf>_Unstable/NES_Custom</rbf>") {
		t.Fatalf("SAM_Game.mgl missing custom rbf:\n%s", string(b))
	}
	r.call(t, "stop", "")
	r.waitFor(t, "stop", func() bool { return !r.status(t).Active })
}
