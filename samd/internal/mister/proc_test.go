package mister

import (
	"os"
	"path/filepath"
	"testing"
)

func fakeProc(t *testing.T, root string, pid, comm, cmdline string) {
	d := filepath.Join(root, "proc", pid)
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, "comm"), []byte(comm+"\n"), 0o644)
	os.WriteFile(filepath.Join(d, "cmdline"), []byte(cmdline), 0o644)
}

func TestMainProc(t *testing.T) {
	root := t.TempDir()
	p := Proc{Root: root}
	if pid, _ := p.Main(); pid != 0 {
		t.Fatal("found Main in an empty /proc")
	}
	fakeProc(t, root, "12", "bash", "bash\x00")
	fakeProc(t, root, "345", "MiSTer", "/media/fat/MiSTer\x00/media/fat/_Console/NES_20240101.rbf\x00/tmp/SAM_Game.mgl\x00")
	os.MkdirAll(filepath.Join(root, "proc", "self"), 0o755)
	pid, args := p.Main()
	if pid != 345 || len(args) != 3 || args[2] != "/tmp/SAM_Game.mgl" || IsMenu(args) {
		t.Fatalf("%d %q", pid, args)
	}
	if !IsMenu([]string{"/media/fat/MiSTer"}) || !IsMenu([]string{"/media/fat/MiSTer", "/media/fat/menu.rbf", ""}) {
		t.Fatal("menu not recognised")
	}
}
