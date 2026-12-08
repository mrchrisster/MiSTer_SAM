// Package search finds games by name in SAM's game lists, for the
// controller's "/" search and `samd find`.
package search

import (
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
		r     Result
		rank  int
		nname string
	}
	var hits []hit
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
			// 0: the name starts with the query as whole words; 1: every
			// word of the query is a word of the name ("zelda" in "Legend
			// of Zelda"); 2: anywhere ("Zeldarado").
			rank := 2
			if strings.HasPrefix(n+" ", q+" ") {
				rank = 0
			} else {
				all := true
				for _, w := range words {
					if !strings.Contains(" "+n+" ", " "+w+" ") {
						all = false
						break
					}
				}
				if all {
					rank = 1
				}
			}
			hits = append(hits, hit{Result{e.core, e.name, e.path}, rank, n})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		if len(a.nname) != len(b.nname) {
			return len(a.nname) < len(b.nname)
		}
		if a.nname != b.nname {
			return a.nname < b.nname
		}
		return a.r.Core < b.r.Core
	})
	// The same game in several folders, zips or sets shows once per core.
	seen := map[string]bool{}
	var uniq []hit
	for _, h := range hits {
		k := h.r.Core + "\x00" + strings.ToLower(h.r.Name)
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
