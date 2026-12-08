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

// command writes one line to the helper's pipe without blocking when no
// helper is reading.
func (t *TTY) command(line string) error {
	// The helper reopens its pipe for every line, so there is a moment
	// between lines with no reader; retry for half a second.
	var f *os.File
	var err error
	for i := 0; i < 25; i++ {
		f, err = os.OpenFile(t.Pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if !errors.Is(err, syscall.ENXIO) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(line + "\n")
	return err
}

// Exit stops the helper and lets the display sleep.
func (t *TTY) Exit() {
	t.command("stop")
	time.Sleep(200 * time.Millisecond)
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
