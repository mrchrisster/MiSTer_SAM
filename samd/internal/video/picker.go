package video

import (
	"context"
	"math/rand/v2"
	"path/filepath"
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
	Rand     *rand.Rand
	Log      func(format string, a ...any)

	// Recent remembers the last commercials across sessions (the daemon
	// keeps one); nil keeps them for this session only.
	Recent *Recent

	// ReloadTVC reads the commercial lists again. With TVC and no
	// commercials (the lists were still downloading when the session
	// started: a fresh install, an idle start at boot) it is tried once a
	// minute, so the session does not play plain videos until a restart.
	ReloadTVC func() []Commercial

	mu       sync.Mutex
	n        int
	reloaded time.Time
}

// Recent is the last commercials played, not repeated soon.
type Recent struct {
	mu    sync.Mutex
	names []string
}

func (p *Picker) rec() *Recent {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.Recent == nil {
		p.Recent = &Recent{}
	}
	return p.Recent
}

// recentMax is how many of the last commercials are skipped while others
// can play.
const recentMax = 20

func (p *Picker) played(name string) bool {
	r := p.rec()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, r := range r.names {
		if r == name {
			return true
		}
	}
	return false
}

func (p *Picker) newRound() {
	r := p.rec()
	r.mu.Lock()
	defer r.mu.Unlock()
	if n := len(r.names); n > 0 {
		r.names = r.names[n-1:]
	}
}

func (p *Picker) remember(name string) {
	r := p.rec()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.names = append(r.names, name)
	if len(r.names) > recentMax {
		r.names = r.names[1:]
	}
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
func (p *Picker) Exclude(core, game string)               { p.Inner.Exclude(core, game) }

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
		// One more on its way each turn: a new video joins the few here.
		p.Prefetch(pickOne(p.Rand, vids))
		if len(here) == 0 {
			return picker.Pick{}, false
		}
		file, _ := p.Cached(pickOne(p.Rand, here))
		return picker.Pick{Video: file}, true
	}
	v := pickOne(p.Rand, vids)
	file, err := p.Fetch(ctx, v)
	if err != nil {
		p.Log("video %s: %v", v.Name, err)
		return picker.Pick{}, false
	}
	return picker.Pick{Video: file}, true
}

type tvcState int

const (
	tvcNone    tvcState = iota // no commercial matches a game the session may play
	tvcPicked                  // a commercial and its game
	tvcWaiting                 // matching ones are still downloading
	tvcFailed                  // the download failed (no fallback this turn)
)

// commercial picks a commercial whose game the session may play.
func (p *Picker) commercial() (picker.Pick, tvcState) {
	p.mu.Lock()
	tvc := p.Commercials
	p.mu.Unlock()
	ctx := context.Background()
	enabled := map[string]bool{}
	for _, c := range p.Cores {
		enabled[c] = true
	}
	// A commercial played lately waits while another one can play.
	// When every one has played, a new round starts (but not with the
	// one just shown).
	waiting := false
	for pass := 0; pass < 3; pass++ {
		if pass == 1 {
			p.newRound()
		}
		for _, i := range p.Rand.Perm(len(tvc)) {
			c := tvc[i]
			if !enabled[c.Core] || pass < 2 && p.played(c.Video.Name) {
				continue
			}
			game := FindGame(p.Master(c.Core), c.Title)
			if game == "" {
				continue
			}
			if p.Cached != nil {
				file, ok := p.Cached(c.Video)
				if !ok {
					p.Prefetch(c.Video)
					waiting = true
					continue
				}
				p.remember(c.Video.Name)
				return picker.Pick{Core: c.Core, Path: game, Video: file}, tvcPicked
			}
			file, err := p.Fetch(ctx, c.Video)
			if err != nil {
				p.Log("commercial %s: %v", c.Video.Name, err)
				return picker.Pick{}, tvcFailed
			}
			p.remember(c.Video.Name)
			return picker.Pick{Core: c.Core, Path: game, Video: file}, tvcPicked
		}
	}
	if waiting {
		return picker.Pick{}, tvcWaiting
	}
	return picker.Pick{}, tvcNone
}
