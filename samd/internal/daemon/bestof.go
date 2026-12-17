package daemon

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"sync"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/lists"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/modes"
)

// bestofLists are a best-of session's lists: SAM_Bestof/<core>_bestof.txt
// (shipped, replaced by Update SAM) or the user's own
// <core>_bestof_custom.txt beside it, which wins. Each core's full list is
// narrowed to its best-of games when the session first needs it, so the
// scans stay in the background as in normal mode.
type bestofLists struct {
	kind string // "bestof", a season ("halloween") or a theme ("sportsbar")
	// passThrough keeps a core with no list in play with all its games
	// (Console Wars: a system with no best-of list still fights).
	passThrough bool
	cores       []string          // the corelist's cores that have a list, in order
	text        map[string]string // core -> list text
	mu          sync.Mutex
	found       map[string]int // core -> games matched, once its list is built
	// filters are the session's (ratings, exclusions, categories,
	// blacklists): a title whose chosen copy they filter out drops out (no
	// other region's copy instead), and found counts only games that can
	// play.
	filters func(core string) lists.Filters
	log     func(string, ...any)
	// extraShare is how many of a refill's extras ("~" lines: the seasonal
	// lists' wintry games) play, 1 in extraShare each, so the season's own
	// games come up about that many times as often. 0: no sampling.
	extraShare int
	rand       func(n int) int
}

func (d *Daemon) bestofLists(corelist []string, filters func(string) lists.Filters) *bestofLists {
	return d.curatedLists("bestof", d.j(Bestof), corelist, filters)
}

// seasonLists are a seasonal session's lists (Halloween, Christmas):
// SAM_Seasonal/<core>_<season>.txt, or the user's own
// <core>_<season>_custom.txt beside it. They are played as Best of plays
// its lists: one exact title a line, systems weighted by the games found.
func (d *Daemon) seasonLists(season string, corelist []string, filters func(string) lists.Filters) *bestofLists {
	bl := d.curatedLists(season, d.j(Seasonal), corelist, filters)
	bl.extraShare = 3
	return bl
}

func (d *Daemon) curatedLists(kind, dir string, corelist []string, filters func(string) lists.Filters) *bestofLists {
	bl := &bestofLists{kind: kind, text: map[string]string{}, found: map[string]int{}, filters: filters, log: d.o.Log}
	var none []string
	for _, c := range corelist {
		var text string
		for _, name := range []string{c + "_" + kind + "_custom.txt", c + "_" + kind + ".txt"} {
			if b, err := os.ReadFile(filepath.Join(dir, name)); err == nil && modes.BestOfCount(string(b)) > 0 {
				text = string(b)
				if name != c+"_"+kind+".txt" {
					d.o.Log("%s: %s list from %s", c, kind, name)
				}
				break
			}
		}
		if text == "" {
			none = append(none, c)
			continue
		}
		bl.cores = append(bl.cores, c)
		bl.text[c] = text
	}
	if len(none) > 0 {
		d.o.Log("%s mode: no %s list for %v; they sit this mode out", kind, kind, none)
	}
	return bl
}

// transform is the picker's Transform: a core's games on its list, from
// those the filters leave. It runs again each time the core's shuffle
// list refills, so a game the static check blacklists drops out of the
// weight too.
func (bl *bestofLists) transform() func(string, []string) []string {
	if bl == nil {
		return nil
	}
	return func(core string, games []string) []string {
		// The copy is chosen from every file, then kept only if the filters
		// keep it: a title whose chosen copy is blacklisted drops out rather
		// than playing another region's copy, which most likely sits on the
		// same still screen.
		if bl.passThrough && bl.text[core] == "" {
			return games
		}
		main, extra := modes.SplitExtras(bl.text[core])
		out := modes.BestOf(main, games)
		extras := modes.BestOf(extra, games)
		if bl.filters != nil {
			keep := map[string]bool{}
			for _, g := range lists.Apply(games, bl.filters(core)).Games {
				keep[g] = true
			}
			kept := out[:0]
			for _, g := range out {
				if keep[g] {
					kept = append(kept, g)
				}
			}
			out = kept
			kept = extras[:0]
			for _, g := range extras {
				if keep[g] {
					kept = append(kept, g)
				}
			}
			extras = kept
		}
		// The extras: each refill takes about one in extraShare of them,
		// a different few each time (all of them if the list has nothing
		// else). The weight counts what this refill plays.
		inOut := map[string]bool{}
		for _, g := range out {
			inOut[g] = true
		}
		for _, g := range extras {
			if inOut[g] {
				continue
			}
			if len(out) == 0 || bl.extraShare <= 1 || bl.roll(bl.extraShare) == 0 {
				out = append(out, g)
			}
		}
		bl.mu.Lock()
		bl.found[core] = len(out)
		bl.mu.Unlock()
		bl.log("%s: %d of the %d %s titles found", core, len(out), modes.BestOfCount(bl.text[core]), bl.kind)
		return out
	}
}

func (bl *bestofLists) roll(n int) int {
	if bl.rand != nil {
		return bl.rand(n)
	}
	return rand.IntN(n)
}

// weight is the picker's Weight: the playable games a core's list matched, or
// before its list is built, the titles on the list. A 100-game system
// comes up ten times as often as a 10-game one, and a system where the
// user has few of the titles comes up as often as it has games.
func (bl *bestofLists) weight() func(string) int {
	if bl == nil {
		return nil
	}
	if bl.passThrough {
		return nil
	}
	return func(core string) int {
		bl.mu.Lock()
		n, ok := bl.found[core]
		bl.mu.Unlock()
		if ok {
			return n
		}
		return modes.BestOfCount(bl.text[core])
	}
}

// bestofNoAttract says whether a best-of session shows the games without an
// attract mode (bestof_noattract, asked when Best of is switched on; default
// no): the blacklists don't filter its lists and the static check doesn't
// skip or blacklist its games. mode is the session's before Best of sets it.
func bestofNoAttract(v ini.Values, mode string) bool {
	return v.Bool("sam_bestof", false) && mode != "goat" && mode != "m82" && v.Bool("bestof_noattract", false)
}
