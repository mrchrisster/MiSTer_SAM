package extras

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// TTY runs SAM's tty2oled helper (MiSTer_SAM_tty2oled) for a session and
// tells it what is playing through tty_currentinfo and its command pipe.
type TTY struct {
	Script    string // .MiSTer_SAM/MiSTer_SAM_tty2oled
	Info      string // /tmp/.SAM_tmp/tty_currentinfo
	Pipe      string // /tmp/.SAM_tmp/TTY_cmd_pipe
	SleepFile string // /tmp/tty2oled_sleep
	Pause     int    // ttyupdate_pause
	Cleanup   bool   // ttyname_cleanup: drop a trailing "(...)"
	Procs     Procs
	Now       func() time.Time

	cmd *exec.Cmd
	w   *os.File // the pipe, held open (see command)
}

// Start runs the helper unless one is already running.
func (t *TTY) Start() error {
	os.Remove(t.Info)
	os.WriteFile(t.SleepFile, nil, 0o644)
	if t.Procs.Running("MiSTer_SAM_tty2oled") {
		return nil
	}
	cmd := exec.Command("/bin/bash", t.Script)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	t.cmd = cmd
	go cmd.Wait()
	// The helper makes its pipe as it starts; wait for it (2 s at most) so
	// the first game shows.
	for i := 0; i < 40; i++ {
		if st, err := os.Stat(t.Pipe); err == nil && st.Mode()&os.ModeNamedPipe != 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil
}

var trailingParen = regexp.MustCompile(` *\([^)]*\) *$`)

// Show writes what is playing and asks the helper to display it.
func (t *TTY) Show(corePretty, name, core string, timer time.Duration, bgmTitle string) error {
	if t.Cleanup {
		name = trailingParen.ReplaceAllString(name, "")
	}
	if bgmTitle != "" {
		name += " - BGM: " + bgmTitle
	}
	scroll := name
	if r := []rune(scroll); len(r) > 21 {
		scroll = string(r[:21])
	}
	now := time.Now
	if t.Now != nil {
		now = t.Now
	}
	info := fmt.Sprintf("declare -gA tty_currentinfo=([core_pretty]=%s [name]=%s [core]=%s [date]=%d [counter]=%d [name_scroll]=%s [name_scroll_position]=0 [name_scroll_direction]=1 [update_pause]=%d )\n",
		Quote(corePretty), Quote(name), Quote(core), now().Unix(), int(timer.Seconds()), Quote(scroll), t.Pause)
	tmp := t.Info + ".tmp"
	if err := os.WriteFile(tmp, []byte(info), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, t.Info); err != nil {
		return err
	}
	return t.command("display_info")
}

// command writes one line to the helper's pipe. The helper reopens the
// pipe for every line it reads and is away for seconds while it talks to
// the display, so a write that needs a reader at that moment failed with
// ENXIO on the device. samd holds the pipe open read-write instead: the
// open never needs a reader, the line waits in the pipe until the helper
// reads it, and O_NONBLOCK keeps a full pipe (no helper) from blocking.
func (t *TTY) command(line string) error {
	if !t.Procs.Running("MiSTer_SAM_tty2oled") {
		t.closePipe()
		return errors.New("the tty2oled helper is not running")
	}
	st, err := os.Stat(t.Pipe)
	if err != nil {
		t.closePipe()
		return err
	}
	if t.w != nil {
		if cur, err := t.w.Stat(); err != nil || !os.SameFile(cur, st) {
			t.closePipe() // the helper made a new pipe
		}
	}
	if t.w == nil {
		f, err := os.OpenFile(t.Pipe, os.O_RDWR|syscall.O_NONBLOCK, 0)
		if err != nil {
			return err
		}
		t.w = f
	}
	_, err = t.w.WriteString(line + "\n")
	return err
}

func (t *TTY) closePipe() {
	if t.w != nil {
		t.w.Close()
		t.w = nil
	}
}

// Exit stops the helper and lets the display sleep.
func (t *TTY) Exit() {
	t.command("stop")
	// Keep the pipe open until the helper has read "stop".
	time.Sleep(500 * time.Millisecond)
	t.closePipe()
	if t.cmd != nil && t.cmd.Process != nil {
		syscall.Kill(-t.cmd.Process.Pid, syscall.SIGTERM)
		t.cmd = nil
	}
	t.Procs.Kill("MiSTer_SAM_tty2oled", time.Second)
	os.Remove(t.SleepFile)
}

// Quote returns s as one bash word.
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
