package session

import (
	"sync"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/launch"
)

// HistoryLen is how many launched games History keeps.
const HistoryLen = 20

// History is the games SAM launched, newest last, for "previous game". The
// daemon owns one for its whole life, so it survives a settings reload and
// a new session: the game before is the game before, whichever session
// showed it. The newest entry is the game on screen while a session plays.
type History struct {
	mu    sync.Mutex
	games []launch.Game
}

// Push records a game that just started.
func (h *History) Push(g launch.Game) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.games = append(h.games, g)
	if len(h.games) > HistoryLen {
		h.games = append(h.games[:0:0], h.games[len(h.games)-HistoryLen:]...)
	}
}

// replayable: a game SAM can launch again by core and path. Amiga games
// have no path (the core picks through AGS), so they are passed over.
func replayable(g launch.Game) bool { return g.Core != "" && g.Path != "" }

// Previous is the game before the one on screen, if there is one to go
// back to.
func (h *History) Previous() (launch.Game, bool) {
	if h == nil {
		return launch.Game{}, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := len(h.games) - 2; i >= 0; i-- {
		if replayable(h.games[i]) {
			return h.games[i], true
		}
	}
	return launch.Game{}, false
}

// Back drops the game on screen and returns the one before it, removed
// too: launching it pushes it again, so going back twice goes two games
// back. ok is false, and nothing changes, when there is none.
func (h *History) Back() (launch.Game, bool) {
	if h == nil {
		return launch.Game{}, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := len(h.games) - 2; i >= 0; i-- {
		if replayable(h.games[i]) {
			g := h.games[i]
			h.games = h.games[:i]
			return g, true
		}
	}
	return launch.Game{}, false
}
