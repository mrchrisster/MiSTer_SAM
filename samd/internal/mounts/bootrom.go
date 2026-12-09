package mounts

import (
	"errors"
	"os"
	"path/filepath"
)

// BootROMs hides boot ROMs for the session (ini disablebootrom), as main's
// disable_bootrom does: an empty folder over Bootrom and an empty file over
// NES boot1-3.rom (boot0.rom, the FDS BIOS, stays). Nothing is written to any
// drive. Main takes a core's folder from the first of /media/usb0-5, the
// network share and the SD card that has one (findPrefixDir), so every one of
// them is covered: main's script covered only the SD card, and a boot ROM on
// a USB drive still played (found 2026-12-09).
type BootROMs struct {
	Root   string // path prefix for tests
	Mister string // /media/fat
	TmpDir string // /tmp/.SAM_tmp
	Mount  Mounter
	Log    func(format string, a ...any) // optional: what Hide did
}

func (b BootROMs) logf(format string, a ...any) {
	if b.Log != nil {
		b.Log(format, a...)
	}
}

func (b BootROMs) emptyDir() string  { return filepath.Join(b.TmpDir, "Bootrom") }
func (b BootROMs) emptyFile() string { return filepath.Join(b.TmpDir, "brfake") }

// roots are the places Main looks for a core's games folder.
func (b BootROMs) roots() []string {
	var r []string
	for i := 0; i <= 5; i++ {
		r = append(r, b.Root+"/media/usb"+string(rune('0'+i)))
	}
	return append(r, b.Root+b.Mister+"/cifs", b.Root+b.Mister)
}

func (b BootROMs) targets() []string {
	var t []string
	for _, r := range b.roots() {
		t = append(t, filepath.Join(r, "Bootrom"))
		// games is how MiSTer spells it; a case-sensitive share may say Games.
		for _, g := range []string{"games", "Games"} {
			for _, f := range []string{"boot1.rom", "boot2.rom", "boot3.rom"} {
				t = append(t, filepath.Join(r, g, "NES", f))
			}
		}
	}
	return t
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
	var hidden, already []string
	missing := 0
	for _, t := range b.targets() {
		short := t[len(b.Root):]
		st, err := os.Stat(t)
		if err != nil {
			missing++
			continue
		}
		// The other spelling of one already hidden (FAT and exFAT ignore
		// case) is the empty file or folder now.
		if src, err := os.Stat(b.source(t)); err == nil && os.SameFile(st, src) {
			continue
		}
		if b.Mount.Mounted(t) {
			already = append(already, short)
			continue
		}
		if err := b.Mount.Bind(b.source(t), t); err != nil {
			errs = append(errs, err)
			continue
		}
		hidden = append(hidden, short)
	}
	// Say what happened: a missing Bootrom folder is normal, and the device
	// run could not tell "nothing to hide" from "hide failed".
	b.logf("boot ROMs: hidden %v, already mounted %v (%d places have none)", hidden, already, missing)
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
