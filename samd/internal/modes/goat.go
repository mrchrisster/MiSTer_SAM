package modes

import (
	"strings"
)

// GOAT reads sam_goat_list.txt ("[CORE]" headers, then one title per line)
// and picks, for each title, the first game in that core's full list whose
// path contains it, ignoring case (main's fgrep -i -m1). It returns the
// cores that got at least one game, in file order, and their lists. main
// also rewrote the ini's corelist; samd keeps this in the session only.
func GOAT(text string, master func(core string) []string) ([]string, map[string][]string) {
	var order []string
	out := map[string][]string{}
	core := ""
	var games []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			core = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			games = master(core)
			continue
		}
		if core == "" || line == "" {
			continue
		}
		want := strings.ToLower(line)
		for _, g := range games {
			if strings.Contains(strings.ToLower(g), want) {
				if _, seen := out[core]; !seen {
					order = append(order, core)
				}
				out[core] = append(out[core], g)
				break
			}
		}
	}
	return order, out
}
