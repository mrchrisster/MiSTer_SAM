// Package extras drives SAM's add-ons around a session: the background
// music player (bgm.sh) and the tty2oled display helper. Each is optional
// and best effort: an add-on that is missing or broken never stops SAM.
package extras

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// Procs finds and signals processes by command line (/proc).
type Procs struct {
	Proc string // default /proc
}

func (p Procs) dir() string {
	if p.Proc == "" {
		return "/proc"
	}
	return p.Proc
}

// Find returns the pids whose command line has an argument ending in
// name (so "bgm.sh" matches "python /media/fat/Scripts/bgm.sh").
func (p Procs) Find(name string) []int {
	entries, _ := os.ReadDir(p.dir())
	var out []int
	self := os.Getpid()
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == self {
			continue
		}
		b, err := os.ReadFile(filepath.Join(p.dir(), e.Name(), "cmdline"))
		if err != nil {
			continue
		}
		for _, arg := range bytes.Split(b, []byte{0}) {
			if len(arg) > 0 && (string(arg) == name || filepath.Base(string(arg)) == name) {
				out = append(out, pid)
				break
			}
		}
	}
	return out
}

// Running reports whether any process matches name.
func (p Procs) Running(name string) bool { return len(p.Find(name)) > 0 }

// Kill sends SIGTERM to every match, then SIGKILL to any still there after
// wait.
func (p Procs) Kill(name string, wait time.Duration) {
	pids := p.Find(name)
	for _, pid := range pids {
		syscall.Kill(pid, syscall.SIGTERM)
	}
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) && p.Running(name) {
		time.Sleep(50 * time.Millisecond)
	}
	for _, pid := range p.Find(name) {
		syscall.Kill(pid, syscall.SIGKILL)
	}
}
