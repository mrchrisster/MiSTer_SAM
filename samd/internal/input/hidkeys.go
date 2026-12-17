package input

import "os"

// KeyLayout is where a keyboard's reports carry its keys, read from its HID
// report descriptor. Many keyboards do not send the 8-byte boot report on
// their hidraw node: report ids (combo keyboards, wireless receivers), or a
// bitmap of every key (n-key rollover). Without the layout their keys could
// not be named, so any key counted as "any other button" and stopped SAM
// (2026-12-17: a user's keys all stopped SAM).
type KeyLayout struct {
	ids    bool                // reports start with a report id
	fields map[byte][]keyField // report id (0 without ids) -> keyboard fields
}

type keyField struct {
	off, size, count int // in bits, from the report's data (after the id)
	variable         bool
	min              int // usage minimum (array: the first value's usage)
}

// ReadKeyLayout parses a hidraw node's report descriptor from sysfs.
func ReadKeyLayout(sysDescriptor string) *KeyLayout {
	b, err := os.ReadFile(sysDescriptor)
	if err != nil {
		return nil
	}
	return ParseKeyLayout(b)
}

// ParseKeyLayout finds the input fields on the keyboard usage page (7).
// nil when the descriptor has none.
func ParseKeyLayout(d []byte) *KeyLayout {
	type global struct{ page, size, count, id int }
	var g global
	var stack []global
	l := &KeyLayout{fields: map[byte][]keyField{}}
	offs := map[int]int{}
	min, max, usages := -1, -1, []int{}
	found := false
	for i := 0; i < len(d); {
		p := d[i]
		if p == 0xfe { // long item
			if i+1 >= len(d) {
				break
			}
			i += 3 + int(d[i+1])
			continue
		}
		n := int(p & 3)
		if n == 3 {
			n = 4
		}
		if i+1+n > len(d) {
			break
		}
		v := 0
		for k := 0; k < n; k++ {
			v |= int(d[i+1+k]) << (8 * k)
		}
		i += 1 + n
		switch p & 0xfc {
		case 0x04: // usage page
			g.page = v
		case 0x74: // report size
			g.size = v
		case 0x94: // report count
			g.count = v
		case 0x84: // report id
			g.id = v
			l.ids = true
		case 0xa4: // push
			stack = append(stack, g)
		case 0xb4: // pop
			if len(stack) > 0 {
				g, stack = stack[len(stack)-1], stack[:len(stack)-1]
			}
		case 0x08: // usage
			usages = append(usages, v&0xffff)
		case 0x18: // usage minimum
			min = v & 0xffff
		case 0x28: // usage maximum
			max = v & 0xffff
		case 0x80: // input
			if g.page == 7 && v&1 == 0 { // keyboard page, data (not constant)
				f := keyField{off: offs[g.id], size: g.size, count: g.count, variable: v&2 != 0, min: min}
				if f.min < 0 && len(usages) > 0 {
					f.min = usages[0]
				}
				if f.min < 0 {
					f.min = 0
				}
				_ = max
				l.fields[byte(g.id)] = append(l.fields[byte(g.id)], f)
				found = true
			}
			offs[g.id] += g.size * g.count
			fallthrough
		case 0x90, 0xb0, 0xa0, 0xc0: // output, feature, collection, end: locals end
			min, max, usages = -1, -1, usages[:0]
		}
	}
	if !found {
		return nil
	}
	return l
}

// Keys returns the keys held in a report (usages, modifiers left out) and
// the modifier bits (E0-E7). ok is false for a report with no keyboard
// field (another report id: media keys, a mouse).
func (l *KeyLayout) Keys(r []byte) (keys []byte, mods byte, ok bool) {
	id := byte(0)
	if l.ids {
		if len(r) == 0 {
			return nil, 0, false
		}
		id, r = r[0], r[1:]
	}
	fs := l.fields[id]
	if len(fs) == 0 {
		return nil, 0, false
	}
	bit := func(o int) bool { return o/8 < len(r) && r[o/8]&(1<<(o%8)) != 0 }
	val := func(o, n int) int {
		x := 0
		for k := 0; k < n; k++ {
			if bit(o + k) {
				x |= 1 << k
			}
		}
		return x
	}
	add := func(u int) {
		switch {
		case u >= 0xe0 && u <= 0xe7:
			mods |= 1 << (u - 0xe0)
		case u > 3 && u < 0xe0:
			keys = append(keys, byte(u))
		}
	}
	for _, f := range fs {
		for k := 0; k < f.count; k++ {
			if f.variable {
				if val(f.off+k*f.size, f.size) != 0 {
					add(f.min + k)
				}
			} else if v := val(f.off+k*f.size, f.size); v != 0 {
				add(f.min + v)
			}
		}
	}
	return keys, mods, true
}

// NewKey is NewKey for a keyboard whose layout is known.
func (l *KeyLayout) NewKey(r []byte, held []byte) (string, []byte) {
	keys, mods, ok := l.Keys(r)
	if !ok {
		return "", nil
	}
	return nameNew(keys, mods, held)
}
