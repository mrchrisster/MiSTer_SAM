// Package input finds SAM's input devices and turns their state into
// actions without reading evdev event streams, which MiSTer Main grabs.
package input

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Device is one block of /proc/bus/input/devices.
type Device struct {
	Bus, Vendor, Product string // lowercase hex, as the kernel prints them
	Name                 string
	Phys                 string
	Sysfs                string
	Uniq                 string // the kernel's unique id (U: Uniq=): Main names some adapters' maps with it
	Handlers             []string
	KeyBits              []uint64 // KEY= bitmap, lowest word first
}

// ID is the vendor_product key used by sam_controllers.json.
func (d Device) ID() string {
	if d.Vendor == "" || d.Product == "" {
		return ""
	}
	return d.Vendor + "_" + d.Product
}

// Handler returns the first handler starting with prefix, such as "js".
func (d Device) Handler(prefix string) string {
	for _, h := range d.Handlers {
		if strings.HasPrefix(h, prefix) {
			if _, err := strconv.Atoi(h[len(prefix):]); err == nil {
				return h
			}
		}
	}
	return ""
}

// Virtual is true for devices created in software, such as uinput keyboards
// that SAM or other tools use to press keys. Bluetooth pads also live under
// /devices/virtual (through uhid) but are physical, so they are kept.
func (d Device) Virtual() bool {
	if TestVirtualPads && d.Name == TestPadName {
		return false
	}
	return strings.HasPrefix(d.Sysfs, "/devices/virtual/") && !strings.Contains(d.Sysfs, "/uhid/")
}

// TestVirtualPads lets one software pad, named TestPadName, count as a
// real controller: for testing SAM's input on a MiSTer with no pad at hand
// (samd daemon with SAMD_TEST_PAD=1). Never set in normal use.
var TestVirtualPads = os.Getenv("SAMD_TEST_PAD") == "1"

// TestPadName is the software pad TestVirtualPads accepts.
const TestPadName = "SAM Test Pad"

// MotionSensor is true for the accelerometer half of Sony pads, which
// reports constant small changes and would keep SAM from ever starting.
func (d Device) MotionSensor() bool {
	return strings.Contains(strings.ToLower(d.Name), "motion sensors")
}

// Keyboard follows udev's rule: a device with all of keys 1 to 31 (Esc,
// digits and the top letter rows) is a keyboard.
func (d Device) Keyboard() bool {
	if len(d.KeyBits) == 0 {
		return false
	}
	return uint32(d.KeyBits[0])&0xFFFFFFFE == 0xFFFFFFFE
}

// ParseDevices reads the format of /proc/bus/input/devices.
func ParseDevices(r io.Reader) []Device {
	var out []Device
	var cur *Device
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 64*1024), 1024*1024)
	for s.Scan() {
		line := s.Text()
		if len(line) < 3 || line[1] != ':' {
			if cur != nil {
				out = append(out, *cur)
				cur = nil
			}
			continue
		}
		if cur == nil {
			cur = &Device{}
		}
		body := strings.TrimSpace(line[3:])
		switch line[0] {
		case 'I':
			for _, f := range strings.Fields(body) {
				k, v, _ := strings.Cut(f, "=")
				switch k {
				case "Bus":
					cur.Bus = strings.ToLower(v)
				case "Vendor":
					cur.Vendor = strings.ToLower(v)
				case "Product":
					cur.Product = strings.ToLower(v)
				}
			}
		case 'N':
			cur.Name = strings.Trim(strings.TrimPrefix(body, "Name="), `"`)
		case 'P':
			cur.Phys = strings.TrimPrefix(body, "Phys=")
		case 'S':
			cur.Sysfs = strings.TrimPrefix(body, "Sysfs=")
		case 'U':
			cur.Uniq = strings.TrimPrefix(body, "Uniq=")
		case 'H':
			cur.Handlers = strings.Fields(strings.TrimPrefix(body, "Handlers="))
		case 'B':
			if v, ok := strings.CutPrefix(body, "KEY="); ok {
				words := strings.Fields(v)
				for i := len(words) - 1; i >= 0; i-- {
					n, _ := strconv.ParseUint(words[i], 16, 64)
					cur.KeyBits = append(cur.KeyBits, n)
				}
			}
		}
	}
	if cur != nil {
		out = append(out, *cur)
	}
	return out
}

// Paths lets tests point the scanner at a fake system. Root is prepended to
// every absolute path; it is "" on a MiSTer.
type Paths struct{ Root string }

func (p Paths) J(path string) string { return filepath.Join(p.Root, path) }

// LoadDevices reads /proc/bus/input/devices.
func (p Paths) LoadDevices() ([]Device, error) {
	f, err := os.Open(p.J("/proc/bus/input/devices"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ParseDevices(f), nil
}

// Pad is a gamepad SAM watches through its joydev node.
type Pad struct {
	Node   string // /dev/input/jsN
	Device Device
}

// Pads returns the joysticks to watch, skipping motion sensors, software
// devices and the ones ig skips (light guns, the ini's ignore list).
func Pads(devs []Device, ig Ignore) []Pad {
	var out []Pad
	for _, d := range devs {
		js := d.Handler("js")
		if js == "" || d.MotionSensor() || d.Virtual() || ig.Skips(d) {
			continue
		}
		out = append(out, Pad{Node: "/dev/input/" + js, Device: d})
	}
	return out
}

// KeyboardHidraw returns the /dev/hidrawN nodes that belong to physical
// keyboards, matched through the HID_PHYS the hidraw node reports. A
// keyboard ig skips is left out: a light gun's keyboard shares its HID
// node with the gun's aim, which would read as constant typing.
func (p Paths) KeyboardHidraw(devs []Device, ig Ignore) []string {
	phys := map[string]bool{}
	for _, d := range devs {
		if d.Keyboard() && !d.Virtual() && !ig.Skips(d) && d.Phys != "" {
			phys[d.Phys] = true
		}
	}
	if len(phys) == 0 {
		return nil
	}
	entries, _ := os.ReadDir(p.J("/sys/class/hidraw"))
	var out []string
	for _, e := range entries {
		b, err := os.ReadFile(p.J("/sys/class/hidraw/" + e.Name() + "/device/uevent"))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(line, "HID_PHYS="); ok && phys[strings.Trim(v, `"`)] {
				out = append(out, "/dev/"+e.Name())
				break
			}
		}
	}
	return out
}

// Mice returns the node to read for mouse input. Normally that is
// /dev/input/mice, every mouse at once; when ig skips a device that is a
// mouse (a light gun aims as one), it is each other physical mouse's own
// /dev/input/mouseN instead, which may be none.
func Mice(devs []Device, ig Ignore) []string {
	skip := false
	var own []string
	for _, d := range devs {
		m := d.Handler("mouse")
		if m == "" {
			continue
		}
		if ig.Skips(d) {
			skip = true
			continue
		}
		if !d.Virtual() {
			own = append(own, "/dev/input/"+m)
		}
	}
	if !skip {
		return []string{"/dev/input/mice"}
	}
	return own
}

// DeviceForNode finds the device that owns a node name such as "js0".
func DeviceForNode(devs []Device, node string) (Device, bool) {
	base := filepath.Base(node)
	for _, d := range devs {
		for _, h := range d.Handlers {
			if h == base {
				return d, true
			}
		}
	}
	return Device{}, false
}
