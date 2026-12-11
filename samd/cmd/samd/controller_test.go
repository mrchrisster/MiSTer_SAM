package main

import (
	"fmt"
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

// The cores sit in the top right corner under the mode: while SAM plays,
// how many are still in play and which dropped out; while it waits, the
// corelist. A long list is cut to fit.
func TestControllerCores(t *testing.T) {
	st := map[string]any{"active": true, "core": "n64", "game": "Mario", "remaining": 41, "mode": "commercials", "rating": "kids",
		"corelist": []string{"nes", "snes", "n64", "genesis", "megacd", "s32x", "tgfx16", "gba", "gb", "gbc", "atari2600", "atari7800"}, "cores": []string{"n64"}}
	c := &ctrl{call: func(r control.Request) (control.Reply, error) { return control.OK(st), nil }, color: true}
	c.refresh()
	for _, size := range [][2]int{{24, 80}, {24, 100}, {12, 80}} {
		var b strings.Builder
		c.render(&b, size[0], size[1], nil)
		if os.Getenv("SAM_PREVIEW") != "" {
			fmt.Println(b.String())
		}
		ls := strings.Split(ansi.ReplaceAllString(strings.TrimPrefix(b.String(), "\x1b[H\x1b[2J"), ""), "\r\n")
		if size[0] < 20 {
			if !strings.HasSuffix(ls[0], "Mode Commercials  Rating Kids  Cores 1/12") {
				t.Errorf("%v: %q", size, ls[0])
			}
		} else if !strings.HasSuffix(ls[2], "Cores 1/12  n64") || !strings.Contains(ls[3], "Dropped nes snes") {
			t.Errorf("%v: corner %q / %q", size, ls[2], ls[3])
		}
		if size[1] == 80 && size[0] >= 20 && !strings.HasSuffix(ls[3], "...") {
			t.Errorf("long Dropped not cut: %q", ls[3])
		}
		for _, l := range ls {
			if n := len([]rune(l)); n > size[1] {
				t.Errorf("%d columns at width %d: %q", n, size[1], l)
			}
		}
		if strings.Contains(strings.Join(ls[6:], "\n"), "Cores") {
			t.Errorf("%v: cores below the header", size)
		}
	}
	st = map[string]any{"active": false, "idle_in": 30, "mode": "normal", "corelist": []string{"nes", "snes"}}
	c.refresh()
	var b strings.Builder
	c.render(&b, 24, 80, nil)
	ls := strings.Split(ansi.ReplaceAllString(b.String(), ""), "\r\n")
	if !strings.HasSuffix(ls[1], "Cores 2  nes snes") || strings.Contains(b.String(), "Dropped") {
		t.Errorf("idle: %q", ls[1])
	}
}

// Every view fills the screen without scrolling it: rows-1 line breaks,
// none after the last line (search mode once ended with one, and the
// banner's top line scrolled off).
func TestControllerFillsScreenExactly(t *testing.T) {
	c := &ctrl{running: true}
	for _, searching := range []bool{false, true} {
		c.searching = searching
		var b strings.Builder
		c.render(&b, 30, 80, nil)
		if n := strings.Count(b.String(), "\r\n"); n != 29 || strings.HasSuffix(b.String(), "\r\n") {
			t.Errorf("searching=%v: %d line breaks, want 29 and none at the end", searching, n)
		}
	}
}
