package daemon

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"sort"
	"strconv"
	"strings"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/cores"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/lists"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/modes"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/picker"
)

// themeLists are a themed session's lists: SAM_Themes/<core>_<theme>.txt,
// or the user's own <core>_<theme>_custom.txt beside it, played as Best of
// plays its lists. Console Wars plays the best-of lists instead.
func (d *Daemon) themeLists(theme string, corelist []string, filters func(string) lists.Filters) *bestofLists {
	if theme == "consolewars" {
		bl := d.bestofLists(corelist, filters)
		// A system with no best-of list still plays, all its games.
		bl.cores, bl.passThrough = corelist, true
		return bl
	}
	return d.curatedLists(theme, d.j(ThemesDir), corelist, filters)
}

// themeName is how the log and the errors name a theme.
var themeName = map[string]string{
	"timemachine": "Time Machine", "consolewars": "Console Wars", "samegame": "Same Game, Every System",
	"saturday": "Saturday Morning", "arcadenight": "Arcade Night", "sportsbar": "Sports Bar", "hiddengems": "Hidden Gems",
}

// innerPicker is what the theme pickers need of a session's picker.
type innerPicker interface {
	Next() (picker.Pick, error)
	NextOn(core string) (picker.Pick, error)
	Drop(core string)
	Exclude(core, game string)
	Active() []string
	Ready(core string) bool
	Playable(core string) []string
	Warm()
}

// ---------------------------------------------------------------------
// Grouped modes: Time Machine (a group is a year) and Same Game, Every
// System (a group is one game, its line on each system's list).

// groupPicker plays one group at a time: up to per games from it (0: one
// game on each system that has it), then the next group, around again
// after the last.
type groupPicker struct {
	inner  innerPicker
	label  string
	groups []groupSet
	at     int
	per    int
	// minCores leaves out a group fewer systems have (Same Game: a game
	// on one system isn't every system's).
	minCores int
	played   int
	usedLine map[string]bool // core + "\x00" + line, this group
	usedCore map[string]bool // this group
	seen     map[string]bool // games played this session, played again only when a group has nothing new
	last     string
	rand     *rand.Rand
	log      func(string, ...any)
	started  bool
	index    map[string]modes.Index // core -> its playable games, by key
	indexed  map[string]int         // core -> len(playable) the index was built from
}

// gameIndex is a core's playable games by key, built again when the
// playable list changes (a scan that finished).
func (g *groupPicker) gameIndex(core string, playable []string) modes.Index {
	if g.index == nil {
		g.index, g.indexed = map[string]modes.Index{}, map[string]int{}
	}
	if ix, ok := g.index[core]; ok && g.indexed[core] == len(playable) {
		return ix
	}
	ix := modes.NewIndex(playable)
	g.index[core], g.indexed[core] = ix, len(playable)
	return ix
}

// groupSet is one group: each system's lines for it.
type groupSet struct {
	name  string
	lines map[string][]string // core -> title lines
}

// mergeGroups joins each system's groups by name, in the order first seen.
func mergeGroups(text map[string]string, corelist []string) []groupSet {
	var out []groupSet
	at := map[string]int{}
	for _, c := range corelist {
		for _, g := range modes.Groups(text[c]) {
			k := strings.ToLower(g.Name)
			i, ok := at[k]
			if !ok {
				i = len(out)
				at[k] = i
				out = append(out, groupSet{name: g.Name, lines: map[string][]string{}})
			}
			out[i].lines[c] = append(out[i].lines[c], g.Lines...)
		}
	}
	return out
}

type groupCand struct{ core, line, path string }

func (g *groupPicker) key(core, line string) string { return core + "\x00" + line }

// cands are the group's games this session can play: on active systems,
// not played from this group yet. With ready, only systems whose lists
// need no scan.
func (g *groupPicker) cands(gs groupSet, ready bool) []groupCand {
	var out []groupCand
	for _, c := range g.inner.Active() {
		lines := gs.lines[c]
		if len(lines) == 0 || g.usedCore[c] && g.per == 0 || ready && !g.inner.Ready(c) {
			continue
		}
		playable := g.inner.Playable(c)
		if len(playable) == 0 {
			continue
		}
		ix := g.gameIndex(c, playable)
		for _, l := range lines {
			if g.usedLine[g.key(c, l)] {
				continue
			}
			if m := ix.Match(l); m != "" {
				out = append(out, groupCand{c, l, m})
			}
		}
	}
	return out
}

// systems is how many systems have a game of the group.
func systems(cands []groupCand) int {
	n := map[string]bool{}
	for _, c := range cands {
		n[c.core] = true
	}
	return len(n)
}

func (g *groupPicker) enter(i int) {
	g.at, g.played = i, 0
	g.usedLine, g.usedCore = map[string]bool{}, map[string]bool{}
	g.log("%s: %s", g.label, g.groups[i].name)
}

func (g *groupPicker) Next() (picker.Pick, error) {
	if !g.started {
		g.started = true
		g.inner.Warm()
		g.enter(g.at)
	}
	for tries := 0; tries <= len(g.groups); tries++ {
		if g.per == 0 || g.played < g.per {
			// first the systems whose lists are at hand, so a pick never
			// waits for a scan the background is still doing
			for _, ready := range []bool{true, false} {
				cs := g.cands(g.groups[g.at], ready)
				if g.played == 0 && systems(cs) < g.minCores && !ready {
					break
				}
				if g.played == 0 && systems(cs) < g.minCores {
					continue
				}
				if c, ok := g.choose(cs); ok {
					g.played++
					g.usedLine[g.key(c.core, c.line)] = true
					g.usedCore[c.core] = true
					g.seen[c.path] = true
					g.last = c.core
					return picker.Pick{Core: c.core, Path: c.path}, nil
				}
			}
		}
		g.enter((g.at + 1) % len(g.groups))
	}
	return picker.Pick{}, fmt.Errorf("%s: %w", g.label, picker.ErrNoGames)
}

// choose prefers a game not seen this session on a system that has not
// played this group, and not the system that just played.
func (g *groupPicker) choose(cs []groupCand) (groupCand, bool) {
	if len(cs) == 0 {
		return groupCand{}, false
	}
	best, score := []groupCand(nil), 1<<30
	for _, c := range cs {
		s := 0
		if g.seen[c.path] {
			s += 4
		}
		if g.usedCore[c.core] {
			s += 2
		}
		if c.core == g.last {
			s++
		}
		if s < score {
			best, score = nil, s
		}
		if s == score {
			best = append(best, c)
		}
	}
	return best[g.rand.IntN(len(best))], true
}

func (g *groupPicker) NextOn(core string) (picker.Pick, error) { return g.inner.NextOn(core) }
func (g *groupPicker) Drop(core string)                        { g.inner.Drop(core) }
func (g *groupPicker) Exclude(core, game string) {
	g.inner.Exclude(core, game)
	g.seen[game] = true
}

// yearRange reads timemachine_years: "" (every year), "1991" (that year
// only), "1985-1995", or a decade ("1980s", "90s").
func yearRange(s string) (from, to int, err error) {
	s = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), " ", ""))
	if s == "" || s == "all" {
		return 0, 9999, nil
	}
	if strings.HasSuffix(s, "s") {
		y, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSuffix(s, "s"), "'"))
		if err != nil {
			return 0, 0, fmt.Errorf("timemachine_years=%q: a year, a range (1985-1995) or a decade (1980s)", s)
		}
		if y < 100 {
			y += 1900
		}
		return y - y%10, y - y%10 + 9, nil
	}
	a, b, isRange := strings.Cut(s, "-")
	from, err = strconv.Atoi(a)
	if err == nil && isRange {
		to, err = strconv.Atoi(b)
	} else {
		to = from
	}
	if err != nil || from > to {
		return 0, 0, fmt.Errorf("timemachine_years=%q: a year, a range (1985-1995) or a decade (1980s)", s)
	}
	return from, to, nil
}

// timeMachine is Time Machine's picker: the years of the range in order,
// timemachine_games games a year (default 5), around again after the
// last. With every year it starts at a random one, with a range at its
// first.
func (d *Daemon) timeMachine(v ini.Values, inner innerPicker, bl *bestofLists, rnd *rand.Rand) (*groupPicker, error) {
	from, to, err := yearRange(v["timemachine_years"])
	if err != nil {
		return nil, err
	}
	var years []groupSet
	for _, g := range mergeGroups(bl.text, bl.cores) {
		if y, err := strconv.Atoi(g.name); err == nil && y >= from && y <= to {
			years = append(years, g)
		}
	}
	if len(years) == 0 {
		return nil, fmt.Errorf("Time Machine: no games from %s on the lists of the corelist's systems", strings.TrimSpace(v["timemachine_years"]))
	}
	sort.Slice(years, func(i, j int) bool { return years[i].name < years[j].name })
	per := v.Int("timemachine_games", 5)
	if per < 1 {
		per = 5
	}
	g := &groupPicker{inner: inner, label: "Time Machine", groups: years, per: per, minCores: 1,
		seen: map[string]bool{}, rand: rnd, log: d.o.Log}
	if from == 0 {
		g.at = rnd.IntN(len(years))
	}
	return g, nil
}

// sameGame is Same Game, Every System's picker: one game at a time, played
// once on each system that has it, the games in a random order.
func (d *Daemon) sameGame(inner innerPicker, bl *bestofLists, rnd *rand.Rand) (*groupPicker, error) {
	games := mergeGroups(bl.text, bl.cores)
	if len(games) == 0 {
		return nil, errors.New("Same Game, Every System: no games on the lists of the corelist's systems")
	}
	rnd.Shuffle(len(games), func(i, j int) { games[i], games[j] = games[j], games[i] })
	return &groupPicker{inner: inner, label: "Same Game", groups: games, per: 0, minCores: 2,
		seen: map[string]bool{}, rand: rnd, log: d.o.Log}, nil
}

// ---------------------------------------------------------------------
// Console Wars: two rival systems in turn, consolewars_games games a
// match (default 6, three each), then the next match.

// matchup is two rival systems.
type matchup struct{ a, b string }

// Matchups are Console Wars' rivalries, in the order they come up (from a
// random one).
var Matchups = []matchup{
	{"genesis", "snes"}, {"nes", "sms"}, {"gb", "gg"}, {"tgfx16", "genesis"}, {"psx", "saturn"},
	{"n64", "psx"}, {"atari2600", "intellivision"}, {"colecovision", "intellivision"}, {"atari7800", "nes"},
	{"atarilynx", "gb"}, {"megacd", "tgfx16cd"}, {"jaguar", "3do"}, {"neogeo", "snes"}, {"gba", "wonderswancolor"},
	{"amiga", "ao486"}, {"c64", "atari2600"}, {"s32x", "snes"}, {"saturn", "n64"},
}

func coreName(id string) string {
	if c, ok := cores.Get(id); ok && c.Pretty != "" {
		return c.Pretty
	}
	return id
}

type warsPicker struct {
	inner   innerPicker
	matches []matchup
	at      int
	turn    int
	per     int
	log     func(string, ...any)
	started bool
}

// consoleWars sets Console Wars up: consolewars_match="genesis,snes" plays
// only that match; otherwise every match whose two systems are in the
// corelist.
func (d *Daemon) consoleWars(v ini.Values, inner innerPicker, corelist []string, rnd *rand.Rand) (*warsPicker, error) {
	var ms []matchup
	if want := v.List("consolewars_match"); len(want) > 0 {
		if len(want) != 2 {
			return nil, fmt.Errorf("Console Wars: consolewars_match names two systems (genesis,snes), not %q", v["consolewars_match"])
		}
		ms = []matchup{{strings.ToLower(want[0]), strings.ToLower(want[1])}}
	} else {
		for _, m := range Matchups {
			if hasCore(corelist, m.a) && hasCore(corelist, m.b) {
				ms = append(ms, m)
			}
		}
	}
	if len(ms) == 0 {
		return nil, errors.New("Console Wars: no two rival systems in the corelist (Genesis and SNES, NES and Master System...)")
	}
	per := v.Int("consolewars_games", 6)
	if per < 2 {
		per = 6
	}
	return &warsPicker{inner: inner, matches: ms, at: rnd.IntN(len(ms)), per: per, log: d.o.Log}, nil
}

func (w *warsPicker) enter(i int) {
	w.at, w.turn = i, 0
	m := w.matches[i]
	w.log("Console Wars: %s vs %s", coreName(m.a), coreName(m.b))
}

func (w *warsPicker) Next() (picker.Pick, error) {
	if !w.started {
		w.started = true
		w.inner.Warm()
		w.enter(w.at)
	}
	var lastErr error
	for tries := 0; tries <= len(w.matches); tries++ {
		if w.turn >= w.per || !w.playable(w.matches[w.at]) {
			if len(w.matches) == 1 && w.playable(w.matches[0]) {
				w.turn = 0
			} else {
				w.enter((w.at + 1) % len(w.matches))
				continue
			}
		}
		m := w.matches[w.at]
		core := m.a
		if w.turn%2 == 1 {
			core = m.b
		}
		p, err := w.inner.NextOn(core)
		if err == nil {
			w.turn++
			return p, nil
		}
		lastErr = err
		w.log("Console Wars: %s: %v", core, err)
		w.inner.Drop(core)
		w.turn = w.per
	}
	if lastErr == nil {
		lastErr = picker.ErrNoGames
	}
	return picker.Pick{}, fmt.Errorf("Console Wars: no match left to play: %w", lastErr)
}

// playable: both systems of a match are still in the session.
func (w *warsPicker) playable(m matchup) bool {
	a := w.inner.Active()
	return hasCore(a, m.a) && hasCore(a, m.b)
}

func (w *warsPicker) NextOn(core string) (picker.Pick, error) { return w.inner.NextOn(core) }
func (w *warsPicker) Drop(core string)                        { w.inner.Drop(core) }
func (w *warsPicker) Exclude(core, game string)               { w.inner.Exclude(core, game) }

func hasCore(l []string, c string) bool {
	for _, x := range l {
		if x == c {
			return true
		}
	}
	return false
}
