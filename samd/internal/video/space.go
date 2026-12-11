package video

import (
	"errors"
	"fmt"
	"syscall"
)

// keep_local_copy saves videos to the SD card (samvideo_path, by default
// /media/fat/video, a folder that also holds the user's own files).
// Christoph's home card had ~3.2 GB free (2026-12-10), less than the
// collection. A download that would leave less than KeepMinFree free is not
// made, and curl is held to the room above it; nothing is ever deleted (the
// maintainer, 2026-12-10: deleting old ones to make room keeps writing to
// the card without ever holding the archive). The videos already there keep
// playing.
const (
	KeepMinFree = 1 << 30 // 1 GB
	// sizeGuess stands for a video whose size the listing does not give.
	sizeGuess = 64 << 20
)

// ErrNoSpace refuses a keep_local_copy download that does not fit.
var ErrNoSpace = errors.New("not enough room on the card for more videos")

// freeBytes is what an unprivileged writer may still use in dir.
var freeBytes = func(dir string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}

// room returns the most a download of size bytes (0: unknown) may write,
// or ErrNoSpace.
func (f *Fetcher) room(size int64) (int64, error) {
	need := size
	if need <= 0 {
		need = sizeGuess
	}
	minFree := f.MinFree
	if minFree == 0 {
		minFree = KeepMinFree
	}
	free, err := freeBytes(f.Dir)
	if err != nil {
		return 0, err
	}
	if free-need < minFree {
		return 0, fmt.Errorf("%w (%d MB free; SAM keeps %d MB free)", ErrNoSpace, free>>20, minFree>>20)
	}
	return free - minFree, nil
}
