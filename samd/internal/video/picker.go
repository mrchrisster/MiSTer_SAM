package video

import (
	"context"
	"math/rand/v2"
	"sync"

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
	Master      func(core string) []string // a core's full game list
	Fetch       func(context.Context, Video) (string, error)
	Rand        *rand.Rand
	Log         func(format string, a ...any)

	mu sync.Mutex
	n  int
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
	if len(p.Videos)+len(p.Commercials) > 0 && p.videoTurn() {
		if pk, ok := p.video(); ok {
			return pk, nil
		}
	}
	return p.Inner.Next()
}

func (p *Picker) NextOn(core string) (picker.Pick, error) { return p.Inner.NextOn(core) }
func (p *Picker) Drop(core string)                        { p.Inner.Drop(core) }
func (p *Picker) Exclude(core, game string)               { p.Inner.Exclude(core, game) }

func (p *Picker) video() (picker.Pick, bool) {
	ctx := context.Background()
	if p.TVC {
		enabled := map[string]bool{}
		for _, c := range p.Cores {
			enabled[c] = true
		}
		for _, i := range p.Rand.Perm(len(p.Commercials)) {
			c := p.Commercials[i]
			if !enabled[c.Core] {
				continue
			}
			game := FindGame(p.Master(c.Core), c.Title)
			if game == "" {
				continue
			}
			file, err := p.Fetch(ctx, c.Video)
			if err != nil {
				p.Log("commercial %s: %v", c.Video.Name, err)
				return picker.Pick{}, false
			}
			return picker.Pick{Core: c.Core, Path: game, Video: file}, true
		}
		p.Log("no commercial matches a game you have; playing a plain video")
	}
	if len(p.Videos) == 0 {
		return picker.Pick{}, false
	}
	v := pickOne(p.Rand, p.Videos)
	file, err := p.Fetch(ctx, v)
	if err != nil {
		p.Log("video %s: %v", v.Name, err)
		return picker.Pick{}, false
	}
	return picker.Pick{Video: file}, true
}
