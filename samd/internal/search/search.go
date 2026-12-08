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
	for core, games := range lists {
		for _, g := range games {
			name := strings.TrimSuffix(path.Base(g), path.Ext(g))
			n := Normalize(name)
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
			rank := 2
			if strings.HasPrefix(n, q) {
				rank = 0
			} else if strings.Contains(" "+n, " "+words[0]) {
				rank = 1
			}
			hits = append(hits, hit{Result{core, name, g}, rank, n})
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
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]Result, len(hits))
	for i, h := range hits {
		out[i] = h.r
	}
	return out
}

// Catalog holds the game lists in memory, reloading a list only when its
// file changes, so typing a search doesn't reread the SD card.
type Catalog struct {
	Dir string // SAM_Gamelists

	mu    sync.Mutex
	lists map[string][]string
	mtime map[string]time.Time
}

// Lists returns every <core>_gamelist.txt in Dir, by core.
func (c *Catalog) Lists() map[string][]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lists == nil {
		c.lists, c.mtime = map[string][]string{}, map[string]time.Time{}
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
			c.lists[core], c.mtime[core] = l, st.ModTime()
		}
	}
	for core := range c.lists {
		if !seen[core] {
			delete(c.lists, core)
			delete(c.mtime, core)
		}
	}
	out := make(map[string][]string, len(c.lists))
	for k, v := range c.lists {
		out[k] = v
	}
	return out
}
