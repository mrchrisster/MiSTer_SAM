package picker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/cores"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/index"
)

func writeFile(t *testing.T, root, p, data string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(root+p), 0o755)
	if err := os.WriteFile(root+p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

const ldOfficial = `<misterromdescription>
    <name>Dragon's Lair</name>
    <setname same_dir="1">dlair</setname>
    <rbf>LaserdiscGames</rbf>
</misterromdescription>
`

func ldLauncher(tar string) string {
	return strings.Replace(ldOfficial, "</misterromdescription>",
		`    <file type="s" index="0" delay="1" root="games" path="`+tar+`"/>`+"\n</misterromdescription>", 1)
}

// The setup script's launchers whose disc is here are the laserdisc
// games; none of the core's MRAs is an arcade game.
func TestBuildLaserdisc(t *testing.T) {
	root := t.TempDir()
	a := "/media/fat/_Arcade/"
	ld := cores.LaserdiscDir + "/"
	writeFile(t, root, a+"Dragon's Lair.mra", ldOfficial)
	writeFile(t, root, a+"_alternatives/_Dragon's Lair/Dragon's Lair (US Rev. E).mra", ldOfficial)
	writeFile(t, root, a+"Space Ace.mra", strings.Replace(ldOfficial, "LaserdiscGames", "laserdiscgames", 1))
	writeFile(t, root, a+"Dragon's Lair II (other core).mra", "<rbf>dlair2fpga</rbf>") // a name match on another core stays
	writeFile(t, root, a+"Pac-Man.mra", "<rbf>pacman</rbf>")
	writeFile(t, root, ld+"Dragon's Lair.mra", ldLauncher("LaserdiscGames/lair_HD.tar"))
	writeFile(t, root, ld+"Space Ace.mra", ldLauncher("LaserdiscGames/Space &amp; Ace.tar"))
	writeFile(t, root, ld+"Cliff Hanger.mra", ldLauncher("LaserdiscGames/gone.tar")) // disc deleted
	writeFile(t, root, ld+"Thayer's Quest.mra", ldOfficial)                            // no disc line
	writeFile(t, root, "/media/fat/games/LaserdiscGames/lair_HD.tar", "x")
	writeFile(t, root, "/media/usb0/games/LaserdiscGames/Space & Ace.tar", "x")

	var log []string
	b := Builder{Root: root, Scanner: index.Scanner{Root: root},
		Log: func(f string, a ...any) { log = append(log, sprintf(f, a...)) }}

	got, err := b.Build("laserdisc")
	if err != nil {
		t.Fatal(err)
	}
	if want := ld + "Dragon's Lair.mra|" + ld + "Space Ace.mra"; strings.Join(got, "|") != want {
		t.Fatalf("laserdisc: %v", got)
	}
	all := strings.Join(log, "\n")
	if !strings.Contains(all, "Cliff Hanger.mra: disc LaserdiscGames/gone.tar not found") ||
		!strings.Contains(all, "Thayer's Quest.mra loads no disc") {
		t.Fatal(all)
	}

	got, err = b.Build("arcade")
	if err != nil {
		t.Fatal(err)
	}
	if want := a + "Dragon's Lair II (other core).mra|" + a + "Pac-Man.mra"; strings.Join(got, "|") != want {
		t.Fatalf("arcade: %v", got)
	}
	if got := b.Quick("arcade"); strings.Join(got, "|") != a+"Dragon's Lair II (other core).mra|"+a+"Pac-Man.mra" {
		t.Fatalf("quick: %v", got)
	}
	if got := b.Sources("laserdisc"); got != cores.LaserdiscDir+"\n" {
		t.Fatalf("sources: %q", got)
	}
}
