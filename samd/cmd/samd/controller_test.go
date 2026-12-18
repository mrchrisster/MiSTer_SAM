package main

import (
	"time"

	"fmt"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/daemon"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/control"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/search"
)

func fakeDaemon(sent *[]control.Request) caller {
	return func(r control.Request) (control.Reply, error) {
		*sent = append(*sent, r)
		switch r.Cmd {
		case "status":
			return control.OK(map[string]any{"active": true, "core": "nes", "game": "Zelda", "remaining": 41}), nil
		case "find":
			var out []search.Result
			if strings.Contains("zelda", r.Text) {
				out = []search.Result{{Core: "nes", Name: "Zelda", Path: "/g/Zelda.nes"}, {Core: "snes", Name: "Zelda 3", Path: "/g/Zelda3.sfc"}}
			}
			return control.OK(out), nil
		}
		return control.OK(nil), nil
	}
}

func TestControllerKeys(t *testing.T) {
	var sent []control.Request
	c := &ctrl{call: fakeDaemon(&sent)}
	c.refresh() // a game plays: x stops
	for _, k := range []string{"n", "p", "i", "x"} {
		c.key(k)
	}
	c.status.Active = false // SAM waits: x starts
	c.key("x")
	var cmds []string
	for _, r := range sent {
		cmds = append(cmds, r.Cmd)
	}
	if strings.Join(cmds, ",") != "status,next,play,ignore,stop,start" {
		t.Fatal(cmds)
	}
	c.key("s")
	if !c.searching {
		t.Fatal("s did not open search")
	}
	c.key("\x1b")
	c.key("q")
	if !c.quit {
		t.Fatal("q did not quit")
	}
}

func TestControllerSearchAndLaunch(t *testing.T) {
	var sent []control.Request
	c := &ctrl{call: fakeDaemon(&sent)}
	c.key("/")
	for _, k := range []string{"z", "e", "l", "x", "\x7f"} {
		c.key(k)
	}
	if len(c.results) != 0 || c.pending {
		t.Fatal("searched on a key press instead of on Enter")
	}
	c.key("\r")
	c.settle()
	if c.query != "zel" || len(c.results) != 2 {
		t.Fatalf("query %q results %v", c.query, c.results)
	}
	c.key("\x1b[B")
	c.key("\r")
	last := sent[len(sent)-1]
	if last.Cmd != "launch" || last.Core != "snes" || last.Path != "/g/Zelda3.sfc" || c.searching {
		t.Fatalf("%+v searching=%v", last, c.searching)
	}
	c.key("/")
	c.key("z")
	c.key("\x1b")
	if c.searching || c.query != "" {
		t.Fatal("Esc did not leave search")
	}
	c.key("n") // back to normal keys
	if sent[len(sent)-1].Cmd != "next" {
		t.Fatal("keys after search")
	}
}

func TestControllerRender(t *testing.T) {
	var sent []control.Request
	c := &ctrl{call: fakeDaemon(&sent), debug: true}
	c.refresh()
	var b strings.Builder
	c.render(&b, 12, 60, []string{"08:00:01 playing Zelda", "08:00:00 SAM started"})
	out := b.String()
	for _, want := range []string{"playing  NES  Zelda", "next in 41 s", "playing Zelda", "s search"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in\n%s", want, out)
		}
	}
	if n := strings.Count(out, "\r\n"); n != 11 {
		t.Fatalf("%d lines for 12 rows", n)
	}
	c.running = false
	b.Reset()
	c.render(&b, 12, 60, nil)
	if !strings.Contains(b.String(), "not running") {
		t.Fatal(b.String())
	}

}

// Outside debug the controller shows the game, the system, the time left,
// what played before and the last start or stop; no raw log.
func TestControllerSimpleView(t *testing.T) {
	var sent []control.Request
	c := &ctrl{call: fakeDaemon(&sent)}
	c.refresh()
	log := []string{
		"10:00:01 SAM started",
		"10:00:02 nes: 812 games in the shuffle list",
		"10:00:03 playing Nintendo NES: Metroid",
		"10:00:40 launch core: /media/fat/_Console/NES.rbf",
		"10:00:41 playing Nintendo NES: Zelda",
	}
	var b strings.Builder
	c.render(&b, 24, 80, log)
	out := b.String()
	for _, want := range []string{"Now playing   Zelda", "Next game in  0:41", "10:00:03  Nintendo NES - Metroid", "SAM started"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	for _, not := range []string{"shuffle list", "launch core"} {
		if strings.Contains(out, not) {
			t.Errorf("debug line %q shown", not)
		}
	}
	c.key("d")
	b.Reset()
	c.render(&b, 24, 80, log)
	if !strings.Contains(b.String(), "launch core") {
		t.Error("d did not show the log")
	}
}

// The Earlier list shows the last three titles, however tall the screen.
func TestControllerEarlierThree(t *testing.T) {
	var sent []control.Request
	c := &ctrl{call: fakeDaemon(&sent)}
	c.refresh()
	var log []string
	for i := 0; i < 8; i++ {
		log = append(log, fmt.Sprintf("10:00:0%d playing Nintendo NES: Game%d", i, i))
	}
	var b strings.Builder
	c.render(&b, 60, 80, log)
	n := 0
	for _, l := range strings.Split(b.String(), "\n") {
		if strings.Contains(l, "Nintendo NES") && strings.Contains(l, "Game") {
			n++
		}
	}
	if n != 3 || strings.Contains(b.String(), "Game0") {
		t.Errorf("%d earlier titles\n%s", n, b.String())
	}
}

// The clean view names controllers coming and going and presses, the
// last three of them; a controller watched again is not "connected" twice.
func TestControllerInputShown(t *testing.T) {
	var sent []control.Request
	c := &ctrl{call: fakeDaemon(&sent)}
	c.refresh()
	log := []string{
		`10:00:01 watching controller /dev/input/js0 "8BitDo Pro 2" (2dc8:6006, map "8BitDo")`,
		`10:00:05 watching controller /dev/input/js0 "8BitDo Pro 2" (2dc8:6006, map "8BitDo")`,
		`10:00:05 watching controller /dev/input/js1 "Xbox Pad" (045e:028e, map "Xbox")`,
		"10:00:06 input: keyboard /dev/hidraw0 [Enter]",
		"10:00:07 input: controller /dev/input/js1 start [Start]",
		"10:00:08 controller /dev/input/js0 disconnected",
	}
	var b strings.Builder
	c.render(&b, 40, 100, log)
	out := b.String()
	for _, want := range []string{"Keyboard: Enter pressed", "Xbox Pad: Start pressed (play this game)", "Controller disconnected: 8BitDo Pro 2"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "Controller connected: 8BitDo") || strings.Contains(out, "watching") {
		t.Errorf("older or debug lines shown\n%s", out)
	}
	_, _, in := summary(log)
	if len(in) != 5 || !strings.HasSuffix(in[0], "Controller connected: 8BitDo Pro 2") || !strings.HasSuffix(in[1], "Controller connected: Xbox Pad") {
		t.Errorf("%q", in)
	}
}

// Colours never count toward the width: every line fits the screen.
func TestControllerColorFits(t *testing.T) {
	var sent []control.Request
	c := &ctrl{call: fakeDaemon(&sent), color: true}
	c.refresh()
	log := []string{
		"10:00:01 SAM started",
		"10:00:03 playing Nintendo NES: Metroid",
		`10:00:04 watching controller /dev/input/js0 "8BitDo Pro 2" (2dc8:6006, map "8BitDo")`,
		"10:00:41 playing Nintendo NES: The Legend of Zelda - A Very Long Title Indeed To Cut",
	}
	for _, cols := range []int{40, 80} {
		var b strings.Builder
		c.render(&b, 24, cols, log)
		if os.Getenv("SAM_PREVIEW") != "" {
			fmt.Println(b.String())
		}
		for _, l := range strings.Split(strings.TrimPrefix(b.String(), "\x1b[H\x1b[2J"), "\r\n") {
			if n := len([]rune(ansi.ReplaceAllString(l, ""))); n > cols {
				t.Errorf("%d columns at width %d: %q", n, cols, l)
			}
		}
		if !strings.Contains(b.String(), "\x1b[") {
			t.Error("no colour")
		}
	}
}

var ansi = regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]")

// While SAM waits, the controller counts down to the idle start, or says
// why it won't start.
func TestControllerIdleCountdown(t *testing.T) {
	for _, c := range []struct {
		status map[string]any
		want   string
	}{
		{map[string]any{"active": false, "idle_in": 42}, "SAM starts in 0:42 without input"},
		{map[string]any{"active": false, "idle_in": 0, "idle_note": "waiting for the menu (menu only)"}, "SAM starts    waiting for the menu"},
	} {
		st := c.status
		ct := &ctrl{call: func(r control.Request) (control.Reply, error) { return control.OK(st), nil }}
		ct.refresh()
		var b strings.Builder
		ct.render(&b, 30, 80, nil)
		if !strings.Contains(b.String(), c.want) {
			t.Errorf("missing %q in\n%s", c.want, b.String())
		}
	}
}

func TestSummaryStaticTags(t *testing.T) {
	log := []string{
		"10:39:40 playing Philips CD-i: Link: The Faces of Evil",
		"10:42:13 playing Philips CD-i: Hotel Mario",
		"10:43:13 added Hotel Mario (Europe) to cdi_blacklist_custom.txt",
		"10:43:13 static screen, skipped and blacklisted (no picture change for 60 s): Hotel Mario",
		"10:44:02 playing Philips CD-i: Burn:Cycle",
		"10:45:30 static screen, blacklisted (no picture change in all 24 s it was watched): Burn:Cycle",
	}
	games, event, _ := summary(log)
	if len(games) != 3 || games[0].tag != "" || games[1].tag != "[static blacklisted]" || games[2].tag != "[static blacklisted]" {
		t.Fatalf("tags: %+v", games)
	}
	if games[0].game != "Link: The Faces of Evil" {
		t.Fatalf("title with a colon: %q", games[0].game)
	}
	want := "10:45:30  Burn:Cycle: no picture change in all 24 s it was watched - timer ran out, blacklisted"
	if event != want {
		t.Fatalf("event %q, want %q", event, want)
	}
	games, event, _ = summary(log[:4])
	if event != "10:43:13  Hotel Mario: no picture change for 60 s - skipped and blacklisted" {
		t.Fatalf("event %q", event)
	}
	_, _, _ = summary([]string{"10:00:00 static screen, skipped (no picture change for 60 s): Odd (USA): Game"})
}

// An ignored game gets its own red tag in "Earlier", and the event line
// says so; the next game is untagged.
func TestSummaryIgnoredTag(t *testing.T) {
	log := []string{
		"11:00:00 playing Nintendo NES: Zelda",
		"11:00:30 playing Sega Genesis: Sonic: The Hedgehog",
		"11:00:41 Sonic: The Hedgehog won't be shown again",
		"11:00:42 playing Nintendo SNES: Mario",
	}
	games, event, _ := summary(log)
	if len(games) != 3 || games[0].tag != "" || games[1].tag != "[ignored]" || games[2].tag != "" {
		t.Fatalf("tags: %+v", games)
	}
	if want := "11:00:41  Sonic: The Hedgehog: ignored - won't be shown again"; event != want {
		t.Fatalf("event %q, want %q", event, want)
	}
	_, event, _ = summary([]string{"11:00:00 playing Nintendo NES: Zelda", "11:00:05 ignoring Zelda: permission denied"})
	if event != "11:00:05  ignoring Zelda: permission denied" {
		t.Fatalf("failure event %q", event)
	}
}

// The mode, and a rating filter when one is on, sit in the top right
// corner, in the banner and in the small header alike.
func TestControllerModeCorner(t *testing.T) {
	st := map[string]any{"active": true, "core": "nes", "game": "Zelda", "remaining": 41, "mode": "goat", "rating": "kids"}
	c := &ctrl{call: func(r control.Request) (control.Reply, error) { return control.OK(st), nil }, color: true}
	c.refresh()
	for _, size := range [][2]int{{24, 80}, {12, 60}, {24, 50}} {
		var b strings.Builder
		c.render(&b, size[0], size[1], nil)
		if os.Getenv("SAM_PREVIEW") != "" {
			fmt.Println(b.String())
		}
		ls := strings.Split(strings.TrimPrefix(b.String(), "\x1b[H\x1b[2J"), "\r\n")
		top := ansi.ReplaceAllString(ls[0], "")
		if size[0] < 20 {
			if !strings.HasSuffix(top, "Mode GOAT  Rating Kids") {
				t.Errorf("%v: top line %q", size, top)
			}
		} else if !strings.HasSuffix(top, "Mode GOAT") || size[1] >= 80 && !strings.HasSuffix(ansi.ReplaceAllString(ls[1], ""), "Rating Kids") {
			t.Errorf("%v: corner %q / %q", size, top, ls[1])
		}
		for _, l := range ls {
			if n := len([]rune(ansi.ReplaceAllString(l, ""))); n > size[1] {
				t.Errorf("%d columns at width %d: %q", n, size[1], l)
			}
		}
	}
	// No rating filter: the mode alone; samd not answering: nothing.
	st = map[string]any{"active": false, "mode": "commercials"}
	c.refresh()
	var b strings.Builder
	c.render(&b, 24, 80, nil)
	if ls := strings.Split(ansi.ReplaceAllString(b.String(), ""), "\r\n"); !strings.HasSuffix(ls[0], "Mode Commercials") || strings.Contains(ls[1], "Rating") {
		t.Errorf("corner %q / %q", ls[0], ls[1])
	}
}

// Background music is a third corner line: the track while one plays.
func TestControllerMusicCorner(t *testing.T) {
	st := map[string]any{"active": true, "core": "nes", "game": "Zelda", "mode": "normal", "music": "Take On Me"}
	c := &ctrl{call: func(r control.Request) (control.Reply, error) { return control.OK(st), nil }, color: true}
	c.refresh()
	var b strings.Builder
	c.render(&b, 24, 80, nil)
	ls := strings.Split(ansi.ReplaceAllString(strings.TrimPrefix(b.String(), "\x1b[H\x1b[2J"), ""), "\r\n")
	if !strings.HasSuffix(ls[1], "Music Take On Me") {
		t.Errorf("corner %q / %q", ls[0], ls[1])
	}
	st = map[string]any{"active": false, "mode": "normal", "music": "on"}
	c.refresh()
	b.Reset()
	c.render(&b, 12, 60, nil)
	if top := ansi.ReplaceAllString(strings.Split(b.String(), "\r\n")[0], ""); !strings.HasSuffix(top, "Mode Normal  Music On") {
		t.Errorf("top line %q", top)
	}
}

// m mutes or unmutes the session's games, + and - change the global
// volume; the corner shows both controls as they are.
func TestControllerSoundKeys(t *testing.T) {
	var sent []control.Request
	st := map[string]any{"active": true, "core": "nes", "game": "Zelda", "mode": "normal", "music": "on", "muted": true, "core_muted": true, "volume": 5}
	c := &ctrl{call: func(r control.Request) (control.Reply, error) {
		sent = append(sent, r)
		return control.OK(st), nil
	}, color: true}
	c.refresh()
	for key, want := range map[string]control.Request{"m": {Cmd: "sound"}, "+": {Cmd: "volume", Core: "up"}, "-": {Cmd: "volume", Core: "down"}} {
		c.key(key)
		if got := sent[len(sent)-1]; got != want {
			t.Errorf("%s sent %+v", key, got)
		}
	}
	render := func() string {
		c.refresh()
		var b strings.Builder
		c.render(&b, 24, 120, nil)
		return ansi.ReplaceAllString(b.String(), "")
	}
	out := render()
	for _, want := range []string{"Volume 5/7", "Core volume Muted", "m unmute", "+/- volume"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	st["muted"], st["core_muted"], st["volume_off"] = false, false, true
	out = render()
	for _, want := range []string{"Volume Off", "Core volume Normal", "m mute"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	// Without music, no core volume.
	delete(st, "music")
	if out = render(); strings.Contains(out, "Core volume") || !strings.Contains(out, "Volume Off") {
		t.Errorf("core volume without music:\n%s", out)
	}
}

// The cores are a section at the bottom, like Input and Earlier: while
// SAM plays, those that dropped out are marked; while it waits, the
// corelist. A long list wraps onto two lines and is cut after them.
func TestControllerCores(t *testing.T) {
	many := []string{"nes", "snes", "n64", "genesis", "megacd", "s32x", "tgfx16", "gba", "gb", "gbc", "atari2600", "atari7800",
		"arcade", "neogeo", "psx", "saturn", "sms", "gg", "c64", "amiga", "ao486", "cdi", "coleco", "intv", "vectrex", "lynx", "jaguar"}
	st := map[string]any{"active": true, "core": "n64", "game": "Mario", "remaining": 41, "mode": "commercials", "rating": "kids",
		"corelist": many[:12], "cores": []string{"n64"}}
	c := &ctrl{call: func(r control.Request) (control.Reply, error) { return control.OK(st), nil }, color: true}
	c.refresh()
	render := func(rows, cols int) []string {
		var b strings.Builder
		c.render(&b, rows, cols, nil)
		if os.Getenv("SAM_PREVIEW") != "" {
			fmt.Println(b.String())
		}
		ls := strings.Split(ansi.ReplaceAllString(strings.TrimPrefix(b.String(), "\x1b[H\x1b[2J"), ""), "\r\n")
		for _, l := range ls {
			if n := len([]rune(l)); n > cols {
				t.Errorf("%d columns at width %d: %q", n, cols, l)
			}
		}
		return ls
	}
	ls := render(24, 80)
	all := strings.Join(ls, "\n")
	if !strings.Contains(all, "Cores  1 of 12 in play (- dropped)\n     -nes -snes n64 -genesis") {
		t.Errorf("playing:\n%s", all)
	}
	if strings.Contains(strings.Join(ls[:6], "\n"), "Cores") {
		t.Error("cores still in the header")
	}
	// The section is the last thing above the key line.
	if !strings.Contains(ls[len(ls)-3], "-atari7800") {
		t.Errorf("not at the bottom: %q", ls[len(ls)-3])
	}
	// A long list: two lines, the second cut with "...".
	st["corelist"], st["cores"] = many, many
	c.refresh()
	ls = render(30, 60)
	all = strings.Join(ls, "\n")
	i := strings.Index(all, "Cores  27 of 27 in play\n")
	if i < 0 {
		t.Fatalf("long:\n%s", all)
	}
	rest := strings.Split(all[i:], "\n")
	if !strings.HasPrefix(rest[1], "     nes snes") || !strings.HasSuffix(rest[2], "...") || strings.Contains(rest[3], "jaguar") {
		t.Errorf("long list: %q", rest[:4])
	}
	st = map[string]any{"active": false, "idle_in": 30, "mode": "normal", "corelist": []string{"nes", "snes"}}
	c.refresh()
	all = strings.Join(render(24, 80), "\n")
	if !strings.Contains(all, "   Cores\n     nes snes") || strings.Contains(all, "-nes") {
		t.Errorf("idle:\n%s", all)
	}
}

// The last key's result shows just under the state at the top, not on the
// key line (which keeps it only in debug).
func TestControllerNoteUnderState(t *testing.T) {
	var sent []control.Request
	c := &ctrl{call: fakeDaemon(&sent), color: true}
	c.refresh()
	c.key("n")
	for _, size := range [][2]int{{24, 80}, {12, 60}} {
		var b strings.Builder
		c.render(&b, size[0], size[1], nil)
		ls := strings.Split(ansi.ReplaceAllString(strings.TrimPrefix(b.String(), "\x1b[H\x1b[2J"), ""), "\r\n")
		at := 4
		if size[0] < 20 {
			at = 0
		}
		if !strings.Contains(ls[at], "[next: ok]") || strings.Contains(ls[len(ls)-1], "[next") {
			t.Errorf("%v: note at %q, key line %q", size, ls[at], ls[len(ls)-1])
		}
		for _, l := range ls {
			if n := len([]rune(l)); n > size[1] {
				t.Errorf("%d columns at width %d: %q", n, size[1], l)
			}
		}
	}
	c.note = strings.Repeat("a very long result ", 10)
	var b strings.Builder
	c.render(&b, 24, 80, nil)
	for _, l := range strings.Split(ansi.ReplaceAllString(b.String(), ""), "\r\n") {
		if n := len([]rune(l)); n > 80 {
			t.Errorf("long note: %d columns: %q", n, l)
		}
	}
}

// Up next shows under the timer when samd knows it, and not otherwise.
func TestControllerUpNext(t *testing.T) {
	st := map[string]any{"active": true, "core": "nes", "game": "Zelda", "remaining": 41, "playing": "game",
		"next": "commercial", "next_core": "snes", "next_system": "Super Nintendo", "next_game": "Super Metroid"}
	c := &ctrl{call: func(r control.Request) (control.Reply, error) { return control.OK(st), nil }}
	c.refresh()
	var b strings.Builder
	c.render(&b, 24, 80, nil)
	if !strings.Contains(b.String(), "Up next       a commercial for Super Nintendo - Super Metroid") {
		t.Errorf("commercial:\n%s", b.String())
	}
	st = map[string]any{"active": true, "core": "nes", "game": "Mario", "remaining": 3, "playing": "commercial",
		"next": "game", "next_core": "nes", "next_system": "NES", "next_game": "Super Mario Bros"}
	c.refresh()
	b.Reset()
	c.render(&b, 24, 80, nil)
	if !strings.Contains(b.String(), "Up next       NES - Super Mario Bros") {
		t.Errorf("game:\n%s", b.String())
	}
	st = map[string]any{"active": true, "core": "nes", "game": "Mario", "remaining": 3}
	c.refresh()
	b.Reset()
	c.render(&b, 24, 80, nil)
	if strings.Contains(b.String(), "Up next") {
		t.Errorf("nothing known:\n%s", b.String())
	}
}

// A start that could launch nothing says why, in the state and above the
// countdown, which then says it tries again.
func TestControllerStoppedError(t *testing.T) {
	st := map[string]any{"active": false, "idle_in": 7, "mode": "normal",
		"stopped_error": "no game could be launched: no core has a playable game (amigacd32: no games found)", "stopped_at": 1}
	c := &ctrl{call: func(r control.Request) (control.Reply, error) { return control.OK(st), nil }}
	c.refresh()
	for _, cols := range []int{140, 60} {
		var b strings.Builder
		c.render(&b, 40, cols, nil)
		if os.Getenv("SAM_PREVIEW") != "" {
			fmt.Println(b.String())
		}
		out := b.String()
		for _, want := range []string{"* stopped on an error", "SAM stopped   no game could be launched", "amigacd32: no games found", "Next try in   0:07"} {
			if !strings.Contains(out, want) {
				t.Errorf("%d columns: missing %q in\n%s", cols, want, out)
			}
		}
		for _, l := range strings.Split(strings.TrimPrefix(out, "\x1b[H\x1b[2J"), "\r\n") {
			if n := len([]rune(l)); n > cols {
				t.Errorf("%d columns at width %d: %q", n, cols, l)
			}
		}
	}
}

func TestWaitStarted(t *testing.T) {
	since := time.Unix(1000, 0)
	seq := func(s ...daemon.StatusData) func() (daemon.StatusData, error) {
		i := 0
		return func() (daemon.StatusData, error) {
			if i < len(s)-1 {
				i++
				return s[i-1], nil
			}
			return s[len(s)-1], nil
		}
	}
	old := daemon.StatusData{StoppedError: "earlier", StoppedAt: 900}
	if n := waitStarted(seq(old, daemon.StatusData{Active: true}, daemon.StatusData{Active: true, Game: "Zelda"}), since, time.Second, time.Millisecond); n != 0 {
		t.Fatal("a game launched:", n)
	}
	if n := waitStarted(seq(old, daemon.StatusData{Active: true}, daemon.StatusData{StoppedError: "no core has a playable game", StoppedAt: 1000}), since, time.Second, time.Millisecond); n != 1 {
		t.Fatal("the failure:", n)
	}
	if n := waitStarted(seq(old), since, 20*time.Millisecond, time.Millisecond); n != 0 {
		t.Fatal("an older failure, then the wait ran out:", n)
	}
}

func TestControllerFavoriteTag(t *testing.T) {
	games, event, _ := summary([]string{
		"11:00:00 playing Nintendo NES: Zelda",
		"11:00:09 Zelda added to Favorites",
		"11:00:30 playing Sega Genesis: Sonic",
	})
	if len(games) != 2 || games[0].tag != "[favorite]" || games[1].tag != "" {
		t.Fatalf("tags: %+v", games)
	}
	if event != "11:00:09  Zelda: added to Favorites" {
		t.Fatalf("event %q", event)
	}
	if _, event, _ = summary([]string{"11:00:00 playing Nintendo NES: Zelda", "11:00:05 Favorites: Zelda: already in Favorites"}); event != "11:00:05  Favorites: Zelda: already in Favorites" {
		t.Fatalf("event %q", event)
	}
}

// A commercial is labelled as one above Now playing, with the game it
// advertises; a game is not.
func TestControllerCommercialLabel(t *testing.T) {
	var sent []control.Request
	c := &ctrl{call: fakeDaemon(&sent)}
	c.refresh()
	var b strings.Builder
	c.render(&b, 24, 80, nil)
	if strings.Contains(b.String(), "Commercial") {
		t.Fatalf("a game labelled a commercial:\n%s", b.String())
	}
	c.status.Playing, c.status.AdGame, c.status.Game = "commercial", "Metroid", "Metroid TV spot"
	b.Reset()
	c.render(&b, 24, 80, nil)
	out := b.String()
	ad, now := strings.Index(out, "Commercial"), strings.Index(out, "Now playing")
	if ad < 0 || now < 0 || ad > now || !strings.Contains(out[ad:now], "for ") || !strings.Contains(out[ad:now], "Metroid") {
		t.Fatalf("no commercial label above Now playing:\n%s", out)
	}
}

// The System line says how many games of the core are in play, of its
// list, in yellow when few and red for one.
func TestControllerPool(t *testing.T) {
	for _, tc := range []struct {
		n, of     int
		want, esc string
	}{
		{1, 273, "Nintendo NES   1 of 273 games in play", "\x1b[1;31m1 of 273"},
		{6, 273, "6 of 273 games in play", "\x1b[1;33m6 of 273"},
		{250, 273, "250 of 273 games in play", "\x1b[33mNintendo NES\x1b[0m   250 of"},
		{812, 812, "Nintendo NES   812 games in play", ""},
		{1, 1, "1 game in play", "\x1b[1;31m1 game"},
	} {
		var sent []control.Request
		c := &ctrl{call: fakeDaemon(&sent)}
		c.refresh()
		c.status.System, c.status.Playing = "Nintendo NES", "game"
		c.status.Pool, c.status.PoolTotal = tc.n, tc.of
		var b strings.Builder
		c.render(&b, 24, 100, nil)
		if out := b.String(); !strings.Contains(out, tc.want) {
			t.Errorf("%d of %d: missing %q in\n%s", tc.n, tc.of, tc.want, out)
		}
		c.color = true
		b.Reset()
		c.render(&b, 24, 100, nil)
		if out := b.String(); tc.esc != "" && !strings.Contains(out, tc.esc) {
			t.Errorf("%d of %d: colour %q missing in %q", tc.n, tc.of, tc.esc, out)
		}
	}
	// unknown: no count
	var sent []control.Request
	c := &ctrl{call: fakeDaemon(&sent)}
	c.refresh()
	var b strings.Builder
	c.render(&b, 24, 100, nil)
	if strings.Contains(b.String(), "in play") {
		t.Errorf("a pool shown while unknown:\n%s", b.String())
	}
}
