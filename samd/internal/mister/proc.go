package mister

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Main finds MiSTer Main's process: its pid and arguments (the core's rbf
// and the MRA or MGL it was started with). Main re-executes itself through
// a double fork for every core load, so a new pid is the earliest sign that
// a load happened; /tmp/CORENAME is written only at the end of user_io_init,
// after BIOS and ROM uploads, and can lag by seconds. Pid 0 means not found.
type Proc struct {
	Root string // prefix for tests; "" is the real /proc
}

func (p Proc) Main() (int, []string) {
	dir := p.Root + "/proc"
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, nil
	}
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		comm, err := os.ReadFile(filepath.Join(dir, e.Name(), "comm"))
		if err != nil || strings.TrimSpace(string(comm)) != "MiSTer" {
			continue
		}
		raw, _ := os.ReadFile(filepath.Join(dir, e.Name(), "cmdline"))
		var args []string
		for _, a := range bytes.Split(bytes.TrimRight(raw, "\x00"), []byte{0}) {
			args = append(args, string(a))
		}
		return pid, args
	}
	return 0, nil
}

// MainPID is Main's pid, 0 if not found.
func (p Proc) MainPID() int { pid, _ := p.Main(); return pid }

// IsMenu reports whether Main's arguments are the menu core's (or none:
// Main started at boot on the menu).
func IsMenu(args []string) bool {
	if len(args) < 2 || args[1] == "" {
		return true
	}
	return strings.EqualFold(filepath.Base(args[1]), "menu.rbf")
}
