package mounts

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBootROMs(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(root+"/media/fat/Bootrom", 0o755)
	os.MkdirAll(root+"/media/fat/Games/NES", 0o755)
	for _, f := range []string{"boot0.rom", "boot1.rom", "boot3.rom"} {
		os.WriteFile(root+"/media/fat/Games/NES/"+f, []byte("rom"), 0o644)
	}
	m := NewFake()
	foreign := root + "/media/fat/Games/NES/boot3.rom"
	m.Bind(root+"/other", foreign)
	m.Binds[foreign] = root + "/other"
	b := BootROMs{Root: root, Mister: "/media/fat", TmpDir: filepath.Join(root, "tmp"), Mount: m}
	if err := b.Hide(); err != nil {
		t.Fatal(err)
	}
	if !m.Mounted(root+"/media/fat/Bootrom") || !m.Mounted(root+"/media/fat/Games/NES/boot1.rom") ||
		m.Mounted(root+"/media/fat/Games/NES/boot0.rom") || m.Mounted(root+"/media/fat/Games/NES/boot2.rom") {
		t.Fatal(m.Binds)
	}
	if err := b.Hide(); err != nil || len(m.Binds) != 3 {
		t.Fatal("second Hide rebound", m.Binds)
	}
	if err := b.Show(); err != nil {
		t.Fatal(err)
	}
	if len(m.Binds) != 1 || !m.Mounted(foreign) {
		t.Fatal("Show touched a foreign bind or left one", m.Binds)
	}
}
