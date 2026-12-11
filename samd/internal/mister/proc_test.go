package mister

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// fakeProc adds a process: state letter and start ticks go into its stat.
func fakeProc(t *testing.T, root string, pid int, comm, state string, ticks int, cmdline string) {
	d := filepath.Join(root, "proc", fmt.Sprint(pid))
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, "comm"), []byte(comm+"\n"), 0o644)
	os.WriteFile(filepath.Join(d, "cmdline"), []byte(cmdline), 0o644)
	os.WriteFile(filepath.Join(d, "stat"), []byte(fmt.Sprintf("%d (%s) %s 1 1 1 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 %d 0 0", pid, comm, state, ticks)), 0o644)
}

func TestMainState(t *testing.T) {
	root := t.TempDir()
	p := Proc{Root: root}
	if m := p.State(); m.PID != 0 || m.Settled() {
		t.Fatalf("found Main in an empty /proc: %+v", m)
	}
	os.MkdirAll(filepath.Join(root, "proc"), 0o755)
	os.WriteFile(filepath.Join(root, "proc/stat"), []byte("cpu  1 2 3\nbtime 1700000000\nprocesses 5\n"), 0o644)
	fakeProc(t, root, 12, "bash", "S", 10, "bash\x00")
	fakeProc(t, root, 345, "MiSTer", "R", 1500, "/media/fat/MiSTer\x00/media/fat/_Arcade/cores/CPS2_20240101.rbf\x00/media/fat/_Arcade/Darkstalkers.mra\x00")
	os.MkdirAll(filepath.Join(root, "proc", "self"), 0o755)
	m := p.State()
	if m.PID != 345 || !m.Settled() || m.Menu() || m.Core() != "CPS2_20240101" || !m.Since.Equal(time.Unix(1700000015, 0)) {
		t.Fatalf("%+v %s", m, m.Core())
	}
	// A core load under way: the old Main and the new one overlap. The
	// newest is reported, and the state is not settled.
	fakeProc(t, root, 300, "MiSTer", "S", 1600, "/media/fat/MiSTer\x00/media/fat/menu.rbf\x00\x00")
	m = p.State()
	if m.PID != 300 || m.Settled() || !m.Menu() {
		t.Fatalf("overlap: %+v", m)
	}
	// An exited Main (zombie, or no cmdline yet reaped) does not count.
	fakeProc(t, root, 345, "MiSTer", "Z", 1500, "")
	if m = p.State(); m.PID != 300 || !m.Settled() {
		t.Fatalf("zombie counted: %+v", m)
	}
	if (MainState{}).Menu() || (MainState{}).Core() != "?" {
		t.Fatal("no Main")
	}
	if !IsMenu([]string{"/media/fat/MiSTer"}) || !IsMenu([]string{"/media/fat/MiSTer", "/media/fat/menu.rbf", ""}) {
		t.Fatal("menu not recognised")
	}
}

func TestRealProcStartTime(t *testing.T) {
	if _, err := os.Stat("/proc/self/stat"); err != nil {
		t.Skip("no /proc")
	}
	_, ticks := Proc{}.stat(os.Getpid())
	since := Proc{}.bootTime().Add(time.Duration(ticks) * time.Second / 100)
	if d := time.Since(since); d > time.Minute || d < -2*time.Second {
		t.Fatalf("this test process started %v ago?", d)
	}
}
