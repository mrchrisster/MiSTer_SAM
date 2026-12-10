package daemon

import (
	"context"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/session"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/video"
)

// Player plays one video file to its end (the H264 core's player).
type Player interface {
	Installed() bool
	Play(ctx context.Context, file string) error
}

// videoSetup is SAM video's part of a session.
type videoSetup struct {
	picker session.Picker
	play   func(context.Context, string) error
}

// withVideo wraps a session's picker when samvideo is on. Videos play on
// the H264 core; with no player installed, or no videos found, SAM plays
// games only and says why in the log. Nothing here writes MiSTer.ini.
func (d *Daemon) withVideo(v ini.Values, inner session.Picker, cores []string, master func(string) []string) (videoSetup, bool) {
	if !v.Bool("samvideo", false) {
		return videoSetup{}, false
	}
	p := d.o.Player
	if p == nil {
		p = video.H264{}
	}
	if !p.Installed() {
		d.o.Log("SAM video: %v; playing games only", video.ErrNoPlayer)
		return videoSetup{}, false
	}
	source := v.Lower("samvideo_source", "archive")
	raw := v["samvideo_path"]
	if raw == "" {
		raw = Mister + "/video"
	}
	path := d.j(raw)
	var vids []video.Video
	switch source {
	case "local":
		vids = video.LocalVideos(path)
	default:
		if source != "archive" {
			d.o.Log("SAM video: source %q is no longer supported; using archive.org", source)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		l := video.Listing{CacheDir: d.j(TmpDir), Base: d.o.ArchiveBase}
		var from map[string]int
		var err error
		vids, from, err = l.All(ctx, video.ArchiveItem, video.ArchiveFallbackItem)
		if err != nil {
			d.o.Log("SAM video: archive.org listing: %v", err)
		} else {
			d.o.Log("SAM video: %d from %s, %d from %s", from[video.ArchiveItem], video.ArchiveItem, from[video.ArchiveFallbackItem], video.ArchiveFallbackItem)
		}
	}
	if len(vids) == 0 {
		d.o.Log("SAM video: no videos found (%s); playing games only", source)
		return videoSetup{}, false
	}
	keep := v.Bool("keep_local_copy", false)
	dir := d.j(TmpDir + "/SAMvideos")
	if keep {
		dir = path
	}
	f := video.NewFetcher(dir, keep, d.o.Log)
	// Downloads in RAM: leave out the videos too large for it.
	small := vids[:0:0]
	for _, x := range vids {
		if !f.TooBig(x) {
			small = append(small, x)
		}
	}
	if n := len(vids) - len(small); n > 0 {
		d.o.Log("SAM video: leaving out %d videos over %d MB (downloads go to RAM; keep_local_copy=\"Yes\" saves them to the SD card instead)", n, video.TmpMaxSize>>20)
		vids = small
	}
	if len(vids) == 0 {
		d.o.Log("SAM video: no videos small enough; playing games only")
		return videoSetup{}, false
	}
	vp := &video.Picker{
		Inner:    inner,
		Freq:     v.Lower("samvideo_freq", "alternate"),
		Videos:   vids,
		Cores:    cores,
		Master:   master,
		Fetch:    f.Fetch,
		Cached:   f.Cached,
		Prefetch: f.Prefetch,
		Recent:   &d.tvcRecent,
		Rand:     rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 0)),
		Log:      d.o.Log,
	}
	if v.Bool("samvideo_tvc", false) {
		vp.TVC = true
		load := func() []video.Commercial {
			return video.Commercials(vids, video.LoadTVC(d.o.Gamelists, d.j(Gamelists), d.j(SamDir+"/tvc")))
		}
		vp.Commercials = load()
		vp.ReloadTVC = load
		in := map[string]bool{}
		for _, c := range cores {
			in[c] = true
		}
		mine := 0
		for _, c := range vp.Commercials {
			if in[c.Core] {
				mine++
			}
		}
		d.o.Log("SAM video: %d videos, %d commercials, %d of them for your cores", len(vids), len(vp.Commercials), mine)
	}
	play := func(ctx context.Context, file string) error {
		err := p.Play(ctx, file)
		if err != nil && (strings.Contains(err.Error(), "cannot play") || strings.Contains(err.Error(), "larger than")) {
			vp.Unplayable(file)
		}
		return err
	}
	return videoSetup{picker: vp, play: play}, true
}
