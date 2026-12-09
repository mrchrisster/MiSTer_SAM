package video

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Listing finds the archive.org videos. Each item's _files.xml is cached
// in CacheDir (/tmp, so once per boot); the first item with playable files
// wins, which makes the MP4 collection the default and the older item's
// MP4s the fallback while it is incomplete.
type Listing struct {
	CacheDir string
	Client   *http.Client
	Base     string // default https://archive.org/download
	MaxAge   time.Duration
}

func (l Listing) base() string {
	if l.Base == "" {
		return "https://archive.org/download"
	}
	return strings.TrimRight(l.Base, "/")
}

// Videos returns the playable files of the first item that has any.
func (l Listing) Videos(ctx context.Context, items ...string) ([]Video, string, error) {
	var errs []error
	for _, item := range items {
		b, err := l.files(ctx, item)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", item, err))
			continue
		}
		v, err := ParseArchiveFiles(bytes.NewReader(b), item)
		if err != nil {
			os.Remove(l.cache(item))
			errs = append(errs, fmt.Errorf("%s: %w", item, err))
			continue
		}
		if l.Base != "" {
			for i := range v {
				v[i].URL = strings.Replace(v[i].URL, "https://archive.org/download", l.base(), 1)
			}
		}
		if len(v) > 0 {
			return v, item, nil
		}
		errs = append(errs, fmt.Errorf("%s: no MP4 files", item))
	}
	return nil, "", errors.Join(errs...)
}

func (l Listing) cache(item string) string {
	return filepath.Join(l.CacheDir, "sv_"+item+"_files.xml")
}

func (l Listing) files(ctx context.Context, item string) ([]byte, error) {
	p := l.cache(item)
	maxAge := l.MaxAge
	if maxAge == 0 {
		maxAge = 24 * time.Hour
	}
	if st, err := os.Stat(p); err == nil && time.Since(st.ModTime()) < maxAge {
		if b, err := os.ReadFile(p); err == nil && len(b) > 0 {
			return b, nil
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.base()+"/"+item+"/"+item+"_files.xml", nil)
	if err != nil {
		return nil, err
	}
	c := l.Client
	if c == nil {
		c = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("listing: %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(l.CacheDir, 0o755); err == nil {
		tmp := p + ".part"
		if os.WriteFile(tmp, b, 0o644) == nil {
			os.Rename(tmp, p)
		}
	}
	return b, nil
}

// All lists the playable videos of every item that answers, one per name
// (without extension): an H.264 file before an .avi of the same name, then
// the earlier item first. The commercials lists name the older
// collection's .avi files, and most of the newer collection is 1280x960,
// above what the core plays: together they cover far more commercials.
// It fails only if no item gave a video.
func (l Listing) All(ctx context.Context, items ...string) ([]Video, map[string]int, error) {
	var errs []error
	var all []Video
	from := map[string]int{}
	byStem := map[string]int{}
	for _, item := range items {
		v, _, err := l.Videos(ctx, item)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, x := range v {
			k := strings.ToLower(stem(x.Name))
			i, seen := byStem[k]
			switch {
			case !seen:
				byStem[k] = len(all)
				all = append(all, x)
				from[item]++
			case isAVI(all[i].Name) && !isAVI(x.Name):
				all[i] = x
			}
		}
	}
	if len(all) == 0 {
		return nil, from, errors.Join(errs...)
	}
	return all, from, nil
}

func isAVI(name string) bool { return strings.EqualFold(path.Ext(name), ".avi") }
