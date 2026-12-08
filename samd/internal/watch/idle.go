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
	CoreName     string    // contents of /tmp/CORENAME
	CoreChanged  time.Time // its modification time
	LastActivity time.Time
}

// IdleRules are the ini settings that decide when SAM starts.
type IdleRules struct {
	Timeout  time.Duration // samtimeout
	MenuOnly bool          // menuonly
}

// coreSettle is how long a core must have been loaded before idle counts,
// main's "find /tmp/CORENAME -mmin +1".
const coreSettle = time.Minute

// ShouldStart is main's MCP rule: with menuonly, only from the Menu core;
// in either case the core must have been loaded for a minute, and there must
// have been no input for samtimeout.
func ShouldStart(s IdleState, r IdleRules) bool {
	if r.MenuOnly && strings.TrimSpace(s.CoreName) != "MENU" {
		return false
	}
	if s.CoreChanged.IsZero() || s.Now.Sub(s.CoreChanged) <= coreSettle {
		return false
	}
	return s.Now.Sub(s.LastActivity) > r.Timeout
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
