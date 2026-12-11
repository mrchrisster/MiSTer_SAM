package extras

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"regexp"
	"syscall"
	"time"
)

// BGM controls wizzo's background music player through /tmp/bgm.sock, one
// command per connection, as main does with socat.
type BGM struct {
	Script  string // /media/fat/Scripts/bgm.sh
	Socket  string // /tmp/bgm.sock
	LogFile string // /tmp/bgm.log
	StopAll bool   // bgmstop: also stop the player itself at the end
	Procs   Procs
	Wait    time.Duration // between commands; main sleeps 1 s
	Log     func(format string, a ...any)
}

func (b BGM) send(cmd string) error {
	c, err := net.DialTimeout("unix", b.Socket, time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err = c.Write([]byte(cmd)); err != nil {
		return err
	}
	// Read until the player closes: closing first would make its reply
	// (to status or pid) fail and stop its listener thread.
	if uc, ok := c.(*net.UnixConn); ok {
		uc.CloseWrite()
	}
	io.Copy(io.Discard, c)
	return nil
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
	err := errors.Join(b.send("set playincore no"), b.send("stop"))
	if !b.StopAll {
		return err
	}
	b.send("set playback disabled")
	b.Procs.Kill("bgm.sh", time.Second)
	b.Procs.Kill("mpg123", time.Second)
	os.Remove(b.Socket)
	return nil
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
