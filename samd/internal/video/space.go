package video

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// keep_local_copy saves videos to the SD card (samvideo_path, by default
// /media/fat/video, a folder that also holds the user's own files:
// Christoph's has 687 .chd files that are not SAM's). Christoph's home
// card had ~3.2 GB free (2026-12-10), less than the collection. So:
//
//   - no download leaves less than KeepMinFree free on the card;
//   - SAM's own downloads hold at most KeepMaxTotal together;
//   - to make room, SAM deletes its own least recently played downloads
//     first (a file's mtime is set when it is downloaded or played), never
//     the two newest, and never a file it did not download.
//
// SAM's downloads are the names in Dir/.sam_downloads, plus (for the
// copies made before that list existed) files whose name is exactly one
// of the archive.org listing's (Fetcher.Listed). A download that still
// does not fit is refused: the videos already there keep playing.
const (
	KeepMinFree  = 1 << 30 // 1 GB
	KeepMaxTotal = 2 << 30 // 2 GB
	// sizeGuess stands for a video whose size the listing does not give.
	sizeGuess = 64 << 20
	ownList   = ".sam_downloads"
)

// ErrNoSpace refuses a keep_local_copy download that does not fit.
var ErrNoSpace = errors.New("not enough room on the card for SAM's videos")

// freeBytes is what an unprivileged writer may still use in dir.
var freeBytes = func(dir string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}

type ownFile struct {
	path string
	size int64
	t    time.Time
}

// own lists SAM's downloads in Dir, least recently used first.
func (f *Fetcher) own() []ownFile {
	names := map[string]bool{}
	if fh, err := os.Open(filepath.Join(f.Dir, ownList)); err == nil {
		sc := bufio.NewScanner(fh)
		for sc.Scan() {
			if n := strings.TrimSpace(sc.Text()); n != "" {
				names[n] = true
			}
		}
		fh.Close()
	}
	for n := range f.Listed {
		names[n] = true
	}
	var out []ownFile
	for n := range names {
		p := filepath.Join(f.Dir, safeName(n))
		st, err := os.Lstat(p)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		out = append(out, ownFile{p, st.Size(), st.ModTime()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].t.Before(out[j].t) })
	return out
}

// markOwn records a finished download as SAM's.
func (f *Fetcher) markOwn(name string) {
	fh, err := os.OpenFile(filepath.Join(f.Dir, ownList), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return
	}
	fmt.Fprintln(fh, safeName(name))
	fh.Close()
}

// makeRoom frees space for a download of size bytes (0: unknown) and
// returns the most it may write.
func (f *Fetcher) makeRoom(size int64) (int64, error) {
	need := size
	if need <= 0 {
		need = sizeGuess
	}
	minFree, maxTotal := f.MinFree, f.MaxTotal
	if minFree == 0 {
		minFree = KeepMinFree
	}
	if maxTotal == 0 {
		maxTotal = KeepMaxTotal
	}
	free, err := freeBytes(f.Dir)
	if err != nil {
		return 0, err
	}
	files := f.own()
	var total int64
	for _, x := range files {
		total += x.size
	}
	fits := func() bool { return free-need >= minFree && total+need <= maxTotal }
	// The two newest stay: the one just played and the one coming up.
	for i := 0; !fits() && i < len(files)-2; i++ {
		x := files[i]
		if err := os.Remove(x.path); err != nil {
			continue
		}
		free += x.size
		total -= x.size
		if f.Log != nil {
			f.Log("SAM video: removed %s (%d MB) to make room", filepath.Base(x.path), x.size>>20)
		}
	}
	if !fits() {
		return 0, fmt.Errorf("%w (%d MB free, %d MB of SAM's videos; keeps %d MB free, holds at most %d MB)",
			ErrNoSpace, free>>20, total>>20, minFree>>20, maxTotal>>20)
	}
	return min(free-minFree, maxTotal-total), nil
}

// Played marks a video as just used, so it is the last to make room.
func Played(file string) {
	now := time.Now()
	os.Chtimes(file, now, now)
}
