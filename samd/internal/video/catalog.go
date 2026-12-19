package video

import (
	"encoding/json"
	"encoding/xml"
	"io"
	"math/rand/v2"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// ArchiveItem is the commercials collection on archive.org: every
// commercial re-encoded by Christoph to 640x480 H.264 MP4 (2026-12-10),
// which the H264 core decodes itself. The older items fill in the names it
// lacks (listing.go's All: an MP4 always wins over an AVI of the same
// name): ArchiveOldMP4Item (H.264, mostly 1280x960, above the core's 720p)
// and ArchiveFallbackItem (XviD AVIs, decoded on the ARM).
const (
	ArchiveItem         = "640x480-retro-game-commercials"
	ArchiveOldMP4Item   = "640x480_videogame_commercials-mp4"
	ArchiveFallbackItem = "640x480_videogame_commercials"
)

// Video is one playable file.
type Video struct {
	Name string // file name
	URL  string // archive.org download URL, or empty for a local file
	Path string // local path, if already on the card or in /tmp
	Size int64  // bytes, from archive.org's listing; 0 unknown
}

// playable are the containers the H264 core's player opens. H.264 plays on
// the core; the older collection's .avi files (XviD / MPEG-4 Part 2,
// 640x480) are decoded on the ARM, about half a CPU core on the MiSTer.
var playable = map[string]bool{".mp4": true, ".m4v": true, ".mov": true, ".mkv": true, ".avi": true}

// ParseArchiveFiles reads an item's _files.xml and returns its playable
// originals as download URLs.
func ParseArchiveFiles(r io.Reader, item string) ([]Video, error) {
	var doc struct {
		Files []struct {
			Name   string `xml:"name,attr"`
			Source string `xml:"source,attr"`
			Width  int    `xml:"width"`
			Height int    `xml:"height"`
			Size   int64  `xml:"size"`
		} `xml:"file"`
	}
	if err := xml.NewDecoder(r).Decode(&doc); err != nil {
		return nil, err
	}
	var out []Video
	for _, f := range doc.Files {
		if f.Source == "derivative" || f.Source == "metadata" || !playable[strings.ToLower(path.Ext(f.Name))] || !Fits(f.Width, f.Height) {
			continue
		}
		u := "https://archive.org/download/" + item + "/" + escapePath(f.Name)
		out = append(out, Video{Name: path.Base(f.Name), URL: u, Size: f.Size})
	}
	return out, nil
}

// The H264 core's player plays at most 720p ("1280x960 is larger than
// 720p"); some files in the 640x480 collection are not 640x480.
const maxW, maxH = 1280, 720

// Fits reports whether a video of w x h can play; 0 is unknown and fits.
func Fits(w, h int) bool {
	if w < h {
		w, h = h, w // portrait
	}
	return w <= maxW && h <= maxH
}

func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

// LocalVideos lists playable files in dir (samvideo_source=local).
func LocalVideos(dir string) []Video {
	var out []Video
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !strings.HasPrefix(d.Name(), ".") && playable[strings.ToLower(filepath.Ext(p))] {
			out = append(out, Video{Name: d.Name(), Path: p})
		}
		return nil
	})
	return out
}

func stem(name string) string { return strings.TrimSuffix(name, path.Ext(name)) }

// OnlyMP4 keeps the .mp4 files: the archive.org source plays the MP4
// collection's H.264 files only, never another container.
func OnlyMP4(v []Video) []Video {
	out := v[:0:0]
	for _, x := range v {
		if strings.EqualFold(path.Ext(x.Name), ".mp4") {
			out = append(out, x)
		}
	}
	return out
}

// tvcKey is how a video's name is matched against the commercial lists:
// without extension, case ignored, and "TV Commercial" read as "TVC" (the
// MP4 collection renamed "... (1991) TVC.avi" to "... (1991) TV
// Commercial.mp4").
func tvcKey(name string) string {
	return strings.ReplaceAll(strings.ToLower(stem(name)), "tv commercial", "tvc")
}

// Commercial is a TV commercial and the game it advertises.
type Commercial struct {
	Video Video
	Core  string
	Title string
}

// LoadTVC reads SAM's commercial lists (commercial file name to game
// title): <core>_tvc.txt in SAM_Gamelists, which the updater installs, or
// <core>_tvc.json. Both hold the same JSON. For a core found in several
// dirs the first wins. Keys are matched without their extension, so the
// .avi names in the files match the MP4 collection's names.
func LoadTVC(dirs ...string) map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, dir := range dirs {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			n := e.Name()
			core := strings.TrimSuffix(strings.TrimSuffix(n, "_tvc.json"), "_tvc.txt")
			if core == n || core == "" || out[core] != nil {
				continue
			}
			b, err := os.ReadFile(filepath.Join(dir, n))
			if err != nil {
				continue
			}
			var m map[string]string
			if json.Unmarshal(b, &m) != nil {
				continue
			}
			out[core] = map[string]string{}
			for k, v := range m {
				out[core][tvcKey(k)] = v
			}
		}
	}
	return out
}

// Commercials pairs the available videos with the tvc mapping.
func Commercials(videos []Video, tvc map[string]map[string]string) []Commercial {
	var out []Commercial
	for _, v := range videos {
		key := tvcKey(v.Name)
		for core, m := range tvc {
			if title, ok := m[key]; ok {
				out = append(out, Commercial{Video: v, Core: core, Title: title})
				break
			}
		}
	}
	return out
}

// Lookup finds a video in the commercial lists: the core and game title
// it advertises. Cores are tried in name order, so a video two lists
// name (GB in sgb_tvc and gb_tvc) always gets the same answer.
func Lookup(tvc map[string]map[string]string, name string) (core, title string, ok bool) {
	key := tvcKey(name)
	cs := make([]string, 0, len(tvc))
	for c := range tvc {
		cs = append(cs, c)
	}
	sort.Strings(cs)
	for _, c := range cs {
		if t, found := tvc[c][key]; found {
			return c, t, true
		}
	}
	return "", "", false
}

// FindGame returns the first game in a core's list whose file name
// contains the title, ignoring case and treating ":" as "-" (file names
// can't hold a colon). A title may name several games as the lists'
// grep alternatives, "Joust\|Space Invaders": the first that has a game wins.
func FindGame(games []string, title string) string {
	for _, t := range strings.Split(title, `\|`) {
		if t = strings.TrimSpace(t); t == "" {
			continue
		}
		if g := findGame(games, t); g != "" {
			return g
		}
	}
	return ""
}

func findGame(games []string, title string) string {
	want := strings.ToLower(strings.ReplaceAll(title, ":", " -"))
	plain := strings.ToLower(title)
	for _, g := range games {
		base := strings.ToLower(path.Base(g))
		if strings.Contains(base, want) || strings.Contains(base, plain) {
			return g
		}
	}
	return ""
}

// DisplayGame returns a clean human-readable game name for a commercial:
// the matched ROM's title when a game was matched on disk, otherwise the
// cleaned commercial list title without grep/regex syntax.
func DisplayGame(title, matchedPath string) string {
	if matchedPath != "" {
		if g := cleanRomName(matchedPath); g != "" {
			return g
		}
	}
	return CleanTitle(title)
}

func cleanRomName(p string) string {
	base := path.Base(p)
	if base == "" || base == "." || base == "/" {
		return ""
	}
	if ext := path.Ext(base); ext != "" {
		base = strings.TrimSuffix(base, ext)
	}
	base = strings.TrimSpace(base)
	if i := strings.IndexAny(base, "(["); i > 0 {
		base = strings.TrimSpace(base[:i])
	}
	return base
}

var romExts = map[string]bool{
	".mra": true, ".mgl": true, ".car": true, ".nes": true, ".fds": true,
	".sfc": true, ".smc": true, ".gb": true, ".gbc": true, ".gba": true,
	".sms": true, ".gg": true, ".md": true, ".gen": true, ".32x": true,
	".bin": true, ".rom": true, ".chd": true, ".cue": true, ".iso": true,
	".z64": true, ".n64": true, ".v64": true, ".pce": true, ".sgx": true,
	".a26": true, ".a52": true, ".a78": true, ".lnx": true, ".jag": true,
	".j64": true, ".neo": true, ".zip": true,
}

// CleanTitle turns a commercial list's grep-style title pattern (such as
// "Out Run (W\|Hang-On (U\|cle World (U\|Monopoly (U\Rocky\Town (W" or
// "(WORLD\|(USA" or "Donkey Kong (US\|Donkey Kong.mra") into a readable
// display title without regex syntax, truncated tags, or file extensions.
func CleanTitle(raw string) string {
	parts := strings.FieldsFunc(strings.ReplaceAll(raw, `\|`, "\x00"), func(r rune) bool {
		return r == '\x00' || r == '\\' || r == '|'
	})
	var names []string
	seen := map[string]bool{}
	for _, p := range parts {
		s := strings.TrimSpace(p)
		s = strings.TrimLeft(s, "^")
		s = strings.TrimRight(s, "$")
		s = strings.TrimSpace(s)
		if s == "" || s[0] == '(' || s[0] == '[' {
			continue
		}
		if len(parts) > 1 && s[0] >= 'a' && s[0] <= 'z' {
			continue // mid-word grep fragment like "cle World (U"
		}
		if i := strings.IndexAny(s, "(["); i >= 0 {
			s = strings.TrimSpace(s[:i])
		}
		if ext := path.Ext(s); romExts[strings.ToLower(ext)] {
			s = strings.TrimSpace(strings.TrimSuffix(s, ext))
		}
		if s == "" {
			continue
		}
		key := strings.ToLower(s)
		if seen[key] {
			continue
		}
		seen[key] = true
		names = append(names, s)
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	case 2, 3:
		return strings.Join(names, ", ")
	default:
		return strings.Join(names[:3], ", ") + " & more"
	}
}

func pickOne[T any](r *rand.Rand, l []T) T { return l[r.IntN(len(l))] }
