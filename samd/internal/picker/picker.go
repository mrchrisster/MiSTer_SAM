// Package picker chooses the next core and game, as main's loop does
// through corelist_update, pick_core, check_list, pick_rom and check_rom.
package picker

import (
	"errors"
	"fmt"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/neogeo"
	"math/rand/v2"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/cores"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/index"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/lists"
)

// Store keeps the full game lists. On a MiSTer it reads and writes
// SAM_Gamelists/<core>_gamelist.txt; tests use memory.
type Store interface {
	Load(core string) ([]string, bool)
	Save(core string, games []string) error
}

// Config is what a session's picker needs.
type Config struct {
	Corelist   []string
	Norepeat   bool
	CoreWeight bool
	// WeightNoRepeat keeps CoreWeight from picking the core that just
	// played (best-of mode); main's coreweight could repeat it.
	WeightNoRepeat bool
	DisableCoreDel bool // keep repeating cores instead of rotating through all
	Retries        int  // games tried per core before it is dropped; main: 3
	// Sources are session lists set up before start, such as a category
	// include from the menu or GOAT mode. They replace the full list.
	Sources map[string][]string
	// Custom marks the cores whose source is the user's own list
	// (CustomSources): a missing game there is skipped, never a reason to
	// rebuild the full list.
	Custom map[string]bool
	// Transform, when set, narrows a core's full list before the filters
	// (best-of mode: the games on the core's best-of list). Unlike
	// Sources it runs when the list is first needed, so the scans stay in
	// the background.
	Transform func(core string, games []string) []string
	// Weight, when set, is a core's odds for CoreWeight instead of the
	// size of its shuffle list, so picking needs no list that isn't built.
	Weight  func(core string) int
	Filters func(core string) lists.Filters
	Build   func(core string) ([]string, error)
	// Quick, when set, lists a few of a core's games without a full scan
	// (arcade: the MRAs at the top of _Arcade, about a second; the full
	// walk takes over a minute). The session's first game uses it when no
	// core has a list yet, so a first launch plays right away.
	Quick func(core string) []string
	// Background builds the lists still missing after the first game, so
	// later picks and later starts never wait for a scan. They start
	// BackgroundDelay after the first pick, so the scans don't slow the
	// first game's load from the same card (an arcade load took 8-15 s
	// beside them, about 5 s alone).
	Background      bool
	BackgroundDelay time.Duration
	Store           Store
	// Fallback is the corelist to go on with when every core of Corelist
	// has dropped out, said once in the log with FallbackWhy. The daemon
	// sets the ini's corelist when the session's came from a one-off list
	// the menu left in /tmp (one core, a category): such a list naming a
	// core that can't play here stopped SAM for good, restarting into the
	// same core a minute later (Christoph's CD32, 2026-12-11).
	Fallback    []string
	FallbackWhy string
	Exists      func(path string) bool
	// Played is what played lately, over this session and the ones
	// before: with Norepeat, a new session's shuffle lists leave those
	// games for later and its first cores are ones not on lately.
	Played *Played
	Rand   *rand.Rand
	Log    func(format string, args ...any)
}

// Pick is one game to launch.
type Pick struct {
	Core  string
	Path  string // ROM, MRA or MGL path; for amiga, the MegaAGS title
	Video string // SAM video: a video to play first; with no Core, the video alone
	// With Video: the core and game title a commercial advertises, from
	// the commercial lists, when it is one (also for a commercial whose
	// game is not played after it). For the state file and `status`.
	VideoCore, VideoGame string
}

// Picker holds one session's state.
type Picker struct {
	cfg      Config
	active   []string            // cores still playable this session
	rotation []string            // cores not yet played this round
	session  map[string][]string // filtered shuffle lists
	lastGame map[string]string   // each core's last game: a refilled list doesn't start with it
	last     string
	started  bool
	why      map[string]string // why each dropped core dropped out
	missing  map[string]error  // ErrNotInstalled from a core's build
	gone     map[string]bool   // cores dropped this session
	fellBack bool              // Fallback taken
	rounds   bool              // a rotation was filled this session

	building atomic.Bool // the background builds have not finished
	loaded   sync.Map    // core -> true: master returned its games this session

	playMu   sync.Mutex
	playable map[string][]string // Playable's lists, built once a session

	shown atomic.Pointer[[]string] // active, for readers on other goroutines

	poolMu sync.Mutex
	pools  map[string][2]int // core -> {in play, on the list}, for Pool
}

// ErrNoGames means no core in the corelist has a playable game.
var ErrNoGames = errors.New("no core has a playable game")

func New(cfg Config) *Picker {
	if cfg.Retries == 0 {
		cfg.Retries = 3
	}
	if cfg.Rand == nil {
		cfg.Rand = rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
	}
	if cfg.Log == nil {
		cfg.Log = func(string, ...any) {}
	}
	if cfg.Exists == nil {
		cfg.Exists = func(p string) bool { _, err := os.Stat(p); return err == nil }
	}
	if cfg.Filters == nil {
		cfg.Filters = func(string) lists.Filters { return lists.Filters{} }
	}
	p := &Picker{cfg: cfg, session: map[string][]string{}}
	for _, c := range cfg.Corelist {
		if _, ok := cores.Get(c); ok && !contains(p.active, c) {
			p.active = append(p.active, c)
		} else if !ok {
			cfg.Log("unknown core %q in corelist, skipped", c)
		}
	}
	p.show()
	return p
}

// Active is the cores still in play. Safe to call while the session picks.
func (p *Picker) Active() []string {
	if a := p.shown.Load(); a != nil {
		return append([]string(nil), (*a)...)
	}
	return nil
}

func (p *Picker) show() {
	a := append([]string(nil), p.active...)
	p.shown.Store(&a)
}

// Next picks the next game. Cores whose games can't be found or all fail
// their checks are dropped for the session, as main does.
func (p *Picker) Next() (Pick, error) {
	return p.next("")
}

// NextOn picks a game on one core (a "next on snes" request).
func (p *Picker) NextOn(core string) (Pick, error) {
	return p.next(core)
}

// Warm starts the background builds without picking a game, for a mode
// that picks its own games from Playable (Time Machine, Same Game): its
// first pick takes a core that is Ready, and the rest build behind it.
func (p *Picker) Warm() {
	if p.started {
		return
	}
	p.started = true
	p.background()
}

func (p *Picker) background() {
	if p.cfg.Background {
		p.building.Store(true)
		go func() {
			defer p.building.Store(false)
			time.Sleep(p.cfg.BackgroundDelay)
			p.buildMissing()
		}()
	}
}

// Ready reports a core whose games are at hand without a scan: a session
// source, or a list loaded this session or stored on the card.
func (p *Picker) Ready(core string) bool {
	return p.loadedCore(core) || p.ready(core)
}

func (p *Picker) next(want string) (Pick, error) {
	if want == "" && !p.started {
		p.started = true
		pick, ok := p.first()
		p.background()
		if ok {
			p.last = pick.Core
			return pick, nil
		}
	}
	for attempts := 0; attempts < 1000; attempts++ {
		core := want
		if core == "" {
			if len(p.active) == 0 {
				if p.fallBack() {
					continue
				}
				return Pick{}, p.noGames()
			}
			core = p.pickCore()
			if p.onlyRecentTitles(core) {
				// Every game this system has left was just on from another
				// system (Home Alone, on seven Christmas lists): another
				// system first, if one has something else; this one keeps
				// its turn.
				var other []string
				for _, from := range [][]string{p.rotation, p.active} {
					for _, c := range from {
						if c != core && c != p.last && !p.onlyRecentTitles(c) {
							other = append(other, c)
						}
					}
					if len(other) > 0 {
						break
					}
				}
				if len(other) > 0 {
					core = other[p.cfg.Rand.IntN(len(other))]
				}
			}
			if p.building.Load() && !p.loadedCore(core) {
				// While the background builds run, a core whose list
				// isn't built yet would wait for its scan (on the office
				// MiSTer a pick came 32 s late): play a core that is
				// ready instead, if there is one.
				if alt := p.readyCore(); alt != "" {
					core = alt
				}
			}
		}
		pick, err := p.pickGame(core)
		if err == nil {
			p.last = core
			return pick, nil
		}
		p.cfg.Log("%s: %v; dropping it for this session", core, err)
		p.drop(core)
		p.noteWhy(core, err.Error())
		if want != "" {
			return Pick{}, err
		}
	}
	return Pick{}, p.noGames()
}

// onlyRecentTitles reports a core whose shuffle list, already filled, holds
// only titles played lately on any system.
func (p *Picker) onlyRecentTitles(core string) bool {
	if !p.cfg.Norepeat || p.cfg.Played == nil {
		return false
	}
	l := p.session[core]
	if len(l) == 0 {
		return false
	}
	recent := p.cfg.Played.recentTitles(TitleGap, core)
	for _, g := range l {
		if !recent[Title(g)] {
			return false
		}
	}
	return true
}

// noGames is ErrNoGames with why each core dropped out, in corelist
// order: "no core has a playable game (amigacd32: no games found)".
func (p *Picker) noGames() error {
	if why := p.whyText(); why != "" {
		return fmt.Errorf("%w (%s)", ErrNoGames, why)
	}
	return ErrNoGames
}

// whyText names why each core dropped out, in corelist order.
func (p *Picker) whyText() string {
	var why []string
	seen := map[string]bool{}
	for _, c := range append(append([]string(nil), p.cfg.Corelist...), p.cfg.Fallback...) {
		if w, ok := p.why[c]; ok && !seen[c] {
			seen[c] = true
			why = append(why, c+": "+w)
		}
	}
	return strings.Join(why, "; ")
}

// pickCore follows corelist_update and pick_core: the last core leaves
// this round's rotation so every core plays before one repeats.
func (p *Picker) pickCore() string {
	p.rotation = intersect(p.rotation, p.active)
	if !p.cfg.DisableCoreDel && p.last != "" {
		p.rotation = remove(p.rotation, p.last)
	}
	if len(p.rotation) == 0 {
		p.rotation = append([]string(nil), p.active...)
		if !p.rounds && p.cfg.Norepeat {
			// The session's first round: the cores played lately, in
			// the sessions before, wait for the next.
			p.rotation = p.cfg.Played.freshCores(p.rotation)
		}
		p.rounds = true
		// Unlike main, a new round never opens with the core that just
		// played, so a core never shows twice in a row.
		if len(p.rotation) > 1 && !p.cfg.DisableCoreDel {
			p.rotation = remove(p.rotation, p.last)
		}
	}
	if p.cfg.CoreWeight {
		from := p.active
		if p.cfg.WeightNoRepeat && len(from) > 1 {
			from = remove(from, p.last)
		}
		return p.weighted(from)
	}
	return p.rotation[p.cfg.Rand.IntN(len(p.rotation))]
}

// weighted picks a core with odds by its number of games.
func (p *Picker) weighted(from []string) string {
	total := 0
	weights := make([]int, len(from))
	for i, c := range from {
		var n int
		if p.cfg.Weight != nil {
			n = p.cfg.Weight(c)
		} else {
			n = len(p.sessionList(c))
		}
		if n == 0 {
			n = 1
		}
		weights[i] = n
		total += n
	}
	x := p.cfg.Rand.IntN(total)
	for i, w := range weights {
		if x < w {
			return from[i]
		}
		x -= w
	}
	return from[len(from)-1]
}

// source is the list a core's shuffle list is filtered from: its session
// source, or its full list through Transform.
func (p *Picker) source(core string) []string {
	if src, ok := p.cfg.Sources[core]; ok {
		return src
	}
	games := p.master(core)
	if p.cfg.Transform != nil && len(games) > 0 {
		games = p.cfg.Transform(core, games)
	}
	return games
}

func (p *Picker) master(core string) []string {
	games := p.loadOrBuild(core)
	if len(games) > 0 {
		p.loaded.Store(core, true)
	}
	return games
}

func (p *Picker) loadOrBuild(core string) []string {
	if games, ok := p.cfg.Store.Load(core); ok && len(games) > 0 {
		return games
	}
	m := p.coreLock(core)
	m.Lock()
	defer m.Unlock()
	// The background build may have stored it while this waited.
	if games, ok := p.cfg.Store.Load(core); ok && len(games) > 0 {
		return games
	}
	return p.rebuild(core)
}

// loadedCore reports a core whose games are at hand without a scan: a
// session source, or a list master returned this session.
func (p *Picker) loadedCore(core string) bool {
	if _, ok := p.cfg.Sources[core]; ok {
		return true
	}
	_, ok := p.loaded.Load(core)
	return ok
}

// readyCore is a random loaded core, from this round's rotation if one
// is there, else from the active cores; "" when none is loaded.
func (p *Picker) readyCore() string {
	for _, from := range [][]string{p.rotation, p.active} {
		var ready []string
		for _, c := range from {
			if c != p.last && p.loadedCore(c) {
				ready = append(ready, c)
			}
		}
		if len(ready) > 0 {
			return ready[p.cfg.Rand.IntN(len(ready))]
		}
	}
	return ""
}

// building holds one lock per core, shared by every session's picker, so
// a core is scanned once at a time: a reload's new session waits for the
// background scan the last one started instead of running a second.
var building sync.Map // core -> *sync.Mutex

func (p *Picker) coreLock(core string) *sync.Mutex { return ScanLock(core) }

// ScanLock is a core's scan lock, for scans outside a picker (the daemon's
// custom lists, GOAT and M82 read a full list too): whoever holds it scans,
// the others wait and load the list it stored.
func ScanLock(core string) *sync.Mutex {
	m, _ := building.LoadOrStore(core, &sync.Mutex{})
	return m.(*sync.Mutex)
}

// ready reports a core whose games need no scan: a session source or a
// stored list.
func (p *Picker) ready(core string) bool {
	if _, ok := p.cfg.Sources[core]; ok {
		return true
	}
	games, ok := p.cfg.Store.Load(core)
	if ok && len(games) > 0 {
		p.loaded.Store(core, true)
		return true
	}
	return false
}

// first is the session's first game, picked so the start does not wait
// for a scan (Christoph, 2026-12-11: "we really want it to start right
// away"; a first launch picking arcade waited 75 s for its 22,670 MRAs).
// A core with its list ready plays first; with none ready (a first
// launch), an arcade game from the top of _Arcade; failing that, the
// usual pick, which scans, drops cores with no games, and ends in
// ErrNoGames when no core has any.
func (p *Picker) first() (Pick, bool) {
	var ready []string
	for _, c := range p.active {
		if p.ready(c) {
			ready = append(ready, c)
		}
	}
	if p.cfg.Norepeat {
		// A core that wasn't on lately first: every start is a new
		// session, so without this the first game of each came from any
		// core, the one that just played too.
		fresh := p.cfg.Played.freshCores(ready)
		for len(fresh) > 0 && len(fresh) < len(ready) {
			c := fresh[p.cfg.Rand.IntN(len(fresh))]
			if pick, err := p.pickGame(c); err == nil {
				return pick, true
			}
			ready, fresh = remove(ready, c), remove(fresh, c)
		}
	}
	for len(ready) > 0 {
		i := p.cfg.Rand.IntN(len(ready))
		if pick, err := p.pickGame(ready[i]); err == nil {
			return pick, true
		}
		ready = append(ready[:i:i], ready[i+1:]...)
	}
	if p.cfg.Quick == nil || !contains(p.active, "arcade") {
		return Pick{}, false
	}
	quick := p.cfg.Quick("arcade")
	if p.cfg.Transform != nil {
		quick = p.cfg.Transform("arcade", quick)
	}
	games := lists.Apply(quick, p.cfg.Filters("arcade")).Games
	c, _ := cores.Get("arcade")
	for len(games) > 0 {
		i := p.cfg.Rand.IntN(len(games))
		if p.check(c, games[i]) == nil {
			p.cfg.Log("arcade: first game from the top of _Arcade while the full list builds")
			return Pick{Core: "arcade", Path: games[i]}, true
		}
		games = append(games[:i:i], games[i+1:]...)
	}
	p.cfg.Log("arcade: no games at the top of _Arcade; trying the other cores")
	return Pick{}, false
}

// buildMissing scans, one core at a time, the lists the session's cores
// do not have yet.
func (p *Picker) buildMissing() {
	for _, c := range p.Active() {
		if _, ok := p.cfg.Sources[c]; ok {
			continue
		}
		p.master(c)
	}
}

func (p *Picker) rebuild(core string) []string {
	if p.cfg.Build == nil {
		return nil
	}
	games, err := p.cfg.Build(core)
	if errors.Is(err, ErrNotInstalled) {
		// said once, as the reason the core drops out
		p.noteMissing(core, err)
		return nil
	}
	if errors.Is(err, index.ErrIncomplete) {
		// Play what was found, but don't store a list with holes in it:
		// the next session scans again.
		p.cfg.Log("%s: some storage could not be read: %v", core, err)
		return games
	}
	if err != nil {
		p.cfg.Log("%s: building the game list: %v", core, err)
		return nil
	}
	if len(games) > 0 {
		if err := p.cfg.Store.Save(core, games); err != nil {
			p.cfg.Log("%s: saving the game list: %v", core, err)
		}
	}
	return games
}

// Playable is every game of a core this session may play: its session
// source (or full list) through the session's filters (ratings, path
// filter, exclusions, blacklist), whatever norepeat has used up. SAM video
// finds a commercial's game here, so a commercial never launches a game
// the filters leave out (kids mode played Hexen after an N64 commercial).
func (p *Picker) Playable(core string) []string {
	p.playMu.Lock()
	defer p.playMu.Unlock()
	if l, ok := p.playable[core]; ok {
		return l
	}
	src := p.source(core)
	l := lists.Apply(src, p.cfg.Filters(core)).Games
	p.notePool(core, len(l), src)
	// source() already waits for any scan of core to finish, so an empty
	// result (no ROMs installed, or filters left none) stays empty for this
	// session; caching it avoids re-scanning storage on every commercial.
	if p.playable == nil {
		p.playable = map[string][]string{}
	}
	p.playable[core] = l
	return l
}

// sessionList returns the filtered shuffle list, filling it when empty.
func (p *Picker) sessionList(core string) []string {
	if l := p.session[core]; len(l) > 0 {
		return l
	}
	src := p.source(core)
	r := lists.Apply(src, p.cfg.Filters(core))
	p.notePool(core, len(r.Games), src)
	for _, n := range r.Notes {
		p.cfg.Log("%s: %s", core, n)
	}
	games := r.Games
	if p.cfg.Norepeat {
		var left int
		if games, left = p.cfg.Played.withoutRecent(core, games); left > 0 {
			p.cfg.Log("%s: %d games in the shuffle list (%d played lately wait for the next round)", core, len(games), left)
			p.session[core] = games
			return games
		}
	}
	p.session[core] = games
	p.cfg.Log("%s: %d games in the shuffle list", core, len(games))
	return games
}

// notePool keeps a core's pool for Pool: the games the filters left of
// its source list. An empty source (a scan not finished) says nothing.
func (p *Picker) notePool(core string, inPlay int, src []string) {
	total := 0
	for _, g := range src {
		if strings.TrimSpace(g) != "" {
			total++
		}
	}
	if total == 0 {
		return
	}
	p.poolMu.Lock()
	defer p.poolMu.Unlock()
	if p.pools == nil {
		p.pools = map[string][2]int{}
	}
	p.pools[core] = [2]int{inPlay, total}
}

// Pool is a core's game pool this session: the games its filters (rating,
// path filter, exclusions, blacklist) leave in play, and the games on its
// list before them (the full list, or the session's source: a category,
// best-of). Games norepeat has used up still count as in play. ok is false
// until the core's list has been filtered this session. Safe to call while
// the session picks.
func (p *Picker) Pool(core string) (inPlay, total int, ok bool) {
	p.poolMu.Lock()
	defer p.poolMu.Unlock()
	v, ok := p.pools[core]
	return v[0], v[1], ok
}

func (p *Picker) pickGame(core string) (Pick, error) {
	c, _ := cores.Get(core)
	for try := 0; try < p.cfg.Retries; try++ {
		if p.onlyRecentTitles(core) {
			// What's left was just on from other systems: a new round,
			// those wait for the one after.
			left := p.session[core]
			delete(p.session, core)
			if l := p.sessionList(core); len(l) == 0 || p.onlyRecentTitles(core) {
				p.session[core] = left
			}
		}
		l := p.sessionList(core)
		if len(l) == 0 {
			if _, own := p.cfg.Sources[core]; !own && len(p.master(core)) == 0 {
				if err := p.missingErr(core); err != nil {
					return Pick{}, err
				}
				return Pick{}, errors.New("no games found")
			}
			return Pick{}, errors.New("no games left after the filters")
		}
		i := p.cfg.Rand.IntN(len(l))
		if p.cfg.Norepeat && len(l) > 1 && l[i] == p.lastGame[core] {
			// The list was just refilled and drew the game that played
			// last: a short list (two Favorites) showed it twice in a row.
			i = (i + 1 + p.cfg.Rand.IntN(len(l)-1)) % len(l)
		}
		if p.cfg.Norepeat && p.cfg.Played != nil && len(l) > 1 {
			// A title another system showed lately (Home Alone on seven
			// Christmas lists) waits, while this system has other games.
			recent := p.cfg.Played.recentTitles(TitleGap, core)
			for n := 0; n < len(l) && recent[Title(l[i])]; n++ {
				i = (i + 1) % len(l)
			}
			// all recent: the loop came round to the first draw
		}
		game := l[i]
		if p.cfg.Norepeat {
			p.session[core] = append(l[:i:i], l[i+1:]...)
		}
		if err := p.check(c, game); err != nil {
			p.cfg.Log("%s: %v", core, err)
			continue
		}
		if p.lastGame == nil {
			p.lastGame = map[string]string{}
		}
		p.lastGame[core] = game
		return Pick{Core: core, Path: game}, nil
	}
	return Pick{}, fmt.Errorf("%d games in a row failed their checks", p.cfg.Retries)
}

// check is main's check_rom: the file (or its zip) must exist, CD games
// can't come from zips, and the extension must suit the core. A missing
// file means the list is stale, so it is rebuilt.
func (p *Picker) check(c cores.Core, game string) error {
	switch c.Kind() {
	case cores.KindAmiga:
		return nil
	case cores.KindOwnMGL:
		if c.ID == "mgls" && strings.HasSuffix(strings.ToLower(game), ".mra") {
			break // an arcade favourite in mgls_dirs
		}
		if !strings.HasSuffix(strings.ToLower(game), ".mgl") {
			return fmt.Errorf("not an MGL: %s", game)
		}
	}
	file := game
	lower := strings.ToLower(game)
	if c.ID == "neogeo" && neogeo.IsSetPath(game) {
		// a romset zip or folder: Main loads it whole
		if !p.cfg.Exists(game) {
			delete(p.session, c.ID)
			if games := p.rebuild(c.ID); len(games) == 0 {
				p.cfg.Store.Save(c.ID, nil)
			}
			return fmt.Errorf("romset not found, game list rebuilt: %s", game)
		}
		return nil
	}
	if i := strings.Index(lower, ".zip"); i >= 0 {
		if c.Disc() {
			return fmt.Errorf("CD game inside a zip: %s", game)
		}
		file = game[:i+4]
	}
	if !p.cfg.Exists(file) {
		if p.cfg.Custom[c.ID] {
			return fmt.Errorf("not found, in your custom list: %s", file)
		}
		delete(p.session, c.ID)
		if games := p.rebuild(c.ID); len(games) == 0 {
			p.cfg.Store.Save(c.ID, nil)
		}
		return fmt.Errorf("file not found, game list rebuilt: %s", file)
	}
	if !c.HasExt(game) {
		return fmt.Errorf("wrong extension: %s", game)
	}
	return nil
}

// Drop removes a core for the rest of the session (it can't run here).
func (p *Picker) Drop(core string) { p.drop(core) }

// DropBecause is Drop with the reason, which the error when no core is
// left names ("amigacd32: launch: ... missing").
func (p *Picker) DropBecause(core string, why error) {
	p.drop(core)
	p.noteWhy(core, why.Error())
}

// noteMissing keeps a core's ErrNotInstalled from its build; builds run
// on the background goroutine too.
func (p *Picker) noteMissing(core string, err error) {
	missingMu.Lock()
	defer missingMu.Unlock()
	if p.missing == nil {
		p.missing = map[string]error{}
	}
	p.missing[core] = err
}

func (p *Picker) missingErr(core string) error {
	missingMu.Lock()
	defer missingMu.Unlock()
	return p.missing[core]
}

var missingMu sync.Mutex

func (p *Picker) noteWhy(core, why string) {
	if p.why == nil {
		p.why = map[string]string{}
	}
	p.why[core] = why
}

// Exclude takes one game out of this session's shuffle list, after the user
// asked SAM to ignore it.
func (p *Picker) Exclude(core, game string) {
	p.session[core] = remove(p.session[core], game)
}

// fallBack makes Fallback's cores the active ones, once, leaving out the
// cores already dropped.
func (p *Picker) fallBack() bool {
	if p.fellBack || len(p.cfg.Fallback) == 0 {
		return false
	}
	p.fellBack = true
	for _, c := range p.cfg.Fallback {
		if _, ok := cores.Get(c); ok && !p.gone[c] && !contains(p.active, c) {
			p.active = append(p.active, c)
		}
	}
	if len(p.active) == 0 {
		return false
	}
	why := p.cfg.FallbackWhy
	if why == "" {
		why = "the session's corelist"
	}
	p.cfg.Log("no core of %s can play (%s); playing the ini's corelist for this session", why, p.whyText())
	p.show()
	return true
}

func (p *Picker) drop(core string) {
	if p.gone == nil {
		p.gone = map[string]bool{}
	}
	p.gone[core] = true
	p.active = remove(p.active, core)
	p.show()
	p.rotation = remove(p.rotation, core)
	delete(p.session, core)
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func remove(l []string, s string) []string {
	var out []string
	for _, x := range l {
		if x != s {
			out = append(out, x)
		}
	}
	return out
}

func intersect(a, b []string) []string {
	var out []string
	for _, x := range a {
		if contains(b, x) {
			out = append(out, x)
		}
	}
	return out
}
