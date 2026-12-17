package daemon

import "testing"

// A seasonal list's "~" extras play about one refill in three; the
// season's own games always do; a list of extras alone plays them all.
func TestSeasonalExtrasSampled(t *testing.T) {
	games := []string{"/g/Home Alone (USA).nes", "/g/Ice Climber (USA).nes", "/g/Snow Bros. (USA).nes"}
	bl := &bestofLists{kind: "christmas", text: map[string]string{
		"nes":  "Home Alone\n~Ice Climber\n~Snow Bros.\n",
		"snes": "~Ice Climber\n",
	}, found: map[string]int{}, log: func(string, ...any) {}, extraShare: 3}
	roll := 0
	bl.rand = func(n int) int { roll++; return roll % n }
	tr := bl.transform()
	counts := map[string]int{}
	for i := 0; i < 30; i++ {
		for _, g := range tr("nes", games) {
			counts[g]++
		}
	}
	if counts[games[0]] != 30 || counts[games[1]] != 10 || counts[games[2]] != 10 {
		t.Fatal(counts)
	}
	if out := tr("snes", games); len(out) != 1 {
		t.Fatal(out)
	}
	// Best of has no extras: a "~" line is an ordinary title there.
	bo := &bestofLists{kind: "bestof", text: map[string]string{"nes": "Home Alone\n~Ice Climber\n"}, found: map[string]int{}, log: func(string, ...any) {}}
	if out := bo.transform()("nes", games); len(out) != 2 {
		t.Fatal(out)
	}
}
