package daemon

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// MiSTer's global volume, as Main keeps it: Volume.dat's low three bits are
// the attenuation (0 loudest, 7 quietest), 0x10 the mute bit. MiSTer_cmd's
// "volume N" sets level N, 0 quietest to 7 loudest, and leaves the mute
// alone (Main's input.cpp: set_volume(0x40 | N)).

// volume is the level now. Main saves Volume.dat a moment after a change,
// and not at all while SAM's mute binds a RAM copy over it, so a level the
// controller set stands for that long.
func (d *Daemon) volume() (int, bool) {
	level, _, ok := d.volumeState()
	return level, ok
}

// volumeState is the level and whether the global mute is on (Main's own,
// or SAM's mute=yes).
func (d *Daemon) volumeState() (level int, off, ok bool) {
	b, err := os.ReadFile(d.j(ConfigDir + "/Volume.dat"))
	switch {
	case err != nil:
		ok = false
	case len(b) == 0:
		level, ok = 7, true // no file: Main's default, full volume
	default:
		level, off, ok = 7-int(b[0]&7), b[0]&0x10 != 0, true
	}
	d.vmu.Lock()
	defer d.vmu.Unlock()
	if !d.volAt.IsZero() && (time.Since(d.volAt) < 3*time.Second || d.audio().Muted()) {
		level, ok = d.vol, true
	}
	return level, off, ok
}

// setVolume sets the level: "up", "down" or 0-7.
func (d *Daemon) setVolume(arg string) (int, error) {
	cur, ok := d.volume()
	n := cur
	switch arg {
	case "up", "+":
		n++
	case "down", "-":
		n--
	default:
		v, err := strconv.Atoi(arg)
		if err != nil {
			return cur, fmt.Errorf("volume: up, down or 0 to 7, not %q", arg)
		}
		n, ok = v, true
	}
	if !ok {
		return 0, fmt.Errorf("volume: can't read the current volume")
	}
	n = max(0, min(7, n))
	if err := d.o.Cmd.Send(fmt.Sprintf("volume %d", n)); err != nil {
		return cur, err
	}
	d.vmu.Lock()
	d.vol, d.volAt = n, time.Now()
	d.vmu.Unlock()
	return n, nil
}
