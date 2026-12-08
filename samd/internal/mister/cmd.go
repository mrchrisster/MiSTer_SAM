// Package mister talks to MiSTer Main: the /dev/MiSTer_cmd command FIFO and
// the small state files Main keeps in /tmp.
package mister

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// DefaultCmdPath is Main's command FIFO.
const DefaultCmdPath = "/dev/MiSTer_cmd"

// ErrNoReader means nothing is reading the command FIFO (Main not running).
var ErrNoReader = errors.New("MiSTer_cmd has no reader")

// Commander sends one command line to Main.
type Commander interface {
	Send(cmd string) error
}

// Cmd writes commands to Main's FIFO. It never blocks for longer than
// Timeout: the FIFO is opened non-blocking, so a missing reader is an error
// instead of a hang (a hung write is how bash scripts used to stall).
type Cmd struct {
	Path    string        // default DefaultCmdPath
	Timeout time.Duration // default 1s
}

func (c Cmd) path() string {
	if c.Path == "" {
		return DefaultCmdPath
	}
	return c.Path
}

// Send writes cmd plus a newline in one write.
func (c Cmd) Send(cmd string) error {
	if strings.ContainsAny(cmd, "\n\r") {
		return fmt.Errorf("mister cmd: command contains a newline")
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = time.Second
	}
	deadline := time.Now().Add(timeout)
	line := []byte(cmd + "\n")
	for {
		err := c.write(line)
		if err == nil {
			return nil
		}
		if !errors.Is(err, ErrNoReader) && !errors.Is(err, syscall.EAGAIN) || time.Now().After(deadline) {
			return fmt.Errorf("mister cmd %q: %w", cmd, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// sendMu keeps samd's own commands from interleaving.
var sendMu sync.Mutex

// drainWait is how long a command waits for Main to read what is already
// in the FIFO, before and after its own write.
var drainWait = time.Second

// Main reads the FIFO with one read() of up to 1023 bytes and treats the
// whole read as one command. Two commands that arrive together become one
// garbled command and the second is lost: "volume mute" written just
// before "load_core" made a healthy Main skip the launch on the device.
// So each write waits for the FIFO to be empty first, and for Main to
// have read it after. A hung Main only costs the wait; the launch check
// reports it.
func (c Cmd) write(line []byte) error {
	sendMu.Lock()
	defer sendMu.Unlock()
	f, err := os.OpenFile(c.path(), os.O_WRONLY|syscall.O_NONBLOCK|os.O_APPEND, 0)
	if err != nil {
		if errors.Is(err, syscall.ENXIO) {
			return ErrNoReader
		}
		return err
	}
	defer f.Close()
	waitDrained(f, drainWait)
	defer waitDrained(f, drainWait)
	n, err := f.Write(line)
	if err != nil {
		return err
	}
	if n != len(line) {
		return syscall.EAGAIN
	}
	return nil
}

// fionread is Linux's FIONREAD: bytes waiting in a pipe, from either end.
const fionread = 0x541B

// pending is how many bytes sit unread in the FIFO; -1 if unknown.
func pending(f *os.File) int {
	var n int32
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), fionread, uintptr(unsafe.Pointer(&n)))
	if e != 0 {
		return -1
	}
	return int(n)
}

func waitDrained(f *os.File, max time.Duration) {
	deadline := time.Now().Add(max)
	for pending(f) > 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
}

// Recorder is a Commander for tests.
type Recorder struct {
	Cmds   []string
	Err    error
	OnSend func(cmd string) // tests: act like Main
}

func (r *Recorder) Send(cmd string) error {
	if r.Err != nil {
		return r.Err
	}
	r.Cmds = append(r.Cmds, cmd)
	if r.OnSend != nil {
		r.OnSend(cmd)
	}
	return nil
}

// CoreName reads /tmp/CORENAME (Main writes the running core's name there).
func CoreName(path string) string {
	if path == "" {
		path = "/tmp/CORENAME"
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
