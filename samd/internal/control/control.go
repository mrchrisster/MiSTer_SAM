// Package control is samd's command socket: a Unix socket in /tmp carrying
// one JSON request line and one JSON reply line per connection. `samd next`,
// the menu, MiSTer Remote hooks and the controller all use it.
//
// Every reply is explicit: {"ok":true,...} or {"ok":false,"error":"..."}.
// A client that says nothing within the deadline is dropped, so one stuck
// client never blocks the others.
package control

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"syscall"
	"time"
)

// maxRequest bounds one request line.
const maxRequest = 64 << 10

// DefaultSocket is where samd listens.
const DefaultSocket = "/tmp/.SAM_tmp/samd.sock"

// Request is one command.
type Request struct {
	Cmd  string `json:"cmd"`
	Core string `json:"core,omitempty"`
	Path string `json:"path,omitempty"` // launch: the game
	Text string `json:"text,omitempty"` // find: the words
}

// Reply answers one request.
type Reply struct {
	OK    bool            `json:"ok"`
	Error string          `json:"error,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
}

// Handler runs a request. It must return quickly; long work goes to the
// daemon's own goroutines.
type Handler func(Request) Reply

// Fail is a failed reply.
func Fail(format string, a ...any) Reply { return Reply{Error: fmt.Sprintf(format, a...)} }

// OK is a successful reply, with optional data.
func OK(data any) Reply {
	if data == nil {
		return Reply{OK: true}
	}
	b, err := json.Marshal(data)
	if err != nil {
		return Fail("encoding reply: %v", err)
	}
	return Reply{OK: true, Data: b}
}

// Server listens on a socket.
type Server struct {
	Path     string
	Deadline time.Duration // per client; default 2s
	Handle   Handler

	ln   net.Listener
	lock *os.File
	wg   sync.WaitGroup
}

// Listen takes the lock beside the socket, removes a stale socket left by
// a crashed samd, and listens. Only after Listen returns may the daemon
// report that it is ready.
func (s *Server) Listen() error {
	if s.Path == "" {
		s.Path = DefaultSocket
	}
	if err := os.MkdirAll(dirOf(s.Path), 0o755); err != nil {
		return err
	}
	lock, err := os.OpenFile(s.Path+".lock", os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return fmt.Errorf("another samd owns %s", s.Path)
	}
	// We hold the lock, so any socket file is a dead samd's.
	os.Remove(s.Path)
	ln, err := net.Listen("unix", s.Path)
	if err != nil {
		lock.Close()
		return err
	}
	s.ln, s.lock = ln, lock
	return nil
}

// Serve answers clients until ctx ends, then removes the socket.
func (s *Server) Serve(ctx context.Context) error {
	if s.Deadline == 0 {
		s.Deadline = 2 * time.Second
	}
	stop := context.AfterFunc(ctx, func() { s.ln.Close() })
	defer stop()
	defer func() {
		s.wg.Wait()
		os.Remove(s.Path)
		s.lock.Close()
	}()
	for {
		c, err := s.ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			return err
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.serveConn(c)
		}()
	}
}

func (s *Server) serveConn(c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(s.Deadline))
	// A request is small; cap it so a bad client can't grow memory.
	line, err := bufio.NewReader(io.LimitReader(c, maxRequest)).ReadBytes('\n')
	var rep Reply
	var req Request
	switch {
	case err != nil:
		rep = Fail("reading request: %v", err)
	case json.Unmarshal(line, &req) != nil:
		rep = Fail("bad request")
	default:
		rep = s.Handle(req)
	}
	b, _ := json.Marshal(rep)
	// The read may have used up the deadline; give the reply its own.
	c.SetWriteDeadline(time.Now().Add(s.Deadline))
	c.Write(append(b, '\n'))
}

func dirOf(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			return p[:i]
		}
	}
	return "."
}

// ErrNotRunning means no samd is listening.
var ErrNotRunning = errors.New("samd is not running")

// Call sends one request. It retries for about a second while the socket
// is missing or refusing (samd starting), then gives up.
func Call(path string, req Request, deadline time.Duration) (Reply, error) {
	if path == "" {
		path = DefaultSocket
	}
	if deadline == 0 {
		deadline = 2 * time.Second
	}
	var c net.Conn
	var err error
	for i := 0; i < 10; i++ {
		c, err = net.DialTimeout("unix", path, deadline)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.ENOENT) && !errors.Is(err, syscall.ECONNREFUSED) {
			return Reply{}, err
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		return Reply{}, ErrNotRunning
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(deadline))
	b, _ := json.Marshal(req)
	if _, err := c.Write(append(b, '\n')); err != nil {
		return Reply{}, err
	}
	// Replies can be large (find lists many games), so read the whole line.
	line, err := bufio.NewReader(c).ReadBytes('\n')
	if err != nil {
		return Reply{}, fmt.Errorf("no reply from samd: %w", err)
	}
	var rep Reply
	if err := json.Unmarshal(line, &rep); err != nil {
		return Reply{}, fmt.Errorf("bad reply from samd: %w", err)
	}
	return rep, nil
}
