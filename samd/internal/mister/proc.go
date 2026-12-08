package mister

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Main finds MiSTer Main's process: its pid and arguments (the core's rbf
// and the MRA or MGL it was started with). Main re-executes itself through
// a double fork for every core load, so a new pid is the earliest sign that
// a load happened; /tmp/CORENAME is written only at the end of user_io_init,
// after BIOS and ROM uploads, and can lag by seconds. Pid 0 means not found.
type Proc struct {
	Root string // prefix for tests; "" is the real /proc
}

// MainState is Main as /proc shows it.
type MainState struct {
	PID   int       // 0: Main not found
	Args  []string  // argv: MiSTer, the core's rbf, its MRA/MGL
	Since time.Time // when this Main started (the core load); zero if unknown
	// Count is how many live Main processes there are. More than one means
	// a core load is under way (the old Main and the new one overlap for up
	// to a second on the device); PID is then the newest.
	Count int
}

// Settled reports one live Main: no core load in progress.
func (m MainState) Settled() bool { return m.Count == 1 }

// Menu reports whether Main runs the menu core.
func (m MainState) Menu() bool { return m.PID != 0 && IsMenu(m.Args) }

// Core names the running core for logs: the rbf's name, or MENU.
func (m MainState) Core() string {
	switch {
	case m.PID == 0:
		return "?"
	case m.Menu():
		return "MENU"
	}
	return strings.TrimSuffix(filepath.Base(m.Args[1]), filepath.Ext(m.Args[1]))
}

// State finds the live Main processes (zombies, which keep the name for a
// moment after exiting, are left out) and returns the newest.
func (p Proc) State() MainState {
	dir := p.Root + "/proc"
	entries, err := os.ReadDir(dir)
	if err != nil {
		return MainState{}
	}
	var best MainState
	var bestTicks int64 = -1
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		comm, err := os.ReadFile(filepath.Join(dir, e.Name(), "comm"))
		if err != nil || strings.TrimSpace(string(comm)) != "MiSTer" {
			continue
		}
		state, ticks := p.stat(pid)
		if state == "Z" || state == "X" {
			continue
		}
		raw, _ := os.ReadFile(filepath.Join(dir, e.Name(), "cmdline"))
		if len(raw) == 0 {
			continue // exiting
		}
		var args []string
		for _, a := range bytes.Split(bytes.TrimRight(raw, "\x00"), []byte{0}) {
			args = append(args, string(a))
		}
		best.Count++
		if ticks > bestTicks || ticks == bestTicks && pid > best.PID {
			bestTicks = ticks
			best.PID, best.Args = pid, args
		}
	}
	if best.PID != 0 && bestTicks >= 0 {
		best.Since = p.bootTime().Add(time.Duration(bestTicks) * time.Second / 100) // USER_HZ
		if p.bootTime().IsZero() {
			best.Since = time.Time{}
		}
	}
	return best
}

// stat reads a process's state letter and start time (clock ticks after
// boot, field 22 of /proc/PID/stat).
func (p Proc) stat(pid int) (string, int64) {
	b, err := os.ReadFile(filepath.Join(p.Root+"/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return "", 0
	}
	// The command name is in parentheses and may hold spaces.
	i := bytes.LastIndexByte(b, ')')
	if i < 0 {
		return "", 0
	}
	f := strings.Fields(string(b[i+1:]))
	if len(f) < 20 {
		return "", 0
	}
	ticks, _ := strconv.ParseInt(f[19], 10, 64)
	return f[0], ticks
}

// CPUTicks is a process's user plus system time in clock ticks (fields 14
// and 15 of /proc/PID/stat): Main at 100 % while it loads a big game.
func (p Proc) CPUTicks(pid int) (int64, bool) {
	b, err := os.ReadFile(filepath.Join(p.Root+"/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return 0, false
	}
	i := bytes.LastIndexByte(b, ')')
	if i < 0 {
		return 0, false
	}
	f := strings.Fields(string(b[i+1:]))
	if len(f) < 13 {
		return 0, false
	}
	u, _ := strconv.ParseInt(f[11], 10, 64)
	s, _ := strconv.ParseInt(f[12], 10, 64)
	return u + s, true
}

// ReadBytes is a process's rchar from /proc/PID/io: every byte it read,
// from the page cache too. Main's idle loop reads only input events; a
// core's ROM, NeoGeo set or BIOS moves it by megabytes.
func (p Proc) ReadBytes(pid int) (int64, bool) {
	b, err := os.ReadFile(filepath.Join(p.Root+"/proc", strconv.Itoa(pid), "io"))
	if err != nil {
		return 0, false
	}
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(l, "rchar: "); ok {
			n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			return n, err == nil
		}
	}
	return 0, false
}

// FIFOPending is how many bytes wait unread in the FIFO at path; -1 if it
// has no reader or cannot be read. A healthy Main reads a command at once
// from its main loop.
func FIFOPending(path string) int {
	f, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return -1
	}
	defer f.Close()
	return pending(f)
}

// FIFOInode is the inode of /dev/MiSTer_cmd; 0 if it is missing. Each Main
// makes a new one when its main loop starts, after the core is up.
func FIFOInode(path string) uint64 {
	var st syscall.Stat_t
	if syscall.Stat(path, &st) != nil {
		return 0
	}
	return uint64(st.Ino)
}

func (p Proc) bootTime() time.Time {
	all, err := os.ReadFile(p.Root + "/proc/stat")
	if err != nil {
		return time.Time{}
	}
	for _, line := range strings.Split(string(all), "\n") {
		if v, ok := strings.CutPrefix(line, "btime "); ok {
			bt, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			if err == nil {
				return time.Unix(bt, 0)
			}
		}
	}
	return time.Time{}
}

// IsMenu reports whether Main's arguments are the menu core's (or none:
// Main started at boot on the menu).
func IsMenu(args []string) bool {
	if len(args) < 2 || args[1] == "" {
		return true
	}
	return strings.EqualFold(filepath.Base(args[1]), "menu.rbf")
}
