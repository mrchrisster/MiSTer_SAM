package extras

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mounts"
)

// BGM controls wizzo's background music player through /tmp/bgm.sock, one
// command per connection, as main does with socat.
type BGM struct {
	Script  string // /media/fat/Scripts/bgm.sh
	Socket  string // /tmp/bgm.sock
	LogFile string // /tmp/bgm.log
	StopAll bool   // bgmstop: also stop the player itself at the end
	// Ini is the player's settings (/media/fat/music/bgm.ini) and IniCopy
	// the RAM copy SAM binds over it while it runs (see keepInCores).
	Ini     string
	IniCopy string
	Mount   mounts.Mounter
	Procs   Procs
	Wait    time.Duration // between commands; main sleeps 1 s
	Log     func(format string, a ...any)
}

func (b BGM) send(cmd string) error {
	_, err := b.query(cmd)
	return err
}

// query sends one command and returns the player's reply.
func (b BGM) query(cmd string) (string, error) {
	c, err := net.DialTimeout("unix", b.Socket, time.Second)
	if err != nil {
		return "", err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err = c.Write([]byte(cmd)); err != nil {
		return "", err
	}
	// Read until the player closes: closing first would make its reply
	// (to status or pid) fail and stop its listener thread.
	if uc, ok := c.(*net.UnixConn); ok {
		uc.CloseWrite()
	}
	reply, _ := io.ReadAll(io.LimitReader(c, 4096))
	return string(reply), nil
}

// Start runs the player if needed and has it play in cores, at random. It
// never probes the socket with an empty message, which bgm.sh logs as an
// unknown command.
func (b BGM) Start() error {
	first := "set playincore yes"
	if err := b.send(first); err != nil {
		if _, err := os.Stat(b.Script); err != nil {
			return errors.New("BGM is on but bgm.sh is not installed")
		}
		os.Remove(b.Socket) // stale: its player is gone
		cmd := exec.Command(b.Script)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := cmd.Start(); err != nil {
			return err
		}
		go cmd.Wait()
		// bgm.sh binds its socket before it listens; retry for 10 s.
		for i := 0; ; i++ {
			err := b.send(first)
			if err == nil {
				break
			}
			if i == 100 {
				return fmt.Errorf("bgm.sh did not start: %w", err)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	var errs []error
	if err := b.keepInCores(); err != nil {
		errs = append(errs, err)
	}
	for _, c := range []string{"set playback random", "play"} {
		time.Sleep(b.Wait)
		errs = append(errs, b.send(c))
	}
	return errors.Join(errs...)
}

// Pause stops the music for a video, which has its own sound.
func (b BGM) Pause() error { return b.send("stop") }

// Resume plays again after a video.
func (b BGM) Resume() error { return b.send("play") }

// Stop takes the music out of cores; with StopAll it also stops the
// player and removes its socket, as main's bgmstop=yes does.
func (b BGM) Stop() error {
	err := errors.Join(b.Release(), b.send("set playincore no"), b.send("stop"))
	if !b.StopAll {
		return err
	}
	b.send("set playback disabled")
	b.Procs.Kill("bgm.sh", time.Second)
	b.Procs.Kill("mpg123", time.Second)
	os.Remove(b.Socket)
	return nil
}

// keepInCores binds a RAM copy of bgm.ini that says playincore = yes over
// the player's own while SAM runs. wizzo's current bgm.sh reads its ini
// again on every core change and takes playincore from it, which undid
// "set playincore yes" at SAM's first game and stopped the music (the copy
// bundled with SAM did not). The SD card is never written; Release, or a
// reboot, puts the user's file back.
func (b BGM) keepInCores() error {
	if b.Mount == nil || b.Ini == "" || b.IniCopy == "" {
		return nil
	}
	if b.Mount.Owned(b.Ini, b.IniCopy) {
		return nil
	}
	if b.Mount.Mounted(b.Ini) {
		return errors.New("bgm.ini is bound by something other than SAM; music may stop in games")
	}
	data, err := os.ReadFile(b.Ini)
	if errors.Is(err, os.ErrNotExist) {
		return nil // the player runs on its defaults; nothing to bind over
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(b.IniCopy), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(b.IniCopy, []byte(playInCore(string(data))), 0o644); err != nil {
		return err
	}
	if err := b.Mount.Bind(b.IniCopy, b.Ini); err != nil {
		return fmt.Errorf("bind bgm.ini: %w", err)
	}
	return nil
}

// Release takes SAM's bgm.ini copy away, if it is there.
func (b BGM) Release() error {
	if b.Mount == nil || b.Ini == "" || !b.Mount.Owned(b.Ini, b.IniCopy) {
		return nil
	}
	return b.Mount.Unmount(b.Ini)
}

// playInCore is the ini with playincore = yes in its [bgm] section.
func playInCore(ini string) string {
	lines := strings.Split(strings.TrimRight(ini, "\n"), "\n")
	section, header := "", -1
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			section = strings.ToLower(strings.TrimSpace(t[1 : len(t)-1]))
			if section == "bgm" && header < 0 {
				header = i
			}
			continue
		}
		if section != "bgm" {
			continue
		}
		k, _, ok := strings.Cut(t, "=")
		if !ok {
			k, _, ok = strings.Cut(t, ":")
		}
		if ok && strings.EqualFold(strings.TrimSpace(k), "playincore") {
			lines[i] = "playincore = yes"
			return strings.Join(lines, "\n") + "\n"
		}
	}
	if header < 0 {
		if len(lines) == 1 && lines[0] == "" {
			lines = nil
		}
		lines = append(lines, "[bgm]", "playincore = yes")
		return strings.Join(lines, "\n") + "\n"
	}
	out := append([]string{}, lines[:header+1]...)
	out = append(out, "playincore = yes")
	out = append(out, lines[header+1:]...)
	return strings.Join(out, "\n") + "\n"
}

// Playing is what the player plays, for the controller: the radio's
// track title when bgm.log has one, else the file; "" when it plays
// nothing or does not answer.
func (b BGM) Playing() string {
	reply, err := b.query("status")
	if err != nil {
		return ""
	}
	f := strings.Split(reply, "\t")
	if len(f) < 4 || f[0] != "yes" {
		return ""
	}
	file := strings.TrimSpace(f[3])
	switch strings.ToLower(filepath.Ext(file)) {
	case ".pls", ".m3u", ".m3u8":
		if t := b.Title(); t != "" {
			return t
		}
	}
	return strings.TrimSuffix(file, filepath.Ext(file))
}

var streamTitle = regexp.MustCompile(`StreamTitle='([^']*)'`)

// Title is the internet radio track playing, from bgm.log, if any.
func (b BGM) Title() string {
	data, err := os.ReadFile(b.LogFile)
	if err != nil {
		return ""
	}
	m := streamTitle.FindAllSubmatch(data, -1)
	if len(m) == 0 {
		return ""
	}
	return string(m[len(m)-1][1])
}
