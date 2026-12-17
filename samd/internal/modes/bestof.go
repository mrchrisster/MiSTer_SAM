package modes

import (
	"strings"
	"unicode"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/lists"
)

// BestOf matches a system's best-of list (SAM_Bestof/<core>_bestof.txt:
// one title per line, best first; "#" starts a comment) against the
// core's full game list. A line is an exact title, the file name before
// " (" or " [", as the kids lists are; " | " separates other names for the
// same game ("Garou - Mark of the Wolves | garou": a Neo Geo romset, a
// Redump name). Unlike GOAT's "first path containing the text", "Contra"
// never picks Contra Force.
//
// Each title gets one game: the copy that is not a beta, prototype, demo
// or hack, in the best region (USA, World, Europe, Japan, the rest).
// Titles the user doesn't have are left out. The result keeps the list's
// order.
func BestOf(text string, games []string) []string {
	ix := NewIndex(games)
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		if g := ix.match(line, seen); g != "" {
			seen[g] = true
			out = append(out, g)
		}
	}
	return out
}

// Index finds a list line's game in a game list without walking the
// list each time (Time Machine and Same Game match line by line).
type Index map[string][]string

// NewIndex indexes games by the keys a game answers to.
func NewIndex(games []string) Index {
	byKey := Index{}
	for _, g := range games {
		if g = strings.TrimSpace(g); g == "" {
			continue
		}
		for _, k := range gameKeys(g) {
			byKey[k] = append(byKey[k], g)
		}
	}
	return byKey
}

// Match is a list line's game, the copy BestOf would choose, or "".
func (ix Index) Match(line string) string { return ix.match(line, nil) }

func (ix Index) match(line string, taken map[string]bool) string {
	line = strings.TrimSpace(strings.TrimRight(line, "\r"))
	if line == "" || strings.HasPrefix(line, "#") || GroupHeader(line) != "" {
		return ""
	}
	var cands []string
	for _, name := range strings.Split(line, "|") {
		if k := TitleKey(name); k != "" {
			cands = append(cands, ix[k]...)
		}
	}
	return bestCopy(cands, taken)
}

// SplitExtras splits a list into its own titles and its extras, the lines
// starting with "~" (a seasonal list's wintry games: they play less often
// than the season's own). The "~" is taken off.
func SplitExtras(text string) (main, extras string) {
	var m, e strings.Builder
	for _, line := range strings.Split(text, "\n") {
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "~") {
			e.WriteString(strings.TrimSpace(t[1:]) + "\n")
		} else {
			m.WriteString(line + "\n")
		}
	}
	return m.String(), e.String()
}

// BestOfCount is the number of titles in a best-of list.
func BestOfCount(text string) int {
	n := 0
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") && GroupHeader(line) == "" {
			n++
		}
	}
	return n
}

// gameKeys are the keys a game answers to: its title, and its file name
// without the extension (a Neo Geo romset "garou", an MRA's full name).
func gameKeys(g string) []string {
	t, s := TitleKey(lists.Title(g)), TitleKey(lists.Stem(g))
	if t == "" || t == s {
		return []string{s}
	}
	return []string{t, s}
}

// TitleKey is the form two names of one game share: an article moved to
// the end by No-Intro put back ("Legend of Zelda, The - A Link to the
// Past"), then letters and digits only, lower case. So case, "_", ": "
// versus " - ", "'" and "&" versus "and" don't matter.
func TitleKey(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "_", " "))
	s = strings.ReplaceAll(s, ": ", " - ")
	parts := strings.Split(s, " - ")
	for i, p := range parts {
		for _, a := range []string{"The", "A", "An"} {
			if strings.HasSuffix(strings.ToLower(p), ", "+strings.ToLower(a)) {
				p = a + " " + strings.TrimSpace(p[:len(p)-len(a)-2])
			}
		}
		parts[i] = p
	}
	s = strings.ToLower(strings.Join(parts, " "))
	s = strings.ReplaceAll(s, "&", "and")
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// bestCopy is the copy of one title to play: release before beta, hack
// or demo, then by region; "" when there is none not already taken.
func bestCopy(cands []string, taken map[string]bool) string {
	best, score := "", 1<<30
	for _, g := range cands {
		if taken[g] {
			continue
		}
		if s := copyScore(g); s < score {
			best, score = g, s
		}
	}
	return best
}

var unwanted = []string{"hbmame", "bootleg", "speedup", "(beta", "(proto", "(demo", "(sample", "(hack", "[h", "hack)", "(pirate", "(unl)", "[b]", "[t", "translat", "/hacks/", "/4 hacks/", "/betas", "/prototypes"}

var regions = []string{"(usa", "(world", "(europe", "(japan"}

func copyScore(g string) int {
	l := strings.ToLower(g)
	s := 0
	for _, u := range unwanted {
		if strings.Contains(l, u) {
			s += 100
			break
		}
	}
	r := len(regions)
	for i, reg := range regions {
		if strings.Contains(l, reg) || strings.Contains(l, ", "+reg[1:]) {
			r = i
			break
		}
	}
	// (Rev 1) and later fix bugs; prefer them only as a tie-break.
	if strings.Contains(l, "(rev") {
		s--
	}
	return s + r*2
}
