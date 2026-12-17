package modes

import "strings"

// Grouped lists are curated lists whose titles fall into groups, a
// "[Group]" line opening each: Time Machine's years
// (SAM_Themes/<core>_timemachine.txt: "[1991]") and Same Game, Every
// System's franchises (<core>_samegame.txt: "[Pac-Man]"). Below a header the
// lines are as a best-of list's (one exact title, " | " before other names),
// so BestOf and BestOfCount read the whole file as one list and skip the
// headers.

// Group is one "[Name]" section of a grouped list.
type Group struct {
	Name  string
	Lines []string // title lines, as BestOf reads them
}

// GroupHeader is the group a "[Name]" line opens, or "" for any other line.
func GroupHeader(line string) string {
	line = strings.TrimSpace(line)
	if len(line) > 2 && line[0] == '[' && line[len(line)-1] == ']' {
		return strings.TrimSpace(line[1 : len(line)-1])
	}
	return ""
}

// Groups splits a grouped list into its sections, in the file's order. A
// group named twice is one group; lines before the first header are left
// out.
func Groups(text string) []Group {
	var out []Group
	at := map[string]int{}
	cur := -1
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if g := GroupHeader(line); g != "" {
			i, ok := at[strings.ToLower(g)]
			if !ok {
				i = len(out)
				at[strings.ToLower(g)] = i
				out = append(out, Group{Name: g})
			}
			cur = i
			continue
		}
		if cur >= 0 {
			out[cur].Lines = append(out[cur].Lines, line)
		}
	}
	return out
}
