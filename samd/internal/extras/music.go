package extras

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Music is SAM's own background music (music=yes): samd plays the files in
// /media/fat/music itself, one player process at a time (mpg123, ogg123,
// aplay, aplaymidi, vgmplay, as wizzo's bgm.sh does), so there is no
// socket to answer, no second daemon and no settings of anyone else's to
// change. Games are muted per core; videos pause it.
//
// wizzo's bgm.sh, when the user runs it for the menu, is left as it is:
// if it is playing when SAM starts it is told "stop", and "play" when SAM
// ends, both best effort. Nothing else (its ini, its process, its
// playback mode) is ever touched: SAM used to, and broke users' BGM.
type Music struct {
	Dir      string // /media/fat/music
	Playlist string // "": the folder's own files (every subfolder when it has none); "all"; a subfolder; or one file (a .pls station)
	// Loop plays one random track over and over (bgm.sh's playback =
	// loop); otherwise a new random track each time (random).
	Loop    bool
	PidFile string // the player's pid, so a crashed samd's player is stopped (StopLeftover)
	Wizzo   string // wizzo's bgm.sh socket, /tmp/bgm.sock
	Log     func(format string, a ...any)
	// Command, when set, replaces the real players (tests).
	Command func(track string) []string

	mu      sync.Mutex
	cond    *sync.Cond
	running bool
	paused  bool
	cmd     *exec.Cmd
	now     string // the track playing
	title   string // a radio's current title (mpg123's ICY StreamTitle)
	station string // a radio's name (ICY-NAME), until the first title
	recent  []string
	again   int    // plays left of the last track (bgm.sh's X##_ prefix)
	last    string // the last track picked
	done    chan struct{}
	wizzo   chan bool // true once bgm.sh was told to stop
}

func (m *Music) logf(format string, a ...any) {
	if m.Log != nil {
		m.Log(format, a...)
	}
}

// IsTrack reports whether name is a file the players play.
func IsTrack(name string) bool {
	n := strings.ToLower(name)
	for _, ext := range []string{".mp3", ".pls", ".ogg", ".wav", ".mid", ".vgm", ".vgz", ".vgm.gz"} {
		if strings.HasSuffix(n, ext) {
			return true
		}
	}
	return false
}

// Tracks lists what the playlist plays. Names starting with "_" and the
// boot folder are bgm.sh's boot sounds, never part of a playlist.
func (m *Music) Tracks() []string {
	// As bgm.sh: "all" leaves out the .pls radio stations.
	list := func(dir string, deep bool) []string {
		var out []string
		filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if e.IsDir() {
				if p != dir && (!deep || strings.EqualFold(e.Name(), "boot")) {
					return filepath.SkipDir
				}
				return nil
			}
			radio := strings.HasSuffix(strings.ToLower(e.Name()), ".pls")
			if !strings.HasPrefix(e.Name(), "_") && IsTrack(e.Name()) && !(radio && m.Playlist == "all") {
				out = append(out, p)
			}
			return nil
		})
		return out
	}
	if IsTrack(m.Playlist) {
		// One file: a radio station (.pls) or a track, played on its own.
		p := filepath.Join(m.Dir, filepath.Base(m.Playlist))
		if _, err := os.Stat(p); err != nil {
			return nil
		}
		return []string{p}
	}
	switch m.Playlist {
	case "", "none":
		if t := list(m.Dir, false); len(t) > 0 {
			return t
		}
		return list(m.Dir, true)
	case "all":
		return list(m.Dir, true)
	}
	return list(filepath.Join(m.Dir, filepath.Base(m.Playlist)), true)
}

var plsURL = regexp.MustCompile(`https?://\S+`)

// command is the player for a track, as bgm.sh runs them.
func command(track string) []string {
	n := strings.ToLower(track)
	switch {
	case strings.HasSuffix(n, ".pls"):
		b, _ := os.ReadFile(track)
		urls := plsURL.FindAllString(string(b), -1)
		if len(urls) == 0 {
			return nil
		}
		// --timeout: a station that is gone or never answers ends the
		// player (a hung connect kept it waiting with no music, no log).
		// Every File in the .pls, in order: mpg123 moves to the next
		// station when one fails to answer or drops (a backup station).
		argv := []string{"mpg123", "--no-control", "--timeout", "10"}
		seen := map[string]bool{}
		for _, u := range urls {
			if !seen[u] {
				seen[u] = true
				argv = append(argv, u)
			}
		}
		return argv
	case strings.HasSuffix(n, ".mp3"):
		return []string{"mpg123", "--no-control", track}
	case strings.HasSuffix(n, ".ogg"):
		return []string{"ogg123", track}
	case strings.HasSuffix(n, ".wav"):
		return []string{"aplay", track}
	case strings.HasSuffix(n, ".mid"):
		return []string{"aplaymidi", "--port=128:0", track}
	}
	return []string{"vgmplay", track}
}

// Start plays at random until Stop. It returns an error only when there
// is nothing to play.
func (m *Music) Start() error {
	if len(m.Tracks()) == 0 {
		return fmt.Errorf("no music in %s (mp3, ogg, wav, mid, vgm or a .pls radio station)", m.Dir)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cond == nil {
		m.cond = sync.NewCond(&m.mu)
	}
	if m.running {
		return nil
	}
	m.running, m.paused = true, false
	m.last, m.again = "", 0
	m.done = make(chan struct{})
	m.wizzo = make(chan bool, 1)
	go func(ch chan bool) { ch <- m.quietWizzo() }(m.wizzo)
	go m.loop(m.done)
	return nil
}

// Pause stops the track for a video, which has its own sound.
func (m *Music) Pause() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running {
		m.paused = true
		m.killLocked()
	}
}

// Resume plays again after a video, with a new track.
func (m *Music) Resume() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running && m.paused {
		m.paused = false
		m.cond.Broadcast()
	}
}

// Stop ends the music and gives the menu back to bgm.sh, if SAM quieted it.
func (m *Music) Stop() {
	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		return
	}
	m.running = false
	m.killLocked()
	m.cond.Broadcast()
	done, wizzo := m.done, m.wizzo
	m.mu.Unlock()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		m.logf("music: the player did not stop")
	}
	select {
	case quieted := <-wizzo:
		if quieted {
			m.wizzoSend("play")
		}
	case <-time.After(3 * time.Second):
	}
}

// Playing is what plays, for the controller: a radio's song title (its
// stream metadata), else the station's name, else the track's name; "" between tracks, paused or stopped.
func (m *Music) Playing() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.title != "" {
		return m.title
	}
	if m.station != "" {
		return m.station
	}
	if m.now == "" {
		return ""
	}
	base := filepath.Base(m.now)
	for _, ext := range []string{".gz", filepath.Ext(strings.TrimSuffix(base, ".gz"))} {
		base = strings.TrimSuffix(base, ext)
	}
	return base
}

func (m *Music) killLocked() {
	if m.cmd != nil && m.cmd.Process != nil {
		syscall.Kill(-m.cmd.Process.Pid, syscall.SIGKILL)
	}
}

var loopPrefix = regexp.MustCompile(`^X(\d\d)_`)

// repeats is how many times a track plays in a row: bgm.sh's X##_ name
// prefix, else once.
func repeats(track string) int {
	if m := loopPrefix.FindStringSubmatch(filepath.Base(track)); m != nil {
		if n, _ := strconv.Atoi(m[1]); n > 0 {
			return n
		}
	}
	return 1
}

// pick is a random track not among the last fifth played (bgm.sh's
// HISTORY_SIZE).
func (m *Music) pick(tracks []string) string {
	if len(tracks) == 0 {
		return ""
	}
	keep := len(tracks) / 5
	if len(m.recent) > keep {
		m.recent = m.recent[len(m.recent)-keep:]
	}
	recent := map[string]bool{}
	for _, r := range m.recent {
		recent[r] = true
	}
	var fresh []string
	for _, t := range tracks {
		if !recent[t] {
			fresh = append(fresh, t)
		}
	}
	if len(fresh) == 0 {
		fresh = tracks
	}
	t := fresh[rand.IntN(len(fresh))]
	m.recent = append(m.recent, t)
	return t
}

// A title may hold an apostrophe ("Guns N' Roses"): it ends at the "';"
// before the next field, or at the line's end.
var (
	icyTitle = regexp.MustCompile(`StreamTitle='(.*?)';(?:Stream|\s*$)`)
	icyName  = regexp.MustCompile(`^ICY-NAME:\s*(.+)$`)
)

func (m *Music) loop(done chan struct{}) {
	defer close(done)
	fails := 0
	for {
		m.mu.Lock()
		for m.running && m.paused {
			m.cond.Wait()
		}
		if !m.running {
			m.mu.Unlock()
			return
		}
		var track string
		if m.again > 0 || m.Loop && m.last != "" {
			// An X##_ track plays ## times, as bgm.sh does; loop
			// playback keeps the one track.
			track = m.last
			if m.again > 0 {
				m.again--
			}
		} else {
			track = m.pick(m.Tracks())
			m.last, m.again = track, repeats(track)-1
		}
		argv := m.argv(track)
		if track == "" || argv == nil {
			m.mu.Unlock()
			if track == "" {
				m.logf("music: no music left in %s", m.Dir)
				return
			}
			m.logf("music: %s: no stream address in it", filepath.Base(track))
			if fails++; fails >= 5 {
				return
			}
			continue
		}
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		out, _ := cmd.StdoutPipe()
		cmd.Stderr = cmd.Stdout
		began := time.Now()
		if err := cmd.Start(); err != nil {
			m.mu.Unlock()
			m.logf("music: %s: %v", argv[0], err)
			if fails++; fails >= 5 {
				m.logf("music: no track would play; music off for this session")
				return
			}
			continue
		}
		m.cmd, m.now, m.title, m.station = cmd, track, "", ""
		m.logf("music: %s", filepath.Base(track))
		if m.PidFile != "" {
			os.WriteFile(m.PidFile, []byte(strconv.Itoa(cmd.Process.Pid)), 0o644)
		}
		m.mu.Unlock()

		last, finished := m.watch(cmd, out)
		err := cmd.Wait()

		m.mu.Lock()
		m.cmd, m.now, m.title, m.station = nil, "", "", ""
		if m.PidFile != "" {
			os.Remove(m.PidFile)
		}
		stopped := !m.running || m.paused
		m.mu.Unlock()
		if stopped {
			continue
		}
		if !finished && killedBySignal(err) {
			// Someone else stopped the player: MiSTer's uartmode runs
			// "killall mpg123" when a core with a serial or MIDI mode
			// (MidiLink) loads. Play the same track again (a station
			// reconnects), not a new one, and never count it as broken
			// unless it keeps happening at once.
			m.mu.Lock()
			m.again++
			m.mu.Unlock()
			if time.Since(began) < 2*time.Second {
				if fails++; fails >= 5 {
					m.logf("music: the player keeps being stopped (%v); music off for this session", err)
					return
				}
				time.Sleep(200 * time.Millisecond)
			} else {
				fails = 0
			}
			m.logf("music: %s was stopped from outside (%v); playing it again", filepath.Base(track), err)
			continue
		}
		// A track that ends at once failed (a missing player, an offline
		// station): try others, but never spin.
		if time.Since(began) < 2*time.Second {
			m.logf("music: %s ended at once (%v): %s", filepath.Base(track), err, last)
			if fails++; fails >= 5 {
				m.logf("music: no track would play; music off for this session")
				return
			}
			time.Sleep(200 * time.Millisecond)
			continue
		}
		fails = 0
	}
}

func (m *Music) argv(track string) []string {
	if track == "" {
		return nil
	}
	if m.Command != nil {
		return m.Command(track)
	}
	return command(track)
}

// watch reads the player's output: a radio's title, and mpg123's
// "finished." (some mp3s leave MiSTer's mpg123 hanging at the end, so
// bgm.sh kills it there; so does SAM).
func (m *Music) watch(cmd *exec.Cmd, out io.Reader) (last string, finished bool) {
	if out == nil {
		return "", false
	}
	sc := bufio.NewScanner(out)
	sc.Split(scanLines)
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) != "" {
			last = strings.TrimSpace(line) // the player's last word, for the log
		}
		if t := icyTitle.FindStringSubmatch(line); t != nil {
			m.mu.Lock()
			m.title = strings.TrimSpace(t[1])
			m.mu.Unlock()
		} else if t := icyName.FindStringSubmatch(strings.TrimSpace(line)); t != nil {
			m.mu.Lock()
			m.station = strings.TrimSpace(t[1])
			m.mu.Unlock()
		}
		if strings.Contains(line, "finished.") {
			finished = true
			syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	}
	return last, finished
}

// killedBySignal: the player died of a signal (killall's TERM, or KILL),
// not of its own error.
func killedBySignal(err error) bool {
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		return false
	}
	ws, ok := ee.Sys().(syscall.WaitStatus)
	return ok && ws.Signaled()
}

// scanLines splits on \n and \r: mpg123 redraws its progress with \r.
func scanLines(data []byte, atEOF bool) (int, []byte, error) {
	for i, b := range data {
		if b == '\n' || b == '\r' {
			return i + 1, data[:i], nil
		}
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	if len(data) > 64*1024 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// StopLeftover stops the player a killed samd left running.
func StopLeftover(pidFile string) {
	b, err := os.ReadFile(pidFile)
	if err != nil {
		return
	}
	os.Remove(pidFile)
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 1 {
		return
	}
	cmdline, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	name := filepath.Base(string(strings.SplitN(string(cmdline), "\x00", 2)[0]))
	switch name {
	case "mpg123", "ogg123", "aplay", "aplaymidi", "vgmplay":
		syscall.Kill(-pid, syscall.SIGKILL)
	}
}

// quietWizzo stops bgm.sh's music if it is playing, and says so.
func (m *Music) quietWizzo() bool {
	if m.Wizzo == "" {
		return false
	}
	reply, err := m.wizzoQuery("status")
	if err != nil || !strings.HasPrefix(reply, "yes") {
		return false
	}
	return m.wizzoSend("stop") == nil
}

func (m *Music) wizzoSend(cmd string) error {
	_, err := m.wizzoQuery(cmd)
	return err
}

// wizzoQuery is one command to bgm.sh, one connection, short timeouts:
// a player that does not answer is left alone.
func (m *Music) wizzoQuery(cmd string) (string, error) {
	if _, err := os.Stat(m.Wizzo); err != nil {
		return "", err
	}
	c, err := net.DialTimeout("unix", m.Wizzo, time.Second)
	if err != nil {
		return "", err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err = c.Write([]byte(cmd)); err != nil {
		return "", err
	}
	// Read until bgm.sh closes: closing first would make its reply fail
	// and stop its listener thread.
	if uc, ok := c.(*net.UnixConn); ok {
		uc.CloseWrite()
	}
	reply, err := io.ReadAll(io.LimitReader(c, 4096))
	if err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
		return string(reply), err
	}
	return string(reply), nil
}
