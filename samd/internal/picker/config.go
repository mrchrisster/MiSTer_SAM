package picker

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/cores"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/lists"
)

// Rating is the ratings mode: "no", "kids" or "mature". kids_safe=yes
// means kids, as in main's sam_prep.
func Rating(v ini.Values) string {
	if v.Bool("kids_safe", false) {
		return "kids"
	}
	switch r := v.Lower("rating", "no"); r {
	case "kids", "mature":
		return r
	}
	return "no"
}

func ratedFile(ratedDir, core, rating string) string {
	suffix := "_rated.txt"
	if rating == "mature" {
		suffix = "_mature.txt"
	}
	return filepath.Join(ratedDir, core+suffix)
}

// FiltersFromIni builds each core's filters from the ini and the list files
// main keeps next to the game lists.
func FiltersFromIni(v ini.Values, gamelistDir, ratedDir string) func(core string) lists.Filters {
	rating := Rating(v)
	exclude := v.List("exclude")
	// The menu's Game categories: names switched off. With the file present
	// samd matches them itself; the per-core snapshots older menus wrote are
	// read only without it.
	tagsFile := filepath.Join(gamelistDir, ".excludetags")
	_, tagsErr := os.Stat(tagsFile)
	cats := nonEmpty(lists.ReadLines(tagsFile))
	useBlacklist := !v.Bool("disable_blacklist", false)
	return func(core string) lists.Filters {
		c, _ := cores.Get(core)
		f := lists.Filters{
			PathFilter:   strings.TrimRight(v[core+"pathfilter"], "/"),
			ArcadeOrient: v.Lower("arcadeorient", ""),
			DupeMode:     v.Lower("dupe_mode", "normal"),
			Exclude:      exclude,
			DiscCore:     c.Disc(),
			Arcade:       core == "arcade",
			Amiga:        core == "amiga",
			Rating:       rating,
		}
		if f.Arcade && f.ArcadeOrient != "" {
			f.Orientation = lists.Orientations(gamelistDir).Lookup
		}
		if tagsErr == nil {
			f.ExcludeCats = cats
		} else {
			f.CategoryExclude = lists.ReadLines(filepath.Join(gamelistDir, core+"_gamelist_exclude.txt"))
		}
		f.UserExclude = lists.ReadLines(filepath.Join(gamelistDir, core+"_excludelist.txt"))
		if rating != "no" {
			// Kids with no list for the core keeps nothing (Apply), so a
			// core that reaches the session another way (GOAT, a one-core
			// pick, a commercial) never plays unrated games. Mature with no
			// list leaves the core as it is, as main does.
			f.Rated = lists.ReadLines(ratedFile(ratedDir, core, rating))
		}
		if useBlacklist {
			// SAM's shipped list (Update SAM replaces it) plus the user's own
			// (the static screen check adds to it; updates never touch it).
			f.Blacklist = append(lists.ReadLines(filepath.Join(gamelistDir, core+"_blacklist.txt")),
				lists.ReadLines(filepath.Join(gamelistDir, core+"_blacklist_custom.txt"))...)
		}
		return f
	}
}

// SessionCorelist is the corelist a session starts with: the ini's, or a
// one-off list the menu left in /tmp/.SAM_List (corelist.single for "play
// one core", corelist for category and GOAT selections), narrowed to cores
// with a ratings list when a ratings mode is on.
func SessionCorelist(v ini.Values, sessionDir, ratedDir string) []string {
	list := v.List("corelist")
	for _, name := range []string{"corelist.single", "corelist"} {
		if l := lists.ReadLines(filepath.Join(sessionDir, name)); len(nonEmpty(l)) > 0 {
			list = nonEmpty(l)
			break
		}
	}
	for i, c := range list {
		list[i] = strings.ToLower(strings.TrimSpace(c))
	}
	rating := Rating(v)
	if rating == "no" {
		return list
	}
	var rated, all []string
	for _, id := range cores.IDs() {
		if _, err := os.Stat(ratedFile(ratedDir, id, rating)); err == nil {
			all = append(all, id)
			if contains(list, id) {
				rated = append(rated, id)
			}
		}
	}
	if len(rated) == 0 {
		// main: none of the enabled cores has a list, so use every rated core.
		return all
	}
	return rated
}

// SessionSources reads per-core lists the menu prepared in /tmp/.SAM_List
// (category include, GOAT), which replace the full lists this session.
func SessionSources(sessionDir string, corelist []string) map[string][]string {
	out := map[string][]string{}
	for _, c := range corelist {
		if l := nonEmpty(lists.ReadLines(filepath.Join(sessionDir, c+"_gamelist.txt"))); len(l) > 0 {
			out[c] = l
		}
	}
	return out
}

func nonEmpty(in []string) []string {
	var out []string
	for _, s := range in {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}
