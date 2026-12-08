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

// M82 turns MiSTer into an M82 kiosk, as main's build_m82_list does: the
// M82 menu ROM, then the next game from m82_list.txt, then the menu again,
// in order, starting over at the end. Each shows for 21 seconds. A button
// on a game hands it to the player for m82_game_timer seconds, with sound
// if m82_muted kept it quiet until then.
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
