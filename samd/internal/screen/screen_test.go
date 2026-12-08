package screen

import (
	"context"
	"errors"
	"testing"
	"time"
)

// frame builds a scaler buffer: header 256 bytes, w x h RGB, fill(x, y).
func frame(w, h int, fill func(x, y int) byte) []byte {
	const header = 256
	line := w * 3
	b := make([]byte, header+line*h)
	b[0], b[1] = 1, 1
	b[2], b[3] = header>>8, header&0xff
	b[6], b[7] = byte(w>>8), byte(w)
	b[8], b[9] = byte(h>>8), byte(h)
	b[10], b[11] = byte(line>>8), byte(line)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := fill(x, y)
			o := header + y*line + x*3
			b[o], b[o+1], b[o+2] = v, v, v
		}
	}
	return b
}

func TestSampleFrame(t *testing.T) {
	if _, err := SampleFrame(make([]byte, 64)); !errors.Is(err, ErrNoScaler) {
		t.Fatal("empty buffer accepted")
	}
	f := frame(320, 240, func(x, y int) byte { return byte(x) })
	s, err := SampleFrame(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(s) != 4+GridX*GridY*3 {
		t.Fatalf("len %d", len(s))
	}
	f[9] = 0xff // height past the buffer
	if _, err := SampleFrame(f); err == nil {
		t.Fatal("bad header accepted")
	}
}

type seq struct {
	at func(i int) []byte
	i  int
	n  int // fail after n samples if > 0
}

func (s *seq) Sample() (Sig, error) {
	s.i++
	if s.n > 0 && s.i > s.n {
		return nil, ErrNoScaler
	}
	return SampleFrame(s.at(s.i))
}

func fastDetector(src Source) Detector {
	return Detector{Src: src, Every: time.Second, Grace: 5 * time.Second, Static: 10 * time.Second,
		Sleep: func(ctx context.Context, d time.Duration) bool { return ctx.Err() == nil }}
}

func TestStaticPictureDetected(t *testing.T) {
	still := frame(320, 240, func(x, y int) byte { return byte(x ^ y) })
	src := &seq{at: func(int) []byte { return still }}
	if !fastDetector(src).Watch(context.Background()) {
		t.Fatal("static picture not reported")
	}
	if src.i != 11 {
		t.Fatalf("reported after %d samples, want 11 (10 s at 1 s)", src.i)
	}
}

func TestMovingPictureNotReported(t *testing.T) {
	src := &seq{n: 200, at: func(i int) []byte {
		return frame(320, 240, func(x, y int) byte { return byte(x + 7*i) })
	}}
	if fastDetector(src).Watch(context.Background()) {
		t.Fatal("moving picture reported as static")
	}
}

func TestBlinkingCursorStillStatic(t *testing.T) {
	// A small "press start" blink: a 16x8 box toggles.
	src := &seq{at: func(i int) []byte {
		return frame(320, 240, func(x, y int) byte {
			if x >= 150 && x < 166 && y >= 116 && y < 124 && i%2 == 0 {
				return 255
			}
			return 40
		})
	}}
	if !fastDetector(src).Watch(context.Background()) {
		t.Fatal("a tiny blink kept a static screen alive")
	}
}

func TestSceneChangeResetsTheClock(t *testing.T) {
	a := frame(320, 240, func(x, y int) byte { return 10 })
	b := frame(320, 240, func(x, y int) byte { return 200 })
	src := &seq{at: func(i int) []byte {
		if i < 8 {
			return a
		}
		return b
	}}
	fastDetector(src).Watch(context.Background())
	if src.i != 18 {
		t.Fatalf("reported after %d samples, want 18 (change at 8, then 10 s)", src.i)
	}
}

func TestResolutionChangeIsChange(t *testing.T) {
	a := frame(320, 240, func(x, y int) byte { return 0 })
	b := frame(256, 224, func(x, y int) byte { return 0 })
	d := fastDetector(nil).defaults()
	sa, _ := SampleFrame(a)
	sb, _ := SampleFrame(b)
	if d.same(sa, sb) {
		t.Fatal("different sizes compared equal")
	}
}

func TestStopsOnCancelAndOnReadError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	still := frame(320, 240, func(x, y int) byte { return 1 })
	if fastDetector(&seq{at: func(int) []byte { return still }}).Watch(ctx) {
		t.Fatal("reported after cancel")
	}
	if fastDetector(&seq{n: 3, at: func(int) []byte { return still }}).Watch(context.Background()) {
		t.Fatal("reported after the buffer went away")
	}
}

func TestRealSleep(t *testing.T) {
	still := frame(320, 240, func(x, y int) byte { return 1 })
	d := Detector{Src: &seq{at: func(int) []byte { return still }}, Every: 10 * time.Millisecond,
		Grace: 10 * time.Millisecond, Static: 50 * time.Millisecond}
	start := time.Now()
	if !d.Watch(context.Background()) || time.Since(start) > time.Second {
		t.Fatal("real-time watch")
	}
}
