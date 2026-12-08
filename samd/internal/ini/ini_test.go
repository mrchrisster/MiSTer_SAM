package ini

import (
	"bufio"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	src := `# comment
samtimeout=60
menuonly="Yes"
listenmouse='No' # trailing
listenjoy=Yes   # comment
corelist="arcade,nes,snes"
	indented="1"
bad key=1
samtimeout=90
empty=
`
	v := Parse(bufio.NewScanner(strings.NewReader(src)))
	want := map[string]string{"samtimeout": "90", "menuonly": "Yes", "listenmouse": "No", "listenjoy": "Yes", "corelist": "arcade,nes,snes", "indented": "1", "empty": ""}
	for k, w := range want {
		if v[k] != w {
			t.Errorf("%s = %q, want %q", k, v[k], w)
		}
	}
	if _, ok := v["bad key"]; ok {
		t.Error("parsed an invalid key")
	}
	if v.Int("samtimeout", 0) != 90 || v.Int("missing", 7) != 7 {
		t.Error("Int")
	}
	if !v.Bool("menuonly", false) || v.Bool("listenmouse", true) || !v.Bool("missing", true) || !v.Bool("empty", true) {
		t.Error("Bool")
	}
}

func TestLoadMissing(t *testing.T) {
	v, err := Load("/nonexistent/x.ini")
	if err != nil || len(v) != 0 {
		t.Fatal(v, err)
	}
}

func TestLists(t *testing.T) {
	src := "exclude=( readme \"unsupported\" bios )\ncorelist=\"arcade, nes,,snes\"\nnone=\n"
	v := Parse(bufio.NewScanner(strings.NewReader(src)))
	if got := strings.Join(v.List("exclude"), "|"); got != "readme|unsupported|bios" {
		t.Errorf("exclude %q", got)
	}
	if got := strings.Join(v.List("corelist"), "|"); got != "arcade|nes|snes" {
		t.Errorf("corelist %q", got)
	}
	if len(v.List("none")) != 0 || len(v.List("missing")) != 0 {
		t.Error("empty lists")
	}
	if v.Lower("corelist", "") != "arcade, nes,,snes" || v.Lower("missing", "x") != "x" {
		t.Error("Lower")
	}
}
