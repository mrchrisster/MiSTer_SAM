package video

import (
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/web"

	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Fetcher brings a video to the MiSTer. Downloads go to Dir: /tmp by
// default (RAM, gone at reboot, no SD writes), or samvideo_path when
// keep_local_copy is on. In /tmp only the newest few are kept.
type Fetcher struct {
	Dir    string
	Keep   bool // keep_local_copy: never prune
	MaxTmp int  // files kept in a /tmp Dir; default 3
	Log    func(format string, a ...any)

	bg *background
}

// background is the one download running behind the picks.
type background struct {
	mu      sync.Mutex
	running bool
}

// NewFetcher is a Fetcher that can download in the background.
func NewFetcher(dir string, keep bool, log func(string, ...any)) *Fetcher {
	return &Fetcher{Dir: dir, Keep: keep, Log: log, bg: &background{}}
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
	return "", false
}

// Prefetch downloads v in the background, one download at a time (a
// second call while one runs does nothing), so that no pick waits on the
// network: the session plays a game meanwhile, and the video once it is
// here (Christoph's home MiSTer: 15 minutes of black screen on a 138 MB
// video over slow Wi-Fi).
func (f *Fetcher) Prefetch(v Video) {
	if f.bg == nil {
		return
	}
	if _, ok := f.Cached(v); ok {
		return
	}
	f.bg.mu.Lock()
	if f.bg.running {
		f.bg.mu.Unlock()
		return
	}
	f.bg.running = true
	f.bg.mu.Unlock()
	go func() {
		defer func() {
			f.bg.mu.Lock()
			f.bg.running = false
			f.bg.mu.Unlock()
		}()
		start := time.Now()
		if _, err := f.Fetch(context.Background(), v); err != nil {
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

// Fetch returns a local path for v, downloading it if needed.
func (f *Fetcher) Fetch(ctx context.Context, v Video) (string, error) {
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
	tmp := dst + ".part"
	os.Remove(tmp)
	if err := web.GetFile(ctx, v.URL, tmp, fetchLimit); err != nil {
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

func safeName(n string) string {
	n = filepath.Base(n)
	return strings.Map(func(r rune) rune {
		if r == '/' || r == 0 {
			return '_'
		}
		return r
	}, n)
}

// prune keeps the newest MaxTmp downloads (and keep) in Dir.
func (f *Fetcher) prune(keep string) {
	max := f.MaxTmp
	if max == 0 {
		max = 3
	}
	entries, _ := os.ReadDir(f.Dir)
	type fi struct {
		p string
		t time.Time
	}
	var files []fi
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || e.IsDir() || strings.HasSuffix(e.Name(), ".part") {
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
