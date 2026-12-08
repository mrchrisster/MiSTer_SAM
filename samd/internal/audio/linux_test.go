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

	if err := a.MuteCore("NES"); err != nil {
		t.Fatal(err)
	}
	if err := a.MuteCore("SNES"); err != nil {
		t.Fatal(err)
	}
	if m.Mounted(filepath.Join(cfg, "NES_volume.cfg")) {
		t.Fatal("NES still bound")
	}
	if err := a.Restore(); err != nil {
		t.Fatal(err)
	}
	if m.Mounted(filepath.Join(cfg, "SNES_volume.cfg")) {
		t.Fatal("SNES still bound")
	}
}
