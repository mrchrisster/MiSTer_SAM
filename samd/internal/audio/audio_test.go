package audio

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mister"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mounts"
)

type rig struct {
	a   *Audio
	m   *mounts.Fake
	cmd *mister.Recorder
	cfg string
}

func newRig(t *testing.T) *rig {
	d := t.TempDir()
	m := mounts.NewFake()
	cmd := &mister.Recorder{}
	cfg := filepath.Join(d, "config")
	os.MkdirAll(cfg, 0o755)
	return &rig{a: &Audio{ConfigDir: cfg, TmpDir: filepath.Join(d, "tmp"), Cmd: cmd, Mount: m}, m: m, cmd: cmd, cfg: cfg}
}

func (r *rig) vol() string { return filepath.Join(r.cfg, "Volume.dat") }

// seen is the byte Main would read for Volume.dat right now.
func (r *rig) seen(t *testing.T) byte {
	b, err := readByte(r.m.Resolve(r.vol()))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (r *rig) sd(t *testing.T) byte {
	b, err := readByte(r.vol())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (r *rig) cmds() string { return strings.Join(r.cmd.Cmds, ",") }

func TestGlobalMuteRestore(t *testing.T) {
	r := newRig(t)
	os.WriteFile(r.vol(), []byte{0x05}, 0o644)
	if err := r.a.MuteGlobal(); err != nil {
		t.Fatal(err)
	}
	if r.seen(t) != 0x15 || r.sd(t) != 0x05 || r.cmds() != "volume mute" || !r.a.Muted() {
		t.Fatalf("after mute: seen %x sd %x cmds %s", r.seen(t), r.sd(t), r.cmds())
	}
	// Muting again in the same session does nothing new.
	if err := r.a.MuteGlobal(); err != nil || r.cmds() != "volume mute" {
		t.Fatalf("second mute: %v %s", err, r.cmds())
	}
	if err := r.a.RestoreGlobal(); err != nil {
		t.Fatal(err)
	}
	if r.m.Mounted(r.vol()) || r.sd(t) != 0x05 || r.cmds() != "volume mute,volume unmute" || r.a.Muted() {
		t.Fatalf("after restore: mounted %v sd %x cmds %s", r.m.Mounted(r.vol()), r.sd(t), r.cmds())
	}
	// Restore with nothing to restore is a no-op.
	if err := r.a.RestoreGlobal(); err != nil || len(r.cmd.Cmds) != 2 {
		t.Fatalf("idle restore: %v %s", err, r.cmds())
	}
}

func TestUserAlreadyMuted(t *testing.T) {
	r := newRig(t)
	os.WriteFile(r.vol(), []byte{0x13}, 0o644)
	if err := r.a.MuteGlobal(); err != nil {
		t.Fatal(err)
	}
	if r.m.Mounted(r.vol()) || len(r.cmd.Cmds) != 0 {
		t.Fatal("touched a user mute")
	}
	r.a.RestoreGlobal()
	if r.sd(t) != 0x13 || len(r.cmd.Cmds) != 0 {
		t.Fatal("restore changed a user mute")
	}
}

func TestMissingVolumeFile(t *testing.T) {
	r := newRig(t)
	if err := r.a.MuteGlobal(); err != nil {
		t.Fatal(err)
	}
	if r.seen(t) != 0x10 {
		t.Fatalf("seen %x", r.seen(t))
	}
	r.a.RestoreGlobal()
	if r.sd(t) != 0x00 {
		t.Fatalf("sd %x", r.sd(t))
	}
}

func TestUserUnmutesFromOSDMidSession(t *testing.T) {
	r := newRig(t)
	os.WriteFile(r.vol(), []byte{0x05}, 0o644)
	r.a.MuteGlobal()
	// Old Main wrote its save through the bind into the copy.
	os.WriteFile(r.m.Resolve(r.vol()), []byte{0x07}, 0o644)
	if err := r.a.MuteGlobal(); err != nil {
		t.Fatal(err)
	}
	if r.seen(t) != 0x17 || r.cmds() != "volume mute,volume mute" {
		t.Fatalf("seen %x cmds %s", r.seen(t), r.cmds())
	}
}

func TestCrashBetweenBindAndRecord(t *testing.T) {
	r := newRig(t)
	os.WriteFile(r.vol(), []byte{0x05}, 0o644)
	r.a.MuteGlobal()
	os.Remove(r.a.record()) // as if killed right after the bind
	if !r.a.Muted() {
		t.Fatal("orphan bind not seen")
	}
	if err := r.a.Restore(); err != nil {
		t.Fatal(err)
	}
	if r.m.Mounted(r.vol()) || r.sd(t) != 0x05 || !strings.HasSuffix(r.cmds(), "volume unmute") {
		t.Fatalf("repair: %v %x %s", r.m.Mounted(r.vol()), r.sd(t), r.cmds())
	}
}

func TestFailedUnmountKeepsRecord(t *testing.T) {
	r := newRig(t)
	os.WriteFile(r.vol(), []byte{0x05}, 0o644)
	r.a.MuteGlobal()
	r.m.FailUmount = true
	if err := r.a.RestoreGlobal(); err == nil {
		t.Fatal("no error")
	}
	if !r.a.Muted() || r.seen(t) != 0x05 {
		t.Fatalf("bind should stay with the live (unmuted) state: seen %x", r.seen(t))
	}
	// Next session mutes again, then a later restore succeeds.
	if err := r.a.MuteGlobal(); err != nil || r.seen(t) != 0x15 {
		t.Fatalf("re-mute: %v seen %x", err, r.seen(t))
	}
	r.m.FailUmount = false
	if err := r.a.RestoreGlobal(); err != nil || r.m.Mounted(r.vol()) || r.sd(t) != 0x05 {
		t.Fatalf("final restore: %v", err)
	}
}

func TestSendFailureKeepsBind(t *testing.T) {
	r := newRig(t)
	os.WriteFile(r.vol(), []byte{0x05}, 0o644)
	r.a.MuteGlobal()
	r.cmd.Err = errors.New("no reader")
	if err := r.a.RestoreGlobal(); err == nil || !r.a.Muted() {
		t.Fatal("restore without a live unmute must keep the bind")
	}
	r.cmd.Err = nil
	if err := r.a.RestoreGlobal(); err != nil || r.a.Muted() {
		t.Fatal(err)
	}
}

func TestForeignBindUntouched(t *testing.T) {
	r := newRig(t)
	os.WriteFile(r.vol(), []byte{0x05}, 0o644)
	other := filepath.Join(t.TempDir(), "other")
	os.WriteFile(other, []byte{0x01}, 0o644)
	r.m.Bind(other, r.vol())
	if err := r.a.MuteGlobal(); !errors.Is(err, ErrForeignBind) {
		t.Fatalf("got %v", err)
	}
	if err := r.a.Restore(); err != nil || !r.m.Mounted(r.vol()) {
		t.Fatalf("restore touched a foreign bind: %v", err)
	}
}

func TestSDChangedUnderBindIsRepaired(t *testing.T) {
	r := newRig(t)
	os.WriteFile(r.vol(), []byte{0x05}, 0o644)
	r.a.MuteGlobal()
	os.WriteFile(r.vol(), []byte{0x15}, 0o644) // something wrote the hidden SD file
	r.a.RestoreGlobal()
	if r.sd(t) != 0x05 {
		t.Fatalf("sd %x", r.sd(t))
	}
}

func TestCoreMute(t *testing.T) {
	r := newRig(t)
	if err := r.a.MuteCore("NES"); err != nil {
		t.Fatal(err)
	}
	nes := filepath.Join(r.cfg, "NES_volume.cfg")
	if b, _ := readByte(r.m.Resolve(nes)); b != coreMute {
		t.Fatalf("NES seen %x", b)
	}
	if st, _ := os.Stat(nes); st.Size() != 0 {
		t.Fatal("SD file got data")
	}
	if err := r.a.MuteCore("SNES"); err != nil {
		t.Fatal(err)
	}
	if r.m.Mounted(nes) || !r.m.Mounted(filepath.Join(r.cfg, "SNES_volume.cfg")) {
		t.Fatalf("binds %v", r.m.Binds)
	}
	// Same core twice: no second bind.
	if err := r.a.MuteCore("SNES"); err != nil || len(r.m.Binds) != 1 {
		t.Fatal(err, r.m.Binds)
	}
	if err := r.a.Restore(); err != nil || len(r.m.Binds) != 0 {
		t.Fatal(err, r.m.Binds)
	}
	for _, bad := range []string{"", "..", "a/b"} {
		if r.a.MuteCore(bad) == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestCoreMuteDropsGlobal(t *testing.T) {
	r := newRig(t)
	os.WriteFile(r.vol(), []byte{0x05}, 0o644)
	r.a.MuteGlobal()
	if err := r.a.Mute(Core, "NES"); err != nil {
		t.Fatal(err)
	}
	if r.m.Mounted(r.vol()) || !r.m.Mounted(filepath.Join(r.cfg, "NES_volume.cfg")) {
		t.Fatal(r.m.Binds)
	}
}

func TestParseMode(t *testing.T) {
	for in, want := range map[string]Mode{"Yes": Global, "global": Global, "core": Core, "No": Off, "": Off} {
		if ParseMode(in) != want {
			t.Fatalf("%q", in)
		}
	}
}
