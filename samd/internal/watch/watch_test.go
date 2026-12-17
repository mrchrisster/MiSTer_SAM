package watch

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/input"
)

func TestShouldStart(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	r := IdleRules{Timeout: 60 * time.Second, MenuOnly: true}
	base := IdleState{Now: now, Main: true, Menu: true, CoreSince: now.Add(-5 * time.Minute), LastActivity: now.Add(-61 * time.Second)}
	cases := []struct {
		name string
		mod  func(*IdleState, *IdleRules)
		want bool
	}{
		{"idle in menu", func(*IdleState, *IdleRules) {}, true},
		{"recent input", func(s *IdleState, _ *IdleRules) { s.LastActivity = now.Add(-59 * time.Second) }, false},
		{"menu just loaded", func(s *IdleState, _ *IdleRules) { s.CoreSince = now.Add(-30 * time.Second) }, false},
		{"in a core with menuonly", func(s *IdleState, _ *IdleRules) { s.Menu = false }, false},
		{"in a core without menuonly", func(s *IdleState, r *IdleRules) { s.Menu = false; r.MenuOnly = false }, true},
		{"no Main found", func(s *IdleState, r *IdleRules) { s.Main, s.Menu = false, false; r.MenuOnly = false }, false},
		{"start time unknown", func(s *IdleState, r *IdleRules) { s.CoreSince = time.Time{} }, true},
	}
	for _, c := range cases {
		s, rr := base, r
		c.mod(&s, &rr)
		if got := ShouldStart(s, rr); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

func TestBlockingProcess(t *testing.T) {
	proc := t.TempDir()
	mk := func(pid int, stdin string, cmd ...string) {
		dir := filepath.Join(proc, fmt.Sprint(pid))
		os.MkdirAll(filepath.Join(dir, "fd"), 0o755)
		os.WriteFile(filepath.Join(dir, "cmdline"), []byte(strings.Join(cmd, "\x00")+"\x00"), 0o644)
		if stdin != "" {
			os.Symlink(stdin, filepath.Join(dir, "fd", "0"))
		}
	}
	rm := func(pids ...int) {
		for _, p := range pids {
			os.RemoveAll(filepath.Join(proc, fmt.Sprint(p)))
		}
	}
	none := func(what string) {
		t.Helper()
		if p, _ := blockingProcess(proc, 50, time.Time{}); p != "" {
			t.Errorf("%s blocked: %q", what, p)
		}
	}
	mk(1, "/dev/console", "/sbin/init")
	mk(50, "/dev/null", "/media/fat/Scripts/.MiSTer_SAM/samd", "watch")
	none("nothing")
	mk(60, "/dev/pts/0", "/bin/bash", "/media/fat/Scripts/update_all.sh")
	if p, pid := blockingProcess(proc, 50, time.Time{}); !strings.Contains(p, "update_all") || pid != 60 {
		t.Errorf("updater: %q %d", p, pid)
	}
	rm(60)
	// SAM's script on the MiSTer's own screen (the menu from Scripts).
	mk(70, "/dev/tty2", "bash", "/media/fat/Scripts/MiSTer_SAM_on.sh")
	if p, pid := blockingProcess(proc, 50, time.Time{}); p == "" || pid != 70 {
		t.Errorf("SAM menu on the console: %q %d", p, pid)
	}
	rm(70)
	// Commands that only name such a file don't block.
	mk(80, "/dev/pts/1", "cp", "/media/fat/Scripts/MiSTer_SAM.ini", "/tmp/MiSTer_SAM.ini.after_update")
	mk(81, "/dev/pts/1", "tail", "-f", "/media/fat/Scripts/MiSTer_SAM_on.sh")
	mk(82, "/dev/pts/1", "/bin/bash", "-c", "echo update")
	none("a command naming the files")
	rm(80, 81, 82)
	// An update blocks wherever it runs, in the background too.
	mk(83, "/dev/null", "/tmp/MiSTer_SAM_on.sh", "update")
	if p, _ := blockingProcess(proc, 50, time.Time{}); p == "" {
		t.Error("SAM's update")
	}
	rm(83)
	// A SAM menu over SSH (one a dropped connection left behind too), the
	// script's background jobs, and one whose fd can't be read don't.
	mk(90, "/dev/pts/3", "/bin/bash", "/media/fat/Scripts/MiSTer_SAM_on.sh")
	mk(91, "/dev/pts/3", "/bin/bash", "/media/fat/Scripts/MiSTer_SAM_on.sh", "menu")
	mk(92, "/dev/null", "/bin/bash", "/media/fat/Scripts/MiSTer_SAM_on.sh", "bootstart")
	mk(93, "", "/bin/bash", "/media/fat/Scripts/MiSTer_SAM_on.sh")
	none("SSH menu or background job")
	rm(90, 91, 92, 93)

	// A menu on the console that a SAM game has covered since it started
	// waits unseen: it doesn't block. One opened after SAM's last game does.
	os.WriteFile(filepath.Join(proc, "stat"), []byte("cpu 1 2 3\nbtime 1000000\nprocesses 9\n"), 0o644)
	mk(95, "/dev/tty2", "/bin/bash", "/media/fat/Scripts/MiSTer_SAM_on.sh")
	// starttime 5000 ticks = 50 s after boot; the comm holds a space and ')'.
	os.WriteFile(filepath.Join(proc, "95", "stat"), []byte("95 (MiSTer SAM) x) S 1 95 95 0 -1 4194560 1 0 0 0 0 0 0 0 20 0 1 0 5000 100 200\n"), 0o644)
	started := time.Unix(1000050, 0)
	if at, ok := procStart(proc, filepath.Join(proc, "95")); !ok || !at.Equal(started) {
		t.Fatalf("procStart: %v %v", at, ok)
	}
	if p, _ := blockingProcess(proc, 50, started.Add(-time.Minute)); p == "" {
		t.Error("a menu opened after SAM's last game")
	}
	if p, _ := blockingProcess(proc, 50, started.Add(time.Minute)); p != "" {
		t.Errorf("a menu a game covered since blocked: %q", p)
	}
	mk(96, "/dev/null", "/tmp/MiSTer_SAM_on.sh", "update")
	if p, _ := blockingProcess(proc, 50, started.Add(time.Hour)); p == "" {
		t.Error("an update, however old")
	}
}

// fakeSystem is a /proc, /sys, /dev and /tmp a watcher can run against.
type fakeSystem struct {
	t    *testing.T
	root string
}

func newFake(t *testing.T) *fakeSystem {
	root := t.TempDir()
	for _, d := range []string{"proc/bus/input", "sys/class/hidraw", "dev/input", "tmp/.SAM_tmp", "sam"} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
	}
	os.WriteFile(filepath.Join(root, "sam/sam_controllers.json"), []byte(`{"default":{"name":"Generic","button":{"start":9,"next":8},"axis":{}}}`), 0o644)
	f := &fakeSystem{t, root}
	f.devices("")
	return f
}

func (f *fakeSystem) p(rel string) string { return filepath.Join(f.root, rel) }

// mainOnMenu puts MiSTer Main in the fake /proc, on the menu since t.
func (f *fakeSystem) mainOnMenu(since time.Time) {
	d := f.p("proc/777")
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, "comm"), []byte("MiSTer\n"), 0o644)
	os.WriteFile(filepath.Join(d, "cmdline"), []byte("/media/fat/MiSTer\x00"), 0o644)
	// Booted at btime; Main's starttime in ticks after that is since.
	boot := since.Add(-time.Hour).Unix()
	ticks := (since.Unix() - boot) * 100
	os.WriteFile(filepath.Join(d, "stat"), []byte(fmt.Sprintf("777 (MiSTer) R 1 1 1 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 %d 0 0", ticks)), 0o644)
	os.WriteFile(f.p("proc/stat"), []byte(fmt.Sprintf("cpu 0\nbtime %d\n", boot)), 0o644)
}

func (f *fakeSystem) devices(s string) {
	os.WriteFile(f.p("proc/bus/input/devices"), []byte(s), 0o644)
}

func padBlock(js, name string) string {
	return fmt.Sprintf("I: Bus=0003 Vendor=1234 Product=abcd Version=1\nN: Name=%q\nP: Phys=usb-1/%s\nS: Sysfs=/devices/platform/usb/%s\nH: Handlers=event9 %s\nB: EV=1b\n\n", name, js, js, js)
}

const kbdBlock = "I: Bus=0003 Vendor=046d Product=c31c Version=1\nN: Name=\"Keyboard\"\nP: Phys=usb-kbd/input0\nS: Sysfs=/devices/platform/usb/kbd\nH: Handlers=sysrq kbd event4\nB: KEY=fffffffffffffffe\n\n"

// writePad stores a joydev snapshot with 12 buttons and 2 axes.
func (f *fakeSystem) writePad(js string, pressed ...int) {
	var b []byte
	rec := func(v int16, typ, num byte) {
		r := make([]byte, 8)
		binary.LittleEndian.PutUint16(r[4:], uint16(v))
		r[6], r[7] = typ|0x80, num
		b = append(b, r...)
	}
	for i := 0; i < 12; i++ {
		v := int16(0)
		for _, p := range pressed {
			if p == i {
				v = 1
			}
		}
		rec(v, 1, byte(i))
	}
	rec(0, 2, 0)
	rec(0, 2, 1)
	tmp := f.p("dev/input/." + js)
	os.WriteFile(tmp, b, 0o644)
	os.Rename(tmp, f.p("dev/input/"+js))
}

type logBuf struct {
	mu    sync.Mutex
	lines []string
}

func (l *logBuf) log(format string, a ...any) {
	l.mu.Lock()
	l.lines = append(l.lines, fmt.Sprintf(format, a...))
	l.mu.Unlock()
}

func (l *logBuf) has(s string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, x := range l.lines {
		if strings.Contains(x, s) {
			return true
		}
	}
	return false
}

func (f *fakeSystem) watcher(cfg Config) (*Watcher, *logBuf, func()) {
	lb := &logBuf{}
	cfg.Root = f.root
	cfg.SamDir = "/sam"
	cfg.Poll = 10 * time.Millisecond
	cfg.Rescan = 50 * time.Millisecond
	cfg.Tick = 20 * time.Millisecond
	cfg.Log = lb.log
	if cfg.Activity == nil {
		cfg.Activity = &Files{Dir: f.p("tmp/.SAM_tmp")}
	}
	if cfg.Rules.Timeout == 0 {
		cfg.Rules = IdleRules{Timeout: time.Hour, MenuOnly: true}
	}
	w := New(cfg)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- w.Run(ctx) }()
	return w, lb, func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			f.t.Fatal("watcher did not stop within 2 s")
		}
	}
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	// Generous: a loaded CI runner stalls goroutines for seconds at times.
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func (f *fakeSystem) activity(name string) string {
	b, _ := os.ReadFile(f.p("tmp/.SAM_tmp/" + name))
	return string(b)
}

func TestPadButtonsWriteMainsActivityText(t *testing.T) {
	f := newFake(t)
	f.writePad("js0")
	f.devices(padBlock("js0", "Pad") + padBlock("js1", "Pad Motion Sensors"))
	f.writePad("js1")
	_, lb, stop := f.watcher(Config{})
	defer stop()
	eventually(t, "pad watched", func() bool { return lb.has("watching controller /dev/input/js0") })
	if lb.has("js1") {
		t.Error("motion sensor must not be watched")
	}
	time.Sleep(30 * time.Millisecond)
	f.writePad("js0", 9)
	eventually(t, "Start", func() bool { return f.activity("SAM_Joy_Activity") == "Start" })
	f.writePad("js0")
	os.WriteFile(f.p("tmp/.SAM_tmp/SAM_Joy_Activity"), nil, 0o644) // engine consumed it
	f.writePad("js0", 8)
	eventually(t, "Next", func() bool { return f.activity("SAM_Joy_Activity") == "Next" })
	f.writePad("js0", 8, 2)
	eventually(t, "other button", func() bool { return f.activity("SAM_Joy_Activity") == "Button pushed" })
}

func TestHotplugAddsAndDropsPads(t *testing.T) {
	f := newFake(t)
	_, lb, stop := f.watcher(Config{})
	defer stop()
	time.Sleep(50 * time.Millisecond)
	f.devices(padBlock("js2", "Late Pad"))
	f.writePad("js2")
	eventually(t, "new pad", func() bool { return lb.has("watching controller /dev/input/js2") })
	time.Sleep(30 * time.Millisecond)
	f.writePad("js2", 0)
	eventually(t, "press on new pad", func() bool { return f.activity("SAM_Joy_Activity") == "Button pushed" })
	os.Remove(f.p("dev/input/js2"))
	f.devices("")
	eventually(t, "disconnect", func() bool { return lb.has("js2 disconnected") })
}

func TestKeyboardAndMouse(t *testing.T) {
	f := newFake(t)
	f.devices(kbdBlock)
	os.MkdirAll(f.p("sys/class/hidraw/hidraw3/device"), 0o755)
	os.WriteFile(f.p("sys/class/hidraw/hidraw3/device/uevent"), []byte("HID_PHYS=usb-kbd/input0\n"), 0o644)
	for _, n := range []string{"dev/hidraw3", "dev/input/mice"} {
		if err := syscall.Mkfifo(f.p(n), 0o644); err != nil {
			t.Skip("no fifos:", err)
		}
	}
	// Hold the write ends open so readers block like on a real device.
	kbd, _ := os.OpenFile(f.p("dev/hidraw3"), os.O_RDWR, 0)
	mice, _ := os.OpenFile(f.p("dev/input/mice"), os.O_RDWR, 0)
	defer kbd.Close()
	defer mice.Close()
	_, lb, stop := f.watcher(Config{MouseInput: true})
	eventually(t, "keyboard watched", func() bool { return lb.has("watching keyboard /dev/hidraw3") })
	kbd.Write([]byte{0, 0, 4, 0, 0, 0, 0, 0})
	eventually(t, "key", func() bool { return f.activity("SAM_Keyboard_Activity") == "Button pushed" })
	// The SAM controller's keys: named at once, each a release apart.
	for _, c := range []struct {
		usage byte
		want  string
	}{{0x28, "Start"}, {0x13, "Start"}, {0x11, "Next"}, {0x05, "Prev"}, {0x0c, "Ignore"}, {0x2c, "Pause"}} {
		kbd.Write([]byte{0, 0, 0, 0, 0, 0, 0, 0})
		time.Sleep(50 * time.Millisecond) // one report a read, as hidraw gives them
		kbd.Write([]byte{0, 0, c.usage, 0, 0, 0, 0, 0})
		want := c.want
		eventually(t, want, func() bool { return f.activity("SAM_Keyboard_Activity") == want })
		os.WriteFile(f.p("tmp/.SAM_tmp/SAM_Keyboard_Activity"), nil, 0o644)
	}
	mice.Write([]byte{8, 1, 0})
	eventually(t, "mouse", func() bool { return f.activity("SAM_Mouse_Activity") == "Mouse moved" })
	stop() // must not hang on the blocked reads
}

func TestMouseOffWhenNotListening(t *testing.T) {
	f := newFake(t)
	syscall.Mkfifo(f.p("dev/input/mice"), 0o644)
	mice, _ := os.OpenFile(f.p("dev/input/mice"), os.O_RDWR, 0)
	defer mice.Close()
	_, _, stop := f.watcher(Config{MouseInput: false})
	defer stop()
	time.Sleep(50 * time.Millisecond)
	mice.Write([]byte{8, 1, 0})
	time.Sleep(100 * time.Millisecond)
	if f.activity("SAM_Mouse_Activity") != "" {
		t.Error("mouse was read with listenmouse off")
	}
}

func TestRemoteLog(t *testing.T) {
	f := newFake(t)
	log := f.p("tmp/remote.log")
	os.WriteFile(log, []byte("kbd old entry before SAM started\n"), 0o644)
	mem := &Memory{}
	_, lb, stop := f.watcher(Config{Activity: mem})
	defer stop()
	time.Sleep(1200 * time.Millisecond) // opened and at the end
	if lb.has("MiSTer Remote") {
		t.Fatal("an old entry counted")
	}
	app := func(s string) {
		fh, _ := os.OpenFile(log, os.O_APPEND|os.O_WRONLY, 0)
		fh.WriteString(s)
		fh.Close()
	}
	app("joy something\n")
	time.Sleep(700 * time.Millisecond)
	if lb.has("MiSTer Remote") {
		t.Fatal("a non-kbd entry counted")
	}
	app("kbd 30\n")
	eventually(t, "remote press", func() bool { return lb.has("MiSTer Remote") })

	// Truncated in place, then written again.
	lb.mu.Lock()
	lb.lines = nil
	lb.mu.Unlock()
	time.Sleep(1100 * time.Millisecond)
	os.WriteFile(log, []byte("kbd 1\n"), 0o644)
	eventually(t, "press after truncate", func() bool { return lb.has("MiSTer Remote") })

	// Replaced by a new file.
	lb.mu.Lock()
	lb.lines = nil
	lb.mu.Unlock()
	time.Sleep(1100 * time.Millisecond)
	os.Remove(log)
	time.Sleep(700 * time.Millisecond)
	os.WriteFile(log, nil, 0o644)
	time.Sleep(1200 * time.Millisecond)
	app("kbd 2\n")
	eventually(t, "press after replace", func() bool { return lb.has("MiSTer Remote") })
}

func TestIdleStartsSAMOnce(t *testing.T) {
	f := newFake(t)
	f.mainOnMenu(time.Now().Add(-2 * time.Minute))
	var mu sync.Mutex
	starts := 0
	release := make(chan struct{})
	_, _, stop := f.watcher(Config{
		Rules: IdleRules{Timeout: 150 * time.Millisecond, MenuOnly: true},
		StartSAM: func(ctx context.Context) error {
			mu.Lock()
			starts++
			mu.Unlock()
			select {
			case <-release:
			case <-ctx.Done():
			}
			return nil
		},
	})
	defer stop()
	eventually(t, "SAM started", func() bool { mu.Lock(); defer mu.Unlock(); return starts == 1 })
	time.Sleep(400 * time.Millisecond)
	mu.Lock()
	if starts != 1 {
		t.Errorf("started %d times while the first start was still running", starts)
	}
	mu.Unlock()
	close(release)
}

func TestIdleWaitsForInput(t *testing.T) {
	f := newFake(t)
	f.mainOnMenu(time.Now().Add(-2 * time.Minute))
	f.writePad("js0")
	f.devices(padBlock("js0", "Pad"))
	started := make(chan struct{}, 10)
	_, _, stop := f.watcher(Config{
		Rules:    IdleRules{Timeout: time.Second, MenuOnly: true},
		StartSAM: func(context.Context) error { started <- struct{}{}; return nil },
	})
	defer stop()
	// Keep pressing for longer than the timeout: SAM must not start. The
	// presses are 100 ms apart against a 1 s timeout, so a CI runner that
	// stalls the watcher for a few hundred ms does not fail it.
	for i := 0; i < 25; i++ {
		f.writePad("js0", i%2)
		time.Sleep(25 * time.Millisecond)
		f.writePad("js0")
		time.Sleep(75 * time.Millisecond)
	}
	select {
	case <-started:
		t.Fatal("SAM started while someone was playing")
	default:
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("SAM never started after input stopped")
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	f := newFake(t)
	f.writePad("js0")
	f.devices(padBlock("js0", "Pad"))
	f.mainOnMenu(time.Now().Add(-2 * time.Minute))
	_, lb, stop := f.watcher(Config{
		DryRun:   true,
		Activity: &Memory{},
		Rules:    IdleRules{Timeout: 100 * time.Millisecond, MenuOnly: true},
		StartSAM: func(context.Context) error { t.Error("dry run started SAM"); return nil },
	})
	time.Sleep(50 * time.Millisecond)
	f.writePad("js0", 9)
	eventually(t, "logged press", func() bool { return lb.has("js0 start") })
	eventually(t, "would start", func() bool { return lb.has("would start SAM") })
	stop()
	entries, _ := os.ReadDir(f.p("tmp/.SAM_tmp"))
	if len(entries) != 0 {
		t.Errorf("dry run wrote %v", entries)
	}
}

// Main adds and removes its own virtual inputs on every core load. The
// device run logged a rescan 1-5 times per game; readers now stay put
// unless a controller or keyboard actually came or went.
func TestCoreLoadNoiseKeepsReaders(t *testing.T) {
	f := newFake(t)
	f.devices(padBlock("js0", "Pad"))
	f.writePad("js0")
	_, lb, stop := f.watcher(Config{})
	defer stop()
	eventually(t, "pad", func() bool { return lb.has("watching controller /dev/input/js0") })
	for i := 0; i < 3; i++ {
		os.WriteFile(f.p("dev/input/event9"), nil, 0o644)
		time.Sleep(20 * time.Millisecond)
		os.Remove(f.p("dev/input/event9"))
		time.Sleep(100 * time.Millisecond)
	}
	if lb.has("rescanning") {
		t.Fatal("rescanned for a change that added no controller")
	}
	// A real change still rescans.
	f.devices(padBlock("js0", "Pad") + padBlock("js1", "Second"))
	f.writePad("js1")
	eventually(t, "second pad", func() bool { return lb.has("watching controller /dev/input/js1") })
}

// Prepare runs once per countdown, PrepareAhead before the start.
func TestIdlePreparesBeforeTheStart(t *testing.T) {
	f := newFake(t)
	f.mainOnMenu(time.Now().Add(-2 * time.Minute))
	var mu sync.Mutex
	var order []string
	_, _, stop := f.watcher(Config{
		Rules:        IdleRules{Timeout: 2 * time.Second, MenuOnly: true},
		PrepareAhead: 1500 * time.Millisecond,
		Prepare:      func() { mu.Lock(); order = append(order, "prepare"); mu.Unlock() },
		StartSAM: func(context.Context) error {
			mu.Lock()
			order = append(order, "start")
			mu.Unlock()
			return nil
		},
	})
	defer stop()
	eventually(t, "SAM started", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(order) > 0 && order[len(order)-1] == "start"
	})
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(order, ",") != "prepare,start" {
		t.Fatalf("order %v", order)
	}
}

// A GUN4IR's aim (pad axes, mouse, its keyboard's shared HID node) and a
// pad on ignore_input_devices are never read; a real mouse still is.
func TestIgnoredDevicesAreNotRead(t *testing.T) {
	f := newFake(t)
	gun := "I: Bus=0003 Vendor=2341 Product=8046 Version=1\nN: Name=\"GUN4IR Pro Micro P1\"\nP: Phys=usb-gun/input2\nS: Sysfs=/devices/platform/usb/gun\nH: Handlers=event7 js1 mouse0\nB: EV=1b\n\n" +
		"I: Bus=0003 Vendor=2341 Product=8046 Version=1\nN: Name=\"GUN4IR Pro Micro P1 Keyboard\"\nP: Phys=usb-gun/input2\nS: Sysfs=/devices/platform/usb/gunk\nH: Handlers=sysrq kbd event8\nB: KEY=fffffffffffffffe\n\n"
	stick := strings.Replace(padBlock("js2", "Stick"), "Vendor=1234 Product=abcd", "Vendor=0f0d Product=00c1", 1)
	mouse := "I: Bus=0003 Vendor=046d Product=c077 Version=1\nN: Name=\"Mouse\"\nP: Phys=usb-mouse/input0\nS: Sysfs=/devices/platform/usb/mouse\nH: Handlers=event10 mouse1\nB: EV=17\n\n"
	f.devices(padBlock("js0", "Pad") + gun + stick + mouse)
	for _, js := range []string{"js0", "js1", "js2"} {
		f.writePad(js)
	}
	os.MkdirAll(f.p("sys/class/hidraw/hidraw4/device"), 0o755)
	os.WriteFile(f.p("sys/class/hidraw/hidraw4/device/uevent"), []byte("HID_PHYS=usb-gun/input2\n"), 0o644)
	for _, n := range []string{"dev/hidraw4", "dev/input/mice", "dev/input/mouse1"} {
		if err := syscall.Mkfifo(f.p(n), 0o644); err != nil {
			t.Skip("no fifos:", err)
		}
	}
	gunRaw, _ := os.OpenFile(f.p("dev/hidraw4"), os.O_RDWR, 0)
	mice, _ := os.OpenFile(f.p("dev/input/mice"), os.O_RDWR, 0)
	mouse1, _ := os.OpenFile(f.p("dev/input/mouse1"), os.O_RDWR, 0)
	defer gunRaw.Close()
	defer mice.Close()
	defer mouse1.Close()

	_, lb, stop := f.watcher(Config{MouseInput: true, Ignore: input.ParseIgnore("0f0d:00c1")})
	defer stop()
	eventually(t, "pad watched", func() bool { return lb.has("watching controller /dev/input/js0") })
	eventually(t, "gun logged", func() bool { return lb.has(`ignoring "GUN4IR Pro Micro P1" (2341_8046, light gun)`) })
	eventually(t, "stick logged", func() bool { return lb.has(`ignoring "Stick" (0f0d_00c1, ignore_input_devices)`) })
	time.Sleep(50 * time.Millisecond)
	if lb.has("watching controller /dev/input/js1") || lb.has("watching controller /dev/input/js2") || lb.has("watching keyboard") {
		t.Error("an ignored device was watched")
	}
	// The gun aims and presses: nothing counts.
	f.writePad("js1", 0)
	f.writePad("js2", 9)
	gunRaw.Write([]byte{1, 0, 4, 0, 0, 0, 0, 0})
	mice.Write([]byte{8, 1, 0}) // the gun, as /dev/input/mice sees it
	time.Sleep(200 * time.Millisecond)
	for _, a := range []string{"SAM_Joy_Activity", "SAM_Keyboard_Activity", "SAM_Mouse_Activity"} {
		if got := f.activity(a); got != "" {
			t.Errorf("%s = %q from an ignored device", a, got)
		}
	}
	// The real mouse, on its own node, still counts.
	mouse1.Write([]byte{8, 1, 0})
	eventually(t, "real mouse", func() bool { return f.activity("SAM_Mouse_Activity") == "Mouse moved" })
}
