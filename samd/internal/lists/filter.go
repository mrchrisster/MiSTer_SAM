// Package lists builds the shuffle list SAM picks games from: the full game
// list of a core, narrowed by the user's filters in the order main applies
// them in filter_list.
package lists

import (
	"bufio"
	"os"
	"path"
	"regexp"
	"strings"
)

// Filters are the ini settings and list files that narrow a core's games.
type Filters struct {
	PathFilter      string                   // <core>pathfilter: keep paths containing this text
	ArcadeOrient    string                   // arcadeorient: horizontal or vertical (arcade only)
	DupeMode        string                   // dupe_mode: normal (same file name) or strict (same title)
	Exclude         []string                 // exclude=( ... ): drop paths with these whole words
	CategoryExclude []string                 // <core>_gamelist_exclude.txt: exact lines to drop (old menus)
	ExcludeCats     []string                 // .excludetags: categories switched off (category.go)
	UserExclude     []string                 // <core>_excludelist.txt: games the user ignored
	Rating          string                   // rating: no, kids or mature
	Rated           []string                 // SAM_Rated/<core>_rated.txt or _mature.txt
	Blacklist       []string                 // <core>_blacklist.txt + _blacklist_custom.txt: file names without extension
	DiscCore        bool                     // CD cores never load from zips
	Orientation     func(game string) string // horizontal, vertical or "" (unknown)
	Arcade          bool
	Amiga           bool // amiga: a ratings mode leaves out the demos, as main does
	// AltTitle, when set, is a game's title where its file name is not
	// one: a Neo Geo romset zupapa.zip is "Zupapa!" in romsets.xml. The
	// ratings lists name titles, so without it kids mode kept only the
	// romsets whose short name happened to be the title: one Neo Geo game,
	// Zupapa, over and over (MW, 2026-12-18).
	AltTitle func(game string) string
}

// Result says what the filters did, for the log.
type Result struct {
	Games []string
	Notes []string
}

// Apply runs every filter in main's order. A filter that would leave an
// arcade orientation or blacklist list empty is skipped, as main does.
func Apply(games []string, f Filters) Result {
	r := Result{Games: nonBlank(games)}
	note := func(s string) { r.Notes = append(r.Notes, s) }

	if f.PathFilter != "" {
		// A folder name ("_The 1990s") from the arcade organizer: on a card
		// without that folder it would leave the core with nothing to play.
		if out := keep(r.Games, func(g string) bool { return strings.Contains(g, f.PathFilter) }); len(out) > 0 {
			r.Games = out
			note("path filter " + f.PathFilter)
		} else {
			note("path filter " + f.PathFilter + " matched nothing, ignored")
		}
	}
	if f.DiscCore {
		r.Games = keep(r.Games, func(g string) bool { return !strings.Contains(strings.ToLower(g), ".zip") })
	}
	if f.Arcade && f.ArcadeOrient != "" {
		o := strings.ToLower(f.ArcadeOrient)
		match := func(g string) bool {
			if f.Orientation != nil {
				if got := f.Orientation(g); got != "" {
					return got == o
				}
			}
			// Not known (yet: the table reads it in the background) or
			// without a <rotation> tag: the path decides, as in main (the
			// arcade organizer's _Horizontal and _Vertical folders).
			return strings.Contains(strings.ToLower(g), o)
		}
		if out := keep(r.Games, match); len(out) > 0 {
			r.Games = out
			note("arcade orientation " + f.ArcadeOrient)
		} else {
			note("arcade orientation " + f.ArcadeOrient + " matched nothing, ignored")
		}
	}
	if len(f.ExcludeCats) > 0 {
		// Before the duplicates: a hack and the original often share a
		// file name, and the hack must not be the one kept.
		r.Games = ExcludeCategories(r.Games, f.ExcludeCats)
		note("categories off: " + strings.Join(f.ExcludeCats, ", "))
	}
	if strings.EqualFold(f.DupeMode, "strict") {
		r.Games = dedupeStrict(r.Games)
	} else {
		r.Games = dedupeByFileName(r.Games)
	}
	if len(f.CategoryExclude) > 0 {
		drop := set(f.CategoryExclude)
		r.Games = keep(r.Games, func(g string) bool { return !drop[g] })
		note("category exclusions")
	}
	if len(f.UserExclude) > 0 {
		raw := set(f.UserExclude)
		names := map[string]bool{}
		for _, e := range f.UserExclude {
			names[stem(e)] = true
		}
		r.Games = keep(r.Games, func(g string) bool { return !raw[g] && !names[stem(g)] })
		note("ignored games")
	}
	switch strings.ToLower(f.Rating) {
	case "kids":
		// No list (or an empty one) keeps nothing: kids mode never plays a
		// game nobody rated.
		if f.Amiga {
			r.Games = withoutDemos(r.Games)
		}
		r.Games = kidsFilter(r.Games, f.Rated, f.AltTitle)
		note("kids-safe ratings")
	case "mature":
		if f.Rated != nil {
			if f.Amiga {
				r.Games = withoutDemos(r.Games)
			}
			r.Games = matureFilter(r.Games, f.Rated, f.AltTitle)
			note("mature ratings")
		}
	}
	for _, w := range f.Exclude {
		re := wordRegexp(w)
		r.Games = keep(r.Games, func(g string) bool { return !re.MatchString(g) })
	}
	if len(f.Blacklist) > 0 {
		bl := set(f.Blacklist)
		if out := keep(r.Games, func(g string) bool { return !bl[stem(g)] }); len(out) > 0 {
			r.Games = out
			note("static screen blacklist")
		}
	}
	return r
}

func keep(in []string, ok func(string) bool) []string {
	out := in[:0:0]
	for _, s := range in {
		if ok(s) {
			out = append(out, s)
		}
	}
	return out
}

func nonBlank(in []string) []string {
	return keep(in, func(s string) bool { return strings.TrimSpace(s) != "" })
}

func set(lines []string) map[string]bool {
	m := make(map[string]bool, len(lines))
	for _, l := range lines {
		m[l] = true
	}
	return m
}

// stem is the file name without folder and extension.
func stem(p string) string { return Stem(p) }

// Stem is a list entry's name as blacklists and exclude lists write it: the
// file name without folder and extension. Only a real extension goes (up to
// 5 letters or digits after the last dot): Amiga entries are titles, not
// files, and "E.T.'s Rugby League" or "(Red Sector Inc.)(OCS)" keep their
// dots (samd cut them at the last one, so they never matched).
func Stem(p string) string {
	b := path.Base(p)
	if i := strings.LastIndexByte(b, '.'); i >= 0 && isExt(b[i+1:]) {
		// A bare title (no folder) keeps ".2" in "Vol.2": an extension
		// there has a letter.
		if strings.Contains(p, "/") || strings.IndexFunc(b[i+1:], func(c rune) bool { return c > '9' }) >= 0 {
			b = b[:i]
		}
	}
	return b
}

func isExt(e string) bool {
	if e == "" || len(e) > 5 {
		return false
	}
	for _, c := range e {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

func dedupeByFileName(in []string) []string {
	seen := map[string]bool{}
	return keep(in, func(g string) bool {
		b := path.Base(g)
		if seen[b] {
			return false
		}
		seen[b] = true
		return true
	})
}

var (
	strictDirTag  = regexp.MustCompile(`/[^/]*(hack|beta|proto)[^/]*/`)
	strictNameTag = regexp.MustCompile(`\([^)]*(hack|beta|proto)[^)]*\)`)
	strictParen   = regexp.MustCompile(`\s*\(.*`)
	strictDate    = regexp.MustCompile(`^([0-9]{4}(-[0-9]{2}(-[0-9]{2})?)?|[0-9]+)[^[:alnum:]]*`)
)

// dedupeStrict is main's strict mode: drop hacks, betas and prototypes, then
// keep one file per title (the name before the first bracket).
func dedupeStrict(in []string) []string {
	seen := map[string]bool{}
	return keep(in, func(g string) bool {
		if strictDirTag.MatchString(strings.ToLower(g)) {
			return false
		}
		name := path.Base(g)
		if strictNameTag.MatchString(strings.ToLower(name)) {
			return false
		}
		if i := strings.LastIndexByte(name, '.'); i >= 0 {
			name = name[:i]
		}
		name = strictParen.ReplaceAllString(name, "")
		name = strictDate.ReplaceAllString(name, "")
		key := strings.ToLower(strings.TrimSpace(name))
		if seen[key] {
			return false
		}
		seen[key] = true
		return true
	})
}

func withoutDemos(in []string) []string {
	return keep(in, func(g string) bool { return !strings.Contains(g, "Demo:") })
}

// kidsFilter keeps games whose title is a line of the rated list, one per
// title. The title is the file name before " (" or " [" (as No-Intro,
// Redump and MRA files name games); case, "_" for " " and ": " for " - "
// do not matter, and a line starting with "#" is a comment. The lists are
// exact titles (tools/kids_lists builds them): main matched a line anywhere
// in the path, so "Legend" approved Final Fantasy Legend III and a word in
// a folder name approved the whole folder.
func kidsFilter(in, rated []string, alt func(string) string) []string {
	ok := map[string]bool{}
	for _, r := range nonBlank(rated) {
		if !strings.HasPrefix(strings.TrimSpace(r), "#") {
			ok[normTitle(r)] = true
			if l := looseTitle(r); l != "~" {
				ok[l] = true
			}
		}
	}
	seen := map[string]bool{}
	return keep(in, func(g string) bool {
		for _, t := range titleKeys(g, alt) {
			if ok[t] {
				if seen[t] {
					return false
				}
				seen[t] = true
				return true
			}
		}
		return false
	})
}

// titleKeys are the forms of a game's title a ratings list may name it by:
// its file name's title, and with alt (a Neo Geo romset's title from
// romsets.xml) that title, its parts around a colon ("Far East of Eden:
// Kabuki Klash", "Top Hunter: Roddy & Cathy"), each also loosely (no
// punctuation, "&" as "and": "Neo Mr. Do!", "Pochi and Nyaa").
func titleKeys(g string, alt func(string) string) []string {
	t := Title(g)
	keys := []string{normTitle(t)}
	var titles []string
	if alt != nil {
		if a := strings.TrimSpace(alt(g)); a != "" {
			if i := strings.Index(a, " ("); i > 0 {
				a = a[:i]
			}
			titles = append(titles, a)
			if before, after, ok := strings.Cut(a, ":"); ok {
				titles = append(titles, before, after)
			}
		}
	}
	for _, x := range titles {
		keys = append(keys, normTitle(x))
	}
	keys = append(keys, looseTitle(t))
	for _, x := range titles {
		keys = append(keys, looseTitle(x))
	}
	return keys
}

// looseTitle is a title's letters and digits only, in lower case, with "&"
// read as "and".
func looseTitle(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "&", " and "))
	var b strings.Builder
	for _, c := range s {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			b.WriteRune(c)
		}
	}
	return "~" + b.String() // apart from the exact keys
}

// Title is a game's title: its file name (Stem) before " (" or " [".
func Title(p string) string {
	t := Stem(p)
	if i := strings.Index(t, " ("); i > 0 {
		t = t[:i]
	}
	if i := strings.Index(t, " ["); i > 0 {
		t = t[:i]
	}
	return strings.TrimSpace(t)
}

func normTitle(s string) string {
	s = strings.ReplaceAll(s, "_", " ")
	s = strings.ReplaceAll(s, ": ", " - ")
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// matureFilter keeps games whose name contains a mature-list entry, ignoring
// case, one per name.
func matureFilter(in, rated []string, alt func(string) string) []string {
	var lower []string
	for _, r := range nonBlank(rated) {
		lower = append(lower, strings.ToLower(r))
	}
	seen := map[string]bool{}
	return keep(in, func(g string) bool {
		n := strings.ToLower(stem(g))
		if alt != nil {
			if a := alt(g); a != "" {
				n = strings.ToLower(a)
			}
		}
		for _, r := range lower {
			if strings.Contains(n, r) {
				if seen[n] {
					return false
				}
				seen[n] = true
				return true
			}
		}
		return false
	})
}

// wordRegexp matches w as a whole word, ignoring case, like grep -iw.
func wordRegexp(w string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(^|[^[:alnum:]_])` + regexp.QuoteMeta(w) + `($|[^[:alnum:]_])`)
}

// ReadLines reads a list file; a missing file is an empty list.
func ReadLines(file string) []string {
	f, err := os.Open(file)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 64*1024), 1024*1024)
	for s.Scan() {
		out = append(out, strings.TrimRight(s.Text(), "\r"))
	}
	return out
}
