package daemon

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/launch"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/session"
)

// StateFile writes /tmp/SAM_state in the format the test branch's control
// tools read: key=value lines, replaced atomically. owner_pid and
// owner_start let a reader tell a live samd from a stale file.
type StateFile struct {
	Path string // default /tmp/SAM_state
}

func (s StateFile) path() string {
	if s.Path == "" {
		return "/tmp/SAM_state"
	}
	return s.Path
}

// clean keeps a value on one line.
func clean(v string) string { return strings.NewReplacer("\n", " ", "\r", " ").Replace(v) }

// Playing records the game now shown.
func (s StateFile) Playing(mode string, timer time.Duration, started time.Time, g launch.Game, setname string) error {
	lines := []string{
		"active=yes",
		"mode=" + mode,
		fmt.Sprintf("timer=%d", int(timer.Seconds())),
		fmt.Sprintf("start_time=%d", started.Unix()),
		fmt.Sprintf("owner_pid=%d", os.Getpid()),
		fmt.Sprintf("owner_start=%d", procStart()),
		"game=" + clean(g.Name),
		"rom_path=" + clean(g.Path),
		"core=" + clean(g.Core),
		"setname=" + clean(setname),
		"game_kept=no",
		"playing=game",
		"system=" + clean(g.Pretty),
	}
	return s.write(lines)
}

// Video records a video (a TV commercial or another video) now shown.
// timer and length are its length in seconds, 0 when unknown (then no
// end_time); game is its title, rom_path the file, core / system what it
// advertises (empty when unknown), ad_game the game it is for.
func (s StateFile) Video(mode string, st session.Status) error {
	secs := int((st.Timer + time.Second/2) / time.Second)
	lines := []string{
		"active=yes",
		"mode=" + mode,
		fmt.Sprintf("timer=%d", secs),
		fmt.Sprintf("start_time=%d", st.StartedAt.Unix()),
		fmt.Sprintf("owner_pid=%d", os.Getpid()),
		fmt.Sprintf("owner_start=%d", procStart()),
		"game=" + clean(st.Game.Name),
		"rom_path=" + clean(st.Game.Path),
		"core=" + clean(st.Game.Core),
		"setname=",
		"game_kept=no",
		"playing=" + st.Playing,
		"system=" + clean(st.Game.Pretty),
		fmt.Sprintf("length=%d", secs),
		"ad_game=" + clean(st.AdGame),
	}
	if st.Timer > 0 {
		lines = append(lines, fmt.Sprintf("end_time=%d", st.StartedAt.Add(st.Timer).Unix()))
	}
	return s.write(lines)
}

// Ended records that no session runs; kept says the last game stayed on.
func (s StateFile) Ended(g launch.Game, kept bool) error {
	k := "no"
	if kept {
		k = "yes"
	}
	return s.write([]string{"active=no", "mode=normal", "game=" + clean(g.Name), "rom_path=" + clean(g.Path),
		"core=" + clean(g.Core), "game_kept=" + k})
}

func (s StateFile) write(lines []string) error {
	tmp := s.path() + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path())
}

// procStart is field 22 of /proc/self/stat: when this process started, in
// clock ticks since boot.
func procStart() uint64 {
	b, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return 0
	}
	s := string(b)
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return 0
	}
	f := strings.Fields(s[i+1:])
	if len(f) < 20 {
		return 0
	}
	var v uint64
	fmt.Sscan(f[19], &v)
	return v
}
