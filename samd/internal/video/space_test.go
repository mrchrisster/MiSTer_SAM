package video

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func fakeFree(t *testing.T, n *int64) {
	old := freeBytes
	freeBytes = func(string) (int64, error) { return *n, nil }
	t.Cleanup(func() { freeBytes = old })
}

// keep_local_copy on a nearly full card (Christoph's: ~3.2 GB free): a
// download that would leave under 1 GB free is not made, and nothing on
// the card is deleted to make room.
func TestKeepLeavesFreeSpace(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("video")) }))
	defer srv.Close()
	dir := t.TempDir()
	old := filepath.Join(dir, "NES-Old.avi")
	os.WriteFile(old, []byte("old"), 0o644)
	free := int64(KeepMinFree + 200)
	fakeFree(t, &free)
	f := NewFetcher(dir, true, nil)
	if _, err := f.Fetch(t.Context(), Video{Name: "N64-X.mp4", URL: srv.URL + "/x", Size: 100}); err != nil {
		t.Fatal(err)
	}
	if max, err := f.room(100); err != nil || max != 200 {
		t.Fatal(max, err)
	}
	for _, size := range []int64{300, 0} { // 0: unknown, counted as 64 MB
		if _, err := f.Fetch(t.Context(), Video{Name: "N64-Y.mp4", URL: srv.URL + "/y", Size: size}); !errors.Is(err, ErrNoSpace) {
			t.Fatal(size, err)
		}
	}
	for _, p := range []string{old, filepath.Join(dir, "N64-X.mp4")} {
		if _, err := os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "N64-Y.mp4")); err == nil {
		t.Fatal("downloaded past the margin")
	}
	if e, _ := os.ReadDir(dir); len(e) != 2 {
		t.Fatalf("%v", e)
	}
}
