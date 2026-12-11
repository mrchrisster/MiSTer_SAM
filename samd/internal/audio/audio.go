// Package audio mutes MiSTer during attract mode without writing the SD card
// and puts the user's sound back exactly as it was.
//
// Global mute binds a RAM copy of Volume.dat (mute bit set) over the real
// file, so Main reads "muted" but nothing is saved to the card. SAM sends the
// live "volume mute" and "volume unmute" itself: since Oct 2026 Main saves
// Volume.dat by writing a temp file and renaming it over the target, which
// fails on a bind mount (EBUSY), so SAM must never wait for Main's save.
//
// mute=core binds a RAM <core>_volume.cfg over the core's own file instead,
// one core at a time, the way main does. Main holds a core's volume no lower
// than about -36 dB, so it also binds a RAM <core>_afilter.cfg that points
// the core's audio filter at a silent one (gain 0): on every core with filter
// support (most of them) the game is fully silent while Linux audio (SAM's
// music) still plays. The volume byte stays as the fallback for cores
// without a filter. Main reads both files only when a core loads, so a game
// the user takes over is loaded again after the binds are gone.
//
// Restore state lives in /tmp only, so a crashed session can be repaired by
// the next start (or the watcher) and a reboot clears everything.
package audio

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mister"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/mounts"
)

const (
	muteBit  = 0x10
	coreMute = 0x06 // the byte main writes into a core's volume.cfg to mute it

	// SilentFilter is the filter file SAM's core mute selects, in
	// <root>/filters_audio. The leading dot hides it from the OSD's list.
	SilentFilter = ".SAM_silent.txt"
)

// silentFilter is Main's v1 filter format: rate, gain, three x scale
// factors, three y coefficients. A gain of 0 sends nothing through, and the
// y coefficients of 0 leave no echo of the samples before it.
const silentFilter = `v1
# MiSTer SAM: silences a core's own audio while SAM plays music over it.
# Only used through a RAM bind during attract mode; never selected for play.
48000
0
0
0
0
0
0
0
`

// muteSuffixes are the per-core files SAM binds.
var muteSuffixes = []string{"_volume.cfg", "_afilter.cfg"}

func isMuteFile(name string) bool {
	for _, s := range muteSuffixes {
		if strings.HasSuffix(name, s) {
			return true
		}
	}
	return false
}

// Mode is the ini "mute" setting.
type Mode int

const (
	Off    Mode = iota // mute=no
	Global             // mute=yes / global
	Core               // mute=core (also forced by BGM)
)

// ParseMode reads the ini value.
func ParseMode(s string) Mode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "yes", "global", "true", "1":
		return Global
	case "core":
		return Core
	}
	return Off
}

// Audio owns SAM's mute state.
type Audio struct {
	ConfigDir     string // holds Volume.dat (/media/fat/config)
	CoreConfigDir string // holds <core>_volume.cfg (cfgcore_subfolder or ConfigDir)
	TmpDir        string // /tmp/.SAM_tmp
	Cmd           mister.Commander
	Mount         mounts.Mounter
	// FilterOnly mutes a core through the silent filter alone, never its
	// volume byte (music): on a core without filter support Main folds
	// the core volume into the global one, which took the music down too.
	FilterOnly bool
}

func (a *Audio) real() string   { return filepath.Join(a.ConfigDir, "Volume.dat") }
func (a *Audio) copy() string   { return filepath.Join(a.TmpDir, "Volume.dat") }
func (a *Audio) record() string { return filepath.Join(a.TmpDir, "volume-restore") }
func (a *Audio) coreDir() string {
	if a.CoreConfigDir != "" {
		return a.CoreConfigDir
	}
	return a.ConfigDir
}
func (a *Audio) coreSrcDir() string { return filepath.Join(a.TmpDir, "SAM_config") }

// ErrForeignBind means someone else has a mount on a file SAM would bind.
var ErrForeignBind = errors.New("audio: file is bound by something other than SAM")

type record struct {
	Path string
	Byte byte
}

func readByte(p string) (byte, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return 0, err
	}
	if len(b) < 1 {
		return 0, nil
	}
	return b[0], nil
}

// writeByte overwrites the first byte in place (Volume.dat is one byte).
func writeByte(p string, v byte) error {
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteAt([]byte{v}, 0); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func (a *Audio) readRecord() (record, bool, error) {
	b, err := os.ReadFile(a.record())
	if errors.Is(err, os.ErrNotExist) {
		return record{}, false, nil
	}
	if err != nil {
		return record{}, false, err
	}
	var r record
	var haveByte bool
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch k {
		case "path":
			r.Path = v
		case "byte":
			n, err := strconv.ParseUint(v, 16, 8)
			if err == nil {
				r.Byte, haveByte = byte(n), true
			}
		}
	}
	if !filepath.IsAbs(r.Path) || !haveByte {
		return record{}, false, fmt.Errorf("audio: bad restore record %s", a.record())
	}
	return r, true, nil
}

func (a *Audio) writeRecord(r record) error {
	if err := os.MkdirAll(a.TmpDir, 0o755); err != nil {
		return err
	}
	tmp := a.record() + ".tmp"
	data := fmt.Sprintf("path=%s\nbyte=%02x\n", r.Path, r.Byte)
	if err := os.WriteFile(tmp, []byte(data), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, a.record())
}

// Muted reports whether SAM currently holds a global mute.
func (a *Audio) Muted() bool {
	_, ok, _ := a.readRecord()
	return ok || a.Mount.Owned(a.real(), a.copy())
}

// Mute applies the mode before a launch. core is the core's launch name
// (the <name>_volume.cfg stem) and only matters for mode Core.
func (a *Audio) Mute(mode Mode, core string) error {
	switch mode {
	case Global:
		return a.MuteGlobal()
	case Core:
		return a.MuteCore(core)
	}
	return nil
}

// MuteGlobal mutes Main without touching the SD card. If the user already
// muted, nothing is bound and nothing will be restored.
func (a *Audio) MuteGlobal() error {
	if _, ok, err := a.readRecord(); err != nil || ok {
		if err == nil && a.Mount.Owned(a.real(), a.copy()) {
			// Still ours from earlier in this session: re-assert the mute,
			// the user may have unmuted from the OSD.
			cur, err := readByte(a.copy())
			if err != nil {
				return err
			}
			if cur&muteBit == 0 {
				if err := a.Cmd.Send("volume mute"); err != nil {
					return err
				}
				return writeByte(a.copy(), cur|muteBit)
			}
			return nil
		}
		// A stale record (failed unmount, crash): put things back first.
		if err := a.RestoreGlobal(); err != nil {
			return err
		}
	} else if a.Mount.Owned(a.real(), a.copy()) {
		if err := a.RestoreGlobal(); err != nil {
			return err
		}
	}
	real := a.real()
	if a.Mount.Mounted(real) {
		return ErrForeignBind
	}
	if _, err := os.Stat(real); errors.Is(err, os.ErrNotExist) {
		// A bind target must exist. 00 is Main's default (full volume,
		// unmuted); this is the only SD write and happens once ever.
		if err := os.MkdirAll(a.ConfigDir, 0o755); err != nil {
			return err
		}
		if err := writeByte(real, 0); err != nil {
			return err
		}
	}
	orig, err := readByte(real)
	if err != nil {
		return err
	}
	if orig&muteBit != 0 {
		return nil // the user muted; leave it alone
	}
	if err := os.MkdirAll(a.TmpDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(a.copy(), []byte{orig | muteBit}, 0o644); err != nil {
		return err
	}
	if err := a.Mount.Bind(a.copy(), real); err != nil {
		return fmt.Errorf("audio: bind Volume.dat: %w", err)
	}
	if !a.Mount.Owned(real, a.copy()) {
		_ = a.Mount.Unmount(real)
		return fmt.Errorf("audio: Volume.dat bind not visible")
	}
	if err := a.writeRecord(record{Path: real, Byte: orig}); err != nil {
		_ = a.Mount.Unmount(real)
		return err
	}
	// A failed send keeps the bind and record, so a later restore is safe.
	return a.Cmd.Send("volume mute")
}

// RestoreGlobal undoes MuteGlobal. It is safe to call at any time and is
// what crash repair runs.
func (a *Audio) RestoreGlobal() error {
	r, ok, err := a.readRecord()
	if err != nil {
		// Unreadable record: fall back to the bind itself.
		ok = false
	}
	if !ok {
		if !a.Mount.Owned(a.real(), a.copy()) {
			if err != nil {
				return os.Remove(a.record())
			}
			return nil
		}
		// Bound without a record (died between bind and record). SAM only
		// binds over an unmuted file, so the original mute bit was clear.
		// Read through the bind if the copy itself was deleted.
		src := a.copy()
		if _, err := os.Stat(src); err != nil {
			src = a.real()
		}
		cur, err := readByte(src)
		if err != nil {
			return err
		}
		r = record{Path: a.real(), Byte: cur &^ muteBit}
	}
	action := "volume unmute"
	if r.Byte&muteBit != 0 {
		action = "volume mute"
	}
	if err := a.Cmd.Send(action); err != nil {
		return err
	}
	if a.Mount.Owned(r.Path, a.copy()) {
		// The copy, or r.Path (the bound copy until the unmount) if
		// something wiped /tmp/.SAM_tmp.
		bound := a.copy()
		if _, err := os.Stat(bound); err != nil {
			bound = r.Path
		}
		cur, err := readByte(bound)
		if err != nil {
			return err
		}
		// Record the live state in the bound copy first: if the unmount
		// fails, the next MuteGlobal sees the bit clear and mutes again.
		if err := writeByte(bound, cur&^muteBit|r.Byte&muteBit); err != nil {
			return err
		}
		if err := a.Mount.Unmount(r.Path); err != nil {
			return fmt.Errorf("audio: unmount Volume.dat: %w", err)
		}
		if a.Mount.Mounted(r.Path) {
			return fmt.Errorf("audio: Volume.dat still mounted")
		}
	} else if a.Mount.Mounted(r.Path) {
		return ErrForeignBind
	}
	// The SD byte was hidden by the bind. Make sure its mute bit is the
	// user's; this writes the card only if something changed it.
	if sd, err := readByte(r.Path); err == nil && sd&muteBit != r.Byte&muteBit {
		if err := writeByte(r.Path, r.Byte); err != nil {
			return err
		}
	}
	err = os.Remove(a.record())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func validCore(core string) bool {
	return core != "" && core != "." && core != ".." && !strings.ContainsAny(core, "/\n\r\x00")
}

func (a *Audio) coreTarget(core string) string {
	return filepath.Join(a.coreDir(), core+"_volume.cfg")
}

// srcName is the RAM copy's name for a config file: lower case, because
// the SD card (FAT) is not case-sensitive and /tmp is. Main and SAM spell
// a core differently (MegaDrive, MEGADRIVE): one bind, whatever the case.
func srcName(name string) string { return strings.ToLower(name) }

func (a *Audio) coreSource(core string) string {
	return filepath.Join(a.coreSrcDir(), srcName(core+"_volume.cfg"))
}

func (a *Audio) filterTarget(core string) string {
	return filepath.Join(a.coreDir(), core+"_afilter.cfg")
}

func (a *Audio) filterSource(core string) string {
	return filepath.Join(a.coreSrcDir(), srcName(core+"_afilter.cfg"))
}

// filterFile is where Main looks for SilentFilter: filters_audio beside the
// config folder that holds Volume.dat.
func (a *Audio) filterFile() string {
	return filepath.Join(filepath.Dir(filepath.Clean(a.ConfigDir)), "filters_audio", SilentFilter)
}

// filterCfg is a <core>_afilter.cfg selecting SilentFilter: an enable byte,
// then the name relative to filters_audio.
func filterCfg() []byte {
	return append(append([]byte{1}, SilentFilter...), 0)
}

// MuteCore mutes one core through its volume.cfg and releases any other
// core SAM had muted.
func (a *Audio) MuteCore(core string) error {
	if !validCore(core) {
		return fmt.Errorf("audio: bad core name %q", core)
	}
	if a.Muted() {
		if err := a.RestoreGlobal(); err != nil {
			return err
		}
	}
	target, src := a.coreTarget(core), a.coreSource(core)
	if err := a.releaseCores(target); err != nil {
		return err
	}
	if err := os.MkdirAll(a.coreSrcDir(), 0o755); err != nil {
		return err
	}
	if a.FilterOnly {
		// A volume bind from a session without music goes.
		for i := 0; i < 4 && a.Mount.Owned(target, src); i++ {
			if err := a.Mount.Unmount(target); err != nil {
				return err
			}
		}
		return a.muteFilter(core)
	}
	if err := a.bindCore(target, src, []byte{coreMute}); err != nil {
		return err
	}
	// The volume byte holds; the silent filter is the full mute on top.
	return a.muteFilter(core)
}

// muteFilter binds the silent filter over the core's filter setting. A
// failure leaves the volume mute in place and no filter bind behind.
func (a *Audio) muteFilter(core string) error {
	target, src := a.filterTarget(core), a.filterSource(core)
	if err := a.releaseFilters(target); err != nil {
		return err
	}
	file := a.filterFile()
	if cur, err := os.ReadFile(file); err != nil || string(cur) != silentFilter {
		// Written once: the only SD write the full mute makes.
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(file, []byte(silentFilter), 0o644); err != nil {
			return err
		}
	}
	if err := a.bindCore(target, src, filterCfg()); err != nil {
		if a.Mount.Owned(target, src) {
			_ = a.Mount.Unmount(target)
		}
		return fmt.Errorf("audio: silent filter (core volume only): %w", err)
	}
	return nil
}

// bindCore binds a RAM copy holding data over one of a core's config files.
func (a *Audio) bindCore(target, src string, data []byte) error {
	if a.Mount.Owned(target, src) {
		return os.WriteFile(src, data, 0o644)
	}
	if a.Mount.Mounted(target) {
		return ErrForeignBind
	}
	if _, err := os.Stat(target); errors.Is(err, os.ErrNotExist) {
		// Main needs a file to bind over. An empty one reads as no file at
		// all to Main (volume 0, or the ini's default filter).
		if err := os.MkdirAll(a.coreDir(), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, nil, 0o644); err != nil {
			return err
		}
	}
	// Publish the data before the bind so Main never sees an empty file.
	if err := os.WriteFile(src, data, 0o644); err != nil {
		return err
	}
	if err := a.Mount.Bind(src, target); err != nil {
		return fmt.Errorf("audio: bind %s: %w", filepath.Base(target), err)
	}
	if !a.Mount.Owned(target, src) {
		return fmt.Errorf("audio: %s bind not visible", filepath.Base(target))
	}
	return nil
}

// Settle undoes whatever mute the mode does not use, so a session started
// after a settings change (reload) does not keep the old mode's mute. With
// nothing muted it does nothing.
func (a *Audio) Settle(mode Mode) error {
	switch mode {
	case Off:
		return a.Restore()
	case Global:
		return a.releaseCores("")
	case Core:
		return a.RestoreGlobal()
	}
	return nil
}

// releaseCores unmounts every core volume and filter bind SAM owns except
// keep's core (keep is a _volume.cfg path). A
// bind made twice on one file (a Next landing as a game loads) is two
// mounts: it goes round until none of SAM's is left.
func (a *Audio) releaseCores(keep string) error {
	return a.release(func(t string) bool {
		if keep == "" {
			return true
		}
		// Keeping a core keeps both its files.
		stem := strings.TrimSuffix(keep, "_volume.cfg")
		return !strings.EqualFold(t, stem+"_volume.cfg") && !strings.EqualFold(t, stem+"_afilter.cfg")
	})
}

// releaseFilters unmounts every silent filter bind SAM owns except keep.
func (a *Audio) releaseFilters(keep string) error {
	return a.release(func(t string) bool { return !strings.EqualFold(t, keep) && strings.HasSuffix(t, "_afilter.cfg") })
}

func (a *Audio) release(drop func(string) bool) error {
	var errs []error
	for pass := 0; pass < 4; pass++ {
		released := false
		seen := map[string]bool{}
		for _, t := range a.Mount.Targets() {
			if seen[t] || !isMuteFile(t) || !drop(t) || filepath.Dir(t) != filepath.Clean(a.coreDir()) {
				continue
			}
			seen[t] = true
			src := filepath.Join(a.coreSrcDir(), srcName(filepath.Base(t)))
			if !a.Mount.Owned(t, src) {
				continue // not ours; never touch it
			}
			if err := a.Mount.Unmount(t); err != nil {
				errs = append(errs, err)
				continue
			}
			released = true
		}
		if !released {
			break
		}
	}
	return errors.Join(errs...)
}

// CoreMuted reports whether SAM holds a core's volume or filter muted.
func (a *Audio) CoreMuted() bool {
	for _, t := range a.Mount.Targets() {
		if isMuteFile(t) && filepath.Dir(t) == filepath.Clean(a.coreDir()) &&
			a.Mount.Owned(t, filepath.Join(a.coreSrcDir(), srcName(filepath.Base(t)))) {
			return true
		}
	}
	return false
}

// Restore puts all sound back: core binds and the global mute.
func (a *Audio) Restore() error {
	return errors.Join(a.releaseCores(""), a.RestoreGlobal())
}
