package video

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/picker"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/session"
)

// Picker mixes videos into a session's picks (samvideo=yes):
//   - Freq "alternate": a video, then a game, then a video...
//   - Freq "core": videos take a turn like one more core in the rotation
//   - Freq "only": videos only
//
// With TVC (samvideo_tvc), a video turn plays a commercial and then the
// game it advertises, on its core.
type Picker struct {
	Inner       session.Picker
	Freq        string
	TVC         bool
	Videos      []Video
	Commercials []Commercial
	Cores       []string                   // the session's corelist
	Master      func(core string) []string // the games a core may play this session (filtered)
	// Allow, when set, says which plain videos may play (a ratings mode:
	// only commercials for games the ratings keep). Commercials with a
	// game are checked through Master instead.
	Allow func(Video) bool
	Fetch func(context.Context, Video) (string, error)
	// Cached and Prefetch, when set, keep a pick from waiting on a
	// download: only a video already here plays, and one that is not is
	// downloaded in the background for a later turn (a game plays now).
	Cached   func(Video) (string, bool)
	Prefetch func(Video)
	// CancelFetch, when set, stops a background download the picker gave
	// up waiting for, so the next one can start.
	CancelFetch func(Video)
	Rand        *rand.Rand
	Log         func(format string, a ...any)

	// Recent remembers the last commercials across sessions (the daemon
	// keeps one); nil keeps them for this session only.
	Recent *Recent
	// Norepeat (ini norepeat="Yes") keeps every played commercial out of
	// rotation until all matching commercials have played once, and skips
	// systems whose commercials are exhausted rather than replaying them.
	Norepeat bool
	// FirstWait is how long commercials mode waits on its very first pick
	// for the first commercial to finish downloading (when none is cached
	// yet) so a commercials session starts with a commercial, not a game.
	FirstWait time.Duration
	// AsyncPrefetch runs next/after commercial selection and prefetching in a
	// background goroutine so returning the ready commercial never blocks on
	// scanning other systems' gamelists (e.g. over CIFS).
	AsyncPrefetch bool

	// ReloadTVC reads the commercial lists again. With TVC and no
	// commercials (the lists were still downloading when the session
	// started: a fresh install, an idle start at boot) it is tried once a
	// minute, so the session does not play plain videos until a restart.
	ReloadTVC func() []Commercial

	// Describe names the core and game a video advertises, from the
	// commercial lists (ok false: not a listed commercial). Optional.
	Describe func(name string) (core, game string, ok bool)

	mu       sync.Mutex
	bgMu     sync.Mutex
	n        int
	reloaded time.Time

	// The commercials' systems take turns like cores do: one per round
	// until each with a commercial has had one (Christoph, 2026-12-10: a
	// pick over all commercials played mostly N64, the system with the
	// most commercials for his games).
	round   []string          // systems that had a commercial this round
	queued  *Commercial       // the next commercial, downloading in the background
	after   *Commercial       // the one after it, downloading too
	waits   int               // turns the queued one has been waited for
	waited1 bool              // already waited once at session start for the first commercial
	games   map[string]string // commercial name -> its game ("" none), per session
	noGames map[string]bool   // cores already proven to have no matching commercial game this session
}

// Recent is the commercials played, newest last, kept across sessions
// (and across samd restarts when backed by a file in /tmp).
type Recent struct {
	mu    sync.Mutex
	path  string
	names []string
}

type recentFile struct {
	Names []string `json:"names"`
}

// LoadRecent reads path ("" keeps it in memory only). A missing or broken
// file starts empty.
func LoadRecent(path string) *Recent {
	r := &Recent{path: path}
	if path == "" {
		return r
	}
	if b, err := os.ReadFile(path); err == nil {
		var f recentFile
		if json.Unmarshal(b, &f) == nil {
			r.names = f.Names
		}
	}
	return r
}

func (p *Picker) rec() *Recent {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.Recent == nil {
		p.Recent = &Recent{}
	}
	return p.Recent
}

// recentMax is how many of the last commercials are skipped when norepeat
// is off; playedVideosMax bounds the full norepeat history in memory/disk.
const (
	recentMax       = 20
	playedVideosMax = 2000
)

func (p *Picker) played(name string) bool {
	r := p.rec()
	r.mu.Lock()
	defer r.mu.Unlock()
	start := 0
	if !p.Norepeat && len(r.names) > recentMax {
		start = len(r.names) - recentMax
	}
	for _, n := range r.names[start:] {
		if n == name {
			return true
		}
	}
	return false
}

// playedAt is where a commercial last is among the played ones (higher is
// later), -1 if it is not.
func (p *Picker) playedAt(name string) int {
	r := p.rec()
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := len(r.names) - 1; i >= 0; i-- {
		if r.names[i] == name {
			return i
		}
	}
	return -1
}

func (p *Picker) remember(name string) {
	r := p.rec()
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.names[:0]
	for _, n := range r.names {
		if n != name {
			out = append(out, n)
		}
	}
	r.names = append(out, name)
	if len(r.names) > playedVideosMax {
		r.names = append([]string(nil), r.names[len(r.names)-playedVideosMax:]...)
	}
	r.save()
}

func (r *Recent) save() {
	if r.path == "" {
		return
	}
	b, err := json.Marshal(recentFile{Names: r.names})
	if err != nil {
		return
	}
	os.MkdirAll(filepath.Dir(r.path), 0o755)
	tmp := r.path + ".new"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, r.path)
	}
}

func (p *Picker) perm(n int) []int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.Rand.Perm(n)
}

func (p *Picker) videoTurn() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	defer func() { p.n++ }()
	switch p.Freq {
	case "only":
		return true
	case "core":
		return p.Rand.IntN(len(p.Cores)+1) == 0
	}
	return p.n%2 == 0
}

func (p *Picker) Next() (picker.Pick, error) {
	p.mu.Lock()
	if p.TVC && len(p.Commercials) == 0 && p.ReloadTVC != nil && time.Since(p.reloaded) >= time.Minute {
		p.reloaded = time.Now()
		if c := p.ReloadTVC(); len(c) > 0 {
			p.Commercials = c
			if p.Log != nil {
				p.Log("SAM video: %d commercials now listed", len(c))
			}
		}
	}
	n := len(p.Videos) + len(p.Commercials)
	tvcAlt := p.TVC && p.Freq == "alternate" && len(p.Commercials) > 0
	p.mu.Unlock()
	if tvcAlt {
		// Commercials alternate with games as main does: a commercial and
		// then its game, then the next commercial. Its game is the game
		// turn, so a turn that plays another game after it (two games
		// back to back) is only taken while no commercial is ready (still
		// downloading: a game now) or none matches (plain videos then
		// alternate with games below).
		pk, state := p.commercial()
		switch state {
		case tvcPicked:
			return pk, nil
		case tvcWaiting:
			return p.Inner.Next()
		}
	}
	if n > 0 && p.videoTurn() {
		if pk, ok := p.video(); ok {
			return pk, nil
		}
	}
	return p.Inner.Next()
}

func (p *Picker) NextOn(core string) (picker.Pick, error) { return p.Inner.NextOn(core) }
func (p *Picker) Drop(core string)                        { p.Inner.Drop(core) }

// DropBecause passes the reason on when the inner picker keeps it.
func (p *Picker) DropBecause(core string, why error) {
	if d, ok := p.Inner.(interface{ DropBecause(string, error) }); ok {
		d.DropBecause(core, why)
		return
	}
	p.Inner.Drop(core)
}
func (p *Picker) Exclude(core, game string) { p.Inner.Exclude(core, game) }

// Unplayable drops a video the player refused (file is the fetched path),
// so this session does not pick it again.
func (p *Picker) Unplayable(file string) {
	name := filepath.Base(file)
	p.mu.Lock()
	defer p.mu.Unlock()
	vids := p.Videos[:0:0]
	for _, v := range p.Videos {
		if safeName(v.Name) != name {
			vids = append(vids, v)
		}
	}
	tvc := p.Commercials[:0:0]
	for _, c := range p.Commercials {
		if safeName(c.Video.Name) != name {
			tvc = append(tvc, c)
		}
	}
	if len(vids) != len(p.Videos) || len(tvc) != len(p.Commercials) {
		p.Log("SAM video: skipping %s from now on", name)
	}
	p.Videos, p.Commercials = vids, tvc
}

func (p *Picker) video() (picker.Pick, bool) {
	p.mu.Lock()
	vids := p.Videos
	p.mu.Unlock()
	ctx := context.Background()
	if p.TVC {
		pk, state := p.commercial()
		switch state {
		case tvcPicked, tvcFailed:
			return pk, state == tvcPicked
		case tvcWaiting:
			return picker.Pick{}, false // a game now; the commercial when it is here
		}
		p.Log("no commercial matches a game you have; playing a plain video")
	}
	if p.Allow != nil {
		ok := vids[:0:0]
		for _, v := range vids {
			if p.Allow(v) {
				ok = append(ok, v)
			}
		}
		vids = ok
	}
	if len(vids) == 0 {
		return picker.Pick{}, false
	}
	if p.Cached != nil {
		var here []Video
		for _, v := range vids {
			if _, ok := p.Cached(v); ok {
				here = append(here, v)
			}
		}
		// Not the ones shown lately, while others are here.
		var fresh, away []Video
		for _, v := range vids {
			if p.played(v.Name) {
				continue
			}
			if _, ok := p.Cached(v); ok {
				fresh = append(fresh, v)
			} else {
				away = append(away, v)
			}
		}
		// One more on its way each turn: a new video joins the few here,
		// one not shown lately when there is one.
		if len(away) > 0 {
			p.Prefetch(pickOne(p.Rand, away))
		} else {
			p.Prefetch(pickOne(p.Rand, vids))
		}
		var v Video
		switch {
		case len(fresh) > 0:
			v = pickOne(p.Rand, fresh)
		case p.Freq == "only" && len(away) > 0:
			// Videos only (Commercials only): wait for one rather than
			// play a game, a few minutes at most.
			wctx, cancel := context.WithTimeout(ctx, OnlyWait)
			w := pickOne(p.Rand, away)
			file, err := p.Fetch(wctx, w)
			cancel()
			if err == nil {
				p.remember(w.Name)
				return p.plain(w, file), true
			}
			p.Log("video %s: %v", w.Name, err)
			fallthrough
		default:
			// Every one here shown lately: the one shown longest ago.
			at := -1
			for _, x := range here {
				if a := p.playedAt(x.Name); at < 0 || a < at {
					v, at = x, a
				}
			}
			if at < 0 {
				return picker.Pick{}, false
			}
		}
		file, _ := p.Cached(v)
		p.remember(v.Name)
		return p.plain(v, file), true
	}
	v := pickOne(p.Rand, vids)
	file, err := p.Fetch(ctx, v)
	if err != nil {
		p.Log("video %s: %v", v.Name, err)
		return picker.Pick{}, false
	}
	return p.plain(v, file), true
}

// OnlyWait bounds the wait for a download on the first commercial (or
// videos-only mode): past it a game plays, as in the other modes.
const OnlyWait = 3 * time.Minute

// plain is a pick of a video on its own, named by the commercial lists
// when it is in them.
func (p *Picker) plain(v Video, file string) picker.Pick {
	pk := picker.Pick{Video: file}
	if p.Describe != nil {
		if core, game, ok := p.Describe(v.Name); ok {
			pk.VideoCore, pk.VideoGame = core, CleanTitle(game)
		}
	}
	return pk
}

type tvcState int

const (
	tvcNone    tvcState = iota // no commercial matches a game the session may play
	tvcPicked                  // a commercial and its game
	tvcWaiting                 // matching ones are still downloading
	tvcFailed                  // the download failed (no fallback this turn)
)

// maxWaits is how many turns a queued commercial is waited for (a game
// each) before another is chosen: its download may have failed.
const maxWaits = 3

// gameFor is the game a commercial's title finds in its system's list.
func (p *Picker) gameFor(c Commercial) string {
	p.mu.Lock()
	if p.games == nil {
		p.games = map[string]string{}
	}
	g, ok := p.games[c.Video.Name]
	p.mu.Unlock()
	if ok {
		return g
	}
	g = FindGame(p.Master(c.Core), c.Title)
	p.mu.Lock()
	p.games[c.Video.Name] = g
	p.mu.Unlock()
	return g
}

// choose picks the next commercial: a system this round has not had (at
// random among them), then one of its commercials not played lately.
// Game matching (p.gameFor -> p.Master) is done lazily one system at a time
// instead of scanning every system's gamelist up front.
func (p *Picker) choose(tvc []Commercial, not ...string) *Commercial {
	skip := map[string]bool{}
	for _, n := range not {
		skip[n] = true
	}
	enabled := map[string]bool{}
	for _, c := range p.Cores {
		enabled[c] = true
	}
	p.mu.Lock()
	noGames := map[string]bool{}
	for k, v := range p.noGames {
		noGames[k] = v
	}
	p.mu.Unlock()
	by := map[string][]Commercial{}
	var systems []string
	for _, c := range tvc {
		if !enabled[c.Core] || skip[c.Video.Name] || noGames[c.Core] {
			continue
		}
		if by[c.Core] == nil {
			systems = append(systems, c.Core)
		}
		by[c.Core] = append(by[c.Core], c)
	}
	if len(systems) == 0 {
		return nil
	}
	var unplayedSys []string
	var unplayedBy map[string][]Commercial
	if p.Norepeat {
		// Systems with unplayed commercials go first: a system with only
		// 1-2 commercials plays them once and steps aside instead of
		// repeating every round while larger systems still have unseen ads.
		unplayedBy = map[string][]Commercial{}
		for _, core := range systems {
			for _, c := range by[core] {
				if !p.played(c.Video.Name) {
					if unplayedBy[core] == nil {
						unplayedSys = append(unplayedSys, core)
					}
					unplayedBy[core] = append(unplayedBy[core], c)
				}
			}
		}
	}

	pickFrom := func(list []Commercial) *Commercial {
		// Prefer unplayed commercials, and among them locally cached ones
		// first so already-saved videos start immediately without waiting.
		var cachedUnplayed, remoteUnplayed, playedList []Commercial
		for _, c := range list {
			if p.played(c.Video.Name) {
				playedList = append(playedList, c)
				continue
			}
			if p.Cached != nil {
				if _, ok := p.Cached(c.Video); ok {
					cachedUnplayed = append(cachedUnplayed, c)
					continue
				}
			}
			remoteUnplayed = append(remoteUnplayed, c)
		}
		for _, bucket := range [][]Commercial{cachedUnplayed, remoteUnplayed} {
			for _, i := range p.perm(len(bucket)) {
				if p.gameFor(bucket[i]) != "" {
					c := bucket[i]
					return &c
				}
			}
		}
		// Every unplayed one failed to match (or all were played): oldest played
		// commercial that matches a game.
		sort.Slice(playedList, func(i, j int) bool {
			return p.playedAt(playedList[i].Video.Name) < p.playedAt(playedList[j].Video.Name)
		})
		for _, c := range playedList {
			if p.gameFor(c) != "" {
				c := c
				return &c
			}
		}
		return nil
	}

	pickSystem := func(sys []string, groups map[string][]Commercial, isFull bool) *Commercial {
		tried := map[string]bool{}
		for pass := 0; pass < 2; pass++ {
			p.mu.Lock()
			had := map[string]bool{}
			for _, c := range p.round {
				had[c] = true
			}
			var fresh []string
			for _, c := range sys {
				if !had[c] && !tried[c] {
					fresh = append(fresh, c)
				}
			}
			if len(fresh) == 0 {
				// A new round, but not with the system just chosen when another
				// can.
				last := ""
				if n := len(p.round); n > 0 {
					last = p.round[n-1]
				}
				p.round = nil
				for _, c := range sys {
					if !tried[c] && c != last {
						fresh = append(fresh, c)
					}
				}
				if len(fresh) == 0 {
					for _, c := range sys {
						if !tried[c] {
							fresh = append(fresh, c)
						}
					}
				}
			}
			p.mu.Unlock()
			if len(fresh) == 0 {
				return nil
			}
			sort.Strings(fresh) // Perm over a fixed order: the same seed, the same picks
			// On the very first pick of a session, try systems that already
			// have a locally cached unplayed commercial first so playback
			// starts immediately without waiting on a download or scanning
			// unrelated remote systems.
			p.mu.Lock()
			firstPick := !p.waited1
			p.mu.Unlock()
			var buckets [][]string
			if firstPick && p.Cached != nil {
				var cachedSys, remoteSys []string
				for _, core := range fresh {
					hasCached := false
					for _, c := range groups[core] {
						if !p.played(c.Video.Name) {
							if _, ok := p.Cached(c.Video); ok {
								hasCached = true
								break
							}
						}
					}
					if hasCached {
						cachedSys = append(cachedSys, core)
					} else {
						remoteSys = append(remoteSys, core)
					}
				}
				if len(cachedSys) > 0 {
					buckets = append(buckets, cachedSys)
				}
				if len(remoteSys) > 0 {
					buckets = append(buckets, remoteSys)
				}
			} else {
				buckets = [][]string{fresh}
			}
			for _, bucket := range buckets {
				for _, idx := range p.perm(len(bucket)) {
					core := bucket[idx]
					tried[core] = true
					if c := pickFrom(groups[core]); c != nil {
						p.took(c.Core)
						return c
					}
					// Only cache noGames when all commercials of this core were in groups[core]
					// (no skip/unplayed subset hid a playable one).
					if isFull {
						p.mu.Lock()
						if p.noGames == nil {
							p.noGames = map[string]bool{}
						}
						p.noGames[core] = true
						p.mu.Unlock()
					}
				}
			}
		}
		return nil
	}

	if len(unplayedSys) > 0 {
		if c := pickSystem(unplayedSys, unplayedBy, false); c != nil {
			return c
		}
	}
	return pickSystem(systems, by, len(skip) == 0)
}

// took counts a system in this round when its commercial is chosen (queued
// or the one after), so the two downloading ahead are of different systems.
func (p *Picker) took(core string) {
	p.mu.Lock()
	p.round = append(p.round, core)
	p.mu.Unlock()
}

// commercial picks a commercial whose game the session may play, the
// systems in turn. With a fetcher, the next one downloads while this one
// and its game play; a game plays while it is not here yet.
func (p *Picker) commercial() (picker.Pick, tvcState) {
	p.mu.Lock()
	tvc := p.Commercials
	q := p.queued
	if q != nil {
		ok := false
		for _, c := range tvc { // Unplayable may have dropped it
			if c.Video.Name == q.Video.Name {
				ok = true
				break
			}
		}
		if !ok || p.waits >= maxWaits {
			if ok && p.CancelFetch != nil {
				p.CancelFetch(q.Video) // free its download for the next one
			}
			q = nil
		}
	}
	if q == nil && p.after != nil {
		q, p.after = p.after, nil // the one after it, already downloading
		p.queued, p.waits = q, 0
	}
	p.mu.Unlock()
	if q == nil {
		if q = p.choose(tvc); q == nil {
			return picker.Pick{}, tvcNone
		}
		p.mu.Lock()
		p.queued, p.waits = q, 0
		p.mu.Unlock()
	}
	scheduleAhead := func(exclude string) {
		if p.Cached == nil {
			return
		}
		if p.AsyncPrefetch {
			go p.prefetchAhead(tvc, exclude)
		} else {
			p.prefetchAhead(tvc, exclude)
		}
	}
	game := p.gameFor(*q)
	var file string
	if p.Cached != nil {
		f, ok := p.Cached(q.Video)
		if !ok {
			// Not here yet (next pressed early, or the session just
			// started): one already downloaded plays instead of a game
			// (Christoph, 2026-12-10: next after a commercial's game played
			// another game). The queued one still comes next.
			alt := p.cachedOther(tvc, q.Video.Name)
			if alt == nil {
				p.mu.Lock()
				firstWait := p.FirstWait
				doWait := !p.waited1 && firstWait > 0 && p.Fetch != nil
				if doWait {
					p.waited1 = true
				}
				p.mu.Unlock()
				if doWait {
					p.Log("SAM video: downloading first commercial %s", q.Video.Name)
					wctx, cancel := context.WithTimeout(context.Background(), firstWait)
					fetched, err := p.Fetch(wctx, q.Video)
					cancel()
					if err == nil {
						f, ok = fetched, true
					} else {
						p.Log("SAM video: first commercial %s: %v", q.Video.Name, err)
					}
				}
			}
			if !ok {
				p.Prefetch(q.Video)
				p.mu.Lock()
				p.waits++
				p.mu.Unlock()
				if alt == nil {
					p.Log("SAM video: %s is still downloading; a game first", q.Video.Name)
					scheduleAhead("")
					return picker.Pick{}, tvcWaiting
				}
				p.Log("SAM video: %s is still downloading; %s (already here) instead", q.Video.Name, alt.Video.Name)
				af, _ := p.Cached(alt.Video)
				p.remember(alt.Video.Name)
				p.mu.Lock()
				p.waited1 = true
				p.round = append(p.round, alt.Core)
				if p.after != nil && p.after.Video.Name == alt.Video.Name {
					p.after = nil
				}
				p.mu.Unlock()
				altGame := p.gameFor(*alt)
				scheduleAhead("")
				return picker.Pick{Core: alt.Core, Path: altGame, Video: af, VideoCore: alt.Core, VideoGame: DisplayGame(alt.Title, altGame)}, tvcPicked
			}
		}
		file = f
	} else {
		f, err := p.Fetch(context.Background(), q.Video)
		if err != nil {
			p.Log("commercial %s: %v", q.Video.Name, err)
			p.mu.Lock()
			p.queued = nil
			p.mu.Unlock()
			return picker.Pick{}, tvcFailed
		}
		file = f
	}
	p.remember(q.Video.Name)
	p.mu.Lock()
	p.waited1 = true
	p.queued = nil
	p.mu.Unlock()
	scheduleAhead(q.Video.Name)
	return picker.Pick{Core: q.Core, Path: game, Video: file, VideoCore: q.Core, VideoGame: DisplayGame(q.Title, game)}, tvcPicked
}

// prefetchAhead queues the next commercial (if none is queued yet) and the one
// after it, starting their background downloads.
func (p *Picker) prefetchAhead(tvc []Commercial, exclude string) {
	p.bgMu.Lock()
	defer p.bgMu.Unlock()
	if p.Cached == nil {
		return
	}
	p.mu.Lock()
	q := p.queued
	if q == nil && p.after != nil {
		q, p.after = p.after, nil
		p.queued, p.waits = q, 0
	}
	p.mu.Unlock()
	if q == nil && exclude != "" {
		if next := p.choose(tvc, exclude); next != nil {
			p.mu.Lock()
			if p.queued == nil {
				p.queued, p.waits = next, 0
			}
			p.mu.Unlock()
			p.Prefetch(next.Video)
		}
	}
	p.fillAhead(tvc)
}

// fillAhead chooses and downloads the commercial after the queued one,
// so a slow download of one is covered by the other (Christoph,
// 2026-12-12: the same few stand-ins played while one download crawled).
func (p *Picker) fillAhead(tvc []Commercial) {
	if p.Cached == nil {
		return
	}
	p.mu.Lock()
	q, a := p.queued, p.after
	p.mu.Unlock()
	if q == nil {
		return
	}
	if a == nil || a.Video.Name == q.Video.Name {
		last := ""
		r := p.rec()
		r.mu.Lock()
		if n := len(r.names); n > 0 {
			last = r.names[n-1]
		}
		r.mu.Unlock()
		if a = p.choose(tvc, q.Video.Name, last); a == nil {
			return
		}
		p.mu.Lock()
		p.after = a
		p.mu.Unlock()
	}
	p.Prefetch(q.Video) // first, so it gets a slot before the one after
	p.Prefetch(a.Video)
}

// Upcoming is the commercial the next pick plays, when that is certain:
// commercials alternating with games, the queued one downloaded. (Its
// pick also launches its game after it.)
func (p *Picker) Upcoming() (picker.Pick, bool) {
	p.mu.Lock()
	q := p.queued
	alt := p.TVC && p.Freq == "alternate" && len(p.Commercials) > 0
	p.mu.Unlock()
	if !alt || q == nil || p.Cached == nil {
		return picker.Pick{}, false
	}
	file, ok := p.Cached(q.Video)
	if !ok {
		return picker.Pick{}, false
	}
	return picker.Pick{Video: file, VideoCore: q.Core, VideoGame: DisplayGame(q.Title, p.gameFor(*q))}, true
}

// cachedOther is a commercial already downloaded whose game the session
// may play, not the one shown last; one of a system this round has not had
// first. Checks p.gameFor lazily so only the chosen system's gamelist loads.
func (p *Picker) cachedOther(tvc []Commercial, queued string) *Commercial {
	enabled := map[string]bool{}
	for _, c := range p.Cores {
		enabled[c] = true
	}
	p.mu.Lock()
	had := map[string]bool{}
	for _, c := range p.round {
		had[c] = true
	}
	p.mu.Unlock()
	last := ""
	r := p.rec()
	r.mu.Lock()
	if n := len(r.names); n > 0 {
		last = r.names[n-1]
	}
	r.mu.Unlock()
	var fresh, rest []Commercial
	for i := range tvc {
		c := tvc[i]
		if !enabled[c.Core] || c.Video.Name == last || c.Video.Name == queued {
			continue
		}
		if p.played(c.Video.Name) {
			// One of the last recentMax (or played under norepeat): skip.
			continue
		}
		if _, ok := p.Cached(c.Video); !ok {
			continue
		}
		if !had[c.Core] {
			fresh = append(fresh, c)
		} else {
			rest = append(rest, c)
		}
	}
	for _, bucket := range [][]Commercial{fresh, rest} {
		for _, i := range p.perm(len(bucket)) {
			if p.gameFor(bucket[i]) != "" {
				c := bucket[i]
				return &c
			}
		}
	}
	return nil
}
