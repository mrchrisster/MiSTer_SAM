package video

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The testdata files were made with ffmpeg (lavfi colour + sine); their
// lengths are ffprobe's. tiny.mp4 has moov at the end (ffmpeg's default,
// as most archive.org files), tiny_faststart.mp4 at the front.
func TestDuration(t *testing.T) {
	for name, want := range map[string]time.Duration{
		"tiny.mp4":           3 * time.Second,
		"tiny_faststart.mp4": 4 * time.Second,
		"tiny.avi":           2500 * time.Millisecond,
	} {
		d, ok := Duration(filepath.Join("testdata", name))
		if diff := d - want; !ok || diff < -100*time.Millisecond || diff > 100*time.Millisecond {
			t.Errorf("%s: %v %v, want %v", name, d, ok, want)
		}
	}
}

func TestDurationUnknown(t *testing.T) {
	dir := t.TempDir()
	junk := filepath.Join(dir, "junk.mp4")
	os.WriteFile(junk, []byte("not a video at all, just some text"), 0o644)
	short := filepath.Join(dir, "short.avi")
	os.WriteFile(short, []byte("RIFF"), 0o644)
	b, _ := os.ReadFile(filepath.Join("testdata", "tiny.mp4"))
	cut := filepath.Join(dir, "cut.mp4") // moov lost: a download cut short
	os.WriteFile(cut, b[:len(b)/2], 0o644)
	for _, f := range []string{junk, short, cut, filepath.Join(dir, "missing.mp4"), filepath.Join(dir, "x.mkv")} {
		if d, ok := Duration(f); ok {
			t.Errorf("%s: %v", f, d)
		}
	}
}

func TestLookup(t *testing.T) {
	tvc := map[string]map[string]string{
		"sgb": {"gb-tetris": "Tetris"},
		"gb":  {"gb-tetris": "Tetris"},
		"n64": {"n64-mario party 3 rest in pieces": "Mario Party 3"},
	}
	if c, g, ok := Lookup(tvc, "N64-Mario Party 3 Rest in Pieces.mp4"); !ok || c != "n64" || g != "Mario Party 3" {
		t.Fatal(c, g, ok)
	}
	for i := 0; i < 20; i++ { // the same answer every time
		if c, _, _ := Lookup(tvc, "GB-Tetris.avi"); c != "gb" {
			t.Fatal(c)
		}
	}
	if _, _, ok := Lookup(tvc, "holiday.mp4"); ok {
		t.Fatal("found")
	}
}
