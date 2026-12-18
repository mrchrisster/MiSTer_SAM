package picker

import (
	"math/rand/v2"
	"path/filepath"
	"testing"
)

// MW, 2026-12-17: any press stops SAM and the idle timer starts a new
// session, so each session's first game came from a fresh shuffle list:
// the same Neo Geo game within half an hour. Played carries what played
// over sessions.
func TestPlayedAcrossSessions(t *testing.T) {
	store := MemStore{"neogeo": games("neogeo", 20, ".zip"), "megacd": games("megacd", 8, ".chd"), "nes": games("nes", 20, ".nes"), "snes": games("snes", 20, ".sfc")}
	for _, withPlayed := range []bool{true, false} {
		played := LoadPlayed(filepath.Join(t.TempDir(), "played.json"))
		lastSeen := map[string]int{}
		minGap := map[string]int{}
		var coreSeq []string
		for s := 0; s < 400; s++ {
			cfg := Config{Corelist: []string{"neogeo", "megacd", "nes", "snes"}, Store: store, Norepeat: true, Exists: func(string) bool { return true }}
			if withPlayed {
				cfg.Played = played
			}
			cfg.Rand = rand.New(rand.NewPCG(uint64(s), 7))
			p := New(cfg)
			// one or two games, then a press ends the session
			for i := 0; i <= s%2; i++ {
				pk, err := p.Next()
				if err != nil {
					t.Fatal(err)
				}
				n := len(coreSeq)
				if at, ok := lastSeen[pk.Path]; ok {
					if g, ok := minGap[pk.Core]; !ok || n-at < g {
						minGap[pk.Core] = n - at
					}
				}
				lastSeen[pk.Path] = n
				coreSeq = append(coreSeq, pk.Core)
				played.Add(pk.Core, pk.Path)
			}
		}
		t.Logf("played=%v: shortest gap between two plays of a game, in picks: %v", withPlayed, minGap)
		if withPlayed {
			// megacd has 8 games: at least 3/4 of them (6) play before one
			// comes back, and with four cores taking turns that is many picks
			if minGap["megacd"] < 6 || minGap["neogeo"] < 15 {
				t.Errorf("repeats too soon across sessions: %v", minGap)
			}
			// a core twice in a row across sessions: never
			for i := 1; i < len(coreSeq); i++ {
				if coreSeq[i] == coreSeq[i-1] {
					t.Fatalf("core %s twice in a row at %d", coreSeq[i], i)
				}
			}
		} else if minGap["neogeo"] >= 15 {
			t.Errorf("without Played the test can't fail: %v", minGap)
		}
	}
}

func TestPlayedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.json")
	h := LoadPlayed(path)
	for i := 0; i < PlayedGames+10; i++ {
		h.Add("nes", games("x", 1, "")[0]+string(rune(i)))
	}
	h.Add("nes", "a")
	h.Add("nes", "b")
	h.Add("nes", "a")
	h2 := LoadPlayed(path)
	if g := h2.Games["nes"]; len(g) != PlayedGames || g[len(g)-1] != "a" || g[len(g)-2] != "b" {
		t.Fatalf("reloaded: %d games, tail %v", len(g), g[len(g)-2:])
	}
	if got, n := h2.withoutRecent("nes", []string{"a", "b", "c", "d"}); n != 2 || len(got) != 2 || got[0] != "c" || got[1] != "d" {
		t.Fatalf("withoutRecent: %v %d", got, n)
	}
	if got, _ := h2.withoutRecent("nes", []string{"a"}); len(got) != 1 {
		t.Fatal("a one-game list must keep its game")
	}
}

// Christoph, 2026-12-18: Home Alone kept coming back from one Christmas
// list after another; each system's norepeat can't see the others.
func TestTitleWaitsAcrossSystems(t *testing.T) {
	store := MemStore{}
	cl := []string{"nes", "snes", "gb", "genesis"}
	ext := map[string]string{"nes": ".nes", "snes": ".sfc", "gb": ".gb", "genesis": ".md"}
	for _, c := range cl {
		e := ext[c]
		store[c] = []string{"/g/" + c + "/Home Alone (USA)" + e}
		for _, o := range "ABCDEFG" {
			store[c] = append(store[c], "/g/"+c+"/Other "+string(o)+" "+c+e)
		}
	}
	for _, withPlayed := range []bool{true, false} {
		played := LoadPlayed("")
		cfg := Config{Corelist: cl, Store: store, Norepeat: true, Exists: func(string) bool { return true }, Rand: rand.New(rand.NewPCG(3, 4))}
		if withPlayed {
			cfg.Played = played
		}
		p := New(cfg)
		last, minGap := -100, 1000
		for i := 0; i < 128; i++ {
			pk, err := p.Next()
			if err != nil {
				t.Fatal(err)
			}
			played.Add(pk.Core, pk.Path)
			if Title(pk.Path) == "home alone" {
				if i-last < minGap {
					minGap = i - last
				}
				last = i
			}
		}
		t.Logf("played=%v: Home Alone at least %d games apart", withPlayed, minGap)
		// 32 games in all, 4 of them Home Alone: with the title rule they
		// spread out; each system still plays its whole list
		if withPlayed && minGap < 5 {
			t.Errorf("Home Alone %d games apart", minGap)
		}
	}
	if Title("/media/fat/games/GBA/Polar Express, The (USA) [!].gba") != "polar express, the" {
		t.Fatal(Title("/media/fat/games/GBA/Polar Express, The (USA) [!].gba"))
	}
}
