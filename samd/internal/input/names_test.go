package input

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// MiSTer's own definition names a button first (a PS3 pad's BTN_SOUTH is
// its B), then the kernel's code, then the bare number; never a guess.
func TestButtonNames(t *testing.T) {
	root := t.TempDir()
	m := make([]byte, 128)
	binary.LittleEndian.PutUint32(m[4*5:], 0x130)              // B = BTN_SOUTH
	binary.LittleEndian.PutUint32(m[4*10:], 0x13a)             // Select
	binary.LittleEndian.PutUint32(m[4*1:], uint32(0x300+16*2)) // Left = hat X negative
	os.MkdirAll(filepath.Join(root, "media/fat/config/inputs"), 0o755)
	os.WriteFile(filepath.Join(root, "media/fat/config/inputs/input_054c_0268_v3.map"), m, 0o644)
	n := &Names{Buttons: []uint16{0x130, 0x131, 0x13a, 0x2c0}, Axes: []uint8{0, 1, 0x10}}
	n.MiSTer = MisterLabels(root, Device{Vendor: "054c", Product: "0268"})
	for _, c := range []struct {
		c    Control
		v    int16
		want string
	}{
		{Control{false, 0}, 1, "B"},
		{Control{false, 1}, 1, "B"}, // the kernel's name when MiSTer has none for it: BTN_EAST
		{Control{false, 2}, 1, "Select"},
		{Control{false, 3}, 1, "button 3"},
		{Control{false, 9}, 1, "button 9"},
		{Control{true, 2}, -32767, "Left"},
		{Control{true, 2}, 32767, "D-pad right"},
		{Control{true, 1}, -32767, "left stick up"},
	} {
		if got := n.Of(c.c, c.v); got != c.want {
			t.Errorf("%+v %d: %q, want %q", c.c, c.v, got, c.want)
		}
	}
	// An Arduino-based adapter with a unique id: Main's map is named with it
	// (a low-latency 8BitDo adapter, 2341:8036, 2026-12-17).
	ard := Device{Vendor: "2341", Product: "8036", Uniq: "LL SNES/2"}
	if MisterLabels(root, ard) != nil {
		t.Error("named with no map")
	}
	os.WriteFile(filepath.Join(root, "media/fat/config/inputs/input_2341_8036_LL_SNES_2_v3.map"), m, 0o644)
	if l := MisterLabels(root, ard); l[0x13a] != "Select" {
		t.Errorf("the adapter's own map not read: %v", l)
	}
	// Main's v4 map (the slots, then a trailer) wins over v3.
	m4 := make([]byte, 152)
	binary.LittleEndian.PutUint32(m4[4*11:], 0x139) // Start
	os.WriteFile(filepath.Join(root, "media/fat/config/inputs/input_2341_8036_LL_SNES_2_v4.map"), m4, 0o644)
	if l := MisterLabels(root, ard); l[0x139] != "Start" || l[0x13a] != "" {
		t.Errorf("v4 not preferred: %v", l)
	}
	if MisterLabels(root, Device{Vendor: "dead", Product: "beef"}) != nil {
		t.Error("a map for a pad that has none")
	}
	if id := MisterID(Device{Vendor: "2341", Product: "8036"}); id != "2341_8036" {
		t.Errorf("no uniq: %s", id)
	}
	if id := MisterID(Device{Vendor: "045e", Product: "028e", Uniq: "x"}); id != "045e_028e" {
		t.Errorf("an ordinary pad's uniq used: %s", id)
	}
	var none *Names
	if none.Of(Control{false, 4}, 1) != "button 4" {
		t.Error(none.Of(Control{false, 4}, 1))
	}
}

func TestNewKey(t *testing.T) {
	k, held := NewKey([]byte{0, 0, 0x28, 0, 0, 0, 0, 0}, nil)
	if k != "Enter" {
		t.Fatal(k)
	}
	if k, held = NewKey([]byte{0, 0, 0x28, 0x04, 0, 0, 0, 0}, held); k != "A" {
		t.Fatal(k)
	}
	if k, held = NewKey([]byte{0, 0, 0, 0, 0, 0, 0, 0}, held); k != "" || held == nil {
		t.Fatal("a release named", k)
	}
	if k, _ = NewKey([]byte{1, 2, 0, 0, 0x2c, 0, 0, 0, 0}, held); k != "Space" {
		t.Fatal("with a report id:", k)
	}
	if _, h := NewKey(make([]byte, 20), nil); h != nil {
		t.Fatal("other layouts are unnamed activity")
	}
}

func TestWithMiSTerTakesStartAndSelect(t *testing.T) {
	def := DefaultMappings()["default"] // start 9, next 8
	n := &Names{
		Buttons: []uint16{0x130, 0x131, 0x133, 0x134, 0x136, 0x137, 0x13a, 0x13b, 0x13c},
		MiSTer:  map[uint32]string{0x130: "B", 0x131: "A", 0x13a: "Select", 0x13b: "Start"},
	}
	m, ok := WithMiSTer(def, n)
	if !ok || m.Button[ActStart] != 7 || m.Button[ActNext] != 6 {
		t.Fatalf("got %v ok %v, want start 7 next 6", m.Button, ok)
	}
	if m.buttonAction(8) != ActDefault || m.buttonAction(9) != ActDefault {
		t.Fatal("the default guesses 8 and 9 should no longer be Start or Next")
	}
	// Only Start defined: the default Next guess stays unless it is that button.
	n.MiSTer = map[uint32]string{0x13c: "Start"} // button 8
	m, ok = WithMiSTer(def, n)
	if !ok || m.Button[ActStart] != 8 {
		t.Fatalf("got %v, want start 8", m.Button)
	}
	if _, has := m.Button[ActNext]; has {
		t.Fatalf("next kept the guess on Start's button: %v", m.Button)
	}
	if _, ok := WithMiSTer(def, &Names{Buttons: n.Buttons}); ok {
		t.Fatal("no MiSTer definition should leave the mapping alone")
	}
}
