package video

import (
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/web"

	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Fetcher brings a video to the MiSTer. Downloads go to Dir: /tmp by
// default (RAM, gone at reboot, no SD writes), or samvideo_path when
// keep_local_copy is on. In /tmp only the newest few are kept.
type Fetcher struct {
	Dir    string
	Keep   bool // keep_local_copy: never prune
	MaxTmp int  // files in a /tmp Dir, downloads included; default 4
	// MaxSize refuses a download over this many bytes (0: no limit): in
	// /tmp a video takes the MiSTer's RAM.
	MaxSize int64
	Log     func(format string, a ...any)
	// MinFree is the free space a download leaves with Keep (space.go);
	// default KeepMinFree.
	MinFree int64
	// ExtraDir is an optional read-only folder (e.g. samvideo_path when
	// downloads go to /tmp) checked for already-saved local videos before
	// downloading. Never written or pruned.
	ExtraDir string

	bg *background
}

// background is the downloads running behind the picks, one set per
// folder: shared by every session's Fetcher, so a session can stop a
// download an earlier one started.
type background struct {
	mu      sync.Mutex
	running map[string]context.CancelFunc // video name -> stop
	full    bool                          // ErrNoSpace logged
}

var backgrounds sync.Map // Dir -> *background

// TmpMaxSize is the largest video downloaded into /tmp, which is RAM: the
// MiSTer has 491 MB and no swap, and three cached 138 MB videos (Christoph's
// home MiSTer, 2026-12-09) leave too little for anything to start. With at
// most four files there (kept or downloading), videos hold at most 160 MB.
const TmpMaxSize = 40 << 20

// MaxDownloads run at once (Prefetch): the next commercial and the one
// after it (Christoph, 2026-12-12).
const MaxDownloads = 2

// PrefetchMinSpeed is the slowest a background download may go, over a
// minute, before it is dropped: one crawling download held the only slot
// for up to 30 minutes, and every commercial after it waited (Christoph's
// home MiSTer: the same few played as stand-ins).
const PrefetchMinSpeed = 50 << 10

// NewFetcher is a Fetcher that can download in the background. Without
// keep (downloads in /tmp, RAM), files over TmpMaxSize are refused.
func NewFetcher(dir string, keep bool, log func(string, ...any)) *Fetcher {
	bg, _ := backgrounds.LoadOrStore(dir, &background{})
	f := &Fetcher{Dir: dir, Keep: keep, Log: log, bg: bg.(*background)}
	if !keep {
		f.MaxSize = TmpMaxSize
	}
	return f
}

// TooBig reports a video this Fetcher will not download.
func (f *Fetcher) TooBig(v Video) bool {
	return f.MaxSize > 0 && v.Path == "" && v.Size > f.MaxSize
}

// fetchLimit bounds one download, however slow the link: past it the
// video is left for another time.
const fetchLimit = 30 * time.Minute

// Cached returns v's local file when it needs no download.
func (f *Fetcher) Cached(v Video) (string, bool) {
	if v.Path != "" {
		return v.Path, true
	}
	if v.URL == "" {
		return "", false
	}
	dst := filepath.Join(f.Dir, safeName(v.Name))
	if st, err := os.Stat(dst); err == nil && st.Size() > 0 {
		return dst, true
	}
	if f.ExtraDir != "" && f.ExtraDir != f.Dir {
		for _, candidate := range []string{filepath.Join(f.ExtraDir, safeName(v.Name)), filepath.Join(f.ExtraDir, v.Name)} {
			if st, err := os.Stat(candidate); err == nil && st.Size() > 0 {
				return candidate, true
			}
		}
	}
	return "", false
}

// Prefetch downloads v in the background, at most MaxDownloads at a time
// (a call past that, or for one already downloading, does nothing), so that
// no pick waits on the network: the session plays a game meanwhile, and the
// video once it is here (Christoph's home MiSTer: 15 minutes of black
// screen on a 138 MB video over slow Wi-Fi). A download slower than
// PrefetchMinSpeed is dropped.
func (f *Fetcher) Prefetch(v Video) {
	if f.bg == nil {
		return
	}
	if _, ok := f.Cached(v); ok {
		return
	}
	name := safeName(v.Name)
	f.bg.mu.Lock()
	if f.bg.running == nil {
		f.bg.running = map[string]context.CancelFunc{}
	}
	if _, ok := f.bg.running[name]; ok || len(f.bg.running) >= MaxDownloads {
		f.bg.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	f.bg.running[name] = cancel
	f.bg.mu.Unlock()
	go func() {
		defer func() {
			cancel()
			f.bg.mu.Lock()
			delete(f.bg.running, name)
			f.bg.mu.Unlock()
		}()
		start := time.Now()
		if _, err := f.fetch(ctx, v, PrefetchMinSpeed); err != nil {
			if ctx.Err() != nil {
				if f.Log != nil {
					f.Log("SAM video: stopped downloading %s (given up on)", v.Name)
				}
				return
			}
			if errors.Is(err, ErrNoSpace) {
				f.bg.mu.Lock()
				said := f.bg.full
				f.bg.full = true
				f.bg.mu.Unlock()
				if said {
					return // said once: the card stays full every turn
				}
				err = fmt.Errorf("%w; playing the videos already there", err)
			}
			if f.Log != nil {
				f.Log("SAM video: downloading %s: %v", v.Name, err)
			}
			return
		}
		if f.Log != nil {
			f.Log("SAM video: %s downloaded in %s", v.Name, time.Since(start).Round(time.Second))
		}
	}()
}

// Cancel stops v's background download, if one runs: the session gave up
// waiting for it, so it no longer holds a download slot.
func (f *Fetcher) Cancel(v Video) {
	if f.bg == nil {
		return
	}
	f.bg.mu.Lock()
	defer f.bg.mu.Unlock()
	if c, ok := f.bg.running[safeName(v.Name)]; ok {
		c()
	}
}

// downloading is how many background downloads run.
func (f *Fetcher) downloading() int {
	if f.bg == nil {
		return 0
	}
	f.bg.mu.Lock()
	defer f.bg.mu.Unlock()
	return len(f.bg.running)
}

// Fetch returns a local path for v, downloading it if needed.
func (f *Fetcher) Fetch(ctx context.Context, v Video) (string, error) {
	return f.fetch(ctx, v, 4096)
}

func (f *Fetcher) fetch(ctx context.Context, v Video, minSpeed int) (string, error) {
	if v.Path != "" {
		return v.Path, nil
	}
	if v.URL == "" {
		return "", errors.New("video has no path or URL")
	}
	if err := os.MkdirAll(f.Dir, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(f.Dir, safeName(v.Name))
	if st, err := os.Stat(dst); err == nil && st.Size() > 0 {
		now := time.Now()
		os.Chtimes(dst, now, now)
		return dst, nil
	}
	// A name of its own: a pick waiting for a video and a background
	// download of the same one must not write and rename one .part file
	// (2026-12-17: the loser's rename failed, and that video was skipped).
	tmp := fmt.Sprintf("%s.%d.part", dst, partSeq.Add(1))
	if f.TooBig(v) {
		return "", errors.New("too large to keep in RAM")
	}
	max := f.MaxSize
	if f.Keep {
		room, err := f.room(v.Size)
		if err != nil {
			return "", err
		}
		max = room
	}
	if err := web.GetFileMin(ctx, v.URL, tmp, fetchLimit, max, minSpeed); err != nil {
		os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, dst); err != nil {
		return "", err
	}
	if !f.Keep {
		f.prune(dst)
	}
	return dst, nil
}

// partSeq numbers the downloads' .part files.
var partSeq atomic.Int64

func safeName(n string) string {
	n = filepath.Base(n)
	return strings.Map(func(r rune) rune {
		if r == '/' || r == 0 {
			return '_'
		}
		return r
	}, n)
}

// prune keeps the newest downloads (and keep) in Dir: MaxTmp files with
// the other downloads still running, so RAM holds at most MaxTmp videos.
func (f *Fetcher) prune(keep string) {
	max := f.MaxTmp
	if max == 0 {
		max = 4
	}
	if others := f.downloading() - 1; others > 0 {
		max -= others // this one's own entry is still in running
	}
	if max < 1 {
		max = 1
	}
	entries, _ := os.ReadDir(f.Dir)
	type fi struct {
		p string
		t time.Time
	}
	var files []fi
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || e.IsDir() {
			continue
		}
		if strings.HasSuffix(e.Name(), ".part") {
			// left by a samd that was stopped mid-download
			if time.Since(info.ModTime()) > fetchLimit+time.Minute {
				os.Remove(filepath.Join(f.Dir, e.Name()))
			}
			continue
		}
		files = append(files, fi{filepath.Join(f.Dir, e.Name()), info.ModTime()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].t.After(files[j].t) })
	for i, x := range files {
		if i >= max && x.p != keep {
			os.Remove(x.p)
		}
	}
}
