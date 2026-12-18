package zaparoo

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNoAnswer(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	defer l.Close()
	go func() {
		c, err := l.Accept()
		if err == nil {
			defer c.Close()
			time.Sleep(2 * time.Second) // hung, as Zaparoo was on the office MiSTer
		}
	}()
	c := &Client{Addr: l.Addr().String(), Timeout: 300 * time.Millisecond}
	t0 := time.Now()
	if _, err := c.Favorite(context.Background(), "NES", "/x.nes"); err == nil || time.Since(t0) > time.Second {
		t.Fatalf("got %v after %v", err, time.Since(t0))
	}
}

type call struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

func fake(t *testing.T, active string, calls *[]call) *Client {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content type %q", r.Header.Get("Content-Type"))
		}
		var c call
		json.NewDecoder(r.Body).Decode(&c)
		*calls = append(*calls, c)
		switch c.Method {
		case "media.active":
			// a large answer goes out chunked
			w.Write([]byte(`{"jsonrpc":"2.0","id":"1","result":` + active + `,"pad":"` + strings.Repeat("x", 9000) + `"}`))
		case "media.tags.update":
			w.Write([]byte(`{"jsonrpc":"2.0","id":"1","result":{"tags":[]}}`))
		default:
			w.Write([]byte(`{"jsonrpc":"2.0","id":"1","error":{"code":-32601,"message":"method not found"}}`))
		}
	}))
	t.Cleanup(srv.Close)
	return &Client{Addr: strings.TrimPrefix(srv.URL, "http://")}
}

func TestFavoriteUsesZaparoosActiveMedia(t *testing.T) {
	var calls []call
	c := fake(t, `{"systemId":"NeoGeo","mediaPath":"/media/usb0/games/NeoGeo/ZUPAPA.zip","mediaName":"Zupapa"}`, &calls)
	p, err := c.Favorite(context.Background(), "NeoGeo", "/media/usb0/games/NeoGeo/zupapa.zip")
	if err != nil || p != "/media/usb0/games/NeoGeo/ZUPAPA.zip" {
		t.Fatalf("%q %v", p, err)
	}
	if len(calls) != 2 || calls[1].Method != "media.tags.update" {
		t.Fatalf("calls: %+v", calls)
	}
	var params struct {
		System, Path string
		Add          []string
	}
	json.Unmarshal(calls[1].Params, &params)
	if params.System != "NeoGeo" || params.Path != "/media/usb0/games/NeoGeo/ZUPAPA.zip" || len(params.Add) != 1 || params.Add[0] != "user:favorite" {
		t.Fatalf("params %+v", params)
	}
}

func TestFavoriteOtherGameActive(t *testing.T) {
	var calls []call
	c := fake(t, `{"systemId":"NES","mediaPath":"/media/fat/games/NES/other.nes"}`, &calls)
	if _, err := c.Favorite(context.Background(), "MegaCD", "/media/fat/games/MegaCD/Ecco/Ecco.chd"); err != nil {
		t.Fatal(err)
	}
	var params struct{ System, Path string }
	json.Unmarshal(calls[1].Params, &params)
	if params.System != "MegaCD" || params.Path != "/media/fat/games/MegaCD/Ecco/Ecco.chd" {
		t.Fatalf("params %+v", params)
	}
	// nothing active (null result) is fine too
	calls = nil
	c = fake(t, `null`, &calls)
	if _, err := c.Favorite(context.Background(), "NES", "/x.nes"); err != nil || len(calls) != 2 {
		t.Fatalf("%v %+v", err, calls)
	}
}

func TestNotRunning(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close()
	c := &Client{Addr: addr}
	if _, err := c.Favorite(context.Background(), "NES", "/x.nes"); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("got %v", err)
	}
}
