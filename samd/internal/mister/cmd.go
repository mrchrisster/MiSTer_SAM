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
	// ReaderWait is how long to wait for a reader: while Main restarts
	// into a core (a big arcade set loads for seconds) there is none.
	// Default 20s; negative means Timeout.
	ReaderWait time.Duration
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
	readerWait := c.ReaderWait
	if readerWait == 0 {
		readerWait = 20 * time.Second
	} else if readerWait < 0 {
		readerWait = timeout
	}
	start := time.Now()
	line := []byte(cmd + "\n")
	for {
		err := c.write(line)
		if err == nil {
			return nil
		}
		limit := timeout
		if errors.Is(err, ErrNoReader) {
			limit = readerWait
		}
		if !errors.Is(err, ErrNoReader) && !errors.Is(err, syscall.EAGAIN) || time.Since(start) > limit {
			return fmt.Errorf("mister cmd %q: %w", cmd, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// sendMu keeps samd's own commands from interleaving.
var sendMu sync.Mutex

// lastIno is the inode of the FIFO the last command went into.
var lastIno uint64

// Replacer is a Commander that can tell whether its last command was lost.
type Replacer interface {
	Replaced() bool
}

// Replaced reports whether the FIFO the last command went into has been
// replaced. Each Main makes a new /dev/MiSTer_cmd (unlink, mkfifo) when its
// main loop starts, so a command written to the old one while Main was
// restarting into another core is gone with it.
func (c Cmd) Replaced() bool {
	sendMu.Lock()
	ino := lastIno
	sendMu.Unlock()
	var st syscall.Stat_t
	if ino == 0 || syscall.Stat(c.path(), &st) != nil {
		return false
	}
	return uint64(st.Ino) != ino
}

// drainWait is how long a command waits for Main to read what is already
// in the FIFO before writing its own. Main reads its pipe only from its main
// loop, so while a big game loads (a CPS2 set into RAM) a command sent then
// waits; the next one must not join it.
var drainWait = 20 * time.Second

// Main reads the FIFO with one read() of up to 1023 bytes and treats the
// whole read as one command. Two commands that arrive together become one
// garbled command and the second is lost: "volume mute" written just
// before "load_core" made a healthy Main skip the launch on the device.
// So each write waits until the FIFO is empty. A hung Main only costs the
// wait; the launch check reports it.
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
	if st, err := f.Stat(); err == nil {
		if sys, ok := st.Sys().(*syscall.Stat_t); ok {
			lastIno = uint64(sys.Ino)
		}
	}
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
	Lost   func() bool      // tests: Replaced
}

func (r *Recorder) Replaced() bool { return r.Lost != nil && r.Lost() }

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
