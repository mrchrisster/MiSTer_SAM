package daemon

import (
	"testing"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/video"
)

// The Hexen report: in kids mode the N64 commercial for Hexen played and
// then Hexen. Only a commercial for a game the session may play is allowed.
func TestKidsVideosOnlyRatedCommercials(t *testing.T) {
	vids := []video.Video{
		{Name: "N64-Nintendo 64 You know that.mp4"},
		{Name: "N64-Pokemon Stadium.mp4"},
		{Name: "PSX-Crash.mp4"},
		{Name: "Some other video.mp4"},
	}
	tvc := map[string]map[string]string{
		"n64": {"n64-nintendo 64 you know that": "Hexen", "n64-pokemon stadium": "Pokemon Stadium"},
		"psx": {"psx-crash": "Crash"},
	}
	playable := func(core string) []string {
		if core == "n64" {
			return []string{"/games/N64/Pokemon Stadium (USA).z64"} // Hexen filtered out
		}
		return []string{"/games/PSX/Crash Bandicoot (USA).chd"}
	}
	allow := kidsVideos(vids, func() map[string]map[string]string { return tvc }, []string{"n64"}, playable)
	want := map[string]bool{"N64-Pokemon Stadium.mp4": true}
	for _, v := range vids {
		if allow(v) != want[v.Name] {
			t.Errorf("%s allowed %v", v.Name, allow(v))
		}
	}
}
