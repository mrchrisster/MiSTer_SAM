package modes

import "testing"

func TestGroups(t *testing.T) {
	text := "# header\nOrphan\n[1991]\nSonic the Hedgehog\n[ 1990 ]\nCastle of Illusion | Castle of Illusion Starring Mickey Mouse\n[1991]\nStreets of Rage\n"
	g := Groups(text)
	if len(g) != 2 || g[0].Name != "1991" || g[1].Name != "1990" || len(g[0].Lines) != 2 || g[0].Lines[1] != "Streets of Rage" {
		t.Fatalf("%+v", g)
	}
	if n := BestOfCount(text); n != 4 {
		t.Fatal(n)
	}
	got := BestOf(text, []string{"/g/Sonic the Hedgehog (USA).md", "/g/1991 (Japan).md"})
	if len(got) != 1 || got[0] != "/g/Sonic the Hedgehog (USA).md" {
		t.Fatal(got) // a "[1991]" header is not a title
	}
}
