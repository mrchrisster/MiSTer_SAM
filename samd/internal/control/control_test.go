package control

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func serve(t *testing.T, path string, h Handler) (context.CancelFunc, chan error) {
	t.Helper()
	s := &Server{Path: path, Handle: h, Deadline: 200 * time.Millisecond}
	if err := s.Listen(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx) }()
	return cancel, done
}

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "samd.sock")
	cancel, done := serve(t, path, func(r Request) Reply {
		if r.Cmd == "next" {
			return OK(map[string]string{"core": r.Core})
		}
		return Fail("unknown command %q", r.Cmd)
	})
	rep, err := Call(path, Request{Cmd: "next", Core: "snes"}, 0)
	if err != nil || !rep.OK || string(rep.Data) != `{"core":"snes"}` {
		t.Fatalf("%+v %v", rep, err)
	}
	rep, _ = Call(path, Request{Cmd: "bogus"}, 0)
	if rep.OK || rep.Error == "" {
		t.Fatalf("%+v", rep)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("socket left behind")
	}
	if _, err := Call(path, Request{Cmd: "ping"}, 0); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("got %v", err)
	}
}

func TestStaleSocketReplaced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "samd.sock")
	// A crashed samd leaves its socket file.
	ln, _ := net.Listen("unix", path)
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	ln.Close()
	cancel, done := serve(t, path, func(Request) Reply { return OK(nil) })
	defer func() { cancel(); <-done }()
	if rep, err := Call(path, Request{Cmd: "ping"}, 0); err != nil || !rep.OK {
		t.Fatalf("%+v %v", rep, err)
	}
	// A second server is refused while the first runs.
	s2 := &Server{Path: path, Handle: func(Request) Reply { return OK(nil) }}
	if err := s2.Listen(); err == nil {
		t.Fatal("second samd took the socket")
	}
}

func TestSilentClientDoesNotBlockOthers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "samd.sock")
	cancel, done := serve(t, path, func(Request) Reply { return OK(nil) })
	defer func() { cancel(); <-done }()
	idle, err := net.Dial("unix", path) // connects, never writes
	if err != nil {
		t.Fatal(err)
	}
	defer idle.Close()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if rep, err := Call(path, Request{Cmd: "ping"}, time.Second); err != nil || !rep.OK {
				t.Errorf("%+v %v", rep, err)
			}
		}()
	}
	wg.Wait()
	// The silent client gets an error reply once its deadline passes.
	idle.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 200)
	n, _ := idle.Read(buf)
	if n == 0 {
		t.Fatal("silent client never answered")
	}
}

func TestBadRequest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "samd.sock")
	cancel, done := serve(t, path, func(Request) Reply { return OK(nil) })
	defer func() { cancel(); <-done }()
	c, _ := net.Dial("unix", path)
	defer c.Close()
	c.Write([]byte("not json\n"))
	buf := make([]byte, 200)
	n, _ := c.Read(buf)
	if string(buf[:n]) != `{"ok":false,"error":"bad request"}`+"\n" {
		t.Fatalf("%q", buf[:n])
	}
}

// The device run found `find mario` failing with "bufio: buffer full":
// a reply longer than 4 KB must still arrive whole.
func TestLargeReply(t *testing.T) {
	path := filepath.Join(t.TempDir(), "samd.sock")
	big := make([]string, 2000)
	for i := range big {
		big[i] = "/media/fat/games/NES/Super Mario Bros (World).nes"
	}
	cancel, done := serve(t, path, func(r Request) Reply { return OK(big) })
	rep, err := Call(path, Request{Cmd: "find", Text: "mario"}, time.Second)
	if err != nil || !rep.OK || len(rep.Data) < 100000 {
		t.Fatalf("len %d %v", len(rep.Data), err)
	}
	cancel()
	<-done
}
