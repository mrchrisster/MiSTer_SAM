package watch

import (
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

// blockingProcess reports whether SAM itself or an updater is running, in
// which case main's MCP does not start SAM. It looks for "mister_sam_on" or
// "update" in any command line, as main's ps | grep did.
func blockingProcess(procDir string, self int) string {
	entries, err := os.ReadDir(procDir)
	if err != nil {
		return ""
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
		cmd := strings.ToLower(strings.ReplaceAll(strings.TrimRight(string(b), "\x00"), "\x00", " "))
		if strings.Contains(cmd, "mister_sam_on") || strings.Contains(cmd, "update") {
			return cmd
		}
	}
	return ""
}

// blockingName is the word of a blocking command line that matched: the
// script's file name, not its whole path and arguments.
func blockingName(cmd string) string {
	for _, f := range strings.Fields(cmd) {
		if strings.Contains(f, "mister_sam_on") || strings.Contains(f, "update") {
			return f[strings.LastIndexByte(f, '/')+1:]
		}
	}
	return cmd
}
