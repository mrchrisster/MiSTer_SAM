package video

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakeFree(t *testing.T, n *int64) {
	old := freeBytes
	freeBytes = func(string) (int64, error) { return *n, nil }
	t.Cleanup(func() { freeBytes = old })
}

func putAged(t *testing.T, dir, name string, size int, age time.Duration) string {
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Now().Add(-age)
	os.Chtimes(p, when, when)
	return p
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// keep_local_copy on a nearly full card (Christoph's: ~3.2 GB free): SAM
// deletes only its own least recently played videos, keeps the two newest,
// never touches the user's files, and refuses what still does not fit.
func TestKeepSpaceGuard(t *testing.T) {
	dir := t.TempDir()
	free := int64(1000)
	fakeFree(t, &free)
	user := putAged(t, dir, "Some Game (USA).chd", 500, 10*time.Hour) // not SAM's
	listedOld := putAged(t, dir, "NES-Old.avi", 100, 9*time.Hour)     // from before the list: named by the listing
	a := putAged(t, dir, "A.mp4", 100, 8*time.Hour)
	b := putAged(t, dir, "B.mp4", 100, 7*time.Hour)
	c := putAged(t, dir, "C.mp4", 100, time.Hour)
	d := putAged(t, dir, "D.mp4", 100, time.Minute)
	os.WriteFile(filepath.Join(dir, ownList), []byte("A.mp4\nB.mp4\nC.mp4\nD.mp4\n"), 0o644)
	f := &Fetcher{Dir: dir, Keep: true, MinFree: 800, MaxTotal: 450, Listed: map[string]bool{"NES-Old.avi": true}}
	// 500 of SAM's; a 150 download must bring it to <= 300 and free to >= 950.
	max, err := f.makeRoom(150)
	if err != nil {
		t.Fatal(err)
	}
	if exists(listedOld) || exists(a) || !exists(b) || !exists(c) || !exists(d) || !exists(user) {
		t.Fatalf("removed the wrong files: old %v a %v b %v c %v d %v user %v", exists(listedOld), exists(a), exists(b), exists(c), exists(d), exists(user))
	}
	if max != 150 {
		t.Fatalf("free %d max %d", free, max)
	}
	// Too big to fit even with everything but the two newest gone.
	if _, err := f.makeRoom(10_000); !errors.Is(err, ErrNoSpace) {
		t.Fatal(err)
	}
	if !exists(c) || !exists(d) || !exists(user) {
		t.Fatal("removed a newest file or the user's")
	}
}

// Played moves a video to the back of the line.
func TestPlayedProtects(t *testing.T) {
	dir := t.TempDir()
	free := int64(0)
	fakeFree(t, &free)
	a := putAged(t, dir, "A.mp4", 100, 3*time.Hour)
	b := putAged(t, dir, "B.mp4", 100, 2*time.Hour)
	putAged(t, dir, "C.mp4", 100, time.Hour)
	putAged(t, dir, "D.mp4", 100, time.Minute)
	os.WriteFile(filepath.Join(dir, ownList), []byte("A.mp4\nB.mp4\nC.mp4\nD.mp4\n"), 0o644)
	Played(a)
	f := &Fetcher{Dir: dir, Keep: true, MinFree: 1, MaxTotal: 350}
	free = 1 << 30
	if _, err := f.makeRoom(50); err != nil {
		t.Fatal(err)
	}
	if exists(b) || !exists(a) {
		t.Fatalf("a %v b %v", exists(a), exists(b))
	}
}

// A download through Fetch is recorded as SAM's and stays within the room.
func TestKeepFetchRecordsAndRefuses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("video")) }))
	defer srv.Close()
	dir := t.TempDir()
	free := int64(2 << 30)
	fakeFree(t, &free)
	f := NewFetcher(dir, true, nil)
	if _, err := f.Fetch(t.Context(), Video{Name: "N64-X.mp4", URL: srv.URL + "/x", Size: 5}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, ownList)); strings.TrimSpace(string(b)) != "N64-X.mp4" {
		t.Fatalf("%q", b)
	}
	free = KeepMinFree + 10
	if _, err := f.Fetch(t.Context(), Video{Name: "N64-Y.mp4", URL: srv.URL + "/y", Size: 100}); !errors.Is(err, ErrNoSpace) {
		t.Fatal(err)
	}
	if exists(filepath.Join(dir, "N64-Y.mp4")) || !exists(filepath.Join(dir, "N64-X.mp4")) {
		t.Fatal("files")
	}
}
