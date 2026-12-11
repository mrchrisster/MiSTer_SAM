package video

import (
	"strings"
	"testing"
)

// Downloads in RAM leave out large videos (Christoph's home MiSTer: three
// cached 138 MB videos in 491 MB); on the SD card (keep_local_copy) any
// size goes, and a local file is never refused.
func TestTooBigInRAM(t *testing.T) {
	v, err := ParseArchiveFiles(strings.NewReader(`<files>
<file name="GB-Mortal Kombat 2.mov" source="original"><size>138000000</size></file>
<file name="NES-Mario.mp4" source="original"><size>9000000</size></file>
</files>`), ArchiveItem)
	if err != nil || len(v) != 2 || v[0].Size != 138000000 {
		t.Fatalf("%+v %v", v, err)
	}
	ram := NewFetcher(t.TempDir(), false, nil)
	if !ram.TooBig(v[0]) || ram.TooBig(v[1]) {
		t.Fatal("RAM: the 138 MB video should be refused, the 9 MB one kept")
	}
	if _, err := ram.Fetch(t.Context(), v[0]); err == nil {
		t.Fatal("RAM: fetched a 138 MB video")
	}
	if card := NewFetcher(t.TempDir(), true, nil); card.TooBig(v[0]) {
		t.Fatal("keep_local_copy: refused a large video")
	}
	if ram.TooBig(Video{Name: "x.mp4", Path: "/media/fat/video/x.mp4", Size: 1 << 40}) {
		t.Fatal("refused a local file")
	}
}
