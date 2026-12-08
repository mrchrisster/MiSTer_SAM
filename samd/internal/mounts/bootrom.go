package mounts

import (
	"errors"
	"os"
	"path/filepath"
)

// BootROMs hides boot ROMs for the session (ini disablebootrom), as main's
// disable_bootrom does: an empty folder over /media/fat/Bootrom and an empty
// file over NES boot1-3.rom (boot0.rom, the FDS BIOS, stays). Nothing is
// written to the SD card.
type BootROMs struct {
	Root   string // path prefix for tests
	Mister string // /media/fat
	TmpDir string // /tmp/.SAM_tmp
	Mount  Mounter
}

func (b BootROMs) emptyDir() string  { return filepath.Join(b.TmpDir, "Bootrom") }
func (b BootROMs) emptyFile() string { return filepath.Join(b.TmpDir, "brfake") }

func (b BootROMs) targets() []string {
	m := b.Root + b.Mister
	return []string{
		filepath.Join(m, "Bootrom"),
		filepath.Join(m, "Games/NES/boot1.rom"),
		filepath.Join(m, "Games/NES/boot2.rom"),
		filepath.Join(m, "Games/NES/boot3.rom"),
	}
}

func (b BootROMs) source(target string) string {
	if filepath.Base(target) == "Bootrom" {
		return b.emptyDir()
	}
	return b.emptyFile()
}

// Hide binds over every boot ROM target that exists and is not mounted yet.
func (b BootROMs) Hide() error {
	if err := os.MkdirAll(b.emptyDir(), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(b.emptyFile(), nil, 0o644); err != nil {
		return err
	}
	var errs []error
	for _, t := range b.targets() {
		if _, err := os.Stat(t); err != nil || b.Mount.Mounted(t) {
			continue
		}
		errs = append(errs, b.Mount.Bind(b.source(t), t))
	}
	return errors.Join(errs...)
}

// Show removes SAM's own boot ROM binds; anything else is left alone.
func (b BootROMs) Show() error {
	var errs []error
	for _, t := range b.targets() {
		if b.Mount.Owned(t, b.source(t)) {
			errs = append(errs, b.Mount.Unmount(t))
		}
	}
	return errors.Join(errs...)
}
