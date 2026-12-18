package session

import (
	"context"
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/launch"
)

// A pad's or the keyboard's mute button turns the sound on and off; the
// socket's CmdSound (the setting already changed) leaves it alone.
func TestMuteButtonToggles(t *testing.T) {
	on := true
	s := &Session{cfg: Config{
		Log:      func(string, ...any) {},
		SoundOn:  func() bool { return on },
		SetSound: func(v bool) { on = v },
	}}
	pad, ok := ParseActivity(joyFile, "Mute")
	if !ok || pad.Kind != CmdSound || !pad.Pad || !pad.Toggle {
		t.Fatalf("pad mute: %+v", pad)
	}
	key, _ := ParseActivity(keyboardFile, "Mute")
	if key.Kind != CmdSound || !key.Key || !key.Toggle {
		t.Fatalf("key mute: %+v", key)
	}
	s.toggleSound(pad)
	if on {
		t.Error("the mute button did not mute")
	}
	s.toggleSound(key)
	if !on {
		t.Error("the mute key did not unmute")
	}
	s.toggleSound(Event{Kind: CmdSound})
	if !on {
		t.Error("the socket's CmdSound toggled again")
	}
}

// The favorite button saves the game and changes nothing else.
func TestFavoriteButton(t *testing.T) {
	ev, ok := ParseActivity(joyFile, "Favorite")
	if !ok || ev.Kind != CmdFavorite || !ev.Pad || !ev.Kind.local() {
		t.Fatalf("pad favorite: %+v", ev)
	}
	if k, _ := ParseActivity(keyboardFile, "Favorite"); k.Kind != CmdFavorite || !k.Key {
		t.Fatalf("key favorite: %+v", k)
	}
	var saved []string
	s := &Session{cfg: Config{
		Log:      func(string, ...any) {},
		Favorite: func(g launch.Game) error { saved = append(saved, g.Name); return nil },
	}}
	s.favorite(launch.Game{Name: "Contra"})
	if len(saved) != 1 || saved[0] != "Contra" {
		t.Fatal(saved)
	}
}

// F on the keyboard during a game: the game is saved and keeps playing.
func TestFavoriteKeyDuringAGame(t *testing.T) {
	r := newRig("nes")
	saved := make(chan string, 1)
	r.s.cfg.ListenKeyboard = true
	r.s.cfg.Favorite = func(g launch.Game) error { saved <- g.Core; return nil }
	done := r.start(context.Background(), "")
	r.waitLaunch(t)
	ev, _ := ParseActivity(keyboardFile, "Favorite")
	r.events <- ev
	select {
	case c := <-saved:
		if c != "nes" {
			t.Fatal(c)
		}
	case <-time.After(time.Second):
		t.Fatal("F saved nothing")
	}
	select {
	case <-done:
		t.Fatal("F ended the session")
	case <-time.After(50 * time.Millisecond):
	}
	r.events <- Event{Kind: CmdPlay}
	r.finish(t, done)
}
