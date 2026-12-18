package picker

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
)

// Played is what SAM played lately, across sessions: each core's games and
// the cores in order, newest last. A session is built anew at every start
// (any press stops SAM, the idle timer starts it again) and a settings
// reload, so the norepeat shuffle list alone forgot what played: a tester
// who pressed buttons often saw the same Neo Geo game within half an hour
// and Ecco CD four times in two hours (MW, 2026-12-17). The daemon keeps
// one for its life and records every game that launched; the file keeps it
// over a samd restart (an update), in /tmp, so nothing is written to the
// card during attract mode.
type Played struct {
	mu    sync.Mutex
	path  string
	Games map[string][]string `json:"games"`
	Cores []string            `json:"cores"`
	// Titles are "core<tab>title" of the games in order: Home
	// Alone is on seven systems' Christmas lists, and each system's own
	// norepeat let it come back from the next one (Christoph, 2026-12-18).
	Titles []string `json:"titles"`
}

// TitleGap is how many games play before a title comes back from another
// system, when a system has another game to show instead.
const TitleGap = 25

// PlayedGames is how many games of a core Played keeps; PlayedCores how
// many cores.
const (
	PlayedGames = 1000
	PlayedCores = 200
)

// LoadPlayed reads path ("" keeps it in memory only). A missing or broken
// file starts empty.
func LoadPlayed(path string) *Played {
	h := &Played{path: path, Games: map[string][]string{}}
	if path == "" {
		return h
	}
	if b, err := os.ReadFile(path); err == nil {
		var f Played
		if json.Unmarshal(b, &f) == nil {
			if f.Games != nil {
				h.Games = f.Games
			}
			h.Cores = f.Cores
			h.Titles = f.Titles
		}
	}
	return h
}

// Add records a game that launched.
func (h *Played) Add(core, game string) {
	if h == nil || core == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if game != "" {
		g := append(removeOne(h.Games[core], game), game)
		if len(g) > PlayedGames {
			g = append([]string(nil), g[len(g)-PlayedGames:]...)
		}
		h.Games[core] = g
	}
	h.Cores = append(h.Cores, core)
	if len(h.Cores) > PlayedCores {
		h.Cores = append([]string(nil), h.Cores[len(h.Cores)-PlayedCores:]...)
	}
	if t := Title(game); t != "" {
		h.Titles = append(h.Titles, core+"\t"+t)
		if len(h.Titles) > PlayedCores {
			h.Titles = append([]string(nil), h.Titles[len(h.Titles)-PlayedCores:]...)
		}
	}
	h.save()
}

func (h *Played) save() {
	if h.path == "" {
		return
	}
	b, err := json.Marshal(h)
	if err != nil {
		return
	}
	os.MkdirAll(filepath.Dir(h.path), 0o755)
	tmp := h.path + ".new"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, h.path)
	}
}

// recentGames is the core's last n games played.
func (h *Played) recentGames(core string, n int) map[string]bool {
	out := map[string]bool{}
	if h == nil || n <= 0 {
		return out
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	g := h.Games[core]
	for i := len(g) - 1; i >= 0 && len(out) < n; i-- {
		out[g[i]] = true
	}
	return out
}

// recentTitles is the titles of the last n games played on systems other
// than core (its own repeats are norepeat's).
func (h *Played) recentTitles(n int, core string) map[string]bool {
	out := map[string]bool{}
	if h == nil {
		return out
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := len(h.Titles) - 1; i >= 0 && i >= len(h.Titles)-n; i-- {
		if c, t, ok := strings.Cut(h.Titles[i], "\t"); ok && c != core {
			out[t] = true
		}
	}
	return out
}

// Title is a game's title for telling the same game on two systems apart
// from two games: the file name without its folder, extension and the
// tags in brackets, in lower case. "/games/NES/Home Alone (USA).nes" and
// "/games/GB/Home Alone (USA, Europe).gb" are both "home alone".
func Title(game string) string {
	if game == "" {
		return ""
	}
	base := path.Base(game)
	if i := strings.LastIndex(base, "."); i > 0 {
		base = base[:i]
	}
	if i := strings.IndexAny(base, "(["); i > 0 {
		base = base[:i]
	}
	return strings.ToLower(strings.Join(strings.Fields(base), " "))
}

// recentCores is the last n different cores played, newest first.
func (h *Played) recentCores(n int) []string {
	if h == nil || n <= 0 {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	for i := len(h.Cores) - 1; i >= 0 && len(out) < n; i-- {
		if !contains(out, h.Cores[i]) {
			out = append(out, h.Cores[i])
		}
	}
	return out
}

func removeOne(l []string, s string) []string {
	for i, x := range l {
		if x == s {
			return append(append([]string(nil), l[:i]...), l[i+1:]...)
		}
	}
	return l
}

// withoutRecent leaves out of games the ones the core played lately: up to
// three quarters of the list, the most recent first, so a list always has
// games to draw from and a short one still varies.
func (h *Played) withoutRecent(core string, games []string) ([]string, int) {
	if h == nil || len(games) < 2 {
		return games, 0
	}
	recent := h.recentGames(core, len(games)*3/4)
	if len(recent) == 0 {
		return games, 0
	}
	out := make([]string, 0, len(games))
	for _, g := range games {
		if !recent[g] {
			out = append(out, g)
		}
	}
	if len(out) == 0 {
		return games, 0
	}
	return out, len(games) - len(out)
}

// freshCores is from without the cores played lately, as many as half of
// them, so a new session's first game and first round open with cores
// that have not been on for a while; from when that leaves none.
func (h *Played) freshCores(from []string) []string {
	if h == nil || len(from) < 2 {
		return from
	}
	recent := h.recentCores(len(from) / 2)
	var out []string
	for _, c := range from {
		if !contains(recent, c) {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return from
	}
	return out
}
