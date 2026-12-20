package daemon

import (
	"context"
	"math/rand/v2"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/picker"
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
//
// playable is a core's games after the session's filters: a commercial's
// game is found there, so the ratings, exclusions and blacklist hold for
// it as for any other pick.
func (d *Daemon) withVideo(v ini.Values, inner session.Picker, cores []string, playable func(string) []string) (videoSetup, bool) {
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
		// Only the MP4 collection (Christoph, 2026-12-17: "play only mp4
		// from the mp4 list"): its 640x480 H.264 files decode on the
		// core. The older items' XviD AVIs (decoded on the ARM, about
		// half a CPU core, beside the downloads) were most of what played
		// and the likely cause of the commercials that stalled.
		var err error
		vids, _, err = l.Videos(ctx, video.ArchiveItem)
		if err != nil {
			d.o.Log("SAM video: archive.org listing: %v", err)
		} else {
			d.o.Log("SAM video: %d from %s", len(vids), video.ArchiveItem)
		}
		vids = video.OnlyMP4(vids)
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
	if !keep && path != "" && path != dir {
		// Check samvideo_path (/media/fat/video) for already-saved local
		// commercials before downloading to RAM.
		f.ExtraDir = path
	}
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
		Inner:       inner,
		Freq:        v.Lower("samvideo_freq", "alternate"),
		Videos:      vids,
		Cores:       cores,
		Master:      playable,
		Fetch:       f.Fetch,
		Cached:      f.Cached,
		Prefetch:    f.Prefetch,
		CancelFetch: f.Cancel,
		Recent:      d.tvcRecent,
		Norepeat:    v.Bool("norepeat", true),
		Rand:        rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 0)),
		Log:         d.o.Log,
	}
	// Every video is named by the commercial lists when it is in them
	// (the state file's core / system), with samvideo_tvc off too.
	vp.Describe = func(name string) (string, string, bool) {
		return video.Lookup(video.LoadTVC(d.o.Gamelists, d.j(Gamelists), d.j(SamDir+"/tvc")), name)
	}
	if picker.Rating(v) == "kids" && source != "local" {
		// The archive.org collection is game commercials, some for games
		// no kid should see advertised: only one whose game the ratings
		// keep may play, alone or before its game. (A local folder is the
		// user's own choice and plays as it is.)
		vp.Allow = kidsVideos(vids, func() map[string]map[string]string {
			return video.LoadTVC(d.o.Gamelists, d.j(Gamelists), d.j(SamDir+"/tvc"))
		}, cores, playable)
		d.o.Log("SAM video: kids mode, only commercials for kids-rated games")
	}
	if themeOf(v) == "saturday" {
		// Saturday Morning: only commercials the lists name for a system
		// older than the N64 / PlayStation (an unlisted one could be for
		// any system).
		kids := vp.Allow
		tvc := video.LoadTVC(d.o.Gamelists, d.j(Gamelists), d.j(SamDir+"/tvc"))
		vp.Allow = func(x video.Video) bool {
			core, _, ok := video.Lookup(tvc, x.Name)
			if !ok || isOneOf(core, saturdayNewer) {
				return false
			}
			return kids == nil || kids(x)
		}
		d.o.Log("SAM video: Saturday Morning, only commercials for systems older than the N64 and PlayStation")
	}
	if v.Bool("samvideo_tvc", false) {
		vp.TVC = true
		vp.FirstWait = video.OnlyWait
		vp.AsyncPrefetch = true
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
		// Newest in /tmp while it plays: a download finishing meanwhile
		// prunes the oldest files, and a commercial picked from the cache
		// may be one of them. Don't touch mtime on SD card files.
		if !keep && strings.HasPrefix(file, dir+"/") {
			now := time.Now()
			os.Chtimes(file, now, now)
		}
		err := p.Play(ctx, file)
		if err != nil && (strings.Contains(err.Error(), "cannot play") || strings.Contains(err.Error(), "larger than")) {
			vp.Unplayable(file)
		}
		return err
	}
	return videoSetup{picker: vp, play: play}, true
}

// kidsVideos allows a video only when it is a commercial for a game one of
// the session's cores may play (the kids-rated list). A video no list
// names (a console ad without a game, an unknown file) does not play. The
// answer is worked out at the first video turn, not at session start (a
// core's list may still be scanning), and again a minute later while the
// commercial lists are missing (still downloading).
func kidsVideos(vids []video.Video, load func() map[string]map[string]string, cores []string, playable func(string) []string) func(video.Video) bool {
	in := map[string]bool{}
	for _, c := range cores {
		in[c] = true
	}
	var (
		mu   sync.Mutex
		ok   map[string]bool
		when time.Time
	)
	return func(x video.Video) bool {
		mu.Lock()
		defer mu.Unlock()
		if ok == nil || len(ok) == 0 && time.Since(when) >= time.Minute {
			when = time.Now()
			m := map[string]bool{}
			for _, c := range video.Commercials(vids, load()) {
				if in[c.Core] && video.FindGame(playable(c.Core), c.Title) != "" {
					m[c.Video.Name] = true
				}
			}
			ok = m
		}
		return ok[x.Name]
	}
}
