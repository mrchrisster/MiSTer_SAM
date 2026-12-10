package session

import "testing"

func TestParseActivityPrev(t *testing.T) {
	if ev, ok := ParseActivity(joyFile, "Prev\n"); !ok || ev.Kind != InputPrev {
		t.Fatalf("%+v %v", ev, ok)
	}
}
