package extras

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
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

type bgmServer struct {
	mu   sync.Mutex
	cmds []string
	ln   net.Listener
}

func serveBGM(t *testing.T, sock string) *bgmServer {
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	s := &bgmServer{ln: ln}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			b := make([]byte, 4096)
			n, _ := c.Read(b)
			if n > 0 {
				s.mu.Lock()
				s.cmds = append(s.cmds, string(b[:n]))
				s.mu.Unlock()
			}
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

func TestBGMStartStop(t *testing.T) {
	dir := t.TempDir()
	sock := filepath.Join(dir, "bgm.sock")
	s := serveBGM(t, sock)
	b := BGM{Socket: sock, Script: "/nonexistent"}
	if err := b.Start(); err != nil {
		t.Fatal(err)
	}
	b.Pause()
	b.Resume()
	b.Stop()
	waitFor(t, func() bool { return strings.Count(s.got(), ",") >= 6 })
	if got := s.got(); got != "set playincore yes,set playback random,play,stop,play,set playincore no,stop" {
		t.Fatal(got)
	}
}

func TestBGMNotInstalled(t *testing.T) {
	dir := t.TempDir()
	b := BGM{Socket: filepath.Join(dir, "bgm.sock"), Script: filepath.Join(dir, "bgm.sh")}
	if err := b.Start(); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatal(err)
	}
	if err := b.Stop(); err == nil {
		t.Fatal("stop with no player should report it")
	}
}

func TestBGMStartsThePlayer(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	dir := t.TempDir()
	sock := filepath.Join(dir, "bgm.sock")
	log := filepath.Join(dir, "log")
	script := filepath.Join(dir, "bgm.sh")
	os.WriteFile(script, []byte(`#!/usr/bin/env python3
import socket,os
s=socket.socket(socket.AF_UNIX); s.bind("`+sock+`"); s.listen(5)
while True:
    c,_=s.accept(); d=c.recv(4096).decode()
    # Log before closing: Stop kills bgm.sh once the last reply ends.
    with open("`+log+`","a") as f: f.write(d+"\n")
    c.close()
    if d=="set playback disabled": break
os.remove("`+sock+`")
`), 0o755)
	b := BGM{Socket: sock, Script: script, StopAll: true}
	if err := b.Start(); err != nil {
		t.Fatal(err)
	}
	b.Stop()
	waitFor(t, func() bool { _, err := os.Stat(sock); return os.IsNotExist(err) })
	data, _ := os.ReadFile(log)
	if !strings.HasPrefix(string(data), "set playincore yes\nset playback random\nplay\nset playincore no\nstop\nset playback disabled") {
		t.Fatalf("%q", data)
	}
}

func TestBGMTitle(t *testing.T) {
	dir := t.TempDir()
	b := BGM{LogFile: filepath.Join(dir, "bgm.log")}
	if b.Title() != "" {
		t.Fatal("title with no log")
	}
	os.WriteFile(b.LogFile, []byte("ICY-META: StreamTitle='One';\nx\nICY-META: StreamTitle='Two - Song';\n"), 0o644)
	if b.Title() != "Two - Song" {
		t.Fatal(b.Title())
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

func TestPlayInCore(t *testing.T) {
	for in, want := range map[string]string{
		"[bgm]\nplayback = random\nplayincore = no\ndebug = yes\n": "[bgm]\nplayback = random\nplayincore = yes\ndebug = yes\n",
		"[bgm]\nplayback = random\n":                               "[bgm]\nplayincore = yes\nplayback = random\n",
		"[other]\nplayincore = no\n[bgm]\nPlayInCore: no":          "[other]\nplayincore = no\n[bgm]\nplayincore = yes\n",
		"": "[bgm]\nplayincore = yes\n",
	} {
		if got := playInCore(in); got != want {
			t.Errorf("playInCore(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}
