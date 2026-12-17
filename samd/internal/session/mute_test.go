package session

import "testing"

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
