package input

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const procDevices = `I: Bus=0003 Vendor=054c Product=0ce6 Version=8111
N: Name="Sony Interactive Entertainment Wireless Controller"
P: Phys=usb-ffb40000.usb-1.1/input3
S: Sysfs=/devices/platform/soc/ffb40000.usb/usb1/1-1/1-1.1/1-1.1:1.3/0003:054C:0CE6.0001/input/input2
U: Uniq=
H: Handlers=event2 js0
B: PROP=0
B: EV=20001b
B: KEY=7fdb000000000000 0 0 0 0

I: Bus=0003 Vendor=054c Product=0ce6 Version=8111
N: Name="Sony Interactive Entertainment Wireless Controller Motion Sensors"
P: Phys=usb-ffb40000.usb-1.1/input3
S: Sysfs=/devices/platform/soc/ffb40000.usb/usb1/1-1/1-1.1/1-1.1:1.3/0003:054C:0CE6.0001/input/input3
H: Handlers=event3 js1
B: EV=19

I: Bus=0003 Vendor=046d Product=c31c Version=0110
N: Name="Logitech USB Keyboard"
P: Phys=usb-ffb40000.usb-1.2/input0
S: Sysfs=/devices/platform/soc/ffb40000.usb/usb1/1-1/1-1.2/1-1.2:1.0/0003:046D:C31C.0002/input/input4
H: Handlers=sysrq kbd leds event4
B: EV=120013
B: KEY=1000000000007 ff9f207ac14057ff febeffdfffefffff fffffffffffffffe

I: Bus=0006 Vendor=1234 Product=5678 Version=0001
N: Name="MiSTer virtual input"
P: Phys=
S: Sysfs=/devices/virtual/input/input5
H: Handlers=sysrq kbd event5 js2
B: KEY=1000000000007 ff9f207ac14057ff febeffdfffefffff fffffffffffffffe

I: Bus=0005 Vendor=057e Product=2009 Version=8001
N: Name="Pro Controller"
P: Phys=00:1a:7d:da:71:13
S: Sysfs=/devices/virtual/misc/uhid/0005:057E:2009.0007/input/input9
H: Handlers=event6 js3
B: KEY=ffff0000 0 0 0 0
`

func TestParseDevicesAndClassify(t *testing.T) {
	devs := ParseDevices(strings.NewReader(procDevices))
	if len(devs) != 5 {
		t.Fatalf("got %d devices", len(devs))
	}
	if devs[0].ID() != "054c_0ce6" || devs[0].Handler("js") != "js0" || devs[0].Handler("event") != "event2" {
		t.Errorf("pad: %+v", devs[0])
	}
	if !devs[1].MotionSensor() || devs[0].MotionSensor() {
		t.Error("motion sensor")
	}
	if !devs[2].Keyboard() || devs[0].Keyboard() || devs[4].Keyboard() {
		t.Error("keyboard detection")
	}
	if !devs[3].Virtual() || devs[4].Virtual() || devs[0].Virtual() {
		t.Error("virtual: uinput is virtual, a Bluetooth uhid pad is not")
	}
	pads := Pads(devs)
	var nodes []string
	for _, p := range pads {
		nodes = append(nodes, p.Node)
	}
	if strings.Join(nodes, " ") != "/dev/input/js0 /dev/input/js3" {
		t.Errorf("pads = %v", nodes)
	}
	if d, ok := DeviceForNode(devs, "/dev/input/js3"); !ok || d.Name != "Pro Controller" {
		t.Error("DeviceForNode")
	}
}

func TestKeyboardHidraw(t *testing.T) {
	root := t.TempDir()
	mk := func(name, phys string) {
		dir := filepath.Join(root, "sys/class/hidraw", name, "device")
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "uevent"), []byte("DRIVER=hid-generic\nHID_ID=0003:0000046D:0000C31C\nHID_PHYS="+phys+"\n"), 0o644)
	}
	mk("hidraw0", "usb-ffb40000.usb-1.1/input3") // the pad
	mk("hidraw1", "usb-ffb40000.usb-1.2/input0") // the keyboard
	mk("hidraw2", "usb-ffb40000.usb-1.2/input1") // the keyboard's media keys
	got := Paths{root}.KeyboardHidraw(ParseDevices(strings.NewReader(procDevices)))
	if strings.Join(got, " ") != "/dev/hidraw1" {
		t.Errorf("got %v", got)
	}
}

func ev(value int16, typ, num uint8) []byte {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint32(b, 1234)
	binary.LittleEndian.PutUint16(b[4:], uint16(value))
	b[6], b[7] = typ, num
	return b
}

// snap builds the init records joydev sends on open: buttons then axes.
func snap(buttons []int16, axes []int16) []byte {
	var out []byte
	for i, v := range buttons {
		out = append(out, ev(v, jsButton|jsInit, uint8(i))...)
	}
	for i, v := range axes {
		out = append(out, ev(v, jsAxis|jsInit, uint8(i))...)
	}
	return out
}

func TestReadSnapshotFromFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "js0")
	os.WriteFile(p, snap([]int16{0, 1}, []int16{-32767}), 0o644)
	s, err := ReadSnapshot(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(s) != 3 || s[Control{false, 1}] != 1 || s[Control{true, 0}] != -32767 {
		t.Errorf("%v", s)
	}
	if _, err := ReadSnapshot(p + "x"); err != ErrGone {
		t.Errorf("missing node: %v", err)
	}
}

func feed(d *Detector, buttons, axes []int16) Action {
	return d.Feed(ParseSnapshot(snap(buttons, axes)))
}

func TestDetectorButtons(t *testing.T) {
	m := DefaultMappings().For("x") // start 9, next 8
	d := &Detector{Mapping: m}
	b := make([]int16, 12)
	ax := []int16{0, 0}
	if a := feed(d, b, ax); a != ActNone {
		t.Fatalf("baseline fired %q", a)
	}
	b[9] = 1
	if a := feed(d, b, ax); a != ActStart {
		t.Errorf("start: %q", a)
	}
	if a := feed(d, b, ax); a != ActNone {
		t.Errorf("held button fired again: %q", a)
	}
	b[9] = 0
	if a := feed(d, b, ax); a != ActNone {
		t.Errorf("release fired: %q", a)
	}
	b[8] = 1
	if a := feed(d, b, ax); a != ActNext {
		t.Errorf("next: %q", a)
	}
	b[8], b[0] = 0, 1
	if a := feed(d, b, ax); a != ActDefault {
		t.Errorf("other button: %q", a)
	}
	b[0], b[1], b[9] = 0, 1, 1
	if a := feed(d, b, ax); a != ActStart {
		t.Errorf("start must win over default: %q", a)
	}
}

func TestDetectorButtonHeldAtStart(t *testing.T) {
	d := &Detector{Mapping: DefaultMappings().For("")}
	b := make([]int16, 10)
	b[9] = 1 // held when SAM started watching
	feed(d, b, nil)
	if a := feed(d, b, nil); a != ActNone {
		t.Errorf("a button already down must not fire: %q", a)
	}
}

func TestDetectorAxisHoldAndDrift(t *testing.T) {
	d := &Detector{Mapping: DefaultMappings().For("")}
	b := make([]int16, 2)
	feed(d, b, []int16{0, -32767}) // axis 1 is a trigger resting at one end
	// Slow drift never fires.
	for v := int16(0); v < 12000; v += 1500 {
		if a := feed(d, b, []int16{v, -32767}); a != ActNone {
			t.Fatalf("drift to %d fired", v)
		}
	}
	// A one-read spike does not fire.
	feed(d, b, []int16{12000, -32767})
	if a := feed(d, b, []int16{32767, -32767}); a != ActNone {
		t.Fatal("first read of a push fired before the hold time")
	}
	if a := feed(d, b, []int16{12000, -32767}); a != ActNone {
		t.Fatal("spike fired")
	}
	// A held push fires once.
	if a := feed(d, b, []int16{-32767, -32767}); a != ActNone {
		t.Fatal("fired too early")
	}
	if a := feed(d, b, []int16{-32767, -32767}); a != ActDefault {
		t.Fatalf("held push: %q", a)
	}
	if a := feed(d, b, []int16{-32767, -32767}); a != ActNone {
		t.Fatal("fired twice for one push")
	}
	// Release, then push again: fires again.
	feed(d, b, []int16{12000, -32767})
	feed(d, b, []int16{32767, -32767})
	if a := feed(d, b, []int16{32767, -32767}); a != ActDefault {
		t.Fatalf("second push: %q", a)
	}
	// Pulling the resting trigger counts as input.
	feed(d, b, []int16{32767, 32767})
	if a := feed(d, b, []int16{32767, 32767}); a != ActDefault {
		t.Fatalf("trigger pull: %q", a)
	}
}

func TestDetectorShapeChangeIsBaseline(t *testing.T) {
	d := &Detector{Mapping: DefaultMappings().For("")}
	feed(d, make([]int16, 4), nil)
	b := make([]int16, 6)
	b[5] = 1
	if a := feed(d, b, nil); a != ActNone {
		t.Errorf("new shape fired: %q", a)
	}
}

func TestMappings(t *testing.T) {
	m, err := ParseMappings([]byte(`{
	  "054c_0ce6": {"name": "DualSense", "button": {"start": 10, "next": 9}, "axis": {}},
	  "aaaa_bbbb": {"button": {"start": 1}, "axis": {"next": 5}},
	  "cccc_dddd": {"button": {}, "axis": {"next": {"code": 7, "value": 32767}}}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if m.For("054c_0ce6").buttonAction(10) != ActStart || m.For("054c_0ce6").buttonAction(9) != ActNext {
		t.Error("DualSense buttons")
	}
	if m.For("unknown").buttonAction(9) != ActStart {
		t.Error("missing default must be filled in")
	}
	if m.For("aaaa_bbbb").axisAction(5, -100) != ActNext || m.For("aaaa_bbbb").axisAction(4, 100) != ActDefault {
		t.Error("plain axis rule")
	}
	c := m.For("cccc_dddd")
	if c.axisAction(7, 32767) != ActNext || c.axisAction(7, -32767) != ActDefault {
		t.Error("axis rule with value")
	}
}

func TestLoadMappingsPrefersCustom(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "sam_controllers.json"), []byte(`{"default":{"button":{"start":9}}}`), 0o644)
	m, _ := LoadMappings(dir)
	if m.For("").buttonAction(9) != ActStart {
		t.Error("shipped file")
	}
	os.WriteFile(filepath.Join(dir, "sam_controllers.custom.json"), []byte(`{"default":{"button":{"start":3}}}`), 0o644)
	m, _ = LoadMappings(dir)
	if m.For("").buttonAction(3) != ActStart {
		t.Error("custom file must win")
	}
}

func TestShippedControllersFile(t *testing.T) {
	m, err := LoadMappings("../../../.MiSTer_SAM")
	if err != nil {
		t.Fatal(err)
	}
	if m.For("054c_0ce6").buttonAction(10) != ActStart {
		t.Error("shipped DualSense start button")
	}
}

func TestWaitButton(t *testing.T) {
	p := filepath.Join(t.TempDir(), "js0")
	os.WriteFile(p, snap(make([]int16, 12), nil), 0o644)
	go func() {
		time.Sleep(50 * time.Millisecond)
		b := make([]int16, 12)
		b[7] = 1
		os.WriteFile(p+".tmp", snap(b, nil), 0o644)
		os.Rename(p+".tmp", p)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	n, err := WaitButton(ctx, p, 5*time.Millisecond)
	if err != nil || n != 7 {
		t.Fatal(n, err)
	}
}

func TestOnlyTheTestPadPassesAsReal(t *testing.T) {
	pad := Device{Name: TestPadName, Sysfs: "/devices/virtual/input/input9"}
	other := Device{Name: "uinput kbd", Sysfs: "/devices/virtual/input/input8"}
	if !pad.Virtual() || !other.Virtual() {
		t.Fatal("software devices seen as real without SAMD_TEST_PAD")
	}
	TestVirtualPads = true
	defer func() { TestVirtualPads = false }()
	if pad.Virtual() || !other.Virtual() {
		t.Fatal("SAMD_TEST_PAD lets the wrong devices through")
	}
}

func TestDetectorPrevButton(t *testing.T) {
	m, _ := ParseMappings([]byte(`{"default":{"name":"x","button":{"start":9,"next":8,"prev":4}}}`))
	d := &Detector{Mapping: m.For("x")}
	b := make([]int16, 12)
	ax := []int16{0, 0}
	feed(d, b, ax)
	b[4] = 1
	if a := feed(d, b, ax); a != ActPrev || a.ActivityText() != "Prev" {
		t.Fatalf("prev: %q", a)
	}
}

// Christoph's PS3 pad pressed Y on its own every few seconds: after
// NoisyPresses presses with nothing else used it is ignored; another
// button brings it back, and other buttons always count.
func TestNoisyButtonIgnoredUntilThePadIsUsed(t *testing.T) {
	now := time.Unix(1000, 0)
	d := &Detector{Mapping: Mapping{}, Now: func() time.Time { return now }}
	snap := func(y, a int16) Snapshot {
		return Snapshot{{false, 3}: y, {false, 0}: a, {true, 0}: 0}
	}
	d.Feed(snap(0, 0))
	counted := 0
	press := func(y, a int16) Action {
		act := d.Feed(snap(y, a))
		now = now.Add(2 * time.Second)
		return act
	}
	for i := 0; i < 30; i++ {
		if press(1, 0) != ActNone {
			counted++
		}
		press(0, 0)
	}
	if counted != NoisyPresses-1 {
		t.Fatalf("%d phantom presses counted, want %d", counted, NoisyPresses-1)
	}
	if a := press(0, 1); a == ActNone {
		t.Fatal("another button was ignored")
	}
	press(0, 0)
	if a := press(1, 0); a == ActNone {
		t.Fatal("Y still ignored after the pad was used")
	}
}

// Presses spread out (a person pressing now and then) never mark a button.
func TestSlowPressesStayCounted(t *testing.T) {
	now := time.Unix(1000, 0)
	d := &Detector{Mapping: Mapping{}, Now: func() time.Time { return now }}
	d.Feed(Snapshot{{false, 3}: 0})
	for i := 0; i < 40; i++ {
		if d.Feed(Snapshot{{false, 3}: 1}) == ActNone {
			t.Fatalf("press %d ignored", i)
		}
		d.Feed(Snapshot{{false, 3}: 0})
		now = now.Add(7 * time.Second)
	}
}
