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
		{joyFile, "Button pushed", InputOther, true},
		{keyboardFile, "Button pushed", InputKeyboard, true},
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
