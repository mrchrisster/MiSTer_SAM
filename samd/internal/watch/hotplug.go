package watch

import (
	"context"
	"os"
	"sync"
	"syscall"
)

// watchHotplug signals changes when nodes appear or vanish in /dev/input
// (pads, event nodes) or /dev (hidraw keyboards). The inotify file is closed
// when ctx ends, which ends the reader.
func (w *Watcher) watchHotplug(ctx context.Context, wg *sync.WaitGroup, changes chan<- struct{}) error {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return err
	}
	mask := uint32(syscall.IN_CREATE | syscall.IN_DELETE | syscall.IN_MOVED_TO | syscall.IN_MOVED_FROM)
	added := 0
	for _, dir := range []string{"/dev/input", "/dev"} {
		if _, err := syscall.InotifyAddWatch(fd, w.p.J(dir), mask); err == nil {
			added++
		}
	}
	f := os.NewFile(uintptr(fd), "inotify")
	if added == 0 {
		f.Close()
		return os.ErrNotExist
	}
	stop := context.AfterFunc(ctx, func() { f.Close() })
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer stop()
		defer f.Close()
		buf := make([]byte, 4096)
		for {
			n, err := f.Read(buf)
			if err != nil {
				return
			}
			if relevant(buf[:n]) {
				select {
				case changes <- struct{}{}:
				default:
				}
			}
		}
	}()
	return nil
}

// relevant is true if any event names a js, event, hidraw or mouse node, or the
// input directory itself.
func relevant(b []byte) bool {
	for i := 0; i+syscall.SizeofInotifyEvent <= len(b); {
		ev := unsafePointer(&b[i])
		start := i + syscall.SizeofInotifyEvent
		end := start + int(ev.Len)
		if end > len(b) {
			return true
		}
		name := string(trimNul(b[start:end]))
		i = end
		if hasPrefix(name, "js") || hasPrefix(name, "event") || hasPrefix(name, "hidraw") || hasPrefix(name, "mouse") || name == "input" || ev.Mask&syscall.IN_Q_OVERFLOW != 0 {
			return true
		}
	}
	return false
}

func trimNul(b []byte) []byte {
	for i, c := range b {
		if c == 0 {
			return b[:i]
		}
	}
	return b
}

func hasPrefix(s, p string) bool { return len(s) >= len(p) && s[:len(p)] == p }
