package session

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// Activity files, as main and Zaparoo write them.
const (
	joyFile      = "SAM_Joy_Activity"
	keyboardFile = "SAM_Keyboard_Activity"
	mouseFile    = "SAM_Mouse_Activity"
)

// ParseActivity maps an activity file and its text to an event, as
// run_countdown_timer and handle_joy_activity read them. Empty text is no
// activity (a cleared file).
func ParseActivity(file, text string) (Event, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Event{}, false
	}
	switch file {
	case joyFile:
		switch text {
		case "Start":
			return Event{Kind: InputStart}, true
		case "Next":
			return Event{Kind: InputNext}, true
		case "Prev":
			return Event{Kind: InputPrev}, true
		case "zaparoo":
			return Event{Kind: InputZaparoo}, true
		case "Ignore":
			// A pad's own ignore button (sam_controllers.custom.json).
			return Event{Kind: CmdIgnore, Pad: true}, true
		case "Mute":
			// A pad's mute button: sound on or off.
			return Event{Kind: CmdSound, Pad: true, Toggle: true}, true
		case "Favorite":
			return Event{Kind: CmdFavorite, Pad: true}, true
		}
		return Event{Kind: InputOther}, true
	case keyboardFile:
		// The keys the watcher names (keyboardKeys in watch): the SAM
		// controller's keys on the MiSTer's own keyboard.
		switch text {
		case "Start":
			return Event{Kind: InputStart, Key: true}, true
		case "Next":
			return Event{Kind: InputNext, Key: true}, true
		case "Prev":
			return Event{Kind: InputPrev, Key: true}, true
		case "Ignore":
			return Event{Kind: CmdIgnore, Key: true}, true
		case "Mute":
			return Event{Kind: CmdSound, Key: true, Toggle: true}, true
		case "Favorite":
			return Event{Kind: CmdFavorite, Key: true}, true
		}
		return Event{Kind: InputKeyboard}, true
	case mouseFile:
		return Event{Kind: InputMouse}, true
	}
	return Event{}, false
}

// WatchActivity sends an event whenever an activity file in dir gets text,
// then empties the file, like main's truncate. It uses inotify, so it costs
// nothing while nobody touches the controls. It stops when ctx ends.
func WatchActivity(ctx context.Context, dir string, out chan<- Event) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return err
	}
	if _, err := syscall.InotifyAddWatch(fd, dir, syscall.IN_CLOSE_WRITE|syscall.IN_MODIFY|syscall.IN_MOVED_TO); err != nil {
		syscall.Close(fd)
		return err
	}
	f := os.NewFile(uintptr(fd), "inotify")
	stop := context.AfterFunc(ctx, func() { f.Close() })
	go func() {
		defer stop()
		defer f.Close()
		buf := make([]byte, 4096)
		for {
			n, err := f.Read(buf)
			if err != nil {
				return
			}
			for _, name := range eventNames(buf[:n]) {
				if name != joyFile && name != keyboardFile && name != mouseFile {
					continue
				}
				p := filepath.Join(dir, name)
				b, err := os.ReadFile(p)
				if err != nil || len(b) == 0 {
					continue
				}
				// Empty it so the same press is not read twice; the
				// truncate's own event finds an empty file.
				os.Truncate(p, 0)
				if ev, ok := ParseActivity(name, string(b)); ok {
					select {
					case out <- ev:
					case <-ctx.Done():
						return
					}
				}
			}
		}
	}()
	return nil
}

func eventNames(b []byte) []string {
	var out []string
	seen := map[string]bool{}
	for i := 0; i+syscall.SizeofInotifyEvent <= len(b); {
		ev := (*syscall.InotifyEvent)(unsafe.Pointer(&b[i]))
		start := i + syscall.SizeofInotifyEvent
		end := start + int(ev.Len)
		if end > len(b) {
			break
		}
		name := strings.TrimRight(string(b[start:end]), "\x00")
		i = end
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}
