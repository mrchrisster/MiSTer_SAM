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

	// Now is the clock (tests); nil means time.Now. Noisy, after a Feed,
	// names a button that has just been found pressing on its own.
	Now   func() time.Time
	Noisy string

	prev    Snapshot
	pending map[uint8]*axisMove
	presses map[uint8][]time.Time // each button's recent presses
	noisy   map[uint8]bool        // buttons pressing on their own: ignored
	other   time.Time             // the last change on any other control
}

// A button that presses NoisyPresses times within NoisyWindow while no
// other control of the pad is used is faulty (a worn or bouncing contact:
// Christoph's PS3 pad pressed Y ~40 times in two minutes, which stopped
// SAM and reset its countdown for good). It is ignored until another
// button or a stick of that pad is used: a person moves more than one
// control.
const (
	NoisyPresses = 10
	NoisyWindow  = time.Minute
)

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
func (d *Detector) Reset() { d.prev = nil; d.pending = nil; d.presses = nil; d.noisy = nil }

func (d *Detector) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// press notes a press of button n and reports whether it counts: false
// for a button found pressing on its own.
func (d *Detector) press(n uint8, c Control, v int16) bool {
	if d.noisy[n] {
		return false
	}
	now := d.now()
	if d.presses == nil {
		d.presses = map[uint8][]time.Time{}
	}
	var keep []time.Time
	for _, t := range d.presses[n] {
		if now.Sub(t) < NoisyWindow && t.After(d.other) {
			keep = append(keep, t)
		}
	}
	keep = append(keep, now)
	d.presses[n] = keep
	if len(keep) >= NoisyPresses {
		if d.noisy == nil {
			d.noisy = map[uint8]bool{}
		}
		d.noisy[n] = true
		delete(d.presses, n)
		d.Noisy = d.Names.Of(c, v)
		return false
	}
	return true
}

// used notes a person using the pad: a control other than one button
// changed. Every button found noisy counts again.
func (d *Detector) used(except uint8, button bool) {
	d.other = d.now()
	for n := range d.noisy {
		if !button || n != except {
			delete(d.noisy, n)
		}
	}
}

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
	d.Last, d.Noisy = "", ""
	best := ActNone
	// Which buttons changed this read: a press of a second one, or one
	// together with a stick, is a person.
	var changed []uint8
	for c, v := range s {
		if old, ok := prev[c]; ok && !c.Axis && old == 0 && v != 0 {
			changed = append(changed, c.Number)
		}
	}
	for c, v := range s {
		old, ok := prev[c]
		if !ok {
			continue
		}
		var a Action
		if !c.Axis {
			if old == 0 && v != 0 {
				if len(changed) > 1 || d.noisyOther(c.Number) {
					d.used(c.Number, true)
				}
				if d.press(c.Number, c, v) {
					a = d.Mapping.buttonAction(int(c.Number))
				}
			}
		} else {
			a = d.axis(c.Number, old, v)
			if a != ActNone {
				d.used(0, false)
			}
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

// noisyOther: a press of a button other than the noisy ones is a person
// using the pad.
func (d *Detector) noisyOther(n uint8) bool {
	if len(d.noisy) == 0 || d.noisy[n] {
		return false
	}
	return true
}

func stronger(a, b Action) Action {
	rank := map[Action]int{ActNone: 0, ActDefault: 1, ActNext: 2, ActPrev: 2, ActStart: 3}
	if rank[b] > rank[a] {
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
