// Package zaparoo talks to Zaparoo Core's API on the MiSTer, for what SAM
// shares with it: a favorite added in SAM shows in Zaparoo's Favorites.
package zaparoo

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"path"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// DefaultAddr is Zaparoo Core's API on the MiSTer itself; requests from
// the loopback need no API key.
const DefaultAddr = "127.0.0.1:7497"

// Client calls Zaparoo Core's JSON-RPC API (POST /api). It speaks the bit
// of HTTP it needs over a plain TCP connection: net/http would add about
// 3 MB to samd for two small calls.
type Client struct {
	Addr    string        // DefaultAddr when empty
	Timeout time.Duration // per request; 5 s when 0
	id      atomic.Int64
}

// ErrNotRunning means nothing answered on Zaparoo's port.
var ErrNotRunning = errors.New("Zaparoo is not running")

// RPCError is an error Zaparoo answered with.
type RPCError struct{ Message string }

func (e *RPCError) Error() string { return "Zaparoo: " + e.Message }

// Call runs one JSON-RPC method; result, when not nil, receives the result.
func (c *Client) Call(ctx context.Context, method string, params, result any) error {
	addr := c.Addr
	if addr == "" {
		addr = DefaultAddr
	}
	timeout := c.Timeout
	if timeout == 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req := map[string]any{"jsonrpc": "2.0", "id": fmt.Sprint(c.id.Add(1)), "method": method}
	if params != nil {
		req["params"] = params
	}
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		if errors.Is(err, syscall.ECONNREFUSED) {
			return ErrNotRunning
		}
		return fmt.Errorf("Zaparoo: %w", err)
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	stop := context.AfterFunc(ctx, func() { conn.SetDeadline(time.Now()) })
	defer stop()
	fmt.Fprintf(conn, "POST /api HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\nConnection: close\r\n\r\n", addr, len(body))
	if _, err := conn.Write(body); err != nil {
		return fmt.Errorf("Zaparoo: %w", err)
	}
	payload, err := readResponse(bufio.NewReader(conn))
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("Zaparoo: no answer in %s", timeout)
		}
		return fmt.Errorf("Zaparoo: %w", err)
	}
	var out struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(payload, &out); err != nil {
		return fmt.Errorf("Zaparoo: %w", err)
	}
	if out.Error != nil {
		return &RPCError{Message: out.Error.Message}
	}
	if result != nil && len(out.Result) > 0 && string(out.Result) != "null" {
		return json.Unmarshal(out.Result, result)
	}
	return nil
}

// readResponse reads an HTTP/1.1 response and returns its body: with a
// Content-Length, chunked, or up to the close.
func readResponse(r *bufio.Reader) ([]byte, error) {
	status, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	f := strings.Fields(status)
	if len(f) < 2 || !strings.HasPrefix(f[0], "HTTP/") {
		return nil, fmt.Errorf("not an HTTP answer: %q", strings.TrimSpace(status))
	}
	if f[1] != "200" {
		return nil, fmt.Errorf("HTTP %s", strings.TrimSpace(strings.Join(f[1:], " ")))
	}
	length, chunked := -1, false
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		k, v, _ := strings.Cut(line, ":")
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		switch {
		case k == "content-length":
			if length, err = strconv.Atoi(v); err != nil {
				return nil, fmt.Errorf("bad Content-Length %q", v)
			}
		case k == "transfer-encoding" && strings.EqualFold(v, "chunked"):
			chunked = true
		}
	}
	const max = 4 << 20
	switch {
	case chunked:
		var body []byte
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return nil, err
			}
			size, _, _ := strings.Cut(strings.TrimSpace(line), ";")
			n, err := strconv.ParseInt(size, 16, 32)
			if err != nil || n < 0 || len(body)+int(n) > max {
				return nil, fmt.Errorf("bad chunk %q", strings.TrimSpace(line))
			}
			if n == 0 {
				return body, nil
			}
			chunk := make([]byte, n+2) // the data and its CRLF
			if _, err := io.ReadFull(r, chunk); err != nil {
				return nil, err
			}
			body = append(body, chunk[:n]...)
		}
	case length >= 0:
		if length > max {
			return nil, fmt.Errorf("answer too long (%d bytes)", length)
		}
		body := make([]byte, length)
		_, err := io.ReadFull(r, body)
		return body, err
	default:
		return io.ReadAll(io.LimitReader(r, max))
	}
}

// Active is the media Zaparoo sees playing.
type Active struct {
	SystemID string `json:"systemId"`
	Path     string `json:"mediaPath"`
	Name     string `json:"mediaName"`
}

// ActiveMedia is what Zaparoo sees playing; ok is false when nothing is.
func (c *Client) ActiveMedia(ctx context.Context) (Active, bool, error) {
	var a Active
	err := c.Call(ctx, "media.active", nil, &a)
	return a, err == nil && a.Path != "", err
}

// Favorite marks a game as a favorite in Zaparoo's library, where its
// Favorites list (the app, the MiSTer launcher) reads them. system is
// Zaparoo's system ID ("NES", "NeoGeo"), file the game's path. When the
// game is the one Zaparoo sees playing, its own system and path are used,
// which name the game the way its index does. It returns the path marked.
func (c *Client) Favorite(ctx context.Context, system, file string) (string, error) {
	var rpc *RPCError
	if a, ok, err := c.ActiveMedia(ctx); err != nil && !errors.As(err, &rpc) {
		return "", err // not running, or not answering: the update would not get through either
	} else if ok && SamePath(a.Path, file) && a.SystemID != "" {
		system, file = a.SystemID, a.Path
	}
	if system == "" {
		return "", fmt.Errorf("no Zaparoo system for %s", file)
	}
	params := map[string]any{"system": system, "path": file, "add": []string{"user:favorite"}}
	if err := c.Call(ctx, "media.tags.update", params, nil); err != nil {
		return "", err
	}
	return file, nil
}

// SamePath reports two paths naming the same file: equal once cleaned,
// ignoring case (the card is FAT).
func SamePath(a, b string) bool {
	return strings.EqualFold(path.Clean(a), path.Clean(b))
}
