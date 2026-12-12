package watch

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// IdleState is what the idle check looks at once a second.
type IdleState struct {
	Now          time.Time
	Main         bool      // MiSTer Main was found
	Menu         bool      // Main runs the menu core
	CoreSince    time.Time // when Main started on its core; zero if unknown
	LastActivity time.Time
}

// IdleRules are the ini settings that decide when SAM starts.
type IdleRules struct {
	Timeout  time.Duration // samtimeout
	MenuOnly bool          // menuonly
}

// coreSettle is how long a core must have been loaded before idle counts,
// main's "find /tmp/CORENAME -mmin +1", from Main's start time instead.
const coreSettle = time.Minute

// ShouldStart is main's MCP rule: with menuonly, only from the Menu core;
// in either case the core must have been loaded for a minute, and there must
// have been no input for samtimeout.
func ShouldStart(s IdleState, r IdleRules) bool {
	if !s.Main || r.MenuOnly && !s.Menu {
		return false
	}
	if !s.CoreSince.IsZero() && s.Now.Sub(s.CoreSince) <= coreSettle {
		return false
	}
	return s.Now.Sub(s.LastActivity) > r.Timeout
}

// IdleLeft is how long until ShouldStart turns true with no more input,
// or why it never will as things stand: "waiting for the menu" (menu
// only, a core is loaded), "MiSTer Main not found". The core settling time
// counts toward it.
func IdleLeft(s IdleState, r IdleRules) (time.Duration, string) {
	if !s.Main {
		return 0, "MiSTer Main not found"
	}
	if r.MenuOnly && !s.Menu {
		return 0, "waiting for the menu (menu only)"
	}
	left := r.Timeout - s.Now.Sub(s.LastActivity)
	if !s.CoreSince.IsZero() {
		if settle := coreSettle - s.Now.Sub(s.CoreSince); settle > left {
			left = settle
		}
	}
	if left < 0 {
		left = 0
	}
	return left, ""
}

// blockingProcess reports whether an updater, or SAM's script in a place
// where a starting game would get in the way, is running; main's MCP did
// not start SAM then. Main grepped ps for "mister_sam_on" or "update"
// anywhere, which also caught a cp or an editor on a file named like that;
// only the program itself is looked at here: the command, or the script an
// interpreter runs. It returns the command line and its pid.
//
// MiSTer_SAM_on.sh blocks only while it updates (an update argument) or
// while it shows on the MiSTer's own screen (its input a console, not an
// SSH pseudo-terminal: the SAM menu from Scripts, which a starting core
// would close). A SAM menu open over SSH does not block (SAM plays on while
// it is open anyway, and one left behind by a dropped connection held SAM
// off for good, 2026-12-12), nor does the script's background work (list
// checks, the video player's download), whose input is /dev/null. A script
// on the console that started before covered (the last time a SAM session
// ran) does not block either: a game has been on the screen since, so it
// waits unseen behind it (a menu from Scripts while SAM was started from
// it or over SSH, 2026-12-12). A zero covered means none ran.
func blockingProcess(procDir string, self int, covered time.Time) (string, int) {
	entries, err := os.ReadDir(procDir)
	if err != nil {
		return "", 0
	}
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == self {
			continue
		}
		b, err := os.ReadFile(procDir + "/" + e.Name() + "/cmdline")
		if err != nil || len(b) == 0 {
			continue
		}
		args := strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")
		prog := program(args)
		if !blocks(prog) {
			continue
		}
		if strings.Contains(prog, "mister_sam_on") && !samScriptBlocks(args, procDir+"/"+e.Name(), procDir, covered) {
			continue
		}
		return strings.ToLower(strings.Join(args, " ")), pid
	}
	return "", 0
}

// samScriptBlocks says whether a MiSTer_SAM_on.sh process holds the idle
// start: an update, or the script showing on the MiSTer's own console.
func samScriptBlocks(args []string, dir, procDir string, covered time.Time) bool {
	for _, a := range args {
		switch strings.ToLower(a) {
		case "update", "autoconfig", "defaultb", "default":
			return true
		}
	}
	in, err := os.Readlink(dir + "/fd/0")
	if err != nil {
		return false // gone, or not ours to read: nothing to wait for
	}
	if !strings.HasPrefix(in, "/dev/tty") && !strings.HasPrefix(in, "/dev/console") {
		return false
	}
	if covered.IsZero() {
		return true
	}
	started, ok := procStart(procDir, dir)
	return !ok || started.After(covered)
}

// clockTicks is USER_HZ, 100 on the MiSTer's kernel (and on every Linux
// for /proc's purposes).
const clockTicks = 100

// procStart is when the process in dir started: its stat's starttime (in
// clock ticks after boot) on top of /proc/stat's btime.
func procStart(procDir, dir string) (time.Time, bool) {
	b, err := os.ReadFile(dir + "/stat")
	if err != nil {
		return time.Time{}, false
	}
	// The command in parentheses may hold spaces: count from after it.
	i := strings.LastIndexByte(string(b), ')')
	if i < 0 {
		return time.Time{}, false
	}
	f := strings.Fields(string(b)[i+1:])
	if len(f) < 20 {
		return time.Time{}, false
	}
	ticks, err := strconv.ParseInt(f[19], 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	st, err := os.ReadFile(procDir + "/stat")
	if err != nil {
		return time.Time{}, false
	}
	for _, l := range strings.Split(string(st), "\n") {
		if v, ok := strings.CutPrefix(l, "btime "); ok {
			bt, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			if err != nil {
				return time.Time{}, false
			}
			return time.Unix(bt, 0).Add(time.Duration(ticks) * time.Second / clockTicks), true
		}
	}
	return time.Time{}, false
}

// program is the base name, lower case, of what a command line runs: the
// script for an interpreter ("bash -e x.sh" is x.sh), else the command.
func program(args []string) string {
	base := func(s string) string { return strings.ToLower(s[strings.LastIndexByte(s, '/')+1:]) }
	if len(args) == 0 {
		return ""
	}
	switch p := base(args[0]); p {
	case "bash", "sh", "ash", "dash", "busybox", "python", "python3", "perl":
		for _, a := range args[1:] {
			if a == "-c" {
				return p // an inline command: not a script file
			}
			if !strings.HasPrefix(a, "-") {
				return base(a)
			}
		}
		return p
	default:
		return p
	}
}

func blocks(prog string) bool {
	return strings.Contains(prog, "mister_sam_on") || strings.Contains(prog, "update")
}

// blockingName is the program of a blocking command line, for the status.
func blockingName(cmd string) string {
	return program(strings.Fields(cmd))
}

// blockingWhy is the controller's "SAM starts" line for a blocking process:
// its program and pid, so a stray one can be found and ended.
func blockingWhy(cmd string, pid int) string {
	return fmt.Sprintf("when %s ends (pid %d)", blockingName(cmd), pid)
}
