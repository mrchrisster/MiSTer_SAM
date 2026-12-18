package input

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"syscall"
	"time"
)

const (
	jsButton = 0x01
	jsAxis   = 0x02
	jsInit   = 0x80
)

// Control is one button or axis of a joydev snapshot.
type Control struct {
	Axis   bool
	Number uint8
}

// Snapshot is the state joydev reports when a jsN node is opened: one init
// event per button and axis. Reading it never touches the evdev stream, so
// it works while MiSTer Main has the pad grabbed.
type Snapshot map[Control]int16

// ParseSnapshot decodes js_event records (8 bytes each, little endian).
func ParseSnapshot(b []byte) Snapshot {
	s := Snapshot{}
	for i := 0; i+8 <= len(b); i += 8 {
		value := int16(binary.LittleEndian.Uint16(b[i+4:]))
		typ := b[i+6] &^ jsInit
		num := b[i+7]
		switch typ {
		case jsButton:
			s[Control{false, num}] = value
		case jsAxis:
			s[Control{true, num}] = value
		}
	}
	return s
}

// ErrGone means the node no longer exists: the pad was unplugged.
var ErrGone = errors.New("device gone")

// ReadSnapshot opens node without blocking, reads what joydev queued on open
// and closes it again.
func ReadSnapshot(node string) (Snapshot, error) {
	fd, err := syscall.Open(node, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ENODEV) {
			return nil, ErrGone
		}
		return nil, &os.PathError{Op: "open", Path: node, Err: err}
	}
	defer syscall.Close(fd)
	// 4 KB covers 512 controls; joydev allows at most KEY_MAX buttons and 64 axes.
	buf := make([]byte, 4096)
	var all []byte
	for {
		n, err := syscall.Read(fd, buf)
		if n > 0 {
			all = append(all, buf[:n]...)
		}
		if err != nil || n <= 0 || len(all) >= 16384 {
			if errors.Is(err, syscall.ENODEV) {
				return nil, ErrGone
			}
			break
		}
	}
	return ParseSnapshot(all), nil
}

// Detector turns successive snapshots of one pad into actions.
//
// Buttons fire on a press (0 to 1), not on release. An axis fires when it
// jumps by more than Deadzone between two reads and stays away from where it
// started for Hold reads, so stick drift, noisy sensors and triggers that
// rest at one end never count. Each movement fires once until the axis
// returns.
type Detector struct {
	Mapping  Mapping
	Deadzone int // default 2000, as main
	Hold     int // reads an axis must stay moved; default 2

	// Names, when set, names the controls (ControlNames); Last is the
	// control behind Feed's last action other than none.
	Names *Names
	Last  string

	prev    Snapshot
	pending map[uint8]*axisMove
}

type axisMove struct {
	from  int16
	count int
	fired bool
}

func (d *Detector) defaults() {
	if d.Deadzone == 0 {
		d.Deadzone = 2000
	}
	if d.Hold == 0 {
		d.Hold = 2
	}
	if d.pending == nil {
		d.pending = map[uint8]*axisMove{}
	}
}

// Reset forgets the previous snapshot, for example after a reconnect.
func (d *Detector) Reset() { d.prev = nil; d.pending = nil }

// Feed takes the next snapshot and returns the strongest action it caused:
// start, then next, then default.
func (d *Detector) Feed(s Snapshot) Action {
	d.defaults()
	prev := d.prev
	d.prev = s
	if prev == nil || len(prev) != len(s) {
		// First read, or the pad changed shape: this is the new baseline.
		d.pending = map[uint8]*axisMove{}
		return ActNone
	}
	d.Last = ""
	best := ActNone
	for c, v := range s {
		old, ok := prev[c]
		if !ok {
			continue
		}
		var a Action
		if !c.Axis {
			if old == 0 && v != 0 {
				a = d.Mapping.buttonAction(int(c.Number))
			}
		} else {
			a = d.axis(c.Number, old, v)
		}
		if a != ActNone && stronger(best, a) == a && (best != a || d.Last == "") {
			d.Last = d.Names.Of(c, v)
		}
		best = stronger(best, a)
	}
	return best
}

func (d *Detector) axis(n uint8, old, v int16) Action {
	dz := d.Deadzone
	m := d.pending[n]
	if m == nil {
		if abs(int(v)-int(old)) <= dz {
			return ActNone
		}
		m = &axisMove{from: old}
		d.pending[n] = m
	}
	if abs(int(v)-int(m.from)) <= dz {
		delete(d.pending, n) // back where it started: a spike, or released
		return ActNone
	}
	m.count++
	if m.fired || m.count < d.Hold {
		return ActNone
	}
	m.fired = true
	return d.Mapping.axisAction(int(n), int(v))
}

func stronger(a, b Action) Action {
	// Every SAM function outranks "any other button" (Mute and Favorite
	// were missing here and their buttons did nothing: 2026-12-18).
	rank := func(a Action) int {
		switch a {
		case ActNone:
			return 0
		case ActDefault:
			return 1
		case ActStart:
			return 3
		}
		return 2
	}
	if rank(b) > rank(a) {
		return b
	}
	return a
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// WaitButton polls node until a button goes down and returns its number.
func WaitButton(ctx context.Context, node string, every time.Duration) (int, error) {
	var prev Snapshot
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		s, err := ReadSnapshot(node)
		if err != nil {
			return 0, err
		}
		if prev != nil && len(prev) == len(s) {
			for c, v := range s {
				if !c.Axis && prev[c] == 0 && v != 0 {
					return int(c.Number), nil
				}
			}
		}
		prev = s
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-t.C:
		}
	}
}
