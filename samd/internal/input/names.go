package input

import (
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// Names maps a joystick's button and axis numbers to the kernel's codes
// (JSIOCGBTNMAP, JSIOCGAXMAP), so a press can be shown as "A" or "Start"
// rather than "button 0".
type Names struct {
	Buttons []uint16 // button number -> BTN_* code
	Axes    []uint8  // axis number -> ABS_* code
	// MiSTer is the controller's own MiSTer definition (MisterLabels):
	// Linux code -> the button's name in MiSTer. It wins over the kernel's
	// names, which differ on many pads (a PS3 pad's BTN_SOUTH is MiSTer's B).
	MiSTer map[uint32]string
}

const (
	keyMax    = 0x2ff
	btnMisc   = 0x100
	absCnt    = 0x40
	iocRead   = 2
	jsIocType = 'j'
)

func ior(nr, size uintptr) uintptr {
	return iocRead<<30 | size<<16 | jsIocType<<8 | nr
}

// ControlNames reads the maps of a joystick node; nil if it cannot.
func ControlNames(node string) *Names {
	fd, err := syscall.Open(node, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil
	}
	defer syscall.Close(fd)
	var btn [keyMax - btnMisc + 1]uint16
	var ax [absCnt]uint8
	var nb, na uint8
	n := &Names{}
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), ior(0x12, 1), uintptr(unsafe.Pointer(&nb))); e == 0 { // JSIOCGBUTTONS
		if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), ior(0x34, unsafe.Sizeof(btn)), uintptr(unsafe.Pointer(&btn))); e == 0 {
			n.Buttons = append([]uint16(nil), btn[:nb]...)
		}
	}
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), ior(0x11, 1), uintptr(unsafe.Pointer(&na))); e == 0 { // JSIOCGAXES
		if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), ior(0x32, unsafe.Sizeof(ax)), uintptr(unsafe.Pointer(&ax))); e == 0 {
			n.Axes = append([]uint8(nil), ax[:na]...)
		}
	}
	return n
}

var buttonNames = map[uint16]string{
	0x120: "Trigger", 0x121: "Thumb", 0x122: "Thumb 2", 0x123: "Top", 0x124: "Top 2", 0x125: "Pinkie",
	0x126: "Base", 0x127: "Base 2", 0x128: "Base 3", 0x129: "Base 4", 0x12a: "Base 5", 0x12b: "Base 6",
	0x130: "A", 0x131: "B", 0x132: "C", 0x133: "X", 0x134: "Y", 0x135: "Z",
	0x136: "L", 0x137: "R", 0x138: "L2", 0x139: "R2", 0x13a: "Select", 0x13b: "Start", 0x13c: "Home",
	0x13d: "L3", 0x13e: "R3",
	0x220: "D-pad up", 0x221: "D-pad down", 0x222: "D-pad left", 0x223: "D-pad right",
}

// Of names a control and the way it moved: "A", "Start", "D-pad left",
// "left stick up", or "button 12" / "axis 7 +" when the kernel gives no name.
func (n *Names) Of(c Control, v int16) string {
	if !c.Axis {
		if n != nil && int(c.Number) < len(n.Buttons) {
			if s, ok := n.MiSTer[uint32(n.Buttons[c.Number])]; ok {
				return s
			}
			if s, ok := buttonNames[n.Buttons[c.Number]]; ok {
				return s
			}
		}
		return fmt.Sprintf("button %d", c.Number)
	}
	neg := v < 0
	code := -1
	if n != nil && int(c.Number) < len(n.Axes) {
		code = int(n.Axes[c.Number])
		dir := 1
		if neg {
			dir = 0
		}
		// MiSTer binds an axis half as 0x300 + ABS code*2 + direction
		if s, ok := n.MiSTer[uint32(0x300+code*2+dir)]; ok {
			return s
		}
	}
	pick := func(lo, hi string) string {
		if neg {
			return lo
		}
		return hi
	}
	switch code {
	case 0x00:
		return pick("left stick left", "left stick right")
	case 0x01:
		return pick("left stick up", "left stick down")
	case 0x03:
		return pick("right stick left", "right stick right")
	case 0x04:
		return pick("right stick up", "right stick down")
	case 0x02:
		return "left trigger"
	case 0x05:
		return "right trigger"
	case 0x10:
		return pick("D-pad left", "D-pad right")
	case 0x11:
		return pick("D-pad up", "D-pad down")
	}
	return fmt.Sprintf("axis %d %s", c.Number, pick("-", "+"))
}

// misterSlots are the global v3 map's first twelve slots, as Main's
// controller definition orders them.
var misterSlots = []string{"Right", "Left", "Down", "Up", "A", "B", "X", "Y", "L", "R", "Select", "Start"}

// PadButtonName names a gamepad or joystick button (BTN_TRIGGER to
// BTN_BASE6, BTN_A to BTN_THUMBR) for the menu's
// gamepad setup: as on a PlayStation pad for Sony's (vendor 054c), else
// the kernel's name. "" for anything else (the d-pad, joystick buttons).
func PadButtonName(vendor string, code uint16) string {
	if code >= 0x120 && code <= 0x12b { // a joystick's (many adapters): Trigger, Thumb...
		return buttonNames[code]
	}
	if code < 0x130 || code > 0x13e {
		return ""
	}
	if vendor == "054c" {
		if s, ok := map[uint16]string{0x130: "Cross", 0x131: "Circle", 0x133: "Triangle", 0x134: "Square",
			0x136: "L1", 0x137: "R1", 0x138: "L2", 0x139: "R2", 0x13a: "Select (Create/Share)",
			0x13b: "Start (Options)", 0x13c: "PS", 0x13d: "L3", 0x13e: "R3"}[code]; ok {
			return s
		}
	}
	return buttonNames[code]
}

// MisterButtonLabels are the definition's button names (the d-pad left
// out), in MiSTer's order.
func MisterButtonLabels() []string { return misterSlots[4:] }

// MisterLabels reads the controller's saved MiSTer definition, the global
// map Main writes when the controller is defined in its menu: under
// config/inputs, then config, input_<id>_v4.map (Main since 2026-12) or
// input_<id>_v3.map, whose first 128 bytes are the button slots (Linux
// codes). <id> is Main's id for the device (MisterID): vendor_product, or
// with the device's unique id for adapters Main tells apart that way
// (Arduino, Teensy...). nil when there is no such map.
//
// 2026-12-17: it read only _v3 maps by vendor_product and gave up on
// Arduino-based adapters, so an 8BitDo pad on a low-latency USB adapter
// (2341:8036) got SAM's guess for Start and Select, and its Select stopped
// SAM.
func MisterLabels(root string, d Device) map[uint32]string {
	id := MisterID(d)
	for _, dir := range []string{"/media/fat/config/inputs/", "/media/fat/config/"} {
		for _, v := range []string{"_v4.map", "_v3.map"} {
			b, err := os.ReadFile(root + dir + "input_" + id + v)
			if err != nil {
				continue
			}
			if len(b) < 128 {
				return nil
			}
			m := map[uint32]string{}
			for i, name := range misterSlots {
				code := binary.LittleEndian.Uint32(b[4*i:])
				if code == 0 {
					continue // unassigned
				}
				if _, dup := m[code]; !dup {
					m[code] = name
				}
			}
			return m
		}
	}
	return nil
}

// MisterID is Main's id for a device in its map file names (input.cpp):
// vendor_product; for Arduino, Teensy and a few other adapters with a
// unique id, vendor_product_uniq ('/', ' ', '*', ':' made '_'); for
// 1209:face / 1209:faca, vendor_product_<sum of the name's bytes>.
func MisterID(d Device) string {
	id := d.Vendor + "_" + d.Product
	v, err1 := strconv.ParseUint(d.Vendor, 16, 16)
	p, err2 := strconv.ParseUint(d.Product, 16, 16)
	if err1 != nil || err2 != nil {
		return id
	}
	if specialIdentity(d.Vendor, d.Product) && !(v == 0x1209 && (p == 0xface || p == 0xfaca)) && d.Uniq != "" {
		u := strings.NewReplacer("/", "_", " ", "_", "*", "_", ":", "_").Replace(d.Uniq)
		return id + "_" + u
	}
	if v == 0x1209 && (p == 0xface || p == 0xfaca) {
		sum := 0
		for i := 0; i < len(d.Name); i++ {
			sum += int(d.Name[i])
		}
		return fmt.Sprintf("%s_%d", id, sum)
	}
	return id
}

// NewKey reads a keyboard's hidraw report in the boot layout (modifiers,
// reserved, six key usages; a leading report id is allowed) and names a key
// that went down since held, the keys of the report before. It returns the
// keys now held, or nil when the report is not in that layout (the caller
// then counts it as activity without a name).
func NewKey(r []byte, held []byte) (string, []byte) {
	var keys []byte
	switch len(r) {
	case 8:
		keys = r[2:8]
	case 9:
		keys = r[3:9]
	default:
		return "", nil
	}
	return nameNew(keys, r[len(r)-8], held)
}

// nameNew names the first key in keys that is not in held (or, with none,
// a modifier in mods) and returns the keys now held.
func nameNew(keys []byte, mods byte, held []byte) (string, []byte) {
	now := []byte{}
	name := ""
	for _, u := range keys {
		if u <= 3 { // none, or a rollover error
			continue
		}
		now = append(now, u)
		was := false
		for _, h := range held {
			was = was || h == u
		}
		if !was && name == "" {
			name = usageName(u)
		}
	}
	if name == "" && mods != 0 {
		name = modName(mods)
	}
	return name, now
}

func modName(m byte) string {
	for i, n := range []string{"Ctrl", "Shift", "Alt", "GUI", "Ctrl", "Shift", "Alt", "GUI"} {
		if m&(1<<i) != 0 {
			return n
		}
	}
	return ""
}

func usageName(u byte) string {
	switch {
	case u >= 0x04 && u <= 0x1d:
		return string(rune('A' + u - 0x04))
	case u >= 0x1e && u <= 0x26:
		return string(rune('1' + u - 0x1e))
	case u == 0x27:
		return "0"
	case u >= 0x3a && u <= 0x45:
		return fmt.Sprintf("F%d", u-0x3a+1)
	}
	if s, ok := map[byte]string{
		0x28: "Enter", 0x29: "Esc", 0x2a: "Backspace", 0x2b: "Tab", 0x2c: "Space",
		0x4f: "Right", 0x50: "Left", 0x51: "Down", 0x52: "Up",
		0x49: "Insert", 0x4a: "Home", 0x4b: "Page Up", 0x4c: "Delete", 0x4d: "End", 0x4e: "Page Down",
	}[u]; ok {
		return s
	}
	return fmt.Sprintf("key 0x%02x", u)
}

// specialIdentity: adapters whose definition Main picks by more than the
// vendor and product (the MCP's list).
func specialIdentity(vendor, product string) bool {
	v, err1 := strconv.ParseUint(vendor, 16, 16)
	p, err2 := strconv.ParseUint(product, 16, 16)
	if err1 != nil || err2 != nil {
		return false
	}
	switch {
	case v == 0x2341:
		return true
	case v == 0x16c0 && p>>8 == 4:
		return true
	case v == 0x16d0 && (p == 0x127e || p == 0x1460):
		return true
	case v == 0x1209 && (p == 0x595a || p == 0xface || p == 0xfaca):
		return true
	case v == 0x303a && p == 0x83f7:
		return true
	}
	return false
}
