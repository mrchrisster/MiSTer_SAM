package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.Write([]byte("hello"))
		case "/moved":
			http.Redirect(w, r, "/ok", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	if b, err := Bytes(ctx, srv.URL+"/moved", 5*time.Second, 0); err != nil || string(b) != "hello" {
		t.Fatalf("%q %v", b, err)
	}
	if _, err := Bytes(ctx, srv.URL+"/gone", 5*time.Second, 0); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("want a 404 error, got %v", err)
	}
	if _, err := Bytes(ctx, srv.URL+"/ok", 5*time.Second, 3); err == nil {
		t.Fatal("max not enforced")
	}
}

// A transfer that drops resumes from where it stopped: curl's own --retry
// starts a large file over each time.
func TestGetFileResumes(t *testing.T) {
	body := strings.Repeat("x", 200000)
	var ranges []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v.mp4" {
			http.NotFound(w, r)
			return
		}
		ranges = append(ranges, r.Header.Get("Range"))
		if len(ranges) == 1 {
			// Half the file, then the connection drops.
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			w.Write([]byte(body[:100000]))
			if hj, ok := w.(http.Hijacker); ok {
				if c, _, err := hj.Hijack(); err == nil {
					c.Close()
				}
			}
			return
		}
		http.ServeContent(w, r, "v.mp4", time.Time{}, strings.NewReader(body))
	}))
	defer srv.Close()
	dst := t.TempDir() + "/v.mp4"
	if err := GetFile(context.Background(), srv.URL+"/v.mp4", dst, time.Minute, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(dst)
	if string(b) != body {
		t.Fatalf("got %d bytes", len(b))
	}
	if len(ranges) != 2 || ranges[1] != "bytes=100000-" {
		t.Fatalf("requests %q: the second should resume at 100000", ranges)
	}
	if err := GetFile(context.Background(), srv.URL+"/gone", dst+"2", time.Minute, 0); err == nil {
		t.Fatal("no error for a failed download")
	}
}
