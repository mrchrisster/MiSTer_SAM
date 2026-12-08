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
	err := Cmd{Path: p, Timeout: 200 * time.Millisecond}.Send("load_core /x")
	if err == nil || time.Since(start) > time.Second {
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

func TestCoreName(t *testing.T) {
	p := filepath.Join(t.TempDir(), "CORENAME")
	os.WriteFile(p, []byte("MENU\n"), 0o644)
	if CoreName(p) != "MENU" {
		t.Fatal(CoreName(p))
	}
	if CoreName(p+"x") != "" {
		t.Fatal("missing file")
	}
}
