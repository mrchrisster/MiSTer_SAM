package video

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Fetcher brings a video to the MiSTer. Downloads go to Dir: /tmp by
// default (RAM, gone at reboot, no SD writes), or samvideo_path when
// keep_local_copy is on. In /tmp only the newest few are kept.
type Fetcher struct {
	Dir    string
	Keep   bool // keep_local_copy: never prune
	Client *http.Client
	MaxTmp int // files kept in a /tmp Dir; default 3
}

func (f Fetcher) client() *http.Client {
	if f.Client != nil {
		return f.Client
	}
	return &http.Client{Timeout: 5 * time.Minute}
}

// Fetch returns a local path for v, downloading it if needed.
func (f Fetcher) Fetch(ctx context.Context, v Video) (string, error) {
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.URL, nil)
	if err != nil {
		return "", err
	}
	resp, err := f.client().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download %s: %s", v.Name, resp.Status)
	}
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(out, resp.Body)
	err = errors.Join(err, out.Close())
	if err == nil && resp.ContentLength > 0 && n != resp.ContentLength {
		err = fmt.Errorf("download %s: got %d of %d bytes", v.Name, n, resp.ContentLength)
	}
	if err != nil {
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
func (f Fetcher) prune(keep string) {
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
