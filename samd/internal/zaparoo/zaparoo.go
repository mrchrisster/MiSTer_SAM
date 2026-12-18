// Package zaparoo talks to Zaparoo Core's API on the MiSTer, for what SAM
// shares with it: a favorite added in SAM shows in Zaparoo's Favorites.
package zaparoo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"
	"sync/atomic"
	"time"
)

// DefaultURL is Zaparoo Core's JSON-RPC endpoint on the MiSTer itself;
// requests from the loopback need no API key.
const DefaultURL = "http://127.0.0.1:7497/api"

// Client calls Zaparoo Core's API.
type Client struct {
	URL     string        // DefaultURL when empty
	Timeout time.Duration // per request; 5 s when 0
	HTTP    *http.Client
	id      atomic.Int64
}

// ErrNotRunning means nothing answered on Zaparoo's port.
var ErrNotRunning = errors.New("Zaparoo is not running")

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return e.Message }

// Call runs one JSON-RPC method; result, when not nil, receives the result.
func (c *Client) Call(ctx context.Context, method string, params, result any) error {
	url := c.URL
	if url == "" {
		url = DefaultURL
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
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	hr.Header.Set("Content-Type", "application/json")
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(hr)
	if err != nil {
		if strings.Contains(err.Error(), "connection refused") {
			return ErrNotRunning
		}
		return fmt.Errorf("Zaparoo: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Zaparoo: HTTP %s", resp.Status)
	}
	var out struct {
		Result json.RawMessage `json:"result"`
		Error  *rpcError       `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return fmt.Errorf("Zaparoo: %w", err)
	}
	if out.Error != nil {
		return fmt.Errorf("Zaparoo: %s", out.Error.Message)
	}
	if result != nil && len(out.Result) > 0 && string(out.Result) != "null" {
		return json.Unmarshal(out.Result, result)
	}
	return nil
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
	if a, ok, err := c.ActiveMedia(ctx); errors.Is(err, ErrNotRunning) {
		return "", err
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
