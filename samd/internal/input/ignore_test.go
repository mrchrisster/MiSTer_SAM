package input

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A GUN4IR as the kernel lists it: one HID interface with a mouse, a
// keyboard and a joystick part (shared Phys, so one hidraw node), next to
// a real mouse and a USB pad that the user puts on the ignore list.
const gunDevices = procDevices + `
I: Bus=0003 Vendor=2341 Product=8046 Version=0101
N: Name="GUN4IR Pro Micro P1 Mouse"
P: Phys=usb-ffb40000.usb-1.3/input2
S: Sysfs=/devices/platform/soc/ffb40000.usb/usb1/1-1/1-1.3/1-1.3:1.2/0003:2341:8046.0008/input/input10
H: Handlers=mouse0 event7
B: KEY=1f0000 0 0 0 0

I: Bus=0003 Vendor=2341 Product=8046 Version=0101
N: Name="GUN4IR Pro Micro P1 Keyboard"
P: Phys=usb-ffb40000.usb-1.3/input2
S: Sysfs=/devices/platform/soc/ffb40000.usb/usb1/1-1/1-1.3/1-1.3:1.2/0003:2341:8046.0008/input/input11
H: Handlers=sysrq kbd leds event8
B: KEY=1000000000007 ff9f207ac14057ff febeffdfffefffff fffffffffffffffe

I: Bus=0003 Vendor=2341 Product=8046 Version=0101
N: Name="GUN4IR Pro Micro P1"
P: Phys=usb-ffb40000.usb-1.3/input2
S: Sysfs=/devices/platform/soc/ffb40000.usb/usb1/1-1/1-1.3/1-1.3:1.2/0003:2341:8046.0008/input/input12
H: Handlers=event9 js4
B: KEY=ffff0000 0 0 0 0

I: Bus=0003 Vendor=046d Product=c077 Version=0111
N: Name="Logitech USB Optical Mouse"
P: Phys=usb-ffb40000.usb-1.4/input0
S: Sysfs=/devices/platform/soc/ffb40000.usb/usb1/1-1/1-1.4/1-1.4:1.0/0003:046D:C077.0009/input/input13
H: Handlers=mouse1 event10
B: KEY=1f0000 0 0 0 0

I: Bus=0003 Vendor=0f0d Product=00c1 Version=0111
N: Name="HORI Fighting Stick"
P: Phys=usb-ffb40000.usb-1.5/input0
S: Sysfs=/devices/platform/soc/ffb40000.usb/usb1/1-1/1-1.5/1-1.5:1.0/0003:0F0D:00C1.000a/input/input14
H: Handlers=event11 js5
B: KEY=ffff0000 0 0 0 0
`

func TestNormID(t *testing.T) {
	for in, want := range map[string]string{
		"2341_8046": "2341_8046", "2341:8046": "2341_8046", "0x2341:0x8046": "2341_8046",
		"2341:8046 ": "2341_8046", "F0D_C1": "0f0d_00c1",
		"": "", "2341": "", "2341_80461": "", "zz_8046": "", "2341_": "",
	} {
		if got := NormID(in); got != want {
			t.Errorf("NormID(%q) = %q, want %q", in, got, want)
		}
	}
	ig := ParseIgnore(`0f0d:00c1, 1234_5678;abcd_ef01  junk`)
	if got := strings.Join(ig.IDs(), " "); got != "0f0d_00c1 1234_5678 abcd_ef01" {
		t.Errorf("IDs = %q", got)
	}
}

func TestLightGun(t *testing.T) {
	for _, c := range []struct {
		d    Device
		want bool
	}{
		{Device{Vendor: "2341", Product: "8046", Name: "Arduino LLC"}, true},
		{Device{Vendor: "2341", Product: "8042"}, true},
		{Device{Vendor: "2341", Product: "8049"}, true},
		{Device{Vendor: "2341", Product: "8036", Name: "Arduino Leonardo"}, false},
		{Device{Vendor: "2341", Product: "804a"}, false},
		{Device{Vendor: "1209", Product: "0001", Name: "My gun4ir clone"}, true},
		{Device{Vendor: "054c", Product: "0ce6", Name: "Wireless Controller"}, false},
	} {
		if got := c.d.LightGun(); got != c.want {
			t.Errorf("%+v: LightGun = %v", c.d, got)
		}
	}
}

func TestIgnoreSkipsGunAndListed(t *testing.T) {
	devs := ParseDevices(strings.NewReader(gunDevices))
	nodes := func(ig Ignore) string {
		var n []string
		for _, p := range Pads(devs, ig) {
			n = append(n, p.Node)
		}
		return strings.Join(n, " ")
	}
	// The gun's joystick is never read; the stick is until it is listed.
	if got := nodes(Ignore{}); got != "/dev/input/js0 /dev/input/js3 /dev/input/js5" {
		t.Errorf("pads = %q", got)
	}
	if got := nodes(ParseIgnore("0f0d:00c1")); got != "/dev/input/js0 /dev/input/js3" {
		t.Errorf("pads with the stick ignored = %q", got)
	}

	// The gun's keyboard part shares the gun's hidraw node: not watched.
	root := t.TempDir()
	mk := func(name, phys string) {
		dir := filepath.Join(root, "sys/class/hidraw", name, "device")
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "uevent"), []byte("HID_PHYS="+phys+"\n"), 0o644)
	}
	mk("hidraw1", "usb-ffb40000.usb-1.2/input0") // the keyboard
	mk("hidraw3", "usb-ffb40000.usb-1.3/input2") // the gun
	if got := (Paths{root}).KeyboardHidraw(devs, Ignore{}); strings.Join(got, " ") != "/dev/hidraw1" {
		t.Errorf("keyboards = %v", got)
	}

	// A skipped mouse: read each other mouse on its own node.
	if got := Mice(devs, Ignore{}); strings.Join(got, " ") != "/dev/input/mouse1" {
		t.Errorf("mice with a gun = %v", got)
	}
	plain := ParseDevices(strings.NewReader(procDevices + `
I: Bus=0003 Vendor=046d Product=c077 Version=0111
N: Name="Logitech USB Optical Mouse"
S: Sysfs=/devices/platform/soc/x/input/input13
H: Handlers=mouse1 event10
`))
	if got := Mice(plain, Ignore{}); strings.Join(got, " ") != "/dev/input/mice" {
		t.Errorf("mice without a gun = %v", got)
	}
	if got := Mice(plain, ParseIgnore("046d_c077")); len(got) != 0 {
		t.Errorf("mice with the only mouse ignored = %v", got)
	}
}

func TestList(t *testing.T) {
	devs := ParseDevices(strings.NewReader(gunDevices))
	var lines []string
	for _, l := range List(devs, ParseIgnore("0f0d_00c1 dead_beef")) {
		lines = append(lines, l.ID+"|"+l.Skip+"|"+strings.Join(l.Kinds, ",")+"|"+l.Name)
	}
	want := []string{
		"054c_0ce6||pad|Sony Interactive Entertainment Wireless Controller",
		"046d_c31c||keyboard|Logitech USB Keyboard",
		"057e_2009||pad|Pro Controller",
		"2341_8046|light gun|mouse,keyboard,pad|GUN4IR Pro Micro P1",
		"046d_c077||mouse|Logitech USB Optical Mouse",
		"0f0d_00c1|listed|pad|HORI Fighting Stick",
		"dead_beef|listed||(not connected)",
	}
	if got := strings.Join(lines, "\n"); got != strings.Join(want, "\n") {
		t.Errorf("List:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
}
