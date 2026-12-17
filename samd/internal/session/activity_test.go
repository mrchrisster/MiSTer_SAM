package session

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseActivity(t *testing.T) {
	cases := []struct {
		file, text string
		want       EventKind
		ok         bool
	}{
		{joyFile, "Start", InputStart, true},
		{joyFile, "Next\n", InputNext, true},
		{joyFile, "zaparoo", InputZaparoo, true},
		{joyFile, "Ignore", CmdIgnore, true},
		{joyFile, "Button pushed", InputOther, true},
		{keyboardFile, "Button pushed", InputKeyboard, true},
		{keyboardFile, "Start", InputStart, true},
		{keyboardFile, "Next", InputNext, true},
		{keyboardFile, "Prev", InputPrev, true},
		{keyboardFile, "Ignore", CmdIgnore, true},
		{keyboardFile, "Pause", CmdPause, true},
		{mouseFile, "x", InputMouse, true},
		{joyFile, " \n", 0, false},
		{"other", "Start", 0, false},
	}
	for _, c := range cases {
		ev, ok := ParseActivity(c.file, c.text)
		if ok != c.ok || ok && ev.Kind != c.want {
			t.Errorf("%s %q: %v %v", c.file, c.text, ev, ok)
		}
	}
}

func TestWatchActivity(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := make(chan Event, 4)
	if err := WatchActivity(ctx, dir, out); err != nil {
		t.Fatal(err)
	}
	expect := func(want EventKind) {
		t.Helper()
		select {
		case ev := <-out:
			if ev.Kind != want {
				t.Fatalf("got %v want %v", ev.Kind, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("no %v", want)
		}
	}
	os.WriteFile(filepath.Join(dir, joyFile), []byte("Start"), 0o644)
	expect(InputStart)
	if b, _ := os.ReadFile(filepath.Join(dir, joyFile)); len(b) != 0 {
		t.Fatal("not emptied")
	}
	// Zaparoo writes with a shell redirect.
	f, _ := os.OpenFile(filepath.Join(dir, joyFile), os.O_WRONLY|os.O_TRUNC, 0)
	f.WriteString("zaparoo")
	f.Close()
	expect(InputZaparoo)
	os.WriteFile(filepath.Join(dir, keyboardFile), []byte("Button pushed"), 0o644)
	expect(InputKeyboard)
	// Clearing files (activity_reset) is not input.
	os.WriteFile(filepath.Join(dir, mouseFile), nil, 0o644)
	select {
	case ev := <-out:
		t.Fatalf("clear read as %v", ev)
	case <-time.After(100 * time.Millisecond):
	}
	cancel()
}

// A key acts only with listenkeyboard on, whatever it does; the same
// action from a pad follows listenjoy.
func TestKeyListening(t *testing.T) {
	ev, _ := ParseActivity(keyboardFile, "Ignore")
	if !ev.Key {
		t.Fatal("keyboard event not marked as a key")
	}
	s := &Session{cfg: Config{ListenJoy: true, ListenKeyboard: false}}
	if s.listening(ev) {
		t.Error("a key counted with listenkeyboard off")
	}
	if !s.listening(Event{Kind: CmdIgnore}) {
		t.Error("a command from the socket must always count")
	}
	if pad, _ := ParseActivity(joyFile, "Ignore"); !pad.Pad || !s.listening(pad) {
		t.Error("a pad's ignore button ignored with listenjoy on")
	}
	s.cfg.ListenKeyboard, s.cfg.ListenJoy = true, false
	if pad, _ := ParseActivity(joyFile, "Ignore"); s.listening(pad) {
		t.Error("a pad's ignore button counted with listenjoy off")
	}
	if st, _ := ParseActivity(keyboardFile, "Start"); !s.listening(st) {
		t.Error("Enter ignored with listenkeyboard on and listenjoy off")
	}
}
