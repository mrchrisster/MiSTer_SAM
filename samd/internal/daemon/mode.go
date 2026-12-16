package daemon

import (
	"os"
	"strings"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/picker"
)

// Modes are SAM's ways of playing, chosen by the one mode= key. The older
// switches (m82, sam_goat_list, sam_bestof, sam_favorites, sam_season, samvideo, samvideo_tvc) are what samd
// reads underneath; when mode= is set it decides all of them, so two
// switches can never ask for two modes at once.
var Modes = []string{"normal", "goat", "bestof", "favorites", "halloween", "christmas", "m82", "video", "commercials"}

// Seasons are the seasonal modes: the hand-picked games of each system
// that fit the season (SAM_Seasonal/<core>_<season>.txt). sam_season=
// names the one on.
var Seasons = []string{"halloween", "christmas"}

// seasonOf is the seasonal mode the ini turns on, or "".
func seasonOf(v ini.Values) string {
	s := strings.TrimSpace(v.Lower("sam_season", ""))
	for _, x := range Seasons {
		if s == x {
			return s
		}
	}
	return ""
}

// FavoritesDir is where the Favorites script (mrext) keeps its list: games
// as .mgl files, arcade games as links to their MRAs. favorites_dir= in
// the ini replaces it (comma separated, subfolders included).
const FavoritesDir = "/media/fat/_@Favorites"

// favoritesDirs are the folders Favorites mode plays from.
func favoritesDirs(v ini.Values) []string {
	if d := v.List("favorites_dir"); len(d) > 0 {
		return d
	}
	return []string{FavoritesDir}
}

// applyMode sets the old switches from mode=, in memory only. An empty or
// unknown mode leaves the ini as it is (an ini from before mode=).
func applyMode(v ini.Values) {
	mode := strings.ToLower(strings.TrimSpace(v["mode"]))
	known := false
	for _, m := range Modes {
		known = known || m == mode
	}
	if !known {
		return
	}
	yes := func(b bool) string {
		if b {
			return "yes"
		}
		return "no"
	}
	v["m82"] = yes(mode == "m82")
	v["sam_goat_list"] = yes(mode == "goat")
	v["sam_bestof"] = yes(mode == "bestof")
	v["sam_favorites"] = yes(mode == "favorites")
	v["sam_season"] = ""
	if mode == "halloween" || mode == "christmas" {
		v["sam_season"] = mode
	}
	v["samvideo"] = yes(mode == "video" || mode == "commercials")
	if mode == "video" || mode == "commercials" {
		v["samvideo_tvc"] = yes(mode == "commercials")
	}
}

// ModeFromLegacy is the mode= value an older ini means, for the one-time
// migration: M82 wins over GOAT, GOAT over video, as samd applies them.
func ModeFromLegacy(v ini.Values) string {
	switch {
	case v.Bool("m82", false):
		return "m82"
	case v.Bool("sam_goat_list", false):
		return "goat"
	case v.Bool("sam_bestof", false):
		// Missing until 2026-12-12: the controller showed a stopped
		// Best of SAM as Normal (iniMode reads the mode back from here).
		return "bestof"
	case v.Bool("sam_favorites", false):
		return "favorites"
	case seasonOf(v) != "":
		return seasonOf(v)
	case v.Bool("samvideo", false) && v.Bool("samvideo_tvc", false):
		return "commercials"
	case v.Bool("samvideo", false):
		return "video"
	}
	return "normal"
}

// iniMode is the mode, rating filter and corelist the next session will use, read
// from the ini (and the menu's roulette overlay) while none runs. Video
// modes are named even if the next session finds no video to play.
func (d *Daemon) iniMode() (mode, rating string, corelist []string) {
	if _, err := os.Stat(d.j(TmpDir + "/gameroulette.ini")); err == nil {
		mode = "roulette"
	}
	v, err := ini.Load(d.j(IniPath))
	if err != nil {
		return mode, "", nil
	}
	applyMode(v)
	if mode == "" {
		mode = ModeFromLegacy(v)
	}
	if r := picker.Rating(v); r != "no" {
		rating = r
	}
	return mode, rating, sessionCores(mode, picker.SessionCorelist(v, d.j(SessionDir), d.j(Rated)))
}

// sessionCores is the corelist a mode plays from; M82 has its own list,
// Favorites plays the favourites folder as the mgls system.
func sessionCores(mode string, corelist []string) []string {
	switch mode {
	case "m82":
		return nil
	case "favorites":
		return []string{"mgls"}
	}
	return corelist
}

// corelistFrom is the one-off list in /tmp/.SAM_List the corelist comes
// from, or "" for the ini's.
func (d *Daemon) corelistFrom() string {
	v, err := ini.Load(d.j(IniPath))
	if err != nil {
		return ""
	}
	_, from := picker.SessionCorelistFrom(v, d.j(SessionDir), d.j(Rated))
	if from == "" {
		return ""
	}
	// as the MiSTer names it, without a test root
	return strings.TrimPrefix(from, d.o.Root)
}
