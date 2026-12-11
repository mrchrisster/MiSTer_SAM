package extras

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestQuoteSurvivesBash(t *testing.T) {
	dir := t.TempDir()
	tty := &TTY{Info: filepath.Join(dir, "info"), Pipe: filepath.Join(dir, "nopipe"), Pause: 10,
		Now: func() time.Time { return time.Unix(1700000000, 0) }}
	name := `Tom's "Game" $HOME ` + "`id`" + ` \ (USA)`
	tty.Show("Super NES", name, "SNES", 120*time.Second, "")
	out, err := exec.Command("bash", "-c", `source "$1"; printf '%s|%s|%s|%s|%s' "${tty_currentinfo[name]}" "${tty_currentinfo[core]}" "${tty_currentinfo[counter]}" "${tty_currentinfo[date]}" "${tty_currentinfo[name_scroll]}"`, "x", tty.Info).Output()
	if err != nil {
		t.Fatal(err)
	}
	want := name + "|SNES|120|1700000000|" + string([]rune(name)[:21])
	if string(out) != want {
		t.Fatalf("got  %q\nwant %q", out, want)
	}
}

func TestShowCleanupAndBGMTitle(t *testing.T) {
	dir := t.TempDir()
	tty := &TTY{Info: filepath.Join(dir, "info"), Pipe: filepath.Join(dir, "nopipe"), Cleanup: true}
	tty.Show("NES", "Zelda (USA)", "NES", time.Minute, "Radio Song")
	b, _ := os.ReadFile(tty.Info)
	if !strings.Contains(string(b), "[name]='Zelda - BGM: Radio Song'") {
		t.Fatal(string(b))
	}
}

// A stand-in helper: makes the pipe and logs what it reads, like
// MiSTer_SAM_tty2oled's pipe reader.
const fakeHelper = `#!/bin/bash
pipe="$1"; log="$2"
rm -f "$pipe"; mkfifo "$pipe"
while true; do
  if read line < "$pipe"; then
    echo "$line" >> "$log"
    [ "$line" = stop ] && exit 0
  fi
done
`

func TestTTYHelperLifecycle(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "MiSTer_SAM_tty2oled")
	os.WriteFile(script, []byte(fakeHelper), 0o755)
	pipe, log := filepath.Join(dir, "pipe"), filepath.Join(dir, "log")
	// The helper takes its paths from arguments here; wrap it.
	wrapper := filepath.Join(dir, "run")
	os.WriteFile(wrapper, []byte("#!/bin/bash\nexec -a MiSTer_SAM_tty2oled_test "+script+" "+pipe+" "+log+"\n"), 0o755)
	tty := &TTY{Script: wrapper, Info: filepath.Join(dir, "info"), Pipe: pipe, SleepFile: filepath.Join(dir, "sleep")}
	if err := tty.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tty.SleepFile); err != nil {
		t.Fatal("sleep file not made")
	}
	waitFor(t, func() bool { st, err := os.Stat(pipe); return err == nil && st.Mode()&os.ModeNamedPipe != 0 })
	var err error
	for i := 0; i < 50; i++ {
		if err = tty.Show("NES", "Zelda", "NES", time.Minute, ""); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { b, _ := os.ReadFile(log); return strings.Contains(string(b), "display_info") })
	pid := tty.cmd.Process.Pid
	tty.Exit()
	waitFor(t, func() bool { return syscall.Kill(pid, 0) != nil })
	if _, err := os.Stat(tty.SleepFile); !os.IsNotExist(err) {
		t.Fatal("sleep file left")
	}
}

func TestShowWithoutHelperDoesNotBlock(t *testing.T) {
	dir := t.TempDir()
	pipe := filepath.Join(dir, "pipe")
	syscall.Mkfifo(pipe, 0o644)
	tty := &TTY{Info: filepath.Join(dir, "info"), Pipe: pipe}
	done := make(chan error, 1)
	go func() { done <- tty.Show("NES", "Zelda", "NES", time.Minute, "") }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("no error with no reader")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocked on a pipe with no reader")
	}
}

func TestProcsFind(t *testing.T) {
	cmd := exec.Command("sleep", "30")
	cmd.Start()
	defer cmd.Process.Kill()
	// the child shows as sleep only once it has exec'd: give it a moment
	found := false
	for i := 0; i < 100 && !found; i++ {
		for _, pid := range (Procs{}).Find("sleep") {
			if pid == cmd.Process.Pid {
				found = true
			}
		}
		if !found {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if !found {
		t.Fatal("sleep not found")
	}
	if (Procs{}).Running("no-such-program-xyz") {
		t.Fatal("found a ghost")
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 300; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out")
}

type bgmServer struct {
	mu    sync.Mutex
	cmds  []string
	reply string // the answer to "status"
}

// serveBGM stands in for wizzo's bgm.sh socket.
func serveBGM(t *testing.T, sock, status string) *bgmServer {
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	s := &bgmServer{reply: status}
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
			if string(b[:n]) == "status" {
				c.Write([]byte(s.reply))
			}
			s.mu.Unlock()
			c.Close()
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return s
}

func (s *bgmServer) got() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.cmds, ",")
}

func put(t *testing.T, p string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func names(l []string) string {
	var out []string
	for _, p := range l {
		out = append(out, filepath.Base(p))
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

func TestMusicTracks(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"a.mp3", "b.OGG", "80s.pls", "_boot.mp3", "notes.txt", "c.vgm.gz",
		"rock/r.mp3", "boot/x.mp3", "chip/deep/d.vgz"} {
		put(t, filepath.Join(dir, f))
	}
	m := &Music{Dir: dir}
	if got := names(m.Tracks()); got != "80s.pls a.mp3 b.OGG c.vgm.gz" {
		t.Errorf("folder: %s", got)
	}
	m.Playlist = "all"
	if got := names(m.Tracks()); got != "a.mp3 b.OGG c.vgm.gz d.vgz r.mp3" {
		t.Errorf("all: %s", got)
	}
	m.Playlist = "80s.pls"
	if got := names(m.Tracks()); got != "80s.pls" {
		t.Errorf("one station: %s", got)
	}
	m.Playlist = "gone.pls"
	if got := names(m.Tracks()); got != "" {
		t.Errorf("a missing station: %s", got)
	}
	m.Playlist = "chip"
	if got := names(m.Tracks()); got != "d.vgz" {
		t.Errorf("chip: %s", got)
	}
	// A folder with only playlists in subfolders plays them all.
	dir2 := t.TempDir()
	put(t, filepath.Join(dir2, "rock/r.mp3"))
	if got := names((&Music{Dir: dir2}).Tracks()); got != "r.mp3" {
		t.Errorf("subfolders only: %s", got)
	}
	if err := (&Music{Dir: t.TempDir()}).Start(); err == nil {
		t.Error("started with no music")
	}
}

func TestMusicCommands(t *testing.T) {
	dir := t.TempDir()
	pls := filepath.Join(dir, "80s.pls")
	os.WriteFile(pls, []byte("[playlist]\nFile1=http://radio.example/stream\nTitle1=80s\n"), 0o644)
	// A backup station: every File, in order, each once.
	two := filepath.Join(dir, "two.pls")
	os.WriteFile(two, []byte("[playlist]\nNumberOfEntries=2\nFile1=http://a.example/128.mp3\nFile2=http://b.example/s\nFile3=http://a.example/128.mp3\n"), 0o644)
	for track, want := range map[string]string{
		pls:           "mpg123 --no-control --timeout 10 http://radio.example/stream",
		two:           "mpg123 --no-control --timeout 10 http://a.example/128.mp3 http://b.example/s",
		"/m/a.MP3":    "mpg123 --no-control /m/a.MP3",
		"/m/b.ogg":    "ogg123 /m/b.ogg",
		"/m/c.wav":    "aplay /m/c.wav",
		"/m/d.mid":    "aplaymidi --port=128:0 /m/d.mid",
		"/m/e.vgm.gz": "vgmplay /m/e.vgm.gz",
	} {
		if got := strings.Join(command(track), " "); got != want {
			t.Errorf("%s: %q", track, got)
		}
	}
}

// fakePlayer logs each track it is started with, prints a radio title,
// and plays for a minute (or until killed).
func fakePlayer(log string) func(string) []string {
	return func(track string) []string {
		return []string{"sh", "-c", `echo "$1" >> "$2"; echo "ICY-META: StreamTitle='Song $(basename "$1")';"; exec sleep 60`, "sh", track, log}
	}
}

func lines(p string) int {
	b, _ := os.ReadFile(p)
	return strings.Count(string(b), "\n")
}

func TestMusicPlaysPausesStops(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "music/a.mp3"))
	put(t, filepath.Join(dir, "music/b.mp3"))
	log, pid := filepath.Join(dir, "log"), filepath.Join(dir, "bgm.pid")
	m := &Music{Dir: filepath.Join(dir, "music"), PidFile: pid, Command: fakePlayer(log)}
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return strings.HasPrefix(m.Playing(), "Song ") })
	if _, err := os.Stat(pid); err != nil {
		t.Fatal("no pid file")
	}
	m.Pause()
	waitFor(t, func() bool { return m.Playing() == "" })
	time.Sleep(100 * time.Millisecond)
	if n := lines(log); n != 1 {
		t.Fatalf("%d tracks before resuming", n)
	}
	m.Resume()
	waitFor(t, func() bool { return lines(log) == 2 && m.Playing() != "" })
	m.Stop()
	if m.Playing() != "" {
		t.Fatal("still playing after Stop")
	}
	if _, err := os.Stat(pid); !os.IsNotExist(err) {
		t.Fatal("pid file left")
	}
	// Starting again works.
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return lines(log) == 3 })
	m.Stop()
}

func TestMusicGivesUpOnBrokenTracks(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "a.mp3"))
	var mu sync.Mutex
	var logged []string
	m := &Music{Dir: dir, Command: func(string) []string { return []string{"false"} },
		Log: func(f string, a ...any) { mu.Lock(); logged = append(logged, fmt.Sprintf(f, a...)); mu.Unlock() }}
	m.Start()
	waitFor(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(logged) > 0 && strings.Contains(logged[len(logged)-1], "music off")
	})
	m.Stop()
}

// wizzo's bgm.sh is paused while SAM plays only if it was playing, and
// given "play" back at the end; nothing else is ever sent to it.
func TestMusicLeavesWizzoAlone(t *testing.T) {
	for _, status := range []string{"yes\trandom\tnone\tsong.mp3", "no\trandom\tnone\t"} {
		dir := t.TempDir()
		put(t, filepath.Join(dir, "a.mp3"))
		sock := filepath.Join(dir, "bgm.sock")
		s := serveBGM(t, sock, status)
		m := &Music{Dir: dir, Wizzo: sock, Command: fakePlayer(filepath.Join(dir, "log"))}
		m.Start()
		waitFor(t, func() bool { return m.Playing() != "" })
		m.Stop()
		want := "status"
		if strings.HasPrefix(status, "yes") {
			want = "status,stop,play"
		}
		waitFor(t, func() bool { return s.got() == want })
		time.Sleep(50 * time.Millisecond)
		if got := s.got(); got != want {
			t.Errorf("%q: sent %q", status, got)
		}
	}
	// No bgm.sh at all: SAM's music plays anyway.
	dir := t.TempDir()
	put(t, filepath.Join(dir, "a.mp3"))
	m := &Music{Dir: dir, Wizzo: filepath.Join(dir, "none.sock"), Command: fakePlayer(filepath.Join(dir, "log"))}
	m.Start()
	waitFor(t, func() bool { return m.Playing() != "" })
	m.Stop()
}

// A radio's metadata, as MiSTer's mpg123 1.25 prints it.
func TestMusicStreamMetadata(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "80s.pls"))
	out := filepath.Join(dir, "out")
	step := filepath.Join(dir, "step")
	os.WriteFile(out, []byte("Directory: http://listen.181fm.com/\nICY-NAME: 181.FM Awesome 80s\nICY-URL: http://181.fm\n\nMPEG 1.0 L III cbr128 44100 j-s\n"), 0o644)
	m := &Music{Dir: dir, Command: func(string) []string {
		// The header, then a title once "step" exists.
		return []string{"sh", "-c", `cat "$1"; while [ ! -e "$2" ]; do sleep 0.02; done; ` +
			`echo "ICY-META: StreamTitle='Guns N' Roses - Paradise City ';StreamUrl='';StreamArtwork='';"; exec sleep 60`, "sh", out, step}
	}}
	m.Start()
	defer m.Stop()
	waitFor(t, func() bool { return m.Playing() == "181.FM Awesome 80s" })
	os.WriteFile(step, nil, 0o644)
	waitFor(t, func() bool { return m.Playing() == "Guns N' Roses - Paradise City" })
}

// bgm.sh's loop playback keeps one track; an X##_ track plays ## times.
func TestMusicLoopAndRepeats(t *testing.T) {
	if n := repeats("/m/X03_theme.mp3"); n != 3 {
		t.Fatalf("X03_: %d", n)
	}
	if n := repeats("/m/theme.mp3"); n != 1 {
		t.Fatalf("plain: %d", n)
	}
	for _, loop := range []bool{true, false} {
		dir := t.TempDir()
		// Ten tracks: the last two played are never picked again.
		for i := 0; i < 10; i++ {
			put(t, filepath.Join(dir, fmt.Sprintf("music/%d.mp3", i)))
		}
		log := filepath.Join(dir, "log")
		m := &Music{Dir: filepath.Join(dir, "music"), Loop: loop, Command: func(track string) []string {
			return []string{"sh", "-c", `echo "$1" >> "$2"; sleep 2.2`, "sh", track, log}
		}}
		m.Start()
		for i := 0; i < 1000 && lines(log) < 3; i++ {
			time.Sleep(10 * time.Millisecond)
		}
		m.Stop()
		b, _ := os.ReadFile(log)
		l := strings.Fields(string(b))
		if len(l) < 3 {
			t.Fatalf("loop %v: %v", loop, l)
		}
		same := l[0] == l[1] && l[1] == l[2]
		if same != loop {
			t.Errorf("loop %v: %v", loop, l)
		}
	}
}

// MiSTer's uartmode runs "killall mpg123" as a core with a serial or MIDI
// mode loads: the same track plays again, not a new one, and the music
// carries on.
func TestMusicReplaysAfterOutsideKill(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 10; i++ {
		put(t, filepath.Join(dir, fmt.Sprintf("t%d.mp3", i)))
	}
	pid := filepath.Join(dir, "pid")
	var mu sync.Mutex
	var played []string
	m := &Music{Dir: dir, PidFile: pid, Command: func(track string) []string {
		mu.Lock()
		played = append(played, filepath.Base(track))
		mu.Unlock()
		return []string{"sleep", "30"}
	}, Log: func(string, ...any) {}}
	m.Start()
	defer m.Stop()
	kill := func(sig syscall.Signal) {
		var p int
		waitFor(t, func() bool {
			b, _ := os.ReadFile(pid)
			p, _ = strconv.Atoi(string(b))
			return p > 0
		})
		os.Remove(pid)
		syscall.Kill(p, sig)
	}
	count := func() int { mu.Lock(); defer mu.Unlock(); return len(played) }
	waitFor(t, func() bool { return count() == 1 })
	kill(syscall.SIGKILL)
	waitFor(t, func() bool { return count() == 2 })
	kill(syscall.SIGTERM) // killall's own signal
	waitFor(t, func() bool { return count() == 3 })
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if played[1] != played[0] || played[2] != played[0] {
		t.Fatalf("a new track after an outside kill: %v", played)
	}
	if m.Playing() == "" {
		t.Fatal("music stopped")
	}
}
