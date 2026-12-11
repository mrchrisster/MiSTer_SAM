package mounts

import (
	"bufio"
	"os"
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

// FAT is not case-sensitive: a bind made as MEGADRIVE_volume.cfg shows up
// as MegaDrive_volume.cfg, from a source in SAM's folder under either
// spelling. It is still SAM's.
func TestOwnedAnyCase(t *testing.T) {
	d := t.TempDir()
	dst := "/media/fat/config/MegaDrive_volume.cfg"
	mounts := d + "/mounts"
	info := d + "/mountinfo"
	writeFile(t, mounts, "tmpfs "+dst+" tmpfs rw,relatime 0 0\n")
	writeFile(t, info, "40 22 0:18 /.SAM_tmp/SAM_config/MEGADRIVE_volume.cfg "+dst+" rw,relatime - tmpfs tmpfs rw\n")
	l := Linux{MountsFile: mounts, MountInfo: info}
	if !l.Owned(dst, "/tmp/.SAM_tmp/SAM_config/megadrive_volume.cfg") {
		t.Fatal("a bind under another spelling is not SAM's")
	}
	if l.boundFrom(dst, "/tmp/.SAM_tmp/SAM_config/megadrive_volume.cfg") != true {
		t.Fatal("not bound from SAM's folder")
	}
	if l.Owned(dst, "/tmp/other/megadrive_volume.cfg") {
		t.Fatal("a bind from another folder is SAM's")
	}
}

func writeFile(t *testing.T, p, s string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}
