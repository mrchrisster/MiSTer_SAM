package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/control"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/daemon"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/search"
)

// The SAM controller: what SAM is doing, its log, and keys to drive it,
// over SSH or on the MiSTer's own terminal. It replaces "SAM monitor"
// (tmux attach) and needs nothing but samd.

const logFile = "/tmp/samd.log"

type caller func(control.Request) (control.Reply, error)

type ctrl struct {
	call    caller
	status  daemon.StatusData
	running bool   // samd answers
	note    string // last action's result
	// search
	searching bool
	query     string
	results   []search.Result
	sel       int
	quit      bool
	pending   bool   // Enter asked for a search: run it after drawing "searching"
	searched  string // the query the results are for
	findErr   string // why the last search failed
	warm      func() // has samd load the game lists ahead of a search
	debug     bool   // the full samd log (the d key)
	color     bool   // ANSI colours (a terminal, NO_COLOR unset)
}

func (c *ctrl) refresh() {
	rep, err := c.call(control.Request{Cmd: "status"})
	c.running = err == nil
	c.status = daemon.StatusData{}
	if err == nil {
		json.Unmarshal(rep.Data, &c.status)
	}
}

func (c *ctrl) do(cmd string) { c.doArg(cmd, "") }

// doArg sends a command with its argument (in the request's Core field).
func (c *ctrl) doArg(cmd, arg string) {
	rep, err := c.call(control.Request{Cmd: cmd, Core: arg})
	switch {
	case err != nil:
		c.note = err.Error()
	case !rep.OK:
		c.note = rep.Error
	default:
		c.note = cmd + ": ok"
	}
}

// settle runs the search Enter asked for, if it hasn't run yet.
func (c *ctrl) settle() {
	if c.pending {
		c.pending = false
		c.find()
	}
}

func (c *ctrl) find() {
	c.results, c.sel, c.findErr = nil, 0, ""
	c.searched = c.query
	if strings.TrimSpace(c.query) == "" {
		return
	}
	rep, err := c.call(control.Request{Cmd: "find", Text: c.query})
	switch {
	case err != nil:
		c.findErr = err.Error()
	case !rep.OK:
		c.findErr = rep.Error
	default:
		json.Unmarshal(rep.Data, &c.results)
	}
}

// key handles one key press: a byte, or an escape sequence for arrows.
func (c *ctrl) key(k string) {
	if c.searching {
		switch k {
		case "\x1b": // Esc
			c.searching, c.query, c.results = false, "", nil
		case "\r", "\n":
			// Enter searches what was typed; Enter on the results plays one.
			if c.query != c.searched {
				c.pending = true
				return
			}
			if c.sel < len(c.results) {
				r := c.results[c.sel]
				rep, err := c.call(control.Request{Cmd: "launch", Core: r.Core, Path: r.Path})
				switch {
				case err != nil:
					c.note = err.Error()
				case !rep.OK:
					c.note = rep.Error
				default:
					c.note = "playing " + r.Name
				}
				c.searching, c.query, c.results = false, "", nil
			}
		case "\x1b[A", "\x1bOA":
			if c.sel > 0 {
				c.sel--
			}
		case "\x1b[B", "\x1bOB":
			if c.sel+1 < len(c.results) {
				c.sel++
			}
		case "\x7f", "\b":
			if r := []rune(c.query); len(r) > 0 {
				c.query = string(r[:len(r)-1])
			}
		default:
			if len(k) == 1 && k[0] >= 0x20 || len(k) > 1 && k[0] != 0x1b {
				c.query += k
			}
		}
		return
	}
	switch k {
	case "n":
		c.do("next")
	case "b":
		c.do("prev")
	case "p":
		c.do("play")
	case "i":
		c.do("ignore")
	case "m":
		c.do("sound")
	case "f":
		c.do("favorite")
	case "+", "=":
		c.doArg("volume", "up")
	case "-", "_":
		c.doArg("volume", "down")
	case "x":
		// x stops SAM, or starts it when it isn't running (s is search).
		if c.running && c.status.Active {
			c.do("stop")
		} else {
			c.do("start")
		}
	case "s", "/":
		c.searching, c.query, c.results, c.sel, c.searched, c.findErr = true, "", nil, 0, "", ""
		if c.warm != nil {
			c.warm() // samd reads the game lists now, while the first word is typed
		}
	case "d":
		c.debug = !c.debug
	case "q", "\x03":
		c.quit = true
	}
}

// played is one "playing" line of the log; tag is set when the static
// screen check skipped or blacklisted the game, or the game was ignored.
type played struct{ at, system, game, tag string }

// staticLine reads samd's "static screen, WHAT (WHY): NAME" line.
func staticLine(msg string) (name, what, why string, ok bool) {
	rest, ok := strings.CutPrefix(msg, "static screen, ")
	if !ok {
		return "", "", "", false
	}
	i := strings.Index(rest, "): ")
	j := strings.Index(rest, " (")
	if i < 0 || j < 0 || j > i {
		return "", "", "", false
	}
	return rest[i+3:], rest[:j], rest[j+2 : i], true
}

// summary picks from the log what a viewer wants: the games played (the
// last one is the current game) and the last start, stop or failure.
func summary(log []string) (games []played, event string, inputs []string) {
	pads := map[string]string{} // connected controllers: node -> name
	for _, l := range log {
		at, msg, ok := strings.Cut(l, " ")
		if !ok || len(at) != 8 || at[2] != ':' {
			continue
		}
		if in, ok := inputLine(msg, pads); ok {
			if in != "" {
				inputs = append(inputs, at+"  "+in)
			}
			continue
		}
		if name, what, why, ok := staticLine(msg); ok {
			tag := "[static skipped]"
			if strings.Contains(what, "blacklisted") && !strings.Contains(what, "not blacklisted") {
				tag = "[static blacklisted]"
			} else if strings.Contains(what, "not blacklisted") {
				tag = "[static]"
			}
			for i := len(games) - 1; i >= 0; i-- {
				if games[i].game == name {
					games[i].tag = tag
					break
				}
			}
			ev := what
			if what == "blacklisted" || what == "not blacklisted" {
				ev = "timer ran out, " + what
			}
			event = at + "  " + name + ": " + why + " - " + ev
			continue
		}
		if name, ok := strings.CutSuffix(msg, " won't be shown again"); ok {
			// The ignore button (or Next with ignore_when_skip) added the
			// game to its core's exclude list.
			for i := len(games) - 1; i >= 0; i-- {
				if games[i].game == name {
					games[i].tag = "[ignored]"
					break
				}
			}
			event = at + "  " + name + ": ignored - won't be shown again"
			continue
		}
		if name, ok := strings.CutSuffix(msg, " added to Favorites"); ok {
			// The favorite button (or F) saved the game in Favorites.
			for i := len(games) - 1; i >= 0; i-- {
				if games[i].game == name {
					games[i].tag = "[favorite]"
					break
				}
			}
			event = at + "  " + name + ": added to Favorites"
			continue
		}
		switch {
		case strings.HasPrefix(msg, "Favorites: "):
			event = at + "  " + msg // already a favorite, or it could not be saved
		case strings.HasPrefix(msg, "ignoring "):
			event = at + "  " + msg // the exclude list could not be written
		case strings.HasPrefix(msg, "playing video "):
			label, title, ok := strings.Cut(strings.TrimPrefix(msg, "playing video "), ": ")
			if !ok {
				label, title = "Video", strings.TrimPrefix(msg, "playing video ")
			}
			games = append(games, played{at: at, system: label, game: title})
		case strings.HasPrefix(msg, "playing "):
			sys, game, _ := strings.Cut(strings.TrimPrefix(msg, "playing "), ": ")
			games = append(games, played{at: at, system: sys, game: game})
		case strings.HasPrefix(msg, "SAM started"), strings.HasPrefix(msg, "SAM stopped"),
			strings.HasPrefix(msg, "no activity for"), strings.Contains(msg, "taken over"),
			strings.Contains(msg, "did not load"), strings.Contains(msg, "launches failed"):
			event = at + "  " + msg
		}
	}
	return games, event, inputs
}

// inputLine turns the watcher's log lines into plain words: a controller
// connected or disconnected, a button, a key, the mouse. ok is false for
// any other line; "" with ok is an input line not worth showing (a
// controller watched again after another was plugged in).
func inputLine(msg string, pads map[string]string) (string, bool) {
	switch {
	case strings.HasPrefix(msg, "watching controller "):
		rest := strings.TrimPrefix(msg, "watching controller ")
		node, rest, _ := strings.Cut(rest, " ")
		name := node
		if q, err := strconv.QuotedPrefix(rest); err == nil {
			if n, err := strconv.Unquote(q); err == nil && n != "" {
				name = n
			}
		}
		if _, known := pads[node]; known {
			return "", true
		}
		pads[node] = name
		return "Controller connected: " + name, true
	case strings.HasPrefix(msg, "controller ") && strings.HasSuffix(msg, " disconnected"):
		node := strings.TrimSuffix(strings.TrimPrefix(msg, "controller "), " disconnected")
		name, ok := pads[node]
		if !ok {
			name = node
		}
		delete(pads, node)
		return "Controller disconnected: " + name, true
	case strings.HasPrefix(msg, "input: controller "):
		rest, button := cutButton(strings.TrimPrefix(msg, "input: controller "))
		f := strings.Fields(rest)
		what := "button pressed"
		if button != "" {
			what = button + " pressed"
		}
		if len(f) == 2 {
			switch f[1] {
			case "start":
				what += " (play this game)"
			case "next":
				what += " (next game)"
			}
		}
		name := ""
		if len(f) > 0 {
			name = pads[f[0]]
		}
		if name == "" {
			return "Controller: " + what, true
		}
		return name + ": " + what, true
	case strings.HasPrefix(msg, "input: keyboard"):
		if _, key := cutButton(msg); key != "" {
			return "Keyboard: " + key + " pressed", true
		}
		return "Keyboard: key pressed", true
	case strings.HasPrefix(msg, "input: mouse"):
		return "Mouse moved", true
	}
	return "", false
}

// The banner, figlet's "standard" font: plain ASCII, so the MiSTer's own
// console font draws it too.
var banner = []string{
	`  ____    _    __  __ `,
	` / ___|  / \  |  \/  |`,
	` \___ \ / _ \ | |\/| |`,
	`  ___) / ___ \| |  | |`,
	` |____/_/   \_\_|  |_|`,
}

// bannerColors run from cyan to magenta down the banner.
//
// The controller's colours must read on dark and light terminals alike:
// text is the terminal's own foreground (bold for emphasis, never white),
// accents only the eight basic colours (themes pick those to read on their
// own background; the bright 9x ones are tuned for dark ones), and green,
// yellow and cyan never bold, as terminals that draw bold as bright would
// make them pale.
var bannerColors = []string{"36", "36", "1;34", "1;35", "1;35"}

// clip cuts s to n visible columns, skipping ANSI escapes, and resets the
// colour after a cut.
func clip(s string, n int) string {
	var b strings.Builder
	w := 0
	esc := false
	for _, r := range s {
		switch {
		case esc:
			b.WriteRune(r)
			if r >= '@' && r <= '~' && r != '[' {
				esc = false
			}
			continue
		case r == '\x1b':
			esc = true
			b.WriteRune(r)
			continue
		}
		if w == n {
			if strings.ContainsRune(s, '\x1b') {
				b.WriteString("\x1b[0m")
			}
			return b.String()
		}
		b.WriteRune(r)
		w++
	}
	return b.String()
}

// cutButton splits off a trailing "[name]" the watcher adds to a press.
func cutButton(s string) (string, string) {
	if i := strings.LastIndex(s, " ["); i >= 0 && strings.HasSuffix(s, "]") {
		return s[:i], s[i+2 : len(s)-1]
	}
	return s, ""
}

// modeNames are how the controller names SAM's modes.
var modeNames = map[string]string{
	"normal": "Normal", "roulette": "Game Roulette", "goat": "GOAT", "bestof": "Best of", "favorites": "Favorites", "m82": "M82",
	"halloween": "Halloween", "christmas": "Christmas", "valentine": "Valentine's", "lunarnewyear": "Lunar New Year", "summer": "Summer",
	"holidays": "Holidays", "timemachine": "Time Machine", "consolewars": "Console Wars", "samegame": "Same Game",
	"saturday": "Saturday Morning", "arcadenight": "Arcade Night", "sportsbar": "Sports Bar", "hiddengems": "Hidden Gems",
	"video": "Video", "commercials": "Commercials",
	"commercialsonly": "Commercials only",
}

// cornerItem is one line of the top right corner: a label, a value, and
// the value's colour. A value too long for the room left is cut with "...".
type cornerItem struct{ label, value, code string }

// corner is what the top right corner shows: the mode, the rating filter
// when one is on, and the background music when BGM is on (the track while
// SAM plays one).
func (c *ctrl) corner() []cornerItem {
	if !c.running || c.status.Mode == "" {
		return nil
	}
	name, ok := modeNames[c.status.Mode]
	if !ok {
		name = c.status.Mode
	}
	out := []cornerItem{{"Mode", name, "1"}}
	switch c.status.Rating {
	case "kids":
		out = append(out, cornerItem{"Rating", "Kids", "32"})
	case "mature":
		out = append(out, cornerItem{"Rating", "Mature", "1;31"})
	}
	switch c.status.Music {
	case "":
	case "on":
		out = append(out, cornerItem{"Music", "On", "36"})
	default:
		out = append(out, cornerItem{"Music", c.status.Music, "36"})
	}
	// Sound, as the two controls MiSTer has: the global volume (+ / -,
	// off when muted) and, while SAM plays with music on, each game's own
	// core volume (silenced by mute=core, music, or the m key). Without
	// music the core volume is left out (Christoph, 2026-12-12).
	if v := c.status.Volume; v != nil {
		if c.status.VolumeOff {
			out = append(out, cornerItem{"Volume", "Off", "33"})
		} else {
			out = append(out, cornerItem{"Volume", fmt.Sprintf("%d/7", *v), "1"})
		}
	}
	if c.status.Active && c.status.Music != "" {
		if c.status.CoreMuted {
			out = append(out, cornerItem{"Core volume", "Muted", "33"})
		} else {
			out = append(out, cornerItem{"Core volume", "Normal", "1"})
		}
	}
	return out
}

// upNext is what plays next, when samd already knows it: a commercial's
// game, or the next commercial (and the game it advertises).
func (c *ctrl) upNext() string {
	st := c.status
	if st.Next == "" {
		return ""
	}
	sys := st.NextSystem
	if sys == "" {
		sys = strings.ToUpper(st.NextCore)
	}
	what := sys
	if st.NextGame != "" {
		what += " - " + st.NextGame
	}
	if st.Next == "commercial" {
		if what == "" {
			return "a commercial"
		}
		return "a commercial for " + what
	}
	return what
}

// coreSection is the Cores section at the bottom: the cores SAM plays
// from, wrapped onto at most two lines and cut with "..." past them. While
// SAM plays, a core that dropped out (no playable game, after the filters)
// is shown red with a "-" before it, and the heading counts those still in
// play; while it waits, the corelist the next session will use.
func (c *ctrl) coreSection(cols int, col func(code, s string) string) []string {
	list := c.status.Corelist
	if !c.running || len(list) == 0 {
		return nil
	}
	head := "   " + col("1;35", "Cores")
	keep := map[string]bool{}
	for _, x := range c.status.Cores {
		keep[x] = true
	}
	type word struct{ text, code string }
	var words []word
	for _, x := range list {
		if c.status.Active && !keep[x] {
			words = append(words, word{"-" + x, "1;31"})
		} else {
			words = append(words, word{x, ""})
		}
	}
	if c.status.Active {
		note := fmt.Sprintf("%d of %d in play", len(c.status.Cores), len(list))
		if len(c.status.Cores) < len(list) {
			note += " (- dropped)"
		}
		head += "  " + col("2", note)
	}
	const indent = "     "
	room := cols - 1 - len(indent)
	var lines [][]word
	var cur []word
	n := 0
	for _, w := range words {
		if n > 0 && n+1+len(w.text) > room {
			lines = append(lines, cur)
			cur, n = nil, 0
			if len(lines) == 2 {
				// Out of room: end the second line with "..." for the rest.
				last, used := lines[1], 0
				for _, x := range last {
					used += len(x.text) + 1
				}
				for len(last) > 1 && used+3 > room {
					used -= len(last[len(last)-1].text) + 1
					last = last[:len(last)-1]
				}
				lines[1] = append(last, word{"...", ""})
				break
			}
		}
		if n > 0 {
			n++
		}
		cur = append(cur, w)
		n += len(w.text)
	}
	if len(lines) < 2 && len(cur) > 0 {
		lines = append(lines, cur)
	}
	out := []string{"", head}
	for _, l := range lines {
		var parts []string
		for _, w := range l {
			parts = append(parts, col(w.code, w.text))
		}
		out = append(out, indent+strings.Join(parts, " "))
	}
	return out
}

// text is the item coloured, its value cut to fit room columns; "" when
// not even the label and a few characters fit.
func (it cornerItem) text(room int, col func(code, s string) string) string {
	v := []rune(it.value)
	if n := len([]rune(it.label)) + 1 + len(v); n > room {
		keep := room - len([]rune(it.label)) - 1 - 3
		if keep < 3 {
			return ""
		}
		v = append(v[:keep], []rune("...")...)
	}
	return col("36", it.label+" ") + col(it.code, string(v))
}

// wrap breaks s at spaces into lines of at most n columns (a word longer
// than n is left whole, for the line's clip to cut).
func wrap(s string, n int) []string {
	var out []string
	cur := ""
	for _, w := range strings.Fields(s) {
		if cur != "" && len([]rune(cur))+1+len([]rune(w)) > n {
			out = append(out, cur)
			cur = ""
		}
		if cur != "" {
			cur += " "
		}
		cur += w
	}
	return append(out, cur)
}

// width is s's width on screen, without its ANSI escapes.
func width(s string) int {
	n, esc := 0, false
	for _, r := range s {
		switch {
		case esc:
			esc = !(r >= '@' && r <= '~' && r != '[')
		case r == '\x1b':
			esc = true
		default:
			n++
		}
	}
	return n
}

// right puts r at the right edge of a line of cols columns after left, one
// column in from the edge, or leaves left alone when both don't fit.
func right(left, r string, cols int) string {
	gap := cols - 1 - width(left) - width(r)
	if gap < 2 {
		return left
	}
	return left + strings.Repeat(" ", gap) + r
}

func clock(sec int) string {
	if sec < 0 {
		sec = 0
	}
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

func (c *ctrl) render(w io.Writer, rows, cols int, logLines []string) {
	var b strings.Builder
	b.WriteString("\x1b[H\x1b[2J")
	line := func(s string) { b.WriteString(clip(s, cols) + "\r\n") }
	col := func(code, s string) string {
		if !c.color || s == "" {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	rule := func() { line(col("36", strings.Repeat("=", cols))) }
	used := 2
	switch {
	case !c.debug:
		state, sc := "waiting", "33"
		switch {
		case !c.running:
			state, sc = "samd is not running", "1;31"
		case c.status.Active && c.status.Paused:
			state, sc = "paused", "33"
		case c.status.Active:
			state, sc = "running", "32"
		case c.status.StoppedError != "":
			state, sc = "stopped on an error", "1;31"
		}
		corner := c.corner()
		// room is what is left of a line for the corner, a gap of four
		// and one column at the right edge kept free.
		room := func(left string) int { return cols - 1 - width(left) - 4 }
		if rows >= 20 && cols >= 50 {
			side := []string{"", col("1", "Super Attract Mode"), "", col(sc, "* "+state), ""}
			for i, l := range banner {
				left := " " + col(bannerColors[i], l) + "    " + side[i]
				var r string
				if i < len(corner) {
					r = corner[i].text(room(left), col)
				}
				if i == 4 && c.note != "" {
					// The last key's result, just under the state; the
					// corner keeps its room.
					n := cols - 1 - width(left) - width(r)
					if r != "" {
						n -= 2
					}
					if n > 0 {
						left += clip(col("33", "["+c.note+"]"), n)
					}
				}
				if r != "" {
					left = right(left, r, cols)
				}
				line(left)
			}
			used += len(banner) - 1
		} else {
			left := " " + col("1;35", "Super Attract Mode") + "   " + col(sc, state)
			if c.note != "" {
				left += "  " + col("33", "["+c.note+"]")
			}
			var parts []string
			for _, it := range corner {
				parts = append(parts, it.text(1000, col))
			}
			// The last items go first when the line is too short for all.
			for len(parts) > 1 && width(left)+4+width(strings.Join(parts, "  ")) > cols-1 {
				parts = parts[:len(parts)-1]
			}
			if len(parts) > 0 {
				left = right(left, strings.Join(parts, "  "), cols)
			}
			line(left)
		}
	case !c.running:
		line(" SAM  samd is not running")
	case c.status.Active && c.status.Paused:
		line(fmt.Sprintf(" SAM  paused   %s  %s    %d s left", strings.ToUpper(c.status.Core), c.status.Game, c.status.Remaining))
	case c.status.Active:
		line(fmt.Sprintf(" SAM  playing  %s  %s    next in %d s", strings.ToUpper(c.status.Core), c.status.Game, c.status.Remaining))
	default:
		line(" SAM  waiting (attract mode starts when the MiSTer is idle)")
	}
	rule()
	var mid, bottom []string
	if c.searching {
		line("   " + col("1;35", "Search for games in SAM's database"))
		line("")
		line("   " + col("36", "Find: ") + col("1", c.query+"_"))
		line("")
		used += 4
		// scroll so the selection stays on screen
		from := 0
		if room := rows - 3 - used - 1; room > 0 && c.sel >= room {
			from = c.sel - room + 1
		}
		for i := from; i < len(c.results); i++ {
			r := c.results[i]
			if used >= rows-3 {
				break
			}
			mark := "  "
			if i == c.sel {
				mark = "> "
			}
			line(fmt.Sprintf(" %s%-10s %s", mark, r.Core, r.Name))
			used++
		}
		switch {
		case c.pending:
			line("   searching...")
			used++
		case c.findErr != "":
			line("   search failed: " + c.findErr)
			used++
		case c.searched != "" && c.searched == c.query && len(c.results) == 0:
			line("   no game matches")
			used++
		case c.query != c.searched:
			line("   press Enter to search")
			used++
		}
	} else if !c.debug {
		games, event, inputs := summary(logLines)
		// Now playing sits in the middle of the screen; Input, the last
		// event and Earlier stack at the bottom, above the keys.
		if c.running && c.status.Active && c.status.Game != "" {
			sys := c.status.System
			if sys == "" {
				sys = strings.ToUpper(c.status.Core)
			}
			label := func(l string) string { return col("36", fmt.Sprintf("%-14s", l)) }
			if c.status.Playing == "commercial" {
				// A commercial says so above its title, with the game it
				// advertises when samd knows it.
				ad := col("1;35", fmt.Sprintf("%-14s", "Commercial"))
				if c.status.AdGame != "" {
					ad += "for " + col("1", c.status.AdGame)
				}
				mid = append(mid, ad)
			}
			sysLine := label("System") + col("33", sys)
			if t, code := poolText(c.status.Pool, c.status.PoolTotal); t != "" {
				// ASCII only: the monitor also runs on consoles without UTF-8.
				if code != "" {
					t = col(code, t)
				}
				sysLine += "   " + t
			}
			mid = append(mid, label("Now playing")+col("1", c.status.Game), sysLine)
			if c.status.Paused {
				mid = append(mid, label("Paused")+col("33", clock(c.status.Remaining))+" left")
			} else {
				mid = append(mid, label("Next game in")+col("32", clock(c.status.Remaining)))
			}
			if l := c.upNext(); l != "" {
				mid = append(mid, label("Up next")+l)
			}
			if len(games) > 0 {
				games = games[:len(games)-1] // the current game
			}
		} else if c.running && c.status.Active {
			mid = append(mid, col("33", "Starting: picking and loading a game..."))
		} else if c.running && c.status.IdleIn != nil {
			label := func(l string) string { return col("36", fmt.Sprintf("%-14s", l)) }
			if c.status.IdleNote != "" {
				mid = append(mid, label("SAM starts")+col("33", c.status.IdleNote))
			} else if c.status.StoppedError != "" {
				mid = append(mid, label("Next try in")+col("32", clock(*c.status.IdleIn))+" without input")
			} else {
				mid = append(mid, label("SAM starts in")+col("32", clock(*c.status.IdleIn))+" without input")
			}
		}
		if c.running && !c.status.Active && c.status.StoppedError != "" {
			// Why SAM stopped, above the countdown: a start that can't
			// launch anything would otherwise only say "waiting".
			lines := wrap(c.status.StoppedError, cols-1-3-14)
			stop := []string{col("36", fmt.Sprintf("%-14s", "SAM stopped")) + col("1;31", lines[0])}
			for _, l := range lines[1:] {
				stop = append(stop, strings.Repeat(" ", 14)+col("1;31", l))
			}
			mid = append(append(stop, ""), mid...)
		}
		if len(inputs) > 0 {
			bottom = append(bottom, "", "   "+col("1;35", "Input"))
			from := len(inputs) - 3
			if from < 0 {
				from = 0
			}
			for _, in := range inputs[from:] {
				at, what, _ := strings.Cut(in, "  ")
				code := "36"
				switch {
				case strings.Contains(what, "disconnected"):
					code = "1;31"
				case strings.Contains(what, "connected"):
					code = "32"
				}
				bottom = append(bottom, "     "+col("2", at)+"  "+col(code, what))
			}
		}
		if event != "" {
			at, what, _ := strings.Cut(event, "  ")
			bottom = append(bottom, "", "   "+col("2", at)+"  "+col("1;35", what))
		}
		if len(games) > 0 {
			from := len(games) - 3 // the last three titles, no more
			if from < 0 {
				from = 0
			}
			bottom = append(bottom, "", "   "+col("1;35", "Earlier"))
			for i := len(games) - 1; i >= from; i-- {
				g := games[i]
				// The tag goes before the title: a long CD-i name pushed it
				// off an 80-column console.
				l := "     " + col("2", g.at) + "  "
				if g.tag == "[favorite]" {
					l += col("1;32", g.tag) + " "
				} else if g.tag != "" {
					l += col("1;31", g.tag) + " "
				}
				l += g.system + " - " + g.game
				bottom = append(bottom, l)
			}
		}
		bottom = append(bottom, c.coreSection(cols, col)...)
		if len(mid) > 0 {
			indent := 3 // on the left, in the middle of the screen
			free := rows - 2 - used - len(bottom)
			top := (free - len(mid)) / 2
			if top < 1 {
				top = 1
			}
			for i := 0; i < top && used < rows-2; i++ {
				line("")
				used++
			}
			for _, l := range mid {
				if used < rows-2 {
					line(strings.Repeat(" ", indent) + l)
					used++
				}
			}
		}
	} else {
		n := rows - used - 3
		if n < 0 {
			n = 0
		}
		if len(logLines) > n {
			logLines = logLines[len(logLines)-n:]
		}
		for _, l := range logLines {
			line(" " + l)
		}
		used += len(logLines)
	}
	if used+len(bottom) > rows-2 { // a short screen: as much as fits
		n := rows - 2 - used
		if n < 0 {
			n = 0
		}
		bottom = bottom[:n]
	}
	for ; used < rows-2-len(bottom); used++ {
		b.WriteString("\r\n")
	}
	for _, l := range bottom {
		line(l)
		used++
	}
	rule()
	keys := func(pairs ...string) string {
		// Two spaces between keys and none before the first: the nine keys
		// fit 80 columns exactly.
		var h []string
		for i := 0; i+1 < len(pairs); i += 2 {
			h = append(h, col("36", pairs[i])+" "+pairs[i+1])
		}
		return strings.Join(h, "  ")
	}
	if c.searching {
		// No newline after the last line: on the bottom row it would
		// scroll the banner's top line off the screen.
		b.WriteString(clip(keys("type", "a title", "Enter", "search, then play", "up/down", "choose", "Esc", "back"), cols))
	} else {
		startStop := "stop"
		if !c.running || !c.status.Active {
			startStop = "start"
		}
		mute := "mute"
		if c.status.Muted {
			mute = "unmute"
		}
		help := keys("n", "next", "b", "back", "p", "play", "i", "ignore", "s", "search", "m", mute, "f", "favorite", "+/-", "volume", "x", startStop, "d", "debug", "q", "quit")
		if c.note != "" && c.debug {
			// Outside debug the result shows under the state at the top.
			help += "  " + col("33", "["+c.note+"]")
		}
		b.WriteString(clip(help, cols))
	}
	io.WriteString(w, b.String())
}

func tailLines(path string, n int) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > 64<<10 {
		f.Seek(-64<<10, io.SeekEnd)
	}
	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

func isTerminal() bool {
	var t syscall.Termios
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, 1, syscall.TCGETS, uintptr(unsafe.Pointer(&t)))
	return e == 0
}

type winsize struct{ Row, Col, X, Y uint16 }

func termSize() (int, int) {
	var ws winsize
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, 1, syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&ws))); e != 0 || ws.Row == 0 {
		return 24, 80
	}
	return int(ws.Row), int(ws.Col)
}

func rawMode() (restore func(), err error) {
	var old syscall.Termios
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, 0, syscall.TCGETS, uintptr(unsafe.Pointer(&old))); e != 0 {
		return nil, fmt.Errorf("the controller needs a terminal")
	}
	raw := old
	raw.Lflag &^= syscall.ECHO | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Iflag &^= syscall.IXON | syscall.ICRNL
	raw.Oflag &^= syscall.OPOST // the screen is drawn with \r\n
	raw.Cc[syscall.VMIN], raw.Cc[syscall.VTIME] = 1, 0
	syscall.Syscall(syscall.SYS_IOCTL, 0, syscall.TCSETS, uintptr(unsafe.Pointer(&raw)))
	return func() {
		syscall.Syscall(syscall.SYS_IOCTL, 0, syscall.TCSETS, uintptr(unsafe.Pointer(&old)))
	}, nil
}

func cmdController() error {
	restore, err := rawMode()
	if err != nil {
		return err
	}
	defer restore()
	os.Stdout.WriteString("\x1b[?25l")                    // hide the cursor
	defer os.Stdout.WriteString("\x1b[?25h\x1b[H\x1b[2J") // and bring it back
	keys := make(chan string, 16)
	go func() {
		buf := make([]byte, 16)
		for {
			n, err := os.Stdin.Read(buf)
			if err != nil {
				close(keys)
				return
			}
			keys <- string(buf[:n])
		}
	}()
	c := &ctrl{color: isTerminal() && os.Getenv("NO_COLOR") == "", call: func(r control.Request) (control.Reply, error) {
		wait := 2 * time.Second
		if r.Cmd == "find" {
			wait = time.Minute
		}
		return control.Call(daemon.Socket, r, wait)
	}}
	c.warm = func() { go c.call(control.Request{Cmd: "find", Text: ""}) }
	// A first search reads every game list from the card: give it time.
	// The controller always opens on its own view; d switches to the full
	// log. (samdebug="Yes" opened the log, and a user who once turned Debug
	// on in the menu got a scrolling wall of text every time: 2026-12-17.)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var logLines []string
	for !c.quit {
		if !c.searching {
			c.refresh()
			logLines = tailLines(logFile, 400)
		}
		rows, cols := termSize()
		c.render(os.Stdout, rows, cols, logLines)
		// While typing a search, the query is drawn at once and searched
		// when no key came for a moment, not on every key.
		var settle <-chan time.Time
		if c.pending {
			settle = time.After(0) // drawn "searching" first
		}
		select {
		case k, ok := <-keys:
			if !ok {
				return nil
			}
			c.key(k)
		case <-settle:
			c.settle()
		case <-tick.C:
		}
	}
	return nil
}

// smallPool: a game pool this small shows in yellow on the System line
// (one game in red), so a filter that leaves a system next to nothing
// stands out (MW's kids mode played one Neo Geo game, 2026-12-18).
const smallPool = 10

// poolText is the System line's game pool, "1 of 273 games in play", or
// "273 games in play" when the filters leave every game, with its colour
// ("" for none); "" when samd does not know it.
func poolText(n, of int) (text, code string) {
	if of <= 0 {
		return "", ""
	}
	games := "games"
	if of == 1 {
		games = "game"
	}
	if n >= of {
		text = fmt.Sprintf("%d %s in play", of, games)
	} else {
		text = fmt.Sprintf("%d of %d %s in play", n, of, games)
	}
	switch {
	case n <= 1:
		code = "1;31"
	case n < smallPool:
		code = "1;33"
	}
	return text, code
}
