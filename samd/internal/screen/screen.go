// Package screen notices a game that sits on one picture: a title screen
// with no attract mode, a "press start" prompt or a black screen. It reads
// the MiSTer scaler's frame buffer, the one the MiSTer uses for
// screenshots, through /dev/mem: a few hundred pixels every couple of
// seconds, nothing written anywhere.
package screen

import (
	"context"
	"errors"
	"os"
	"syscall"
	"time"
)

// The scaler's frame buffer in DDR3, as the MiSTer's own screenshot code
// reads it: a header (bytes 0 and 1 are 1 when valid), then RGB rows.
const (
	ScalerBase = 0x20000000
	ScalerSize = 2048 * 3 * 1024
)

// ErrNoScaler means the scaler buffer is not there (no core using the
// scaler, or not a MiSTer).
var ErrNoScaler = errors.New("screen: no scaler frame buffer")

// Sig is a sample of one frame: RGB of a fixed grid of pixels.
type Sig []byte

// Source gives a sample of the current frame.
type Source interface {
	Sample() (Sig, error)
}

// Grid is how many pixels are sampled across and down.
const (
	GridX = 32
	GridY = 24
)

// SampleFrame samples a frame laid out as the scaler lays it out.
func SampleFrame(buf []byte) (Sig, error) {
	if len(buf) < 16 || buf[0] != 1 || buf[1] != 1 {
		return nil, ErrNoScaler
	}
	header := int(buf[2])<<8 | int(buf[3])
	width := int(buf[6])<<8 | int(buf[7])
	height := int(buf[8])<<8 | int(buf[9])
	line := int(buf[10])<<8 | int(buf[11])
	if width < GridX || height < GridY || line < width*3 || header+line*height > len(buf) {
		return nil, ErrNoScaler
	}
	sig := make(Sig, 0, GridX*GridY*3+4)
	// The size is part of the sample: a resolution change is a change.
	sig = append(sig, buf[6], buf[7], buf[8], buf[9])
	for gy := 0; gy < GridY; gy++ {
		y := (2*gy + 1) * height / (2 * GridY)
		for gx := 0; gx < GridX; gx++ {
			x := (2*gx + 1) * width / (2 * GridX)
			off := header + y*line + x*3
			sig = append(sig, buf[off], buf[off+1], buf[off+2])
		}
	}
	return sig, nil
}

// Scaler reads the frame buffer through /dev/mem.
type Scaler struct {
	Path string // default /dev/mem
	mem  []byte
}

// Open maps the frame buffer read-only.
func (s *Scaler) Open() error {
	p := s.Path
	if p == "" {
		p = "/dev/mem"
	}
	f, err := os.OpenFile(p, os.O_RDONLY|syscall.O_SYNC, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	mem, err := syscall.Mmap(int(f.Fd()), ScalerBase, ScalerSize, syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return err
	}
	s.mem = mem
	return nil
}

func (s *Scaler) Sample() (Sig, error) {
	if s.mem == nil {
		return nil, ErrNoScaler
	}
	return SampleFrame(s.mem)
}

func (s *Scaler) Close() {
	if s.mem != nil {
		syscall.Munmap(s.mem)
		s.mem = nil
	}
}

// Detector reports a picture that has not changed for Static.
type Detector struct {
	Src    Source
	Every  time.Duration // between samples; default 2 s
	Grace  time.Duration // after a launch, before watching; default 15 s
	Static time.Duration // unchanged this long is static; default 60 s
	// A pixel has changed when a channel moved by more than Delta; the
	// frame has changed when more than Changed of the pixels did. Small
	// blinking cursors and "press start" flashes stay under it only if
	// they are tiny; anything that moves passes it.
	Delta   int     // default 24
	Changed float64 // default 0.01
	Sleep   func(context.Context, time.Duration) bool
	// Progress, if set, hears after each sample how long the picture has
	// been watched (since the grace) and whether it ever changed.
	Progress func(watched time.Duration, changed bool)
}

func (d Detector) defaults() Detector {
	if d.Every == 0 {
		d.Every = 2 * time.Second
	}
	if d.Grace == 0 {
		d.Grace = 15 * time.Second
	}
	if d.Static == 0 {
		d.Static = 60 * time.Second
	}
	if d.Delta == 0 {
		d.Delta = 24
	}
	if d.Changed == 0 {
		d.Changed = 0.01
	}
	if d.Sleep == nil {
		d.Sleep = sleepCtx
	}
	return d
}

func sleepCtx(ctx context.Context, t time.Duration) bool {
	tm := time.NewTimer(t)
	defer tm.Stop()
	select {
	case <-tm.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// Watch returns true once the picture has been static for Static, false
// when ctx ends or the frame buffer can't be read.
func (d Detector) Watch(ctx context.Context) bool {
	d = d.defaults()
	if !d.Sleep(ctx, d.Grace) {
		return false
	}
	var ref Sig
	var still time.Duration
	changed := false
	// watched is the time the samples span: the first one starts it.
	watched := -d.Every
	for {
		sig, err := d.Src.Sample()
		if err != nil {
			return false
		}
		if ref != nil && d.same(ref, sig) {
			still += d.Every
		} else {
			if ref != nil {
				changed = true
			}
			ref, still = sig, 0
		}
		watched += d.Every
		if d.Progress != nil {
			d.Progress(watched, changed)
		}
		if still >= d.Static {
			return true
		}
		if !d.Sleep(ctx, d.Every) {
			return false
		}
	}
}

// same compares two samples within the detector's tolerance.
func (d Detector) same(a, b Sig) bool {
	if len(a) != len(b) || len(a) < 4 {
		return false
	}
	for i := 0; i < 4; i++ {
		if a[i] != b[i] {
			return false
		}
	}
	px := (len(a) - 4) / 3
	allowed := int(float64(px) * d.Changed)
	changed := 0
	for i := 4; i+2 < len(a); i += 3 {
		if diff(a[i], b[i]) > d.Delta || diff(a[i+1], b[i+1]) > d.Delta || diff(a[i+2], b[i+2]) > d.Delta {
			changed++
			if changed > allowed {
				return false
			}
		}
	}
	return true
}

func diff(a, b byte) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
