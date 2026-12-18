package input

import (
	"os"
	"testing"
)

func TestAllPadsSetupOnEveryPad(t *testing.T) {
	dir := t.TempDir()
	if LoadAllPads(dir) != nil {
		t.Fatal("a setup with no file")
	}
	if SetAllPads(dir, map[string]string{"start": "Start"}) == nil {
		t.Error("a setup without next was taken")
	}
	if SetAllPads(dir, map[string]string{"start": "Start", "next": "Start"}) == nil {
		t.Error("a button used twice was taken")
	}
	if SetAllPads(dir, map[string]string{"start": "Start", "next": "Pinkie"}) == nil {
		t.Error("an unknown button was taken")
	}
	if err := SetAllPads(dir, map[string]string{"start": "Start", "next": "R", "prev": "L", "ignore": "", "mute": "Y"}); err != nil {
		t.Fatal(err)
	}
	all := LoadAllPads(dir)
	if all[ActStart] != "Start" || all[ActNext] != "R" || all[ActPrev] != "L" || all[ActMute] != "Y" || all[ActIgnore] != "" {
		t.Fatalf("loaded %v", all)
	}

	def := DefaultMappings()["default"] // start 9, next 8
	// A pad defined in MiSTer: its own order (a PS3 pad's BTN_SOUTH is B).
	mister := &Names{
		Buttons: []uint16{0x130, 0x131, 0x133, 0x134, 0x136, 0x137, 0x13a, 0x13b},
		MiSTer:  map[uint32]string{0x130: "B", 0x131: "A", 0x133: "Y", 0x134: "X", 0x136: "L", 0x137: "R", 0x13a: "Select", 0x13b: "Start"},
	}
	m, _ := WithMiSTer(def, mister)
	m, ok := WithLabels(m, mister, all)
	if !ok || m.Button[ActStart] != 7 || m.Button[ActNext] != 5 || m.Button[ActPrev] != 4 || m.Button[ActMute] != 2 {
		t.Fatalf("MiSTer pad: %v", m.Button)
	}
	if m.buttonAction(6) != ActDefault {
		t.Error("Select still skips after next moved to R")
	}
	// A pad never defined in MiSTer: the kernel's names.
	kernel := &Names{Buttons: []uint16{0x130, 0x131, 0x133, 0x134, 0x136, 0x137, 0x13a, 0x13b}}
	m, ok = WithLabels(def, kernel, all)
	if !ok || m.Button[ActStart] != 7 || m.Button[ActNext] != 5 || m.Button[ActMute] != 3 {
		t.Fatalf("kernel pad: %v", m.Button)
	}
	// A pad without L or R keeps its Start / Select for what it lacks.
	small := &Names{Buttons: []uint16{0x130, 0x131, 0x13a, 0x13b}, MiSTer: map[uint32]string{0x130: "A", 0x131: "B", 0x13a: "Select", 0x13b: "Start"}}
	m, _ = WithMiSTer(def, small)
	m, _ = WithLabels(m, small, all)
	if m.Button[ActStart] != 3 || m.Button[ActNext] != 2 {
		t.Fatalf("small pad: %v", m.Button)
	}
	if _, has := m.Button[ActPrev]; has {
		t.Error("a missing L became a button")
	}
	// Other entries are kept, and reset takes the setup out.
	SetCustom(dir, "2dc8_6006", "8BitDo", map[string]int{"start": 11, "next": 10})
	if err := UnsetCustom(dir, AllPadsID); err != nil {
		t.Fatal(err)
	}
	if LoadAllPads(dir) != nil {
		t.Error("reset left the setup")
	}
	if mm, _ := LoadMappings(dir); mm.For("2dc8_6006").Button[ActStart] != 11 {
		t.Error("the pad's own entry was lost")
	}
}

func TestMuteKey(t *testing.T) {
	dir := t.TempDir()
	if LoadKeys(dir)["M"] != "Mute" {
		t.Error("M does not mute by default")
	}
	// Keys saved before Mute existed get M, unless M is taken.
	os.WriteFile(dir+"/sam_controllers.custom.json", []byte(`{"keyboard":{"name":"Keyboard","keys":{"start":"Enter","next":"N"}}}`), 0o644)
	if LoadKeys(dir)["M"] != "Mute" {
		t.Error("old keys: M does not mute")
	}
	os.WriteFile(dir+"/sam_controllers.custom.json", []byte(`{"keyboard":{"name":"Keyboard","keys":{"start":"Enter","next":"M"}}}`), 0o644)
	if LoadKeys(dir)["M"] != "Next" {
		t.Error("M taken from next")
	}
	if err := SetKeys(dir, map[string]string{"start": "Enter", "next": "N", "mute": ""}); err != nil {
		t.Fatal(err)
	}
	if LoadKeys(dir)["M"] != "" {
		t.Error("mute set to no key still mutes")
	}
}

func TestFavoriteKey(t *testing.T) {
	dir := t.TempDir()
	if LoadKeys(dir)["F"] != "Favorite" {
		t.Error("F does not favorite by default")
	}
	os.WriteFile(dir+"/sam_controllers.custom.json", []byte(`{"keyboard":{"name":"Keyboard","keys":{"start":"Enter","next":"F"}}}`), 0o644)
	if k := LoadKeys(dir); k["F"] != "Next" || k["M"] != "Mute" {
		t.Errorf("old keys: %v", k)
	}
}

// A pad's Mute and Favorite buttons act; they were dropped as weaker than
// no press at all (2026-12-18, MW's test).
func TestDetectorMuteFavorite(t *testing.T) {
	m := Mapping{Button: map[Action]int{ActStart: 7, ActNext: 6, ActMute: 2, ActFavorite: 3}}
	d := &Detector{Mapping: m}
	up := Snapshot{{Number: 2}: 0, {Number: 3}: 0, {Number: 4}: 0}
	d.Feed(up)
	if a := d.Feed(Snapshot{{Number: 2}: 1, {Number: 3}: 0, {Number: 4}: 0}); a != ActMute || a.ActivityText() != "Mute" {
		t.Errorf("mute button: %q", a)
	}
	d.Feed(up)
	if a := d.Feed(Snapshot{{Number: 2}: 0, {Number: 3}: 1, {Number: 4}: 0}); a != ActFavorite || a.ActivityText() != "Favorite" {
		t.Errorf("favorite button: %q", a)
	}
	d.Feed(up)
	if a := d.Feed(Snapshot{{Number: 2}: 0, {Number: 3}: 1, {Number: 4}: 1}); a != ActFavorite {
		t.Errorf("favorite with another button: %q", a)
	}
}

// A pad with its own entry gets Mute and Favorite from the all-pads setup
// when its entry has none, never on a button the entry uses (MW, 2026-12-18:
// those buttons stopped SAM on pads set up on their own).
func TestFillLabelsOwnEntry(t *testing.T) {
	names := &Names{
		Buttons: []uint16{0x130, 0x131, 0x133, 0x134, 0x136, 0x137, 0x13a, 0x13b},
		MiSTer:  map[uint32]string{0x130: "B", 0x131: "A", 0x133: "Y", 0x134: "X", 0x136: "L", 0x137: "R", 0x13a: "Select", 0x13b: "Start"},
	}
	own := Mapping{Name: "mine", Button: map[Action]int{ActStart: 7, ActNext: 6, ActPrev: 2}, Axis: map[Action]AxisRule{}}
	all := map[Action]string{ActStart: "Start", ActNext: "Select", ActMute: "Y", ActFavorite: "X", ActIgnore: "R"}
	m, ok := FillLabels(own, names, all)
	if !ok {
		t.Fatal("nothing added")
	}
	if m.Button[ActStart] != 7 || m.Button[ActNext] != 6 || m.Button[ActPrev] != 2 {
		t.Fatalf("own buttons changed: %v", m.Button)
	}
	if _, has := m.Button[ActMute]; has {
		t.Error("mute put on the pad's own Back button (Y)")
	}
	if m.Button[ActFavorite] != 3 || m.Button[ActIgnore] != 5 {
		t.Fatalf("favorite / ignore not added: %v", m.Button)
	}
	d := &Detector{Mapping: m}
	up := Snapshot{{Number: 3}: 0}
	d.Feed(up)
	if a := d.Feed(Snapshot{{Number: 3}: 1}); a != ActFavorite {
		t.Errorf("favorite button: %q", a)
	}
	if own.Button[ActFavorite] != 0 || len(own.Button) != 3 {
		t.Error("the pad's own mapping was changed in place")
	}
	if _, ok := FillLabels(m, names, map[Action]string{ActStart: "Start"}); ok {
		t.Error("added with nothing missing")
	}
}
