package picker

import (
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/cores"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/lists"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/neogeo"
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
		if core == "neogeo" && rating != "no" {
			f.AltTitle = neoTitles("")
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

// neoTitles gives a Neo Geo romset (zupapa.zip, a Darksoft folder) its
// title from romsets.xml ("Zupapa!"), as Main's browser shows it; the
// ratings lists name titles. Each folder's xml is read once.
func neoTitles(root string) func(game string) string {
	byDir := map[string]neogeo.Sets{}
	return func(game string) string {
		if !neogeo.IsSetPath(game) {
			return ""
		}
		dir := path.Dir(game)
		sets, ok := byDir[dir]
		if !ok {
			sets = neogeo.For(root, game)
			byDir[dir] = sets
		}
		if set, ok := sets.Lookup(neogeo.SetName(game)); ok {
			return set.Title
		}
		return ""
	}
}

// SessionCorelist is the corelist a session starts with: the ini's, or a
// one-off list the menu left in /tmp/.SAM_List (corelist.single for "play
// one core", corelist for category and GOAT selections), narrowed to cores
// with a ratings list when a ratings mode is on.
func SessionCorelist(v ini.Values, sessionDir, ratedDir string) []string {
	l, _ := SessionCorelistFrom(v, sessionDir, ratedDir)
	return l
}

// SessionCorelistFrom is SessionCorelist with where the list came from:
// "" for the ini's corelist, else the one-off file in sessionDir. That
// file wins over the ini until it is removed (SAM's stop from the bash
// side, a reboot), which is why a core the ini leaves out can still play.
func SessionCorelistFrom(v ini.Values, sessionDir, ratedDir string) (list []string, from string) {
	list = v.List("corelist")
	for _, name := range []string{"corelist.single", "corelist"} {
		if l := lists.ReadLines(filepath.Join(sessionDir, name)); len(nonEmpty(l)) > 0 {
			list, from = nonEmpty(l), filepath.Join(sessionDir, name)
			break
		}
	}
	return narrowRated(v, list, ratedDir), from
}

// IniCorelist is the ini's own corelist, narrowed as a session's is.
func IniCorelist(v ini.Values, ratedDir string) []string {
	return narrowRated(v, v.List("corelist"), ratedDir)
}

func narrowRated(v ini.Values, list []string, ratedDir string) []string {
	list = append([]string(nil), list...)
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

// CustomSuffix names a user's own list beside a core's full list:
// SAM_Gamelists/<core>_gamelist_custom.txt. SAM never writes it.
const CustomSuffix = "_gamelist_custom.txt"

// CustomSources reads the user's own per-core lists. A core with one plays
// only those games (still through the session's filters); its full list is
// left as it is and kept up to date for search and the menus. A list the
// menu prepared for this session (in sources) wins. Blank lines and lines
// starting with # are skipped. Each other line is one of:
//
//   - a full path (it has a /), used as it is;
//   - a file name, with or without its extension (any case): every game in
//     the full list with that name;
//   - otherwise any part of a file name (any case): every game whose file
//     name contains it, so "Mario" picks every Mario game.
//
// master gives a core's full list; it is only read when a line needs it.
// It returns the cores it set. A core whose lines match nothing gets an
// empty source, so it drops out of the session with a reason in the log.
func CustomSources(gamelistDir string, corelist []string, sources map[string][]string, master func(core string) []string, logf func(format string, a ...any)) []string {
	var set []string
	for _, c := range corelist {
		if _, ok := sources[c]; ok {
			continue
		}
		var lines []string
		for _, s := range lists.ReadLines(filepath.Join(gamelistDir, c+CustomSuffix)) {
			if s = strings.TrimSpace(s); s != "" && !strings.HasPrefix(s, "#") {
				lines = append(lines, s)
			}
		}
		if len(lines) == 0 {
			continue
		}
		l, missed := resolveCustom(lines, func() []string { return master(c) })
		if logf != nil {
			for _, m := range missed {
				logf("%s: %s%s: no game matches %q", c, c, CustomSuffix, m)
			}
			logf("%s: playing only your list %s%s (%d games)", c, c, CustomSuffix, len(l))
		}
		if l == nil {
			l = []string{}
		}
		sources[c] = l
		set = append(set, c)
	}
	return set
}

// resolveCustom turns a custom list's lines into games, in the list's
// order, each game once. missed holds the lines that matched nothing.
func resolveCustom(lines []string, full func() []string) (games, missed []string) {
	var all []string
	loaded := false
	seen := map[string]bool{}
	add := func(g string) {
		if !seen[g] {
			seen[g] = true
			games = append(games, g)
		}
	}
	for _, line := range lines {
		if strings.Contains(line, "/") {
			add(line)
			continue
		}
		if !loaded {
			all, loaded = full(), true
		}
		want := strings.ToLower(line)
		wantStem := strings.ToLower(lists.Stem(line))
		var hit []string
		for _, g := range all {
			if n := strings.ToLower(path.Base(g)); n == want || strings.ToLower(lists.Stem(g)) == wantStem {
				hit = append(hit, g)
			}
		}
		if len(hit) == 0 {
			for _, g := range all {
				if strings.Contains(strings.ToLower(path.Base(g)), want) {
					hit = append(hit, g)
				}
			}
		}
		if len(hit) == 0 {
			missed = append(missed, line)
		}
		for _, g := range hit {
			add(g)
		}
	}
	return games, missed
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
