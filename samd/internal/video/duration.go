package video

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Duration reads a video's length from its container header: an MP4 /
// MOV's mvhd box, or an AVI's main header (frames x frame time). It reads
// a few hundred bytes plus one seek per top-level box, so it is cheap on
// a 40 MB file in RAM or on the SD card. ok is false for any other
// container (.mkv) or a header it cannot make sense of: the caller then
// reports no length rather than a guess.
func Duration(file string) (time.Duration, bool) {
	f, err := os.Open(file)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	var d time.Duration
	switch strings.ToLower(filepath.Ext(file)) {
	case ".mp4", ".m4v", ".mov":
		d, err = mp4Duration(f)
	case ".avi":
		d, err = aviDuration(f)
	default:
		return 0, false
	}
	if err != nil || d <= 0 || d > 24*time.Hour {
		return 0, false
	}
	return d, true
}

var errNoHeader = errors.New("no duration in the header")

// mp4Duration walks the top-level boxes to moov (at either end of the
// file), then moov's children to mvhd.
func mp4Duration(f io.ReadSeeker) (time.Duration, error) {
	end, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, err
	}
	moov, moovEnd, err := findBox(f, 0, end, "moov")
	if err != nil {
		return 0, err
	}
	mvhd, _, err := findBox(f, moov, moovEnd, "mvhd")
	if err != nil {
		return 0, err
	}
	if _, err := f.Seek(mvhd, io.SeekStart); err != nil {
		return 0, err
	}
	var b [32]byte
	if _, err := io.ReadFull(f, b[:]); err != nil {
		return 0, err
	}
	var scale uint32
	var dur uint64
	switch b[0] { // version
	case 0: // flags 3, created 4, modified 4, timescale 4, duration 4
		scale = binary.BigEndian.Uint32(b[12:])
		dur = uint64(binary.BigEndian.Uint32(b[16:]))
		if dur == 0xFFFFFFFF {
			return 0, errNoHeader
		}
	case 1: // flags 3, created 8, modified 8, timescale 4, duration 8
		scale = binary.BigEndian.Uint32(b[20:])
		dur = binary.BigEndian.Uint64(b[24:])
		if dur == ^uint64(0) {
			return 0, errNoHeader
		}
	default:
		return 0, errNoHeader
	}
	if scale == 0 {
		return 0, errNoHeader
	}
	return time.Duration(float64(dur) / float64(scale) * float64(time.Second)), nil
}

// findBox finds the box named typ among the boxes in [from, to) and
// returns where its payload starts and ends.
func findBox(f io.ReadSeeker, from, to int64, typ string) (int64, int64, error) {
	for pos := from; pos+8 <= to; {
		if _, err := f.Seek(pos, io.SeekStart); err != nil {
			return 0, 0, err
		}
		var h [16]byte
		if _, err := io.ReadFull(f, h[:8]); err != nil {
			return 0, 0, err
		}
		size := int64(binary.BigEndian.Uint32(h[:4]))
		hdr := int64(8)
		switch size {
		case 0: // to the end
			size = to - pos
		case 1: // 64-bit size follows
			if _, err := io.ReadFull(f, h[8:16]); err != nil {
				return 0, 0, err
			}
			size, hdr = int64(binary.BigEndian.Uint64(h[8:16])), 16
		}
		if size < hdr || pos+size > to {
			return 0, 0, errNoHeader
		}
		if string(h[4:8]) == typ {
			return pos + hdr, pos + size, nil
		}
		pos += size
	}
	return 0, 0, errNoHeader
}

// aviDuration reads RIFF AVI / LIST hdrl / avih: dwMicroSecPerFrame and
// dwTotalFrames. (In an OpenDML file over 1 GB dwTotalFrames counts the
// first RIFF only; SAM's videos are far smaller.)
func aviDuration(f io.Reader) (time.Duration, error) {
	var b [12 + 12 + 8 + 20]byte
	if _, err := io.ReadFull(f, b[:]); err != nil {
		return 0, err
	}
	if string(b[0:4]) != "RIFF" || string(b[8:12]) != "AVI " ||
		string(b[12:16]) != "LIST" || string(b[20:24]) != "hdrl" || string(b[24:28]) != "avih" {
		return 0, errNoHeader
	}
	h := b[32:]
	usPerFrame := binary.LittleEndian.Uint32(h[0:])
	frames := binary.LittleEndian.Uint32(h[16:])
	if usPerFrame == 0 || frames == 0 {
		return 0, errNoHeader
	}
	return time.Duration(uint64(usPerFrame)*uint64(frames)) * time.Microsecond, nil
}
