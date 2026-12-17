package input

import (
	"os"
	"testing"
)

func TestSetCustomKeepsOthers(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(dir+"/sam_controllers.custom.json", []byte(`{"aaaa_bbbb":{"name":"old","button":{"start":1,"next":2}}}`), 0o644)
	if err := SetCustom(dir, "2dc8_6006", "8BitDo", map[string]int{"start": 11, "next": 10, "ignore": 3}); err != nil {
		t.Fatal(err)
	}
	m, err := LoadMappings(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := m.For("2dc8_6006")
	if p.Button[ActStart] != 11 || p.Button[ActNext] != 10 || p.Button[ActIgnore] != 3 {
		t.Errorf("new pad: %+v", p)
	}
	if _, has := p.Button[ActPrev]; has {
		t.Error("a skipped prev was written")
	}
	if m.For("aaaa_bbbb").Button[ActStart] != 1 {
		t.Error("the other pad's entry was lost")
	}
	UnsetCustom(dir, "2dc8_6006")
	UnsetCustom(dir, "aaaa_bbbb")
	if HasCustom(dir) {
		t.Error("an empty custom file was left behind")
	}
}

func TestSetCustomRefusesBrokenFile(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(dir+"/sam_controllers.custom.json", []byte(`{broken`), 0o644)
	if SetCustom(dir, "x_y", "x", map[string]int{"start": 1, "next": 2}) == nil {
		t.Error("a broken file was overwritten")
	}
}

func TestKeys(t *testing.T) {
	dir := t.TempDir()
	if k := LoadKeys(dir); k["Enter"] != "Start" || k["P"] != "Start" || k["N"] != "Next" || k["B"] != "Prev" || k["I"] != "Ignore" || k["Space"] != "" {
		t.Errorf("defaults: %v", k)
	}
	SetCustom(dir, "2dc8_6006", "pad", map[string]int{"start": 1, "next": 2})
	if err := SetKeys(dir, map[string]string{"start": "enter", "next": "right, n", "prev": "", "ignore": "f5"}); err != nil {
		t.Fatal(err)
	}
	k := LoadKeys(dir)
	if k["Enter"] != "Start" || k["Right"] != "Next" || k["N"] != "Next" || k["F5"] != "Ignore" || k["B"] != "" || k["P"] != "" {
		t.Errorf("set: %v", k)
	}
	if m, _ := LoadMappings(dir); m.For("2dc8_6006").Button[ActStart] != 1 {
		t.Error("the pad's entry was lost")
	}
	if SetKeys(dir, map[string]string{"start": "N", "next": "N"}) == nil {
		t.Error("a key used twice was taken")
	}
	if SetKeys(dir, map[string]string{"start": "Banana"}) == nil {
		t.Error("an unknown key was taken")
	}
	UnsetCustom(dir, KeyboardID)
	if LoadKeys(dir)["I"] != "Ignore" {
		t.Error("reset did not bring the defaults back")
	}
}
