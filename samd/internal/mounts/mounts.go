// Package mounts makes and checks the bind mounts SAM uses to keep runtime
// state off the SD card (mute files, boot ROM blockers).
//
// SAM only ever removes a bind it can prove it owns: the target must be a
// mount point and must be the same file as SAM's own source in /tmp.
package mounts

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

// Mounter binds and unbinds files and folders.
type Mounter interface {
	Bind(src, dst string) error
	Unmount(dst string) error // lazy (MNT_DETACH)
	Mounted(dst string) bool
	// Owned reports whether dst is currently a bind of src.
	Owned(dst, src string) bool
	// Targets lists every mount point, in /proc/mounts order.
	Targets() []string
}

// Linux is the real Mounter.
type Linux struct {
	MountsFile string // default /proc/mounts
	MountInfo  string // default /proc/self/mountinfo
}

func (l Linux) Bind(src, dst string) error {
	return syscall.Mount(src, dst, "", syscall.MS_BIND, "")
}

func (l Linux) Unmount(dst string) error {
	return syscall.Unmount(dst, syscall.MNT_DETACH)
}

func (l Linux) Targets() []string {
	p := l.MountsFile
	if p == "" {
		p = "/proc/mounts"
	}
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	return ParseTargets(bufio.NewScanner(f))
}

func (l Linux) Mounted(dst string) bool {
	for _, t := range l.Targets() {
		if t == dst || sameFile(t, dst) {
			return true
		}
	}
	return false
}

func (l Linux) Owned(dst, src string) bool {
	if !l.Mounted(dst) {
		return false
	}
	return sameFile(dst, src) || l.boundFrom(dst, src)
}

// boundFrom reports whether the top mount on dst was bound from a file
// named like src (its folder and name), even if that file has since been
// deleted or replaced: a script that wipes /tmp/.SAM_tmp mid-session must
// not leave SAM unable to undo its own binds.
func (l Linux) boundFrom(dst, src string) bool {
	p := l.MountInfo
	if p == "" {
		p = "/proc/self/mountinfo"
	}
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	root := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		// id parent major:minor root mountpoint ...
		fl := strings.Fields(sc.Text())
		if len(fl) >= 5 && (Unescape(fl[4]) == dst || strings.EqualFold(Unescape(fl[4]), dst) && sameFile(Unescape(fl[4]), dst)) {
			root = Unescape(fl[3]) // the last line is the top mount
		}
	}
	if root == "" {
		return false
	}
	root = strings.TrimSuffix(root, "//deleted")
	want := "/" + filepath.Base(filepath.Dir(src)) + "/" + filepath.Base(src)
	// Any case: a bind made under another spelling of a FAT name
	// (MEGADRIVE_volume.cfg) is still SAM's to undo.
	return len(root) >= len(want) && strings.EqualFold(root[len(root)-len(want):], want)
}

func sameFile(a, b string) bool {
	sa, err := os.Stat(a)
	if err != nil {
		return false
	}
	sb, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(sa, sb)
}

// ParseTargets reads the mount point column of /proc/mounts, undoing the
// kernel's octal escapes (\040 space, \011 tab, \012 newline, \134 backslash).
func ParseTargets(s *bufio.Scanner) []string {
	var out []string
	for s.Scan() {
		f := strings.Fields(s.Text())
		if len(f) < 2 {
			continue
		}
		out = append(out, Unescape(f[1]))
	}
	return out
}

// Unescape undoes /proc/mounts octal escapes.
func Unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) && isOct(s[i+1]) && isOct(s[i+2]) && isOct(s[i+3]) {
			b.WriteByte((s[i+1]-'0')<<6 | (s[i+2]-'0')<<3 | (s[i+3] - '0'))
			i += 3
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isOct(c byte) bool { return c >= '0' && c <= '7' }

// Fake is an in-memory Mounter for tests. A bound target reads as its
// source only through Resolve; tests use it to check what Main would see.
type Fake struct {
	Binds      map[string]string // dst -> src
	Order      []string
	FailBind   bool
	FailUmount bool
	Log        []string
	mu         sync.Mutex // the methods may run beside a test's checks
}

func NewFake() *Fake { return &Fake{Binds: map[string]string{}} }

func (f *Fake) Bind(src, dst string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Log = append(f.Log, "bind "+dst)
	if f.FailBind {
		return syscall.EPERM
	}
	if _, err := os.Stat(dst); err != nil {
		return err
	}
	f.Binds[dst] = src
	f.Order = append(f.Order, dst)
	return nil
}

func (f *Fake) Unmount(dst string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Log = append(f.Log, "umount "+dst)
	if f.FailUmount {
		return syscall.EBUSY
	}
	if _, ok := f.Binds[dst]; !ok {
		return syscall.EINVAL
	}
	delete(f.Binds, dst)
	for i, d := range f.Order {
		if d == dst {
			f.Order = append(f.Order[:i], f.Order[i+1:]...)
			break
		}
	}
	return nil
}

func (f *Fake) Mounted(dst string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.Binds[dst]
	return ok
}

func (f *Fake) Owned(dst, src string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.Binds[dst] == src && src != ""
}

func (f *Fake) Targets() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.Order...)
}

// Resolve returns the file a reader of p would see.
func (f *Fake) Resolve(p string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if s, ok := f.Binds[p]; ok {
		return s
	}
	return p
}
