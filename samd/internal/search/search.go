// Package search finds games by name in SAM's game lists, for the
// controller's "/" search and `samd find`.
package search

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/index"
)

// Result is one game.
type Result struct {
	Core string `json:"core"`
	Name string `json:"name"` // file name without extension
	Path string `json:"path"`
}

// Normalize lowercases s and turns punctuation into spaces, so "Super
// Mario Bros. 3" matches "mario bros 3" and "Castlevania: SotN" matches
// "castlevania sotn".
func Normalize(s string) string {
	var b strings.Builder
	space := true
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// Find returns up to limit games whose names hold every word of query:
// names that start with the query first, then names with a word that
// starts with it, then the rest; shorter names first within each.
func Find(lists map[string][]string, query string, limit int) []Result {
	return find(prepare(lists), query, limit)
}

// entry is one game with its name already normalized: normalizing every
// name of a big collection on each key press made typing slow on the MiSTer.
type entry struct {
	core, name, path, norm string
}

func prepare(lists map[string][]string) map[string][]entry {
	out := make(map[string][]entry, len(lists))
	for core, games := range lists {
		out[core] = entries(core, games)
	}
	return out
}

func entries(core string, games []string) []entry {
	es := make([]entry, len(games))
	for i, g := range games {
		name := strings.TrimSuffix(path.Base(g), path.Ext(g))
		es[i] = entry{core, name, g, Normalize(name)}
	}
	return es
}

func find(lists map[string][]entry, query string, limit int) []Result {
	q := Normalize(query)
	if q == "" {
		return nil
	}
	words := strings.Fields(q)
	type hit struct {
		r                   Result
		bad, rank, pop, reg int
		base                string
	}
	var hits []hit
	// pop counts the distinct file names of a title on a core (regions,
	// revisions): a well-known game has many, a hack or a curiosity one.
	pop := map[string]map[string]bool{}
	for _, es := range lists {
		for _, e := range es {
			n := e.norm
			ok := true
			for _, w := range words {
				if !strings.Contains(n, w) {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
			base := Normalize(Title(e.name))
			k := e.core + "\x00" + base
			if pop[k] == nil {
				pop[k] = map[string]bool{}
			}
			pop[k][strings.ToLower(e.name)] = true
			hits = append(hits, hit{r: Result{e.core, e.name, e.path}, bad: Flawed(e.name), rank: matchRank(base, q, words), reg: region(e.name), base: base})
		}
	}
	for i := range hits {
		hits[i].pop = len(pop[hits[i].r.Core+"\x00"+hits[i].base])
		if hits[i].pop > 6 {
			hits[i].pop = 6
		}
		if hits[i].bad > 0 {
			hits[i].bad = 1
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		switch {
		case a.bad != b.bad:
			return a.bad < b.bad
		case a.rank != b.rank:
			return a.rank < b.rank
		case a.pop != b.pop:
			return a.pop > b.pop
		case len(a.base) != len(b.base):
			return len(a.base) < len(b.base)
		case a.base != b.base:
			return a.base < b.base
		case a.reg != b.reg:
			return a.reg < b.reg
		case a.r.Core != b.r.Core:
			return a.r.Core < b.r.Core
		case len(a.r.Name) != len(b.r.Name):
			return len(a.r.Name) < len(b.r.Name) // the original before (Rev 1)
		}
		return a.r.Name < b.r.Name
	})
	// The same game in several folders, zips, sets or regions shows once
	// per core: the best of them. A hack keeps its own line.
	seen := map[string]bool{}
	var uniq []hit
	for _, h := range hits {
		k := fmt.Sprintf("%s\x00%s\x00%d", h.r.Core, h.base, h.bad)
		if !seen[k] {
			seen[k] = true
			uniq = append(uniq, h)
		}
	}
	// Spread across systems: the best perCore of each core first (in rank
	// order), then the rest, so one big collection doesn't fill the list.
	const perCore = 5
	var first, rest []hit
	count := map[string]int{}
	for _, h := range uniq {
		if count[h.r.Core] < perCore {
			count[h.r.Core]++
			first = append(first, h)
		} else {
			rest = append(rest, h)
		}
	}
	ordered := append(first, rest...)
	var out []Result
	for _, h := range ordered {
		out = append(out, h.r)
		if limit > 0 && len(out) == limit {
			break
		}
	}
	return out
}

// matchRank looks at the title alone, never the (tags): "(Mario Walther)"
// is an author and "(Dr. Mario Hack)" a hack's origin. 0 the title is the
// query ("legend of zelda" -> "Legend of Zelda, The"); 1 every word of
// the query is a whole word of the title, wherever it stands ("mario" in
// "Mario Paint" and "Super Mario World" alike); 2 the letters inside a
// word of the title ("Zeldarado"); 3 only in the tags.
func matchRank(base, q string, words []string) int {
	if base == q || base == q+" the" || base == "the "+q {
		return 0
	}
	for _, w := range words {
		if !strings.Contains(base, w) {
			return 3
		}
	}
	for _, w := range words {
		if !strings.Contains(" "+base+" ", " "+w+" ") {
			return 2
		}
	}
	return 1
}

// Title is a name without its (tags) and [flags]: "Legend of Zelda, The
// (USA) (Rev 1)" -> "Legend of Zelda, The".
func Title(name string) string {
	var b strings.Builder
	depth := 0
	for _, r := range name {
		switch {
		case r == '(' || r == '[':
			depth++
		case (r == ')' || r == ']') && depth > 0:
			depth--
		case depth == 0:
			b.WriteRune(r)
		}
	}
	t := strings.TrimSpace(b.String())
	if t == "" {
		return name
	}
	return t
}

// flawWords in a tag mark a release that isn't the original game:
// "(Hack)", "(Zelda Hack)", "(Ponpoko bootleg with Mario)", "(Debug)",
// "(MSU1)" and so on.
var flawWords = map[string]bool{"hack": true, "hacked": true, "beta": true, "demo": true, "proto": true, "prototype": true, "debug": true, "sample": true, "pirate": true, "bootleg": true, "unl": true, "unlicensed": true, "pd": true, "bios": true, "msu1": true, "msu": true, "aftermarket": true, "homebrew": true, "translation": true, "translated": true, "kiosk": true, "pc10": true}

// Flawed counts a name's tags that mark it as other than the original:
// any tag holding one of flawWords, and GoodTools' [T+..], [h..], [b..],
// [a..], [o..], [f..], [p..] flags.
func Flawed(name string) int {
	n := 0
	sq := map[string]bool{}
	for _, f := range squareTags(name) {
		sq[f] = true
	}
	for _, tag := range tags(name) {
		bad := false
		for _, w := range strings.Fields(Normalize(tag)) {
			if flawWords[w] {
				bad = true
			}
		}
		if sq[tag] && len(tag) >= 2 && strings.ContainsRune("thbaofp", rune(tag[0])) && strings.ContainsRune("+-0123456789", rune(tag[1])) {
			bad = true
		}
		if sq[tag] && (tag == "h" || tag == "b" || tag == "t") {
			bad = true
		}
		if bad {
			n++
		}
	}
	return n
}

// region: 0 USA, 1 World or no region at all (arcade sets, most computer
// software), 2 Europe, 3 any other.
func region(name string) int {
	best := 1
	found := false
	for _, tag := range tags(name) {
		for _, part := range strings.Split(tag, ",") {
			r := -1
			switch strings.TrimSpace(part) {
			case "usa", "us", "u", "ue", "jue", "ju":
				r = 0
			case "world", "w":
				r = 1
			case "europe", "eu", "e", "uk":
				r = 2
			case "japan", "jp", "j", "germany", "de", "france", "fr", "spain", "es", "italy", "it", "korea", "k", "china", "brazil", "asia", "australia", "sweden", "netherlands", "taiwan", "hong kong", "russia", "canada", "g", "f":
				r = 3
			}
			if r >= 0 && (!found || r < best) {
				best, found = r, true
			}
		}
	}
	return best
}

// squareTags are the lowercased contents of a name's [..] groups only:
// GoodTools' and TOSEC's dump flags, where "(A500)" is an Amiga model.
func squareTags(name string) []string {
	var out []string
	l := strings.ToLower(name)
	for {
		i := strings.IndexByte(l, '[')
		if i < 0 {
			return out
		}
		j := strings.IndexByte(l[i:], ']')
		if j < 0 {
			return out
		}
		out = append(out, strings.TrimSpace(l[i+1:i+j]))
		l = l[i+j+1:]
	}
}

// tags are the lowercased contents of a name's (..) and [..] groups.
func tags(name string) []string {
	var out []string
	l := strings.ToLower(name)
	for {
		i := strings.IndexAny(l, "([")
		if i < 0 {
			return out
		}
		close := ")"
		if l[i] == '[' {
			close = "]"
		}
		j := strings.Index(l[i+1:], close)
		if j < 0 {
			return out
		}
		out = append(out, strings.TrimSpace(l[i+1:i+1+j]))
		l = l[i+2+j:]
	}
}

// Catalog holds the game lists in memory, reloading a list only when its
// file changes, so typing a search doesn't reread the SD card.
type Catalog struct {
	Dir string // SAM_Gamelists

	mu    sync.Mutex
	lists map[string][]string
	norm  map[string][]entry
	mtime map[string]time.Time
}

// Find searches the lists (see Find), with every name normalized once
// per list file rather than on each search.
func (c *Catalog) Find(query string, limit int) []Result {
	c.Lists()
	c.mu.Lock()
	norm := make(map[string][]entry, len(c.norm))
	for k, v := range c.norm {
		norm[k] = v
	}
	c.mu.Unlock()
	return find(norm, query, limit)
}

// Lists returns every <core>_gamelist.txt in Dir, by core.
func (c *Catalog) Lists() map[string][]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lists == nil {
		c.lists, c.mtime, c.norm = map[string][]string{}, map[string]time.Time{}, map[string][]entry{}
	}
	files, _ := filepath.Glob(filepath.Join(c.Dir, "*_gamelist.txt"))
	seen := map[string]bool{}
	for _, f := range files {
		core := strings.TrimSuffix(filepath.Base(f), "_gamelist.txt")
		st, err := os.Stat(f)
		if err != nil {
			continue
		}
		seen[core] = true
		if t, ok := c.mtime[core]; ok && t.Equal(st.ModTime()) {
			continue
		}
		if l, ok := index.ReadList(f); ok {
			c.lists[core], c.mtime[core], c.norm[core] = l, st.ModTime(), entries(core, l)
		}
	}
	for core := range c.lists {
		if !seen[core] {
			delete(c.lists, core)
			delete(c.mtime, core)
			delete(c.norm, core)
		}
	}
	out := make(map[string][]string, len(c.lists))
	for k, v := range c.lists {
		out[k] = v
	}
	return out
}
