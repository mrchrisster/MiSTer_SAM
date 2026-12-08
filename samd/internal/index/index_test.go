package index

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// mainCorelist is the default corelist in main's MiSTer_SAM.ini.
const mainCorelist = "amiga,3do,amigacd32,ao486,arcade,atari2600,atari5200,atari7800,atarilynx,c64,cdi,coco2,colecovision,intellivision,fds,gb,gbc,gba,genesis,gg,jaguar,megacd,n64,neogeo,neogeocd,nes,s32x,saturn,sgb,sms,snes,stv,tgfx16,tgfx16cd,vectrex,wonderswan,wonderswancolor,psx,x68k"

func TestEveryMainCoreResolves(t *testing.T) {
	for _, id := range strings.Split(mainCorelist, ",") {
		s, err := Lookup(id)
		if err != nil {
			t.Errorf("%s: %v", id, err)
			continue
		}
		if len(s.Folders) == 0 || len(s.Extensions) == 0 {
			t.Errorf("%s: folders %v extensions %v", id, s.Folders, s.Extensions)
		}
		if s.SamID != id && id != "stv" {
			t.Errorf("%s: list would be named %s", id, s.ListName())
		}
	}
	if _, err := Lookup("mgls"); err == nil {
		t.Error("mgls has its own builder and must not be indexed")
	}
}

func TestSystemsMainsOldSamindexLacked(t *testing.T) {
	want := map[string]string{"3do": "3DO", "cdi": "CD-i", "jaguar": "Jaguar", "amigacd32": "AmigaCD32"}
	for id, folder := range want {
		s, err := Lookup(id)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		found := false
		for _, f := range s.Folders {
			found = found || strings.EqualFold(f, folder)
		}
		if !found {
			t.Errorf("%s folders %v, want %s", id, s.Folders, folder)
		}
	}
}

func TestAliasesAndExtensions(t *testing.T) {
	cases := map[string][]string{
		"sms":     {".sms", ".sg"},
		"genesis": {".md", ".gen"},
		"psx":     {".chd", ".cue", ".exe"},
		"snes":    {".sfc", ".smc"},
	}
	for id, exts := range cases {
		s, _ := Lookup(id)
		if strings.Join(s.Extensions, " ") != strings.Join(exts, " ") {
			t.Errorf("%s: %v, want %v", id, s.Extensions, exts)
		}
	}
	if s, _ := Lookup("NES"); s.SamID != "nes" {
		t.Errorf("catalog ID NES -> %q", s.SamID)
	}
	if s, _ := Lookup("MasterSystem"); s.SamID != "sms" {
		t.Errorf("MasterSystem -> %q", s.SamID)
	}
	if s, _ := Lookup("Gameboy"); s.ListName() != "gb_gamelist.txt" {
		t.Errorf("Gameboy list name %q", s.ListName())
	}
	for _, s := range All() {
		if s.SamID != strings.ToLower(s.SamID) {
			t.Errorf("All(): %q not lowercase", s.SamID)
		}
	}
}

type tree struct {
	t    *testing.T
	root string
}

func (tr tree) file(rel string) {
	p := filepath.Join(tr.root, rel)
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte("x"), 0o644)
}

func (tr tree) zip(rel string, members ...string) {
	p := filepath.Join(tr.root, rel)
	os.MkdirAll(filepath.Dir(p), 0o755)
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, m := range members {
		f, _ := w.Create(m)
		f.Write([]byte("rom"))
	}
	w.Close()
	os.WriteFile(p, b.Bytes(), 0o644)
}

func newTree(t *testing.T) (tree, Scanner) {
	tr := tree{t, t.TempDir()}
	return tr, Scanner{Root: tr.root, Roots: []string{"/media/usb0/games", "/media/fat/games"}}
}

func TestFoldersPriorityAndCase(t *testing.T) {
	tr, sc := newTree(t)
	tr.file("media/fat/games/NES/a.nes")
	tr.file("media/usb0/games/nes/b.nes") // lowercase folder on USB
	s, _ := Lookup("nes")
	got := sc.Folders(s, false)
	if strings.Join(got, " ") != "/media/usb0/games/nes /media/fat/games/NES" {
		t.Errorf("folders %v", got)
	}
	if got := sc.Folders(s, true); len(got) != 1 || got[0] != "/media/usb0/games/nes" {
		t.Errorf("active %v", got)
	}
}

func TestFiles(t *testing.T) {
	tr, sc := newTree(t)
	tr.file("media/fat/games/NES/Mario.nes")
	tr.file("media/fat/games/NES/Sub/Zelda.NES")
	tr.file("media/fat/games/NES/readme.txt")
	tr.file("media/fat/games/NES/boot1.rom")
	tr.file("media/fat/games/NES/.hidden.nes")
	tr.file("media/fat/games/NES/.Trash/old.nes")
	tr.zip("media/fat/games/NES/Pack.zip", "1/Contra.nes", "notes.txt", "dir/")
	os.WriteFile(filepath.Join(tr.root, "media/fat/games/NES/Broken.zip"), []byte("not a zip"), 0o644)
	tr.file("elsewhere/Linked/Metroid.nes")
	os.Symlink(filepath.Join(tr.root, "elsewhere/Linked"), filepath.Join(tr.root, "media/fat/games/NES/Linked"))
	os.Symlink(filepath.Join(tr.root, "nowhere"), filepath.Join(tr.root, "media/fat/games/NES/dangling.nes"))
	os.Symlink(filepath.Join(tr.root, "media/fat/games/NES"), filepath.Join(tr.root, "media/fat/games/NES/Sub/loop"))
	s, _ := Lookup("nes")
	got, err := sc.Files(s, "/media/fat/games/NES")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"/media/fat/games/NES/Linked/Metroid.nes",
		"/media/fat/games/NES/Mario.nes",
		"/media/fat/games/NES/Pack.zip/1/Contra.nes",
		"/media/fat/games/NES/Sub/Zelda.NES",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestUniqueNames(t *testing.T) {
	got := UniqueNames([]string{"/a/x.nes", "/b/x.nes", "/b/X.nes", "/c/y.nes"})
	if strings.Join(got, " ") != "/a/x.nes /b/X.nes /c/y.nes" {
		t.Error(got)
	}
}

func TestWriteListReplacesAtomically(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "nes_gamelist.txt"), []byte("old\n"), 0o644)
	if err := WriteList(dir, "nes_gamelist.txt", []string{"/a.nes", "/b.nes"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "nes_gamelist.txt"))
	if string(b) != "/a.nes\n/b.nes\n" {
		t.Errorf("%q", b)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("temporary file left behind: %v", entries)
	}
}

func run(sc Scanner, args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := Main(args, &out, &errb, sc, "test")
	return code, out.String(), errb.String()
}

func TestMainCommandLine(t *testing.T) {
	tr, sc := newTree(t)
	tr.file("media/fat/games/NES/Mario.nes")
	tr.file("media/usb0/games/NES/Mario.nes")
	tr.file("media/fat/games/Amiga/listings/games.txt")
	tr.file("media/fat/games/SMS/Alex.sms")
	tr.file("media/fat/games/SMS/Choplifter.sg")
	out := t.TempDir()

	code, stdout, _ := run(sc, "-q", "-s", "nes", "-o", out)
	if code != ExitGames || stdout != "" {
		t.Fatalf("code %d, output %q", code, stdout)
	}
	b, _ := os.ReadFile(filepath.Join(out, "nes_gamelist.txt"))
	if string(b) != "/media/usb0/games/NES/Mario.nes\n/media/fat/games/NES/Mario.nes\n" {
		t.Errorf("nes list %q", b)
	}

	run(sc, "-q", "-nodupes", "-s", "nes", "-o", out)
	b, _ = os.ReadFile(filepath.Join(out, "nes_gamelist.txt"))
	if string(b) != "/media/usb0/games/NES/Mario.nes\n" {
		t.Errorf("nodupes %q", b)
	}

	run(sc, "-q", "-s", "sms", "-o", out)
	b, _ = os.ReadFile(filepath.Join(out, "sms_gamelist.txt"))
	if string(b) != "/media/fat/games/SMS/Alex.sms\n/media/fat/games/SMS/Choplifter.sg\n" {
		t.Errorf("sms list %q", b)
	}

	code, stdout, _ = run(sc, "-q", "-s", "amiga", "-d")
	if code != 0 || stdout != "amiga:/media/fat/games/Amiga\n" {
		t.Errorf("detect: %d %q", code, stdout)
	}

	code, _, _ = run(sc, "-q", "-s", "snes", "-o", out)
	if code != ExitNoGames {
		t.Errorf("no SNES games: exit %d", code)
	}
	if _, err := os.Stat(filepath.Join(out, "snes_gamelist.txt")); err == nil {
		t.Error("an empty list was written")
	}

	_, stdout, _ = run(sc, "-p", "-s", "nes,sms", "-o", out)
	if !strings.HasPrefix(stdout, "XXX\n0\nScanning nes") || !strings.Contains(stdout, "XXX\n100\nIndexing complete (4 games") {
		t.Errorf("progress output:\n%s", stdout)
	}
}

func TestMainFailure(t *testing.T) {
	tr, sc := newTree(t)
	tr.file("media/fat/games/NES/Mario.nes")
	code, _, stderr := run(sc, "-q", "-s", "nes", "-o", filepath.Join(tr.root, "media/fat/games/NES/Mario.nes"))
	if code != ExitFailed || stderr == "" {
		t.Errorf("unwritable output: exit %d, %q", code, stderr)
	}
}

func TestBootROMsAreNotGames(t *testing.T) {
	tr, sc := newTree(t)
	tr.file("media/fat/games/Intellivision/boot0.rom")
	tr.file("media/fat/games/Intellivision/BOOT3.ROM")
	tr.file("media/fat/games/Intellivision/Astrosmash (1981).int")
	tr.file("media/fat/games/Intellivision/Space Spartans.rom")
	tr.zip("media/fat/games/Intellivision/Pack.zip", "x/boot1.rom", "x/Demo.rom")
	s, _ := Lookup("intellivision")
	got, _ := sc.Files(s, sc.Folders(s, true)[0])
	want := "/media/fat/games/Intellivision/Astrosmash (1981).int|/media/fat/games/Intellivision/Pack.zip/x/Demo.rom|/media/fat/games/Intellivision/Space Spartans.rom"
	if strings.Join(got, "|") != want {
		t.Errorf("got %v", got)
	}
}

// A change is a different time stamp, even an older one (a MiSTer without
// a clock starts in 1970).
func TestStampsCompareForEquality(t *testing.T) {
	root := t.TempDir()
	d := filepath.Join(root, "games", "NES")
	os.MkdirAll(d, 0o755)
	now := time.Now()
	os.Chtimes(d, now, now)
	src := SourcesWithStamps(root, "/games/NES\n", []string{"/games/NES/a.nes"})
	_, stamps, _ := strings.Cut(src, StampSep)
	if !StampsHold(root, stamps) {
		t.Fatal("unchanged folder seen as changed")
	}
	old := time.Unix(83, 0) // a write after a boot in 1970
	os.Chtimes(d, old, old)
	if StampsHold(root, stamps) {
		t.Fatal("folder changed with an older time stamp not seen")
	}
}

// The Amiga core writes ags_current into games/Amiga/shared while it
// plays: that folder is not stamped, or every Amiga game would rescan.
func TestCoreWrittenFoldersNotStamped(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "games", "Amiga", "shared"), 0o755)
	os.MkdirAll(filepath.Join(root, "games", "Amiga", "new"), 0o755)
	src := SourcesWithStamps(root, "/games/Amiga\n", []string{"/games/Amiga/a.adf"})
	if strings.Contains(src, "/shared") || !strings.Contains(src, "/games/Amiga/new") {
		t.Fatal(src)
	}
	_, stamps, _ := strings.Cut(src, StampSep)
	os.WriteFile(filepath.Join(root, "games", "Amiga", "shared", "ags_current"), []byte("x"), 0o644)
	if !StampsHold(root, stamps) {
		t.Fatal(StampChanged(root, stamps))
	}
}

// Lists stamped by an older samd hold /Amiga/shared: it no longer counts.
func TestOldSharedStampIgnored(t *testing.T) {
	root := t.TempDir()
	shared := filepath.Join(root, "games", "Amiga", "shared")
	os.MkdirAll(shared, 0o755)
	st, _ := os.Stat(shared)
	stamps := stampLine(st, "/games/Amiga/shared")
	os.WriteFile(filepath.Join(shared, "ags_current"), []byte("x"), 0o644)
	os.Chtimes(shared, time.Now().Add(time.Hour), time.Now().Add(time.Hour))
	if !StampsHold(root, stamps) {
		t.Fatal(StampChanged(root, stamps))
	}
}
