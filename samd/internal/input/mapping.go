package input

import (
	"encoding/json"
	"os"
)

// Action is what a press means to SAM.
type Action string

const (
	ActNone    Action = ""
	ActDefault Action = "default" // any other input: stop SAM
	ActStart   Action = "start"   // play the game on screen
	ActNext    Action = "next"    // skip to the next game
	ActPrev    Action = "prev"    // back to the game before (no default button)
	// ActIgnore: ignore the game for good and skip. No default button and
	// none from MiSTer's definition, so nobody ignores a game by accident:
	// only a button the user sets in sam_controllers.custom.json ("ignore").
	ActIgnore Action = "ignore"
	// ActMute: sound on or off for the rest of the session (asked
	// 2026-12-17). No default button, as Ignore; M on the keyboard.
	ActMute Action = "mute"
	// ActFavorite: add the game on screen to Favorites and keep going
	// (asked 2026-12-17). No default button; F on the keyboard.
	ActFavorite Action = "favorite"
)

// Actions are SAM's functions in a fixed order: a button set for two of
// them means the first.
var Actions = []Action{ActStart, ActNext, ActPrev, ActIgnore, ActMute, ActFavorite}

// ActivityText is what main's bash engine expects in SAM_Joy_Activity.
func (a Action) ActivityText() string {
	switch a {
	case ActStart:
		return "Start"
	case ActNext:
		return "Next"
	case ActPrev:
		return "Prev"
	case ActIgnore:
		return "Ignore"
	case ActMute:
		return "Mute"
	case ActFavorite:
		return "Favorite"
	case ActDefault:
		return "Button pushed"
	}
	return ""
}

// AxisRule maps an axis to an action. Value 0 means any movement counts.
type AxisRule struct {
	Axis  int
	Value int
}

// Mapping is one controller's entry in sam_controllers.json.
type Mapping struct {
	Name   string
	Button map[Action]int
	Axis   map[Action]AxisRule
}

type rawMapping struct {
	Name   string                     `json:"name"`
	Button map[string]int             `json:"button"`
	Axis   map[string]json.RawMessage `json:"axis"`
}

// Mappings is the whole file, keyed by vendor_product and "default".
type Mappings map[string]Mapping

// LoadMappings reads sam_controllers.custom.json if it exists, otherwise
// sam_controllers.json, as main's joy.py does.
func LoadMappings(dir string) (Mappings, error) {
	path := dir + "/sam_controllers.custom.json"
	if _, err := os.Stat(path); err != nil {
		path = dir + "/sam_controllers.json"
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return DefaultMappings(), err
	}
	return ParseMappings(b)
}

// DefaultMappings matches the "default" entry SAM ships.
func DefaultMappings() Mappings {
	return Mappings{"default": {Name: "Generic Controller", Button: map[Action]int{ActStart: 9, ActNext: 8}}}
}

// ParseMappings accepts both axis forms SAM has used: "next": 5 (any
// movement of axis 5) and "next": {"code": 5, "value": 32767}.
func ParseMappings(b []byte) (Mappings, error) {
	var raw map[string]rawMapping
	if err := json.Unmarshal(b, &raw); err != nil {
		return DefaultMappings(), err
	}
	out := Mappings{}
	for id, r := range raw {
		m := Mapping{Name: r.Name, Button: map[Action]int{}, Axis: map[Action]AxisRule{}}
		for k, n := range r.Button {
			m.Button[Action(k)] = n
		}
		for k, v := range r.Axis {
			var n int
			if json.Unmarshal(v, &n) == nil {
				m.Axis[Action(k)] = AxisRule{Axis: n}
				continue
			}
			var o struct{ Code, Value int }
			if json.Unmarshal(v, &o) == nil {
				m.Axis[Action(k)] = AxisRule{Axis: o.Code, Value: o.Value}
			}
		}
		out[id] = m
	}
	if _, ok := out["default"]; !ok {
		out["default"] = DefaultMappings()["default"]
	}
	return out, nil
}

// For returns the mapping for a vendor_product id, or the default one.
func (m Mappings) For(id string) Mapping {
	if v, ok := m[id]; ok {
		return v
	}
	return m["default"]
}

func (m Mapping) buttonAction(n int) Action {
	// Fixed order so a button mapped twice always means the same thing.
	for _, a := range Actions {
		if b, ok := m.Button[a]; ok && b == n {
			return a
		}
	}
	return ActDefault
}

func (m Mapping) axisAction(n, value int) Action {
	for _, a := range Actions {
		if r, ok := m.Axis[a]; ok && r.Axis == n && (r.Value == 0 || r.Value == value) {
			return a
		}
	}
	return ActDefault
}

// HasCustom says whether the user made their own sam_controllers.custom.json
// (the old gamepad setup did): its entries win over MiSTer's definitions.
func HasCustom(dir string) bool {
	_, err := os.Stat(dir + "/sam_controllers.custom.json")
	return err == nil
}

// Has says whether the file has an entry for this vendor_product id.
func (m Mappings) Has(id string) bool {
	_, ok := m[id]
	return ok
}

// WithMiSTer takes Start and Next from the pad's own MiSTer definition:
// the buttons the user defined as Start and Select in Main's menu. A button
// the definition does not name keeps m's. ok is false when the definition
// names neither (no definition, or one SAM does not read).
func WithMiSTer(m Mapping, n *Names) (Mapping, bool) {
	if n == nil || n.MiSTer == nil {
		return m, false
	}
	found := map[Action]int{}
	for i, code := range n.Buttons {
		switch n.MiSTer[uint32(code)] {
		case "Start":
			if _, ok := found[ActStart]; !ok {
				found[ActStart] = i
			}
		case "Select":
			if _, ok := found[ActNext]; !ok {
				found[ActNext] = i
			}
		}
	}
	if len(found) == 0 {
		return m, false
	}
	out := Mapping{Name: m.Name, Button: map[Action]int{}, Axis: map[Action]AxisRule{}}
	for a, b := range m.Button {
		out.Button[a] = b
	}
	for a, r := range m.Axis {
		out.Axis[a] = r
	}
	for a, b := range found {
		out.Button[a] = b
		delete(out.Axis, a)
		// The other action must not keep a guess on this same button.
		for o, ob := range out.Button {
			if o != a && ob == b {
				if _, mine := found[o]; !mine {
					delete(out.Button, o)
				}
			}
		}
	}
	out.Name = "MiSTer's definition"
	return out, true
}

// FillLabels adds to a pad's own entry (sam_controllers.custom.json) the
// functions it has no button or axis for, from the all-pads setup, on
// buttons the entry does not use. A pad set up on its own before Mute and
// Favorite existed (or without them) otherwise had no button for them, and
// their buttons, set under All gamepads, stopped SAM as "any other button"
// (MW's test, 2026-12-18). ok is false when nothing was added.
func FillLabels(m Mapping, n *Names, labels map[Action]string) (Mapping, bool) {
	missing := map[Action]string{}
	for a, l := range labels {
		_, b := m.Button[a]
		_, x := m.Axis[a]
		if !b && !x {
			missing[a] = l
		}
	}
	if len(missing) == 0 {
		return m, false
	}
	wl, ok := WithLabels(Mapping{}, n, missing)
	if !ok {
		return m, false
	}
	used := map[int]bool{}
	for _, b := range m.Button {
		used[b] = true
	}
	out := Mapping{Name: m.Name, Button: map[Action]int{}, Axis: map[Action]AxisRule{}}
	for a, b := range m.Button {
		out.Button[a] = b
	}
	for a, r := range m.Axis {
		out.Axis[a] = r
	}
	added := false
	for _, a := range Actions {
		if b, ok := wl.Button[a]; ok && !used[b] {
			out.Button[a] = b
			used[b] = true
			added = true
		}
	}
	return out, added
}

// WithLabels puts the all-pads setup (LoadAllPads: action -> button name)
// on a pad: each name is found in the pad's MiSTer definition, or, for a
// pad never defined in MiSTer, among the kernel's names (A, B, X, Y, L, R,
// Select, Start). An action whose button this pad lacks keeps m's (Start
// and Next from MiSTer's definition or the table; Back and Ignore none).
// ok is false when no name was found on this pad.
func WithLabels(m Mapping, n *Names, labels map[Action]string) (Mapping, bool) {
	if n == nil || len(labels) == 0 {
		return m, false
	}
	name := func(code uint16) string {
		if n.MiSTer != nil {
			return n.MiSTer[uint32(code)]
		}
		return buttonNames[code]
	}
	found := map[Action]int{}
	for _, a := range Actions {
		l, ok := labels[a]
		if !ok {
			continue
		}
		for i, code := range n.Buttons {
			if name(code) == l {
				found[a] = i
				break
			}
		}
	}
	if len(found) == 0 {
		return m, false
	}
	out := Mapping{Button: map[Action]int{}, Axis: map[Action]AxisRule{}}
	for a, b := range m.Button {
		out.Button[a] = b
	}
	for a, r := range m.Axis {
		out.Axis[a] = r
	}
	for a, b := range found {
		out.Button[a] = b
		delete(out.Axis, a)
		for o, ob := range out.Button {
			if o != a && ob == b {
				if _, mine := found[o]; !mine {
					delete(out.Button, o)
				}
			}
		}
	}
	out.Name = "all gamepads' setup"
	return out, true
}
