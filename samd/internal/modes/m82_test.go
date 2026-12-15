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

// Game Select (Next) on a game goes past the menu ROM to the next game,
// wrapping at the end; on the menu ROM it leaves the order alone.
func TestM82GameSelect(t *testing.T) {
	m, _ := BuildM82(nes, []string{"Ice Hockey", "Metroid", "Super Mario Bros. 3"})
	next := func() string { p, _ := m.Next(); return p.Path }
	if p := next(); p != m.Bios {
		t.Fatal(p)
	}
	m.Skip(launch.Game{Path: m.Bios}) // on the menu ROM: its game is next anyway
	if p := next(); p != nes[0] {
		t.Fatal(p)
	}
	m.Skip(launch.Game{Path: nes[0]})
	if p := next(); p != nes[2] {
		t.Fatalf("Game Select on Ice Hockey gave %s", p)
	}
	m.Skip(launch.Game{Path: nes[2]})
	if p := next(); p != nes[4] {
		t.Fatal(p)
	}
	m.Skip(launch.Game{Path: nes[4]}) // the last game: back to the first
	if p := next(); p != nes[0] {
		t.Fatal(p)
	}
	if p := next(); p != m.Bios { // no Game Select: the menu ROM again
		t.Fatal(p)
	}
}

// Start is one more button on a kiosk: it hands a game over like any other.
func TestM82StartHandsOver(t *testing.T) {
	m, _ := BuildM82(nes, []string{"Metroid"})
	m.Next()
	game, _ := m.Next()
	if left, keep := m.Extend(session.Event{Kind: session.InputStart}, launch.Game{Path: game.Path}); !keep || left != 180*time.Second {
		t.Fatal(left, keep)
	}
}

// Start on the M82 menu ROM quits; Start on a game and other buttons on the
// menu don't.
func TestM82Quit(t *testing.T) {
	m, _ := BuildM82(nes, []string{"Metroid"})
	bios, game := launch.Game{Path: m.Bios}, launch.Game{Path: nes[2]}
	start, other := session.Event{Kind: session.InputStart}, session.Event{Kind: session.InputOther}
	if !m.Quit(start, bios) || m.Quit(start, game) || m.Quit(other, bios) {
		t.Fatal("wrong quit rule")
	}
}
