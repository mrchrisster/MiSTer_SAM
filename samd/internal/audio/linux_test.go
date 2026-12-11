package audio

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mister"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mounts"
)

// TestRealBindMounts runs the global and core paths with real bind mounts.
// It needs root (CAP_SYS_ADMIN) and is skipped otherwise.
func TestRealBindMounts(t *testing.T) {
	d := t.TempDir()
	probeSrc, probeDst := filepath.Join(d, "ps"), filepath.Join(d, "pd")
	os.WriteFile(probeSrc, nil, 0o644)
	os.WriteFile(probeDst, nil, 0o644)
	m := mounts.Linux{}
	if err := m.Bind(probeSrc, probeDst); err != nil {
		t.Skipf("bind mounts not allowed here: %v", err)
	}
	m.Unmount(probeDst)

	cfg := filepath.Join(d, "config dir") // a space, as /proc/mounts escapes it
	os.MkdirAll(cfg, 0o755)
	vol := filepath.Join(cfg, "Volume.dat")
	os.WriteFile(vol, []byte{0x05}, 0o644)
	cmd := &mister.Recorder{}
	a := &Audio{ConfigDir: cfg, TmpDir: filepath.Join(d, "tmp"), Cmd: cmd, Mount: m}
	t.Cleanup(func() { a.Restore() })

	if err := a.MuteGlobal(); err != nil {
		t.Fatal(err)
	}
	if b, _ := readByte(vol); b != 0x15 || !m.Owned(vol, a.copy()) {
		t.Fatalf("seen %x owned %v", b, m.Owned(vol, a.copy()))
	}
	// Main's Oct 2026 save: temp file renamed over the target fails on a bind.
	tmp := filepath.Join(cfg, "Volume.dat.tmp")
	os.WriteFile(tmp, []byte{0x05}, 0o644)
	if err := os.Rename(tmp, vol); err == nil {
		t.Log("note: rename over the bind succeeded on this kernel")
	}
	os.Remove(tmp)
	if err := a.RestoreGlobal(); err != nil {
		t.Fatal(err)
	}
	if b, _ := readByte(vol); b != 0x05 || m.Mounted(vol) {
		t.Fatalf("after restore %x mounted %v", b, m.Mounted(vol))
	}

	userFilter := append([]byte{1}, "MyFilter.txt"...)
	snesF := filepath.Join(cfg, "SNES_afilter.cfg")
	os.WriteFile(snesF, userFilter, 0o644)
	if err := a.MuteCore("NES"); err != nil {
		t.Fatal(err)
	}
	if err := a.MuteCore("SNES"); err != nil {
		t.Fatal(err)
	}
	if m.Mounted(filepath.Join(cfg, "NES_volume.cfg")) || m.Mounted(filepath.Join(cfg, "NES_afilter.cfg")) {
		t.Fatal("NES still bound")
	}
	if b, _ := os.ReadFile(snesF); string(b) != "\x01"+SilentFilter+"\x00" {
		t.Fatalf("Main reads %q", b)
	}
	if err := a.Restore(); err != nil {
		t.Fatal(err)
	}
	if m.Mounted(filepath.Join(cfg, "SNES_volume.cfg")) || m.Mounted(snesF) {
		t.Fatal("SNES still bound")
	}
	if b, _ := os.ReadFile(snesF); string(b) != string(userFilter) {
		t.Fatalf("user filter after restore %q", b)
	}
}

// A script that wipes /tmp/.SAM_tmp mid-session (main's tmp_reset) deletes
// the bind sources; SAM must still give the sound back.
func TestRealBindRestoreAfterTmpWiped(t *testing.T) {
	d := t.TempDir()
	m := mounts.Linux{}
	probe := filepath.Join(d, "p")
	os.WriteFile(probe, nil, 0o644)
	if err := m.Bind(probe, probe); err != nil {
		t.Skipf("bind mounts not allowed here: %v", err)
	}
	m.Unmount(probe)
	cfg := filepath.Join(d, "config")
	os.MkdirAll(cfg, 0o755)
	vol := filepath.Join(cfg, "Volume.dat")
	core := filepath.Join(cfg, "NES_volume.cfg")
	os.WriteFile(vol, []byte{0x02}, 0o644)
	tmp := filepath.Join(d, ".SAM_tmp")
	a := &Audio{ConfigDir: cfg, TmpDir: tmp, Cmd: &mister.Recorder{}, Mount: m}
	t.Cleanup(func() { m.Unmount(vol); m.Unmount(core) })
	wipe := func(keepRecord bool) {
		rec, _ := os.ReadFile(a.record())
		os.RemoveAll(tmp)
		if keepRecord {
			os.MkdirAll(tmp, 0o755)
			os.WriteFile(a.record(), rec, 0o644)
		}
	}
	for _, keep := range []bool{true, false} {
		if err := a.MuteGlobal(); err != nil {
			t.Fatal(err)
		}
		wipe(keep)
		if !m.Owned(vol, a.copy()) {
			t.Fatal("deleted-source Volume.dat bind not recognised as SAM's")
		}
		if err := a.Restore(); err != nil {
			t.Fatal(err)
		}
		if m.Mounted(vol) {
			t.Fatalf("Volume.dat still bound (record kept: %v)", keep)
		}
		if b, _ := readByte(vol); b != 0x02 {
			t.Fatalf("SD byte %x", b)
		}
	}
	if err := a.MuteCore("NES"); err != nil {
		t.Fatal(err)
	}
	wipe(false)
	if err := a.Restore(); err != nil {
		t.Fatal(err)
	}
	if m.Mounted(core) {
		t.Fatal("core volume.cfg still bound")
	}
}

// A bind from somewhere else is never touched.
func TestRealBindForeignLeftAlone(t *testing.T) {
	d := t.TempDir()
	m := mounts.Linux{}
	cfg := filepath.Join(d, "config")
	os.MkdirAll(cfg, 0o755)
	vol := filepath.Join(cfg, "Volume.dat")
	os.WriteFile(vol, []byte{0x02}, 0o644)
	other := filepath.Join(d, "other.dat")
	os.WriteFile(other, []byte{0x12}, 0o644)
	if err := m.Bind(other, vol); err != nil {
		t.Skipf("bind mounts not allowed here: %v", err)
	}
	t.Cleanup(func() { m.Unmount(vol) })
	a := &Audio{ConfigDir: cfg, TmpDir: filepath.Join(d, ".SAM_tmp"), Cmd: &mister.Recorder{}, Mount: m}
	if m.Owned(vol, a.copy()) {
		t.Fatal("foreign bind taken as SAM's")
	}
	a.RestoreGlobal()
	if !m.Mounted(vol) {
		t.Fatal("foreign bind removed")
	}
}
