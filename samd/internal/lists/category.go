package lists

import (
	"path"
	"strings"
)

// Category exclusions: the menu's "Game categories" writes the categories
// switched off, one name per line, to SAM_Gamelists/.excludetags, and samd
// drops matching games when it builds a shuffle list. samd matches the
// names itself, so a game list rebuilt later (new games on the card) is
// filtered too. The menu used to write a snapshot per core
// (<core>_gamelist_exclude.txt, grep -iF of the names over the list): stale
// after the next scan, "Hack" matched "Shack", and a core with no match
// made grep fail ("Failed to build exclude lists for these cores: fds").

// Category is one switchable group of games.
type Category struct {
	Name  string // as written in .excludetags (matched ignoring case)
	Label string // the menu's text
	// Words found as a whole word inside a "( )" or "[ ]" tag of the file
	// name, or in a folder's name (Everdrive packs: "Hacks", "Unlicensed").
	Words []string
	// GoodTools' short codes: a whole "[ ]" tag (case-sensitive) that
	// starts with one of these, then digits or the code's own suffixes.
	Codes []string
	// No-Intro / GoodTools one-letter regions, a whole "( )" tag made of
	// these letters ("(U)", "(JU)").
	Region byte
}

// Categories are the menu's categories in its order. The names of the
// first nine are the ones the old Exclude categories menu wrote: an
// existing .excludetags keeps working.
var Categories = []Category{
	{Name: "Hack", Label: "Hacks", Words: []string{"hack", "hacks", "hacked"}, Codes: []string{"h"}},
	{Name: "Beta", Label: "Betas", Words: []string{"beta", "betas"}},
	{Name: "Prototype", Label: "Prototypes", Words: []string{"proto", "protos", "prototype", "prototypes"}},
	{Name: "Demo", Label: "Demos, samples and kiosk versions", Words: []string{"demo", "demos", "sample", "samples", "kiosk"}},
	{Name: "Unlicensed", Label: "Unlicensed games", Words: []string{"unl", "unlicensed", "unlicenced"}},
	{Name: "Bootleg", Label: "Bootlegs and pirates", Words: []string{"bootleg", "bootlegs", "pirate", "pirates"}, Codes: []string{"p"}},
	{Name: "Homebrew", Label: "Homebrew", Words: []string{"homebrew", "homebrews", "aftermarket"}},
	{Name: "Translations", Label: "Fan translations", Words: []string{"translation", "translations", "translated"}, Codes: []string{"T+", "T-"}},
	{Name: "USA", Label: "USA games", Words: []string{"usa"}, Region: 'U'},
	{Name: "Japan", Label: "Japanese games", Words: []string{"japan"}, Region: 'J'},
	{Name: "Europe", Label: "European games", Words: []string{"europe"}, Region: 'E'},
}

// CategoryByName finds a category, ignoring case.
func CategoryByName(name string) (Category, bool) {
	name = strings.TrimSpace(name)
	for _, c := range Categories {
		if strings.EqualFold(c.Name, name) {
			return c, true
		}
	}
	return Category{}, false
}

// Match reports whether a game path belongs to the category.
func (c Category) Match(game string) bool {
	dir, file := path.Split(game)
	for _, comp := range strings.Split(dir, "/") {
		if c.hasWord(comp) {
			return true
		}
	}
	for _, t := range tags(file) {
		if c.hasWord(t.text) {
			return true
		}
		if t.square && c.hasCode(t.text) {
			return true
		}
		if !t.square && c.Region != 0 && isRegionCode(t.text, c.Region) {
			return true
		}
	}
	return false
}

func (c Category) hasWord(s string) bool {
	if s == "" {
		return false
	}
	for _, w := range words(s) {
		for _, cw := range c.Words {
			if w == cw {
				return true
			}
		}
	}
	return false
}

// hasCode: "[h]", "[h1]", "[h1C]", "[hI]", "[h2+1C]" (hacks), "[p1]"
// (pirates), "[T+Eng]", "[T-Fre]" (translations).
func (c Category) hasCode(s string) bool {
	for _, code := range c.Codes {
		if !strings.HasPrefix(s, code) {
			continue
		}
		rest := s[len(code):]
		if strings.HasSuffix(code, "+") || strings.HasSuffix(code, "-") {
			return true
		}
		ok := true
		for _, r := range rest {
			if !(r >= '0' && r <= '9' || r == 'C' || r == 'I' || r == '+') {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// isRegionCode: a tag of one to four region letters, such as "U", "JU",
// "UE" or "JUE", holding r.
func isRegionCode(s string, r byte) bool {
	if len(s) == 0 || len(s) > 4 {
		return false
	}
	has := false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case 'U', 'J', 'E', 'W':
		default:
			return false
		}
		if s[i] == r {
			has = true
		}
	}
	return has
}

type tag struct {
	text   string
	square bool
}

// tags are the contents of a file name's "( )" and "[ ]" groups.
func tags(name string) []tag {
	var out []tag
	for i := 0; i < len(name); i++ {
		var end byte
		switch name[i] {
		case '(':
			end = ')'
		case '[':
			end = ']'
		default:
			continue
		}
		j := strings.IndexByte(name[i+1:], end)
		if j < 0 {
			break
		}
		out = append(out, tag{text: strings.TrimSpace(name[i+1 : i+1+j]), square: end == ']'})
		i += j + 1
	}
	return out
}

// words splits s into lower-case runs of letters and digits.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
}

// ExcludeCategories drops the games of the named categories. Unknown names
// are skipped (a newer menu's category on an older samd).
func ExcludeCategories(games, names []string) []string {
	var cats []Category
	for _, n := range names {
		if c, ok := CategoryByName(n); ok {
			cats = append(cats, c)
		}
	}
	if len(cats) == 0 {
		return games
	}
	return keep(games, func(g string) bool {
		for _, c := range cats {
			if c.Match(g) {
				return false
			}
		}
		return true
	})
}
