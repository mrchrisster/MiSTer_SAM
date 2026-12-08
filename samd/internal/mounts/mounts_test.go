package mounts

import (
	"bufio"
	"strings"
	"testing"
)

func TestParseTargets(t *testing.T) {
	in := `/dev/mmcblk0p1 /media/fat vfat rw 0 0
tmpfs /media/fat/config/Volume.dat tmpfs rw 0 0
/dev/x /media/fat/_Console/Amiga\040CD32 vfat rw 0 0
/dev/y /a\134b vfat rw 0 0
`
	got := ParseTargets(bufio.NewScanner(strings.NewReader(in)))
	want := []string{"/media/fat", "/media/fat/config/Volume.dat", "/media/fat/_Console/Amiga CD32", `/a\b`}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
	if Unescape(`a\04`) != `a\04` {
		t.Fatal("short escape changed")
	}
}
