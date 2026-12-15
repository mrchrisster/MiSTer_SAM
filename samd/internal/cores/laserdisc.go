package cores

import (
	"path"
	"regexp"
	"strings"
)

// Laserdisc games run on the LaserdiscGames arcade core
// (github.com/mrchrisster/Arcade-LaserdiscGames_MiSTer): Dragon's Lair,
// Space Ace, Dragon's Lair II, Cliff Hanger, Thayer's Quest, Super Don
// Quix-ote and more, from the users' Daphne video sets.
//
// The core's official MRAs in _Arcade load the ROMs but no disc: launched
// as they are, the board runs with nothing to play. The core's setup
// script (laserdisc_setup.sh) packs each Daphne set into one .tar under
// games/LaserdiscGames and writes a launcher per game into LaserdiscDir:
// the official MRA plus a line that loads the disc,
//
//	<file type="s" index="0" delay="1" root="games" path="LaserdiscGames/X.tar"/>
//
// Those launchers are SAM's "laserdisc" games. The arcade list leaves out
// every LaserdiscGames MRA, launcher or not.
const LaserdiscDir = "/media/fat/_Arcade/_Laserdisc Games"

// LaserdiscGamesRoots are the folders Main may resolve an MRA's
// root="games" against: the SD card's games folder, or a USB drive's or
// share's.
var LaserdiscGamesRoots = []string{
	"/media/fat/games",
	"/media/usb0/games", "/media/usb1/games", "/media/usb2/games",
	"/media/usb3/games", "/media/usb4/games", "/media/usb5/games",
	"/media/fat/cifs/games", "/media/network/games",
}

var (
	ldRbf  = regexp.MustCompile(`(?i)<rbf>\s*laserdiscgames\s*</rbf>`)
	ldDisc = regexp.MustCompile(`<file\b[^>]*\btype="s"[^>]*/?>`)
	ldAttr = regexp.MustCompile(`\b(root|path)="([^"]*)"`)
	xmlEnt = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&apos;", "'")
)

// IsLaserdiscMRA reports whether an MRA runs the LaserdiscGames core.
func IsLaserdiscMRA(data []byte) bool { return ldRbf.Match(data) }

// LaserdiscDisc returns the disc an MRA loads, as written in it (root and
// path), and false when it loads none (the core's official MRAs).
func LaserdiscDisc(data []byte) (root, file string, ok bool) {
	m := ldDisc.Find(data)
	if m == nil {
		return "", "", false
	}
	for _, a := range ldAttr.FindAllSubmatch(m, -1) {
		v := xmlEnt.Replace(string(a[2]))
		if string(a[1]) == "root" {
			root = v
		} else {
			file = v
		}
	}
	return root, file, file != ""
}

// LaserdiscDiscPaths lists where a disc can be on this MiSTer: under each
// games folder for root="games", the path itself when it is absolute, and
// below /media/fat otherwise (Main's own relative paths).
func LaserdiscDiscPaths(root, file string) []string {
	if strings.HasPrefix(file, "/") {
		return []string{file}
	}
	if strings.EqualFold(root, "games") {
		out := make([]string, 0, len(LaserdiscGamesRoots))
		for _, r := range LaserdiscGamesRoots {
			out = append(out, path.Join(r, file))
		}
		return out
	}
	return []string{path.Join("/media/fat", root, file)}
}

// laserdiscTitles are the names of the core's MRAs (releases/, its
// _alternatives and "Not Working" folders). An arcade MRA whose name starts
// with one is read to see if it runs the LaserdiscGames core; reading
// every one of an _Arcade's 20,000 MRAs would slow every arcade scan.
var laserdiscTitles = []string{
	"dragon's lair", "dragons lair", "space ace", "thayer's quest", "thayers quest",
	"cliff hanger", "super don quix-ote", "super don quixote", "astron belt",
	"cobra command", "gp world", "goal to go", "m.a.c.h. 3", "mach 3", "us vs them",
	"mad dog", "crime patrol", "the last bounty hunter", "space pirates",
	"who shot johnny rock", "drug wars",
}

// MaybeLaserdisc reports whether an MRA's name is one of the laserdisc
// games, so it is worth reading to check its core.
func MaybeLaserdisc(mraPath string) bool {
	name := strings.ToLower(path.Base(mraPath))
	for _, t := range laserdiscTitles {
		if strings.HasPrefix(name, t) {
			return true
		}
	}
	return false
}

// InLaserdiscDir reports whether an MRA is one of the setup script's
// launchers.
func InLaserdiscDir(mraPath string) bool {
	return strings.HasPrefix(strings.ToLower(mraPath), strings.ToLower(LaserdiscDir)+"/")
}
