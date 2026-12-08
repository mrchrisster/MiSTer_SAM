package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/control"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/daemon"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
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
	debug     bool // the full samd log (samdebug=yes, or the d key)
}

func (c *ctrl) refresh() {
	rep, err := c.call(control.Request{Cmd: "status"})
	c.running = err == nil
	c.status = daemon.StatusData{}
	if err == nil {
		json.Unmarshal(rep.Data, &c.status)
	}
}

func (c *ctrl) do(cmd string) {
	rep, err := c.call(control.Request{Cmd: cmd})
	switch {
	case err != nil:
		c.note = err.Error()
	case !rep.OK:
		c.note = rep.Error
	default:
		c.note = cmd + ": ok"
	}
}

func (c *ctrl) find() {
	c.results, c.sel = nil, 0
	if strings.TrimSpace(c.query) == "" {
		return
	}
	rep, err := c.call(control.Request{Cmd: "find", Text: c.query})
	if err == nil && rep.OK {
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
		case "\x1b[A":
			if c.sel > 0 {
				c.sel--
			}
		case "\x1b[B":
			if c.sel+1 < len(c.results) {
				c.sel++
			}
		case "\x7f", "\b":
			if r := []rune(c.query); len(r) > 0 {
				c.query = string(r[:len(r)-1])
				c.find()
			}
		default:
			if len(k) == 1 && k[0] >= 0x20 || len(k) > 1 && k[0] != 0x1b {
				c.query += k
				c.find()
			}
		}
		return
	}
	switch k {
	case "n":
		c.do("next")
	case "p":
		c.do("play")
	case "i":
		c.do("ignore")
	case "x":
		c.do("stop")
	case "s":
		c.do("start")
	case " ":
		c.do("pause")
	case "/":
		c.searching, c.query, c.results, c.sel = true, "", nil, 0
	case "d":
		c.debug = !c.debug
	case "q", "\x03":
		c.quit = true
	}
}

// played is one "playing" line of the log.
type played struct{ at, system, game string }

// summary picks from the log what a viewer wants: the games played (the
// last one is the current game) and the last start, stop or failure.
func summary(log []string) (games []played, event string) {
	for _, l := range log {
		at, msg, ok := strings.Cut(l, " ")
		if !ok || len(at) != 8 || at[2] != ':' {
			continue
		}
		switch {
		case strings.HasPrefix(msg, "playing video "):
			games = append(games, played{at, "Video", strings.TrimPrefix(msg, "playing video ")})
		case strings.HasPrefix(msg, "playing "):
			sys, game, _ := strings.Cut(strings.TrimPrefix(msg, "playing "), ": ")
			games = append(games, played{at, sys, game})
		case strings.HasPrefix(msg, "SAM started"), strings.HasPrefix(msg, "SAM stopped"),
			strings.HasPrefix(msg, "no activity for"), strings.Contains(msg, "taken over"),
			strings.Contains(msg, "did not load"), strings.Contains(msg, "launches failed"):
			event = at + "  " + msg
		}
	}
	return games, event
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
	line := func(s string) {
		if r := []rune(s); len(r) > cols {
			s = string(r[:cols])
		}
		b.WriteString(s + "\r\n")
	}
	switch {
	case !c.debug:
		state := "stopped (attract mode starts when the MiSTer is idle)"
		switch {
		case !c.running:
			state = "samd is not running"
		case c.status.Active && c.status.Paused:
			state = "paused"
		case c.status.Active:
			state = "running"
		}
		line(" Super Attract Mode   " + state)
	case !c.running:
		line(" SAM  samd is not running")
	case c.status.Active && c.status.Paused:
		line(fmt.Sprintf(" SAM  paused   %s  %s    %d s left (space resumes)", strings.ToUpper(c.status.Core), c.status.Game, c.status.Remaining))
	case c.status.Active:
		line(fmt.Sprintf(" SAM  playing  %s  %s    next in %d s", strings.ToUpper(c.status.Core), c.status.Game, c.status.Remaining))
	default:
		line(" SAM  waiting (attract mode starts when the MiSTer is idle)")
	}
	line(strings.Repeat("-", cols))
	used := 2
	if c.searching {
		line(" search: " + c.query + "_")
		used++
		for i, r := range c.results {
			if used >= rows-3 {
				break
			}
			mark := "  "
			if i == c.sel {
				mark = "> "
			}
			line(fmt.Sprintf(" %s%-8s %s", mark, r.Core, r.Name))
			used++
		}
		if c.query != "" && len(c.results) == 0 {
			line("   no game matches")
			used++
		}
	} else if !c.debug {
		games, event := summary(logLines)
		line("")
		used++
		if c.running && c.status.Active && c.status.Game != "" {
			sys := c.status.System
			if sys == "" {
				sys = strings.ToUpper(c.status.Core)
			}
			line("   Now playing   " + c.status.Game)
			line("   System        " + sys)
			if c.status.Paused {
				line("   Paused        " + clock(c.status.Remaining) + " left (space resumes)")
			} else {
				line("   Next game in  " + clock(c.status.Remaining))
			}
			used += 3
			if len(games) > 0 {
				games = games[:len(games)-1] // the current game
			}
		} else if c.running && c.status.Active {
			line("   Starting: picking and loading a game...")
			used++
		}
		if len(games) > 0 {
			line("")
			line("   Earlier")
			used += 2
			room := rows - used - 6
			if room > 3 {
				room = 3 // the last three titles, no more
			}
			for i := len(games) - 1; i >= 0 && room > 0; i, room = i-1, room-1 {
				g := games[i]
				line(fmt.Sprintf("     %s  %-22s %s", g.at, g.system, g.game))
				used++
			}
		}
		if event != "" {
			line("")
			line("   " + event)
			used += 2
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
	for ; used < rows-2; used++ {
		b.WriteString("\r\n")
	}
	line(strings.Repeat("-", cols))
	if c.searching {
		line(" type to search  up/down choose  Enter play now  Esc back")
	} else {
		help := " n next  p play this  space pause  i ignore  / search  x stop  s start  d log  q quit"
		if c.note != "" {
			help += "   [" + c.note + "]"
		}
		b.WriteString(help)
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
	c := &ctrl{call: func(r control.Request) (control.Reply, error) {
		return control.Call(daemon.Socket, r, 2*time.Second)
	}}
	// samdebug=yes in MiSTer_SAM.ini opens the full log; d switches.
	if v, err := ini.Load(iniPath); err == nil && v.Bool("samdebug", false) {
		c.debug = true
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for !c.quit {
		c.refresh()
		rows, cols := termSize()
		c.render(os.Stdout, rows, cols, tailLines(logFile, 400))
		select {
		case k, ok := <-keys:
			if !ok {
				return nil
			}
			c.key(k)
		case <-tick.C:
		}
	}
	return nil
}
