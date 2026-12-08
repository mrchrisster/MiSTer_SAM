package mister

import (
	"bufio"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestSendFIFO(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cmd")
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		t.Fatal(err)
	}
	// No reader: an error after the timeout, never a hang.
	start := time.Now()
	err := Cmd{Path: p, Timeout: 200 * time.Millisecond, ReaderWait: 400 * time.Millisecond}.Send("load_core /x")
	if err == nil || time.Since(start) > time.Second || time.Since(start) < 400*time.Millisecond {
		t.Fatalf("no reader: err=%v after %v", err, time.Since(start))
	}
	// With a reader the line arrives whole.
	got := make(chan string, 1)
	go func() {
		f, err := os.Open(p)
		if err != nil {
			got <- err.Error()
			return
		}
		defer f.Close()
		s := bufio.NewScanner(f)
		s.Scan()
		got <- s.Text()
	}()
	if err := (Cmd{Path: p, Timeout: 2 * time.Second}).Send("volume mute"); err != nil {
		t.Fatal(err)
	}
	if g := <-got; g != "volume mute" {
		t.Fatalf("got %q", g)
	}
	if err := (Cmd{Path: p}).Send("a\nb"); err == nil {
		t.Fatal("newline accepted")
	}
}

// Main reads the FIFO in one read() and takes it as one command. Two quick
// commands must arrive in separate reads, as Main's poll loop would see them.
func TestCommandsNeverShareARead(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cmd")
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		t.Fatal(err)
	}
	reads := make(chan string, 10)
	go func() {
		f, err := os.OpenFile(p, os.O_RDWR, 0) // like Main: never sees EOF
		if err != nil {
			return
		}
		defer f.Close()
		buf := make([]byte, 1023)
		for {
			time.Sleep(50 * time.Millisecond) // Main polls between other work
			n, err := f.Read(buf)
			if err != nil {
				return
			}
			reads <- string(buf[:n])
		}
	}()
	c := Cmd{Path: p, Timeout: 2 * time.Second}
	if err := c.Send("volume mute"); err != nil {
		t.Fatal(err)
	}
	if err := c.Send("load_core /tmp/SAM_Game.mgl"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"volume mute\n", "load_core /tmp/SAM_Game.mgl\n"} {
		select {
		case g := <-reads:
			if g != want {
				t.Fatalf("read %q, want %q", g, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("nothing read")
		}
	}
}

// Each Main makes a new FIFO: a command in the old one is lost.
func TestReplacedFIFO(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cmd")
	mk := func() *os.File {
		os.Remove(p)
		if err := syscall.Mkfifo(p, 0o666); err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(p, os.O_RDWR|syscall.O_NONBLOCK, 0)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	old := mk()
	defer old.Close()
	c := Cmd{Path: p}
	if err := c.Send("load_core menu"); err != nil {
		t.Fatal(err)
	}
	if c.Replaced() {
		t.Fatal("replaced before Main restarted")
	}
	nf := mk()
	defer nf.Close()
	if !c.Replaced() {
		t.Fatal("new FIFO not noticed")
	}
}

// While Main restarts into a core there is no reader for a while: the
// command waits for the next Main instead of failing.
func TestSendWaitsForReader(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cmd")
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 1)
	go func() {
		time.Sleep(1500 * time.Millisecond) // Main loading a big arcade set
		f, err := os.OpenFile(p, os.O_RDONLY, 0)
		if err != nil {
			got <- err.Error()
			return
		}
		defer f.Close()
		l, _ := bufio.NewReader(f).ReadString('\n')
		got <- l
	}()
	if err := (Cmd{Path: p}).Send("load_core /next.mgl"); err != nil {
		t.Fatal(err)
	}
	if l := <-got; l != "load_core /next.mgl\n" {
		t.Fatalf("got %q", l)
	}
}
