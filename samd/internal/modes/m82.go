// Package modes holds SAM's special game modes. Each one supplies its own
// game order and input rules to an ordinary session.
package modes

import (
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/launch"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/picker"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/session"
)

// M82 turns MiSTer into an M82 kiosk, as the bash SAM did (main-pre-samd:
// build_m82_list, check_list, handle_joy_activity and the MCP's M82 branch;
// ai_docs/m82.md): the M82 menu ROM, then the next game from m82_list.txt,
// then the menu again, in order, starting over at the end. Each shows for
// 21 seconds. Any button but Next (Start included), a key or the mouse on a
// game hands it to the player for m82_game_timer seconds, once, with sound
// if m82_muted kept it quiet until then; on the menu ROM they do nothing.
// Next is the cabinet's Game Select: from a game it goes past the menu ROM
// straight to the next game. Start on the menu ROM quits to MiSTer's menu
// (decided 2026-12-12; the old SAM had only the OSD), as does the OSD.
type M82 struct {
	Bios     string        // the "M82 Game" ROM path
	Games    []string      // one NES path per m82_list.txt title, in order
	Show     time.Duration // per slot; main: 21 s
	PlayTime time.Duration // m82_game_timer
	Unmute   func() error  // m82_muted: sound back when a player takes over

	mu       sync.Mutex
	next     int // index into the bios/game sequence
	extended bool
}

// ErrNoBios means no NES ROM named "M82 Game..." was found.
var ErrNoBios = errors.New(`M82: no NES ROM named "M82 Game..." in the NES list`)

// BuildM82 makes the sequence from the full NES list and m82_list.txt's
// titles: the BIOS is the first ROM whose name contains "m82 game" (any
// case); each title takes the first ROM containing it (exact case, like
// main's fgrep). Titles with no ROM are skipped.
func BuildM82(nes, titles []string) (*M82, error) {
	m := &M82{Show: 21 * time.Second, PlayTime: 180 * time.Second}
	for _, p := range nes {
		if strings.Contains(strings.ToLower(p), "m82 game") {
			m.Bios = p
			break
		}
	}
	if m.Bios == "" {
		return nil, ErrNoBios
	}
	for _, t := range titles {
		if t = strings.TrimSpace(t); t == "" {
			continue // an empty title would match every ROM
		}
		for _, p := range nes {
			if p != m.Bios && strings.Contains(p, t) {
				m.Games = append(m.Games, p)
				break
			}
		}
	}
	if len(m.Games) == 0 {
		return nil, errors.New("M82: none of the m82_list.txt titles are in the NES list")
	}
	return m, nil
}

// Next is the session's picker: BIOS, game, BIOS, game...
func (m *M82) Next() (picker.Pick, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.extended = false
	i := m.next
	m.next = (m.next + 1) % (2 * len(m.Games))
	if i%2 == 0 {
		return picker.Pick{Core: "nes", Path: m.Bios}, nil
	}
	return picker.Pick{Core: "nes", Path: m.Games[i/2]}, nil
}

func (m *M82) NextOn(string) (picker.Pick, error) { return m.Next() }
func (m *M82) Drop(string)                        {}

// Exclude takes a game out of the rotation for this session.
func (m *M82) Exclude(_, game string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, g := range m.Games {
		if g == game && len(m.Games) > 1 {
			m.Games = append(m.Games[:i], m.Games[i+1:]...)
			m.next %= 2 * len(m.Games)
			return
		}
	}
}

// Skip is the session's Next hook, main's "Skipping M82 and jump to next
// game": Next on a game drops the menu ROM that follows it, so the next
// game comes straight up. Next on the menu ROM goes to its game as usual.
func (m *M82) Skip(g launch.Game) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if g.Path != m.Bios && m.next%2 == 0 {
		m.next = (m.next + 1) % (2 * len(m.Games))
	}
}

// Quit is the session's quit hook: Start on the M82 menu ROM ends the kiosk
// and goes back to MiSTer's menu. Other buttons there do nothing, and Start
// on a game hands it over like any button, so a passer-by can't end it.
func (m *M82) Quit(ev session.Event, g launch.Game) bool {
	return ev.Kind == session.InputStart && g.Path == m.Bios
}

// Extend is the session hook: a button on a game (not the M82 menu) gives
// it PlayTime once and turns the sound on.
func (m *M82) Extend(ev session.Event, g launch.Game) (time.Duration, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if g.Path == m.Bios || m.extended {
		return 0, true // presses on the menu, or after the hand-over, change nothing
	}
	m.extended = true
	if m.Unmute != nil {
		m.Unmute()
	}
	return m.PlayTime, true
}
