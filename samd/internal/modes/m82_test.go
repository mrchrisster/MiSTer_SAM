package modes

import (
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/launch"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/session"
)

var nes = []string{
	"/g/NES/Ice Hockey (USA).nes",
	"/g/NES/M82 Game Selectable Working Product Display (USA).nes",
	"/g/NES/Metroid (USA).nes",
	"/g/NES/Super Mario Bros. (World).nes",
	"/g/NES/Super Mario Bros. 3 (USA).nes",
}

func TestM82Sequence(t *testing.T) {
	m, err := BuildM82(nes, []string{"Super Mario Bros.", "", "Zelda", "Metroid"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{m.Bios, nes[3], m.Bios, nes[2], m.Bios, nes[3]}
	for i, w := range want {
		p, _ := m.Next()
		if p.Path != w || p.Core != "nes" {
			t.Fatalf("%d: %s", i, p.Path)
		}
	}
	if _, err := BuildM82(nes[2:], []string{"Metroid"}); err != ErrNoBios {
		t.Fatal(err)
	}
}

func TestM82ButtonHandsOver(t *testing.T) {
	m, _ := BuildM82(nes, []string{"Metroid"})
	unmuted := 0
	m.Unmute = func() error { unmuted++; return nil }
	bios, _ := m.Next()
	if left, keep := m.Extend(session.Event{Kind: session.InputOther}, launch.Game{Path: bios.Path}); !keep || left != 0 || unmuted != 0 {
		t.Fatal("a press on the M82 menu changed something")
	}
	game, _ := m.Next()
	left, keep := m.Extend(session.Event{Kind: session.InputOther}, launch.Game{Path: game.Path})
	if !keep || left != 180*time.Second || unmuted != 1 {
		t.Fatalf("%v %v %d", left, keep, unmuted)
	}
	if _, _ = m.Extend(session.Event{Kind: session.InputOther}, launch.Game{Path: game.Path}); unmuted != 1 {
		t.Fatal("extended twice")
	}
}
