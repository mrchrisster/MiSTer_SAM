package video

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/picker"
)

const filesXML = `<?xml version="1.0" encoding="UTF-8"?>
<files>
  <file name="NES-Tetris_Tetrizoid.mp4" source="original"><size>100</size></file>
  <file name="NES-Tetris_Tetrizoid.thumbs/x.jpg" source="derivative"/>
  <file name="sub dir/Dr. Mario #1.MOV" source="original"/>
  <file name="640x480_videogame_commercials-mp4_meta.xml" source="metadata"/>
  <file name="notes.txt" source="original"/>
</files>`

func TestParseArchiveFiles(t *testing.T) {
	v, err := ParseArchiveFiles(strings.NewReader(filesXML), ArchiveItem)
	if err != nil {
		t.Fatal(err)
	}
	if len(v) != 2 {
		t.Fatalf("got %d videos: %+v", len(v), v)
	}
	if v[0].Name != "NES-Tetris_Tetrizoid.mp4" || v[0].URL != "https://archive.org/download/"+ArchiveItem+"/NES-Tetris_Tetrizoid.mp4" {
		t.Errorf("first: %+v", v[0])
	}
	if v[1].Name != "Dr. Mario #1.MOV" || v[1].URL != "https://archive.org/download/"+ArchiveItem+"/sub%20dir/Dr.%20Mario%20%231.MOV" {
		t.Errorf("second: %+v", v[1])
	}
	if _, err := ParseArchiveFiles(strings.NewReader("<files><file"), ArchiveItem); err == nil {
		t.Error("truncated listing parsed without error")
	}
}

func TestLocalVideos(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "nes"), 0o755)
	for _, n := range []string{"a.mp4", "nes/b.MKV", ".hidden.mp4", "c.wmv", "d.txt"} {
		os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644)
	}
	got := LocalVideos(dir)
	if len(got) != 2 || got[0].Name != "a.mp4" || got[1].Name != "b.MKV" || got[1].Path != filepath.Join(dir, "nes/b.MKV") {
		t.Fatalf("got %+v", got)
	}
	if LocalVideos(filepath.Join(dir, "missing")) != nil {
		t.Error("missing dir should give nothing")
	}
}

func TestTVCMatchesMP4Names(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "nes_tvc.json"), []byte(`{"NES-Tetris_Tetrizoid.avi": "Tetris", "NES-Paperboy.avi": "Paperboy"}`), 0o644)
	os.WriteFile(filepath.Join(dir, "snes_tvc.json"), []byte(`{"SNES-Super_Metroid.avi": "Super Metroid"}`), 0o644)
	os.WriteFile(filepath.Join(dir, "bad_tvc.json"), []byte(`{broken`), 0o644)
	tvc := LoadTVC(dir)
	if len(tvc) != 2 {
		t.Fatalf("cores: %v", tvc)
	}
	videos := []Video{{Name: "NES-Tetris_Tetrizoid.mp4"}, {Name: "snes-super_metroid.MP4"}, {Name: "Unknown.mp4"}}
	c := Commercials(videos, tvc)
	if len(c) != 2 || c[0].Core != "nes" || c[0].Title != "Tetris" || c[1].Core != "snes" || c[1].Title != "Super Metroid" {
		t.Fatalf("commercials: %+v", c)
	}
}

func TestShippedTVCFilesLoad(t *testing.T) {
	tvc := LoadTVC("../../../.MiSTer_SAM/tvc")
	if len(tvc["nes"]) == 0 || len(tvc["psx"]) == 0 {
		t.Fatalf("shipped tvc files did not load: %d cores", len(tvc))
	}
	if tvc["nes"]["nes-tetris_tetrizoid"] == "" {
		t.Error("nes tetris commercial missing")
	}
}

func TestFindGame(t *testing.T) {
	games := []string{
		"/media/fat/games/NES/Dr. Mario (USA).nes",
		"/media/fat/games/NES/Castlevania II - Simon's Quest (USA).nes",
		"/media/fat/games/NES/Tetris (USA).nes",
	}
	for title, want := range map[string]string{
		"dr. mario":                     games[0],
		"Castlevania II: Simon's Quest": games[1],
		"Simon's Quest":                 games[1],
		"Tetris":                        games[2],
		"Zelda":                         "",
	} {
		if got := FindGame(games, title); got != want {
			t.Errorf("%q: got %q want %q", title, got, want)
		}
	}
	if FindGame(nil, "Tetris") != "" {
		t.Error("empty list")
	}
	// the lists' grep alternatives: the first title that has a game
	if got := FindGame(games, `Zelda\|Tetris (U`); got != games[2] {
		t.Errorf("alternatives: got %q", got)
	}
}

// The MP4 collection names "... (1991) TVC.avi" as "... (1991) TV
// Commercial.mp4": both find the list's entry. Only its .mp4 files play.
func TestTVCKeyAndOnlyMP4(t *testing.T) {
	tvc := map[string]map[string]string{"gb": {tvcKey("Kirby's Dream Land for Nintendo Game Boy (1992) TVC.avi"): "Kirby"}}
	if c, g, ok := Lookup(tvc, "Kirby's Dream Land for Nintendo Game Boy (1992) TV Commercial.mp4"); !ok || c != "gb" || g != "Kirby" {
		t.Fatalf("got %q %q %v", c, g, ok)
	}
	v := OnlyMP4([]Video{{Name: "a.mp4"}, {Name: "b.avi"}, {Name: "c.MP4"}, {Name: "d.mkv"}})
	if len(v) != 2 || v[0].Name != "a.mp4" || v[1].Name != "c.MP4" {
		t.Fatalf("got %v", v)
	}
}

func TestFetchDownloadsCachesAndPrunes(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/missing.mp4" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte("video:" + r.URL.Path))
	}))
	defer srv.Close()
	dir := t.TempDir()
	f := Fetcher{Dir: dir, MaxTmp: 2}
	ctx := context.Background()
	p, err := f.Fetch(ctx, Video{Name: "a.mp4", URL: srv.URL + "/a.mp4"})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "video:/a.mp4" {
		t.Fatalf("content %q", b)
	}
	if _, err := f.Fetch(ctx, Video{Name: "a.mp4", URL: srv.URL + "/a.mp4"}); err != nil || hits.Load() != 1 {
		t.Fatalf("cached fetch: err=%v hits=%d", err, hits.Load())
	}
	old := time.Now().Add(-time.Hour)
	os.Chtimes(p, old, old)
	for _, n := range []string{"b.mp4", "c.mp4"} {
		if _, err := f.Fetch(ctx, Video{Name: n, URL: srv.URL + "/" + n}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Error("oldest download was not pruned")
	}
	if _, err := f.Fetch(ctx, Video{Name: "missing.mp4", URL: srv.URL + "/missing.mp4"}); err == nil {
		t.Error("404 gave no error")
	}
	if got, _ := f.Fetch(ctx, Video{Name: "x.mp4", Path: "/local/x.mp4"}); got != "/local/x.mp4" {
		t.Error("local path not returned as is")
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".part") || e.Name() == "missing.mp4" {
			t.Errorf("leftover %s", e.Name())
		}
	}
}

func TestFetchTruncatedDownloadLeavesNothing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		w.Write([]byte("short"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	f := Fetcher{Dir: dir}
	if _, err := f.Fetch(context.Background(), Video{Name: "t.mp4", URL: srv.URL + "/t.mp4"}); err == nil {
		t.Fatal("truncated download accepted")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("left %v", entries)
	}
}

func TestFetchKeepNeverPrunes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("v")) }))
	defer srv.Close()
	dir := t.TempDir()
	// MinFree 1: the space guard (space_test.go) is not what this checks.
	f := Fetcher{Dir: dir, Keep: true, MaxTmp: 1, MinFree: 1}
	for _, n := range []string{"a.mp4", "b.mp4", "c.mp4"} {
		f.Fetch(context.Background(), Video{Name: n, URL: srv.URL + "/" + n})
	}
	for _, n := range []string{"a.mp4", "b.mp4", "c.mp4"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Fatal(err)
		}
	}
}

type games struct{ n int }

func (g *games) Next() (picker.Pick, error) {
	g.n++
	return picker.Pick{Core: "snes", Path: "game"}, nil
}
func (g *games) NextOn(c string) (picker.Pick, error) { return picker.Pick{Core: c, Path: "game"}, nil }
func (g *games) Drop(string)                          {}
func (g *games) Exclude(string, string)               {}

func newPicker(freq string) (*Picker, *games, *[]string) {
	g := &games{}
	var fetched []string
	return &Picker{
		Inner:  g,
		Freq:   freq,
		Videos: []Video{{Name: "v.mp4", URL: "u"}},
		Cores:  []string{"nes", "snes"},
		Master: func(core string) []string {
			if core == "nes" {
				return []string{"/games/NES/Tetris (USA).nes"}
			}
			return nil
		},
		Fetch: func(_ context.Context, v Video) (string, error) {
			fetched = append(fetched, v.Name)
			if v.Name == "broken.mp4" {
				return "", os.ErrNotExist
			}
			return "/tmp/" + v.Name, nil
		},
		Rand: rand.New(rand.NewPCG(1, 2)),
		Log:  func(string, ...any) {},
	}, g, &fetched
}

func TestPickerAlternates(t *testing.T) {
	p, g, _ := newPicker("alternate")
	var seq []string
	for i := 0; i < 4; i++ {
		pk, _ := p.Next()
		if pk.Core == "" {
			seq = append(seq, "video")
		} else {
			seq = append(seq, "game")
		}
	}
	if strings.Join(seq, ",") != "video,game,video,game" || g.n != 2 {
		t.Fatalf("seq %v games %d", seq, g.n)
	}
}

func TestPickerOnlyVideos(t *testing.T) {
	p, g, _ := newPicker("only")
	for i := 0; i < 5; i++ {
		pk, _ := p.Next()
		if pk.Video != "/tmp/v.mp4" || pk.Core != "" {
			t.Fatalf("pick %+v", pk)
		}
	}
	if g.n != 0 {
		t.Fatal("games picked in only mode")
	}
}

func TestPickerCommercialPlaysItsGame(t *testing.T) {
	p, _, _ := newPicker("only")
	p.TVC = true
	p.Commercials = []Commercial{
		{Video: Video{Name: "SNES-Mario.mp4"}, Core: "snes", Title: "Mario"}, // no game in the list
		{Video: Video{Name: "PSX-Crash.mp4"}, Core: "psx", Title: "Crash"},   // core not enabled
		{Video: Video{Name: "NES-Tetris.mp4"}, Core: "nes", Title: "Tetris"},
	}
	for i := 0; i < 5; i++ {
		pk, _ := p.Next()
		if pk.Core != "nes" || pk.Path != "/games/NES/Tetris (USA).nes" || pk.Video != "/tmp/NES-Tetris.mp4" {
			t.Fatalf("pick %+v", pk)
		}
	}
}

func TestPickerNoMatchingCommercialPlaysPlainVideo(t *testing.T) {
	p, _, _ := newPicker("only")
	p.TVC = true
	p.Commercials = []Commercial{{Video: Video{Name: "SNES-Mario.mp4"}, Core: "snes", Title: "Mario"}}
	pk, _ := p.Next()
	if pk.Core != "" || pk.Video != "/tmp/v.mp4" {
		t.Fatalf("pick %+v", pk)
	}
}

func TestPickerFailedFetchFallsBackToGame(t *testing.T) {
	p, g, _ := newPicker("only")
	p.Videos = []Video{{Name: "broken.mp4", URL: "u"}}
	pk, err := p.Next()
	if err != nil || pk.Core != "snes" || pk.Video != "" || g.n != 1 {
		t.Fatalf("pick %+v err %v", pk, err)
	}
}

func TestPickerCoreFrequency(t *testing.T) {
	p, g, _ := newPicker("core")
	videos := 0
	for i := 0; i < 300; i++ {
		if pk, _ := p.Next(); pk.Core == "" {
			videos++
		}
	}
	// One turn in three (two cores plus videos).
	if videos < 70 || videos > 130 || g.n+videos != 300 {
		t.Fatalf("videos %d games %d", videos, g.n)
	}
}

func TestListingFallsBackAndCaches(t *testing.T) {
	// The handler runs on the server's goroutines: guard the counts.
	var mu sync.Mutex
	hits := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits[r.URL.Path]++
		mu.Unlock()
		switch r.URL.Path {
		case "/new/new_files.xml":
			w.Write([]byte(`<files><file name="only.txt"/></files>`))
		case "/old/old_files.xml":
			w.Write([]byte(`<files><file name="NES-Tetris.mp4"/><file name="x.txt"/></files>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	l := Listing{CacheDir: t.TempDir(), Base: srv.URL}
	for i := 0; i < 2; i++ {
		v, item, err := l.Videos(context.Background(), "gone", "new", "old")
		if err != nil || item != "old" || len(v) != 1 || v[0].URL != srv.URL+"/old/NES-Tetris.mp4" {
			t.Fatalf("v=%+v item=%s err=%v", v, item, err)
		}
	}
	mu.Lock()
	old, gone := hits["/old/old_files.xml"], hits["/gone/gone_files.xml"]
	mu.Unlock()
	if old != 1 || gone != 2 {
		t.Fatalf("hits old=%d gone=%d", old, gone)
	}
	if _, _, err := l.Videos(context.Background(), "gone"); err == nil {
		t.Fatal("no error when nothing is reachable")
	}
}

// A fresh install has SAM_Gamelists/<core>_tvc.txt (what the updater
// downloads), not the tvc/*.json files; both must work, the first dir wins.
func TestTVCFromInstalledLists(t *testing.T) {
	lists, extra := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(lists, "nes_tvc.txt"), []byte(`{"NES-Paperboy.avi": "Paperboy"}`), 0o644)
	os.WriteFile(filepath.Join(lists, "nes_gamelist.txt"), []byte("/media/fat/games/NES/a.nes\n"), 0o644)
	os.WriteFile(filepath.Join(extra, "nes_tvc.json"), []byte(`{"NES-Other.avi": "Other"}`), 0o644)
	os.WriteFile(filepath.Join(extra, "gb_tvc.json"), []byte(`{"GB-Tetris.avi": "Tetris"}`), 0o644)
	tvc := LoadTVC(lists, filepath.Join(lists, "missing"), extra)
	if len(tvc) != 2 || tvc["nes"]["nes-paperboy"] != "Paperboy" || tvc["gb"]["gb-tetris"] != "Tetris" {
		t.Fatalf("%v", tvc)
	}
}

func TestTooBigVideosSkipped(t *testing.T) {
	xml := `<files>
<file name="a.mp4" source="original"><width>640</width><height>480</height></file>
<file name="b.mp4" source="original"><width>1280</width><height>960</height></file>
<file name="c.mp4" source="original"></file>
</files>`
	v, err := ParseArchiveFiles(strings.NewReader(xml), "item")
	if err != nil || len(v) != 2 || v[0].Name != "a.mp4" || v[1].Name != "c.mp4" {
		t.Fatalf("%v %v", v, err)
	}
	p := &Picker{Videos: v, Commercials: []Commercial{{Video: v[1], Core: "nes"}}, Log: func(string, ...any) {}}
	p.Unplayable("/tmp/.SAM_tmp/SAMvideos/c.mp4")
	if len(p.Videos) != 1 || len(p.Commercials) != 0 {
		t.Fatalf("%v %v", p.Videos, p.Commercials)
	}
}

// On the device the same commercial came back again and again: one
// played lately waits while another can play.
func TestCommercialsDontRepeatSoon(t *testing.T) {
	p, _, fetched := newPicker("only")
	p.TVC = true
	for i := 0; i < 5; i++ {
		p.Commercials = append(p.Commercials, Commercial{Video: Video{Name: fmt.Sprintf("c%d.mp4", i), URL: "u"}, Core: "nes", Title: "Tetris"})
	}
	for i := 0; i < 10; i++ {
		p.Next()
	}
	for i := 0; i+5 <= len(*fetched); i += 5 {
		seen := map[string]bool{}
		for _, n := range (*fetched)[i : i+5] {
			if seen[n] {
				t.Fatalf("repeat within 5: %v", *fetched)
			}
			seen[n] = true
		}
	}
	if len(*fetched) != 10 {
		t.Fatalf("%v", *fetched)
	}
}

// The commercials lists name the old collection's .avi files and most of
// the new one is above 720p: both are listed, one per name, H.264 first.
func TestListingAllMergesCollections(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/new/new_files.xml":
			w.Write([]byte(`<files><file name="NES-Tetris.mp4" source="original"><width>640</width><height>480</height></file><file name="Big.mp4" source="original"><width>1280</width><height>960</height></file></files>`))
		case "/old/old_files.xml":
			w.Write([]byte(`<files><file name="NES-Tetris.avi" source="original"/><file name="Big.avi" source="original"/><file name="SNES-Mario.avi" source="original"/><file name="SNES-Mario.mp4" source="derivative"/></files>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	l := Listing{CacheDir: t.TempDir(), Base: srv.URL}
	v, from, err := l.All(context.Background(), "gone", "new", "old")
	if err != nil || len(v) != 3 || from["new"] != 1 || from["old"] != 2 {
		t.Fatalf("v=%+v from=%v err=%v", v, from, err)
	}
	names := map[string]bool{}
	for _, x := range v {
		names[x.Name] = true
	}
	if !names["NES-Tetris.mp4"] || !names["Big.avi"] || !names["SNES-Mario.avi"] {
		t.Fatalf("%+v", v)
	}
	if _, _, err := l.All(context.Background(), "gone"); err == nil {
		t.Fatal("no error when nothing is reachable")
	}
}

// Kids mode: a plain video plays only when Allow says so, also as the
// fallback when no commercial matches; with none allowed, a game plays.
func TestPickerAllowLimitsPlainVideos(t *testing.T) {
	p, g, _ := newPicker("only")
	p.Videos = []Video{{Name: "N64-Hexen.mp4"}, {Name: "NES-Tetris.mp4"}}
	p.Allow = func(v Video) bool { return v.Name == "NES-Tetris.mp4" }
	for i := 0; i < 10; i++ {
		if pk, _ := p.Next(); pk.Video != "/tmp/NES-Tetris.mp4" {
			t.Fatalf("pick %+v", pk)
		}
	}
	p.TVC = true
	p.Commercials = []Commercial{{Video: Video{Name: "N64-Hexen.mp4"}, Core: "nes", Title: "Hexen"}}
	p.Allow = func(Video) bool { return false }
	if pk, _ := p.Next(); pk.Video != "" || pk.Core != "snes" || g.n != 1 {
		t.Fatalf("no video allowed, yet %+v", pk)
	}
}

// Commercials mode, alternate: a commercial and its game, then the next
// commercial, never a second game after a commercial's (Christoph,
// 2026-12-10: Ken Griffey's commercial, its game, then Galaga '90). While
// none is downloaded yet, a game plays and the commercial comes after it.
func TestPickerCommercialsAlternateWithTheirGames(t *testing.T) {
	p, g, _ := newPicker("alternate")
	p.TVC = true
	p.Commercials = []Commercial{{Video: Video{Name: "NES-Tetris.mp4"}, Core: "nes", Title: "Tetris"}}
	for i := 0; i < 6; i++ {
		pk, _ := p.Next()
		if pk.Core != "nes" || pk.Video != "/tmp/NES-Tetris.mp4" {
			t.Fatalf("pick %d: %+v (games in between: %d)", i, pk, g.n)
		}
	}
	if g.n != 0 {
		t.Fatalf("%d other games between commercials", g.n)
	}
	here := false
	p.Cached = func(v Video) (string, bool) { return "/tmp/" + v.Name, here }
	p.Prefetch = func(Video) { here = true }
	if pk, _ := p.Next(); pk.Video != "" || g.n != 1 {
		t.Fatalf("not downloaded yet, want a game: %+v", pk)
	}
	if pk, _ := p.Next(); pk.Video != "/tmp/NES-Tetris.mp4" || g.n != 1 {
		t.Fatalf("downloaded, want the commercial: %+v", pk)
	}
}

// Christoph, 2026-12-10: only N64 played. A pick over every commercial
// favours the system with the most; the systems take turns instead, each
// once a round, and the next commercial downloads while one plays.
func TestCommercialsRotateSystems(t *testing.T) {
	p, _, _ := newPicker("alternate")
	p.TVC = true
	p.Cores = []string{"n64", "nes", "snes"}
	p.Master = func(core string) []string { return []string{"/games/" + core + "/Game (USA).rom"} }
	for i := 0; i < 30; i++ {
		p.Commercials = append(p.Commercials, Commercial{Video: Video{Name: fmt.Sprintf("N64-%d.mp4", i)}, Core: "n64", Title: "Game"})
	}
	p.Commercials = append(p.Commercials,
		Commercial{Video: Video{Name: "NES-1.mp4"}, Core: "nes", Title: "Game"},
		Commercial{Video: Video{Name: "SNES-1.mp4"}, Core: "snes", Title: "Game"},
		Commercial{Video: Video{Name: "PSX-1.mp4"}, Core: "psx", Title: "Game"}) // core not enabled
	here := map[string]bool{}
	var queued []string
	p.Cached = func(v Video) (string, bool) { return "/tmp/" + v.Name, here[v.Name] }
	p.Prefetch = func(v Video) { here[v.Name] = true; queued = append(queued, v.Name) }
	var systems []string
	games := 0
	for len(systems) < 9 {
		pk, _ := p.Next()
		if pk.Video == "" {
			games++
			continue
		}
		systems = append(systems, pk.Core)
	}
	for r := 0; r < 9; r += 3 {
		seen := map[string]bool{}
		for _, s := range systems[r : r+3] {
			seen[s] = true
		}
		if len(seen) != 3 {
			t.Fatalf("round %d not one of each system: %v", r/3, systems)
		}
	}
	if games != 1 {
		t.Errorf("%d games while waiting for downloads, want only the first (the next one downloads ahead): %v", games, queued)
	}
}

// Christoph, 2026-12-10: next pressed during a commercial's game played
// another game, the next commercial still downloading. One already here
// (not the one just shown) plays instead; with none, a game.
func TestCommercialWhileNextDownloads(t *testing.T) {
	p, g, _ := newPicker("alternate")
	p.TVC = true
	p.Cores = []string{"nes", "snes", "psx"}
	p.Master = func(core string) []string { return []string{"/games/" + core + "/Game (USA).rom"} }
	p.Commercials = []Commercial{
		{Video: Video{Name: "NES-1.mp4"}, Core: "nes", Title: "Game"},
		{Video: Video{Name: "SNES-1.mp4"}, Core: "snes", Title: "Game"},
		{Video: Video{Name: "PSX-1.mp4"}, Core: "psx", Title: "Game"},
	}
	here := map[string]bool{}
	p.Cached = func(v Video) (string, bool) { return "/tmp/" + v.Name, here[v.Name] }
	p.Prefetch = func(Video) {} // downloads never finish
	// Nothing here: a game.
	if pk, _ := p.Next(); pk.Video != "" || g.n != 1 {
		t.Fatalf("nothing downloaded, want a game: %+v", pk)
	}
	// One here (from before): it plays though another is queued.
	here["PSX-1.mp4"] = true
	pk, _ := p.Next()
	if pk.Video != "/tmp/PSX-1.mp4" || pk.Core != "psx" || g.n != 1 {
		t.Fatalf("want the commercial already here: %+v", pk)
	}
	// Only the one just shown is here: not again, a game.
	if pk, _ := p.Next(); pk.Video != "" || g.n != 2 {
		t.Fatalf("the same commercial twice running: %+v", pk)
	}
}

// Christoph's 640x480 MP4 item (2026-12-10) comes first: its MP4 wins over
// the AVI of the same name, and the AVIs it does not have yet (PSX, N64)
// still play.
func TestListingNewMP4ItemFirst(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/"+ArchiveItem+"_files.xml"):
			w.Write([]byte(`<files><file name="N64-Mario Party 3.mp4" source="original"><width>640</width><height>480</height></file></files>`))
		case strings.HasSuffix(r.URL.Path, "/"+ArchiveOldMP4Item+"_files.xml"):
			w.Write([]byte(`<files><file name="PSX-Big.mp4" source="original"><width>1280</width><height>960</height></file></files>`))
		case strings.HasSuffix(r.URL.Path, "/"+ArchiveFallbackItem+"_files.xml"):
			w.Write([]byte(`<files><file name="N64-Mario Party 3.avi" source="original"/><file name="PSX-Big.avi" source="original"/></files>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	l := Listing{CacheDir: t.TempDir(), Base: srv.URL}
	v, _, err := l.All(t.Context(), ArchiveItem, ArchiveOldMP4Item, ArchiveFallbackItem)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, x := range v {
		names = append(names, x.Name)
	}
	if strings.Join(names, ",") != "N64-Mario Party 3.mp4,PSX-Big.avi" || !strings.Contains(v[0].URL, ArchiveItem+"/") {
		t.Fatalf("%v %v", names, v[0].URL)
	}
}

// Upcoming names the queued commercial once it is downloaded, and it is
// what the next pick plays; nothing while it downloads.
func TestPickerUpcomingCommercial(t *testing.T) {
	p, _, _ := newPicker("alternate")
	p.TVC = true
	p.Cores = []string{"nes", "snes"}
	p.Master = func(core string) []string { return []string{"/games/" + core + "/Game (USA).rom"} }
	p.Commercials = []Commercial{
		{Video: Video{Name: "NES-1.mp4"}, Core: "nes", Title: "Game"},
		{Video: Video{Name: "SNES-1.mp4"}, Core: "snes", Title: "Game"},
	}
	here := map[string]bool{}
	p.Cached = func(v Video) (string, bool) { return "/tmp/" + v.Name, here[v.Name] }
	p.Prefetch = func(Video) {}
	if _, ok := p.Upcoming(); ok {
		t.Fatal("upcoming before anything is queued")
	}
	p.Next() // queues one, not downloaded: a game
	if _, ok := p.Upcoming(); ok {
		t.Fatal("upcoming while it downloads")
	}
	here["NES-1.mp4"], here["SNES-1.mp4"] = true, true
	for i := 0; i < 4; i++ {
		up, ok := p.Upcoming()
		if !ok {
			t.Fatalf("turn %d: nothing upcoming", i)
		}
		pk, _ := p.Next()
		if pk.Video != up.Video || pk.Core != up.VideoCore || pk.VideoGame != up.VideoGame {
			t.Fatalf("turn %d: upcoming %+v, picked %+v", i, up, pk)
		}
	}
	p.Freq = "only"
	if _, ok := p.Upcoming(); ok {
		t.Fatal("upcoming outside alternate")
	}
}

// Two commercials download ahead, of different systems; one given up on
// (maxWaits turns) has its download stopped so another can start; a
// stand-in is never one of the recent ones (Christoph, 2026-12-12: the
// same few played while one download crawled).
func TestCommercialsDownloadAheadAndUnstick(t *testing.T) {
	p, g, _ := newPicker("alternate")
	p.TVC = true
	p.Cores = []string{"nes", "snes", "n64"}
	p.Master = func(core string) []string { return []string{"/games/" + core + "/Game (USA).rom"} }
	for _, c := range []string{"nes", "snes", "n64"} {
		for i := 0; i < 3; i++ {
			p.Commercials = append(p.Commercials, Commercial{Video: Video{Name: fmt.Sprintf("%s-%d.mp4", c, i)}, Core: c, Title: "Game"})
		}
	}
	here := map[string]bool{}
	downloading := map[string]bool{}
	var cancelled []string
	p.Cached = func(v Video) (string, bool) { return "/tmp/" + v.Name, here[v.Name] }
	p.Prefetch = func(v Video) { downloading[v.Name] = true } // never finish
	p.CancelFetch = func(v Video) { cancelled = append(cancelled, v.Name); delete(downloading, v.Name) }
	if pk, _ := p.Next(); pk.Video != "" {
		t.Fatalf("nothing here yet, want a game: %+v", pk)
	}
	if len(downloading) != 2 {
		t.Fatalf("downloading %v, want two ahead", downloading)
	}
	sys := map[string]bool{}
	for n := range downloading {
		sys[strings.SplitN(n, "-", 2)[0]] = true
	}
	if len(sys) != 2 {
		t.Fatalf("the two ahead are of one system: %v", downloading)
	}
	q := p.queued.Video.Name
	for i := 0; i < maxWaits+1; i++ {
		p.Next()
	}
	if len(cancelled) == 0 || cancelled[0] != q {
		t.Fatalf("the given-up %s was not stopped: %v", q, cancelled)
	}
	// A stand-in from the recent ones never plays: only recent ones here.
	for n := range downloading {
		here[n] = true
	}
	pk, _ := p.Next()
	if pk.Video == "" {
		t.Fatal("a downloaded commercial did not play")
	}
	for k := range here {
		delete(here, k)
	}
	// snes-0 played lately but not last: it is here, yet must not stand in.
	p.remember("snes-0.mp4")
	p.remember("n64-0.mp4")
	here["snes-0.mp4"] = true
	p.queued = &Commercial{Video: Video{Name: "nes-9.mp4"}, Core: "nes", Title: "Game"}
	p.Commercials = append(p.Commercials, *p.queued)
	before := g.n
	for i := 0; i < 2; i++ {
		if pk, _ := p.Next(); pk.Video == "/tmp/snes-0.mp4" {
			t.Fatalf("a recent commercial played again as a stand-in: %+v", pk)
		}
	}
	if g.n == before {
		t.Fatal("no game while the queued one downloads")
	}
}

// Background downloads: at most MaxDownloads at once, and Cancel stops
// one (its slot frees, no file is left).
func TestPrefetchSlotsAndCancel(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("x"))
		w.(http.Flusher).Flush()
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(block)
	dir := t.TempDir()
	f := NewFetcher(dir, false, nil)
	vids := []Video{{Name: "a.mp4", URL: srv.URL + "/a"}, {Name: "b.mp4", URL: srv.URL + "/b"}, {Name: "c.mp4", URL: srv.URL + "/c"}}
	for _, v := range vids {
		f.Prefetch(v)
	}
	if n := f.downloading(); n != MaxDownloads {
		t.Fatalf("%d downloads, want %d", n, MaxDownloads)
	}
	f.Cancel(vids[0])
	for i := 0; i < 200 && f.downloading() == MaxDownloads; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if n := f.downloading(); n != MaxDownloads-1 {
		t.Fatalf("cancel did not free the slot: %d running", n)
	}
	if _, ok := f.Cached(vids[0]); ok {
		t.Fatal("a cancelled download left its file")
	}
	f.Prefetch(vids[2])
	if n := f.downloading(); n != MaxDownloads {
		t.Fatalf("the freed slot was not taken: %d", n)
	}
	f.Cancel(vids[1])
	f.Cancel(vids[2])
}

// With norepeat on, systems with only 1-2 commercials play them once and step
// aside until every matching commercial across all systems has played once.
func TestCommercialsNorepeatSkipsExhaustedSystems(t *testing.T) {
	p, _, _ := newPicker("alternate")
	p.TVC = true
	p.Norepeat = true
	p.Cores = []string{"n64", "sms", "saturn"}
	p.Master = func(core string) []string { return []string{"/games/" + core + "/Game (USA).rom"} }
	for i := 0; i < 30; i++ {
		p.Commercials = append(p.Commercials, Commercial{Video: Video{Name: fmt.Sprintf("N64-%d.mp4", i)}, Core: "n64", Title: "Game"})
	}
	p.Commercials = append(p.Commercials,
		Commercial{Video: Video{Name: "SMS-1.mp4"}, Core: "sms", Title: "Game"},
		Commercial{Video: Video{Name: "Saturn-1.mp4"}, Core: "saturn", Title: "Game"},
		Commercial{Video: Video{Name: "Saturn-2.mp4"}, Core: "saturn", Title: "Game"})
	here := map[string]bool{}
	for _, c := range p.Commercials {
		here[c.Video.Name] = true
	}
	p.Cached = func(v Video) (string, bool) { return "/tmp/" + v.Name, here[v.Name] }
	p.Prefetch = func(Video) {}

	seen := map[string]int{}
	var firstThree []string
	for len(seen) < 33 {
		pk, err := p.Next()
		if err != nil || pk.Video == "" {
			t.Fatalf("pick failed at %d: %+v %v", len(seen), pk, err)
		}
		if len(firstThree) < 3 {
			firstThree = append(firstThree, pk.Core)
		}
		if seen[pk.Video] > 0 {
			t.Fatalf("repeated %s after only %d/33 commercials", pk.Video, len(seen))
		}
		seen[pk.Video]++
	}
	// First round still rotates across all three systems.
	round1 := map[string]bool{}
	for _, c := range firstThree {
		round1[c] = true
	}
	if len(round1) != 3 {
		t.Fatalf("first round did not rotate all systems: %v", firstThree)
	}
	// After all 33 played, pick 34 starts a fresh cycle cleanly.
	pk, err := p.Next()
	if err != nil || pk.Video == "" {
		t.Fatalf("pick 34 after full cycle: %+v %v", pk, err)
	}
}

// Played commercial history persists to disk (across samd restarts) and
// remembers more than recentMax (20) commercials when norepeat is on.
func TestRecentPersistsAcrossReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "played_videos.json")
	makePicker := func() *Picker {
		p, _, _ := newPicker("only")
		p.TVC = true
		p.Norepeat = true
		p.Recent = LoadRecent(path)
		p.Cores = []string{"nes"}
		p.Master = func(string) []string { return []string{"/games/NES/Game (USA).nes"} }
		for i := 0; i < 30; i++ {
			p.Commercials = append(p.Commercials, Commercial{Video: Video{Name: fmt.Sprintf("NES-%02d.mp4", i)}, Core: "nes", Title: "Game"})
		}
		return p
	}
	first := map[string]bool{}
	p1 := makePicker()
	for i := 0; i < 25; i++ {
		pk, _ := p1.Next()
		if first[pk.Video] {
			t.Fatalf("repeat %s in first 25", pk.Video)
		}
		first[pk.Video] = true
	}
	// Fresh picker loaded from disk must play the remaining 5 before repeating any of the first 25.
	p2 := makePicker()
	for i := 0; i < 5; i++ {
		pk, _ := p2.Next()
		if first[pk.Video] {
			t.Fatalf("replayed %s from before restart while 5 unplayed commercials remained", pk.Video)
		}
		first[pk.Video] = true
	}
	if len(first) != 30 {
		t.Fatalf("expected all 30 unique commercials, got %d", len(first))
	}
}

// Commercials mode downloads the first commercial directly (bounded by
// FirstWait) so a session opens with a commercial rather than a game, while
// failing fast or timing out cleanly to a game if the network is unavailable.
func TestCommercialStartsWithCommercial(t *testing.T) {
	p, g, _ := newPicker("alternate")
	p.TVC = true
	p.FirstWait = time.Second
	p.Cores = []string{"nes"}
	p.Master = func(string) []string { return []string{"/games/NES/Game (USA).nes"} }
	p.Commercials = []Commercial{{Video: Video{Name: "NES-1.mp4"}, Core: "nes", Title: "Game"}}
	p.Cached = func(Video) (string, bool) { return "", false }
	p.Prefetch = func(Video) {}
	p.Fetch = func(ctx context.Context, v Video) (string, error) {
		time.Sleep(30 * time.Millisecond)
		return "/tmp/" + v.Name, nil
	}
	pk, err := p.Next()
	if err != nil || pk.Video != "/tmp/NES-1.mp4" || g.n != 0 {
		t.Fatalf("expected first pick to be the commercial, got %+v games=%d err=%v", pk, g.n, err)
	}

	// Slow download past FirstWait falls back to a game instead of stalling forever.
	p2, g2, _ := newPicker("alternate")
	p2.TVC = true
	p2.FirstWait = 80 * time.Millisecond
	p2.Cores = []string{"nes"}
	p2.Master = func(string) []string { return []string{"/games/NES/Game (USA).nes"} }
	p2.Commercials = []Commercial{{Video: Video{Name: "NES-Slow.mp4"}, Core: "nes", Title: "Game"}}
	p2.Cached = func(Video) (string, bool) { return "", false }
	p2.Prefetch = func(Video) {}
	p2.Fetch = func(ctx context.Context, v Video) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}
	pk2, err := p2.Next()
	if err != nil || pk2.Video != "" || g2.n != 1 {
		t.Fatalf("expected fallback to a game after FirstWait, got %+v games=%d err=%v", pk2, g2.n, err)
	}

	// If a locally saved unplayed commercial already exists (e.g. in samvideo_path
	// via ExtraDir or /tmp cache), play it immediately without waiting on Fetch.
	tmpDir := t.TempDir()
	localDir := t.TempDir()
	localFile := filepath.Join(localDir, "SNES-Local.mp4")
	if err := os.WriteFile(localFile, []byte("mp4data"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := NewFetcher(tmpDir, false, nil)
	f.ExtraDir = localDir
	p3, g3, _ := newPicker("alternate")
	p3.TVC = true
	p3.FirstWait = time.Second
	p3.Cores = []string{"nes", "snes"}
	p3.Master = func(core string) []string { return []string{"/games/" + core + "/Game (USA).rom"} }
	p3.Commercials = []Commercial{
		{Video: Video{Name: "NES-Remote.mp4", URL: "http://127.0.0.1:1/nes"}, Core: "nes", Title: "Game"},
		{Video: Video{Name: "SNES-Local.mp4", URL: "http://127.0.0.1:1/snes"}, Core: "snes", Title: "Game"},
	}
	p3.Cached = f.Cached
	p3.Prefetch = func(Video) {}
	fetchCalled := false
	p3.Fetch = func(ctx context.Context, v Video) (string, error) {
		fetchCalled = true
		return "", context.DeadlineExceeded
	}
	pk3, err := p3.Next()
	if err != nil || pk3.Video != localFile || pk3.Core != "snes" || pk3.VideoCore != "snes" || pk3.VideoGame != "Game" || g3.n != 0 || fetchCalled {
		t.Fatalf("expected instant local commercial without Fetch, got %+v games=%d fetchCalled=%v err=%v", pk3, g3.n, fetchCalled, err)
	}
}

// Startup commercial picking must be lazy per system (not calling Master on
// every enabled core up front) and prefer locally cached commercials first.
func TestCommercialStartupLazyAndLocalFirst(t *testing.T) {
	p, _, _ := newPicker("alternate")
	p.TVC = true
	p.Norepeat = true
	loaded := map[string]int{}
	var cores []string
	here := map[string]bool{}
	for i := 0; i < 15; i++ {
		c := fmt.Sprintf("sys%02d", i)
		cores = append(cores, c)
		for j := 0; j < 5; j++ {
			name := fmt.Sprintf("%s-%d.mp4", c, j)
			p.Commercials = append(p.Commercials, Commercial{Video: Video{Name: name}, Core: c, Title: "Game"})
			if j == 0 {
				here[name] = true
			}
		}
	}
	p.Cores = cores
	p.Master = func(core string) []string {
		loaded[core]++
		return []string{"/games/" + core + "/Game (USA).rom"}
	}
	p.Cached = func(v Video) (string, bool) { return "/local/" + v.Name, here[v.Name] }
	p.Prefetch = func(Video) {}

	pk, err := p.Next()
	if err != nil || !strings.HasPrefix(pk.Video, "/local/") || !strings.HasSuffix(pk.Video, "-0.mp4") {
		t.Fatalf("expected locally cached commercial immediately, got %+v err=%v", pk, err)
	}
	// Only the picked system + up to 2 lookahead systems should have Master called,
	// never all 15 enabled systems.
	if len(loaded) > 3 {
		t.Fatalf("Master called for %d/15 systems on first pick (expected <= 3): %v", len(loaded), loaded)
	}
}

// With AsyncPrefetch enabled, the first pick prefers a system that already has
// a cached commercial and returns immediately without waiting for lookahead
// systems' Master scans to complete.
func TestCommercialAsyncPrefetchAndCachedSystemFirst(t *testing.T) {
	p, _, _ := newPicker("alternate")
	p.TVC = true
	p.Norepeat = true
	p.AsyncPrefetch = true
	p.FirstWait = time.Second
	block := make(chan struct{})
	defer close(block)
	var cores []string
	for i := 0; i < 10; i++ {
		c := fmt.Sprintf("sys%02d", i)
		cores = append(cores, c)
		p.Commercials = append(p.Commercials, Commercial{Video: Video{Name: c + "-0.mp4"}, Core: c, Title: "Game"})
	}
	p.Cores = cores
	// Only sys07 has a cached commercial; all other systems' Master scans block.
	p.Cached = func(v Video) (string, bool) {
		if v.Name == "sys07-0.mp4" {
			return "/local/sys07-0.mp4", true
		}
		return "", false
	}
	p.Master = func(core string) []string {
		if core != "sys07" {
			<-block
		}
		return []string{"/games/" + core + "/Game (USA).rom"}
	}
	p.Prefetch = func(Video) {}

	done := make(chan picker.Pick, 1)
	go func() {
		pk, _ := p.Next()
		done <- pk
	}()
	select {
	case pk := <-done:
		if pk.Core != "sys07" || pk.Video != "/local/sys07-0.mp4" {
			t.Fatalf("expected cached sys07 commercial immediately, got %+v", pk)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("first pick blocked on remote system Master scans")
	}
}

// Under norepeat, if the only unplayed commercials belong to cores with no
// matching ROMs on disk, choose must fall back and wrap around to played ones.
func TestCommercialNorepeatWrapWithUnmatchedUnplayed(t *testing.T) {
	p, _, _ := newPicker("alternate")
	p.TVC = true
	p.Norepeat = true
	p.Cores = []string{"cdi", "snes"}
	p.Commercials = []Commercial{
		{Video: Video{Name: "cdi-missing.mp4"}, Core: "cdi", Title: "Not Installed"},
		{Video: Video{Name: "snes-mario.mp4"}, Core: "snes", Title: "Super Mario World"},
	}
	p.Master = func(core string) []string {
		if core == "snes" {
			return []string{"/games/SNES/Super Mario World (USA).sfc"}
		}
		return nil
	}
	p.Fetch = func(_ context.Context, v Video) (string, error) { return "/cache/" + v.Name, nil }

	for turn := 1; turn <= 3; turn++ {
		pk, err := p.Next()
		if err != nil || pk.Core != "snes" || pk.Video != "/cache/snes-mario.mp4" {
			t.Fatalf("turn %d: expected snes commercial wraparound, got %+v err=%v", turn, pk, err)
		}
	}
}

func TestDisplayGameAndCleanTitle(t *testing.T) {
	// Matched ROM wins over raw grep alternatives in commercials mode.
	rawSMS := `Out Run (W\|Hang-On (U\|cle World (U\|Monopoly (U\Rocky\Town (W`
	if got := DisplayGame(rawSMS, "/media/fat/games/SMS/Out Run (World).sms"); got != "Out Run" {
		t.Fatalf("matched SMS: got %q, want %q", got, "Out Run")
	}
	if got := DisplayGame(`(WORLD\|(USA`, "/media/fat/games/GB/Tetris (World).gb"); got != "Tetris" {
		t.Fatalf("matched generic GB: got %q, want %q", got, "Tetris")
	}
	// Without a matched ROM (e.g. commercials-only), grep syntax is stripped.
	cases := []struct {
		raw, want string
	}{
		{rawSMS, "Out Run, Hang-On, Monopoly & more"},
		{`(WORLD\|(USA`, ""},
		{`Bagman.mra\|Bagman (`, "Bagman"},
		{`Dig Dug (Rev 2)\|Dig Dug (Atari, rev 2)\|Dig Dug.mra`, "Dig Dug"},
		{`Stargate.mra`, "Stargate"},
		{`Crash 'n Burn\|Alone in the Dark\|MegaRace`, "Crash 'n Burn, Alone in the Dark, MegaRace"},
		{`H.E.R.O.`, "H.E.R.O."},
		{`Mario Party 3`, "Mario Party 3"},
	}
	for _, tc := range cases {
		if got := CleanTitle(tc.raw); got != tc.want {
			t.Errorf("CleanTitle(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}
