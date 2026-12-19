package session

import (
	"context"
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/launch"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/picker"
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

// Mute/unmute during a video applies sound live without interrupting playback.
func TestVideoSoundAppliesLive(t *testing.T) {
	on := false
	applied := make(chan bool, 4)
	release := make(chan struct{})
	s := New(Config{
		Log:            func(string, ...any) {},
		ListenKeyboard: true,
		SoundOn:        func() bool { return on },
		SetSound:       func(v bool) { on = v },
		VideoSound:     func() { applied <- on },
		Video: func(ctx context.Context, file string) error {
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	})
	events := make(chan Event, 4)
	done := make(chan bool, 1)
	go func() {
		_, ok := s.playVideo(context.Background(), picker.Pick{Video: "/tmp/NES-Mario.mp4", Core: "nes"}, events)
		done <- ok
	}()
	// Socket unmute: SetSound already flipped on=true before sending CmdSound.
	on = true
	events <- Event{Kind: CmdSound}
	select {
	case got := <-applied:
		if !got {
			t.Fatal("expected VideoSound with sound on")
		}
	case <-time.After(time.Second):
		t.Fatal("VideoSound not called for socket CmdSound")
	}
	// Keyboard mute toggle: flips on=false and calls VideoSound.
	key, _ := ParseActivity(keyboardFile, "Mute")
	events <- key
	select {
	case got := <-applied:
		if got {
			t.Fatal("expected VideoSound with sound muted")
		}
	case <-time.After(time.Second):
		t.Fatal("VideoSound not called for keyboard CmdSound")
	}
	select {
	case <-done:
		t.Fatal("CmdSound interrupted video playback")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if ok := <-done; ok {
		t.Fatal("expected normal video end")
	}
}
