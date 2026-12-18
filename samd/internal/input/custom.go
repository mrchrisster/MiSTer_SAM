package input

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
)

// SetCustom puts one pad's buttons (start, next, prev, ignore, mute, favorite) into
// dir/sam_controllers.custom.json, keeping every other entry as it is.
// An entry there wins over MiSTer's definition for that pad, so the menu
// always writes Start and Next with it.
func SetCustom(dir, id, name string, buttons map[string]int) error {
	return editCustom(dir, func(m map[string]json.RawMessage) error {
		b, err := json.Marshal(struct {
			Name   string         `json:"name"`
			Button map[string]int `json:"button"`
		}{name, buttons})
		if err != nil {
			return err
		}
		m[id] = b
		return nil
	})
}

// UnsetCustom takes a pad out of the custom file; the file goes when it
// is left empty, so MiSTer's definition and the shipped table count again.
func UnsetCustom(dir, id string) error {
	return editCustom(dir, func(m map[string]json.RawMessage) error {
		delete(m, id)
		return nil
	})
}

func editCustom(dir string, edit func(map[string]json.RawMessage) error) error {
	path := dir + "/sam_controllers.custom.json"
	m := map[string]json.RawMessage{}
	b, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &m); err != nil {
			return errors.New(path + " is not valid JSON: fix or delete it first")
		}
	case !os.IsNotExist(err):
		return err
	}
	if err := edit(m); err != nil {
		return err
	}
	if len(m) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	// exFAT: remove before the rename, as a rename over a file leaks space.
	tmp := path + ".new"
	if err := os.WriteFile(tmp, append(out, '\n'), 0o644); err != nil {
		return err
	}
	os.Remove(path)
	return os.Rename(tmp, path)
}

// KeyboardID is the custom file's entry for the keyboard's SAM keys
// ({"keyboard": {"name": "Keyboard", "keys": {"start": "Enter,P", ...}}}).
// No pad has this id, so the pad maps never use it.
const KeyboardID = "keyboard"

// DefaultKeys are the keyboard's SAM keys when the user set none: the SAM
// controller's (Enter or P plays, N skips, B goes back, I ignores, M mutes,
// F adds the game to Favorites).
func DefaultKeys() map[string]string {
	return map[string]string{"start": "Enter,P", "next": "N", "prev": "B", "ignore": "I", "mute": "M", "favorite": "F"}
}

// keyActions turns an action name into the keyboard activity text.
var keyActions = map[string]string{"start": "Start", "next": "Next", "prev": "Prev", "ignore": "Ignore", "mute": "Mute", "favorite": "Favorite"}

// LoadKeys returns the keyboard's SAM keys, key name (as NewKey names
// keys: "Enter", "P", "F1", "Up") -> activity text, from the custom file's
// keyboard entry, or the defaults.
func LoadKeys(dir string) map[string]string {
	set := DefaultKeys()
	if b, err := os.ReadFile(dir + "/sam_controllers.custom.json"); err == nil {
		var m map[string]struct {
			Keys map[string]string `json:"keys"`
		}
		if json.Unmarshal(b, &m) == nil {
			if e, ok := m[KeyboardID]; ok && e.Keys != nil {
				set = e.Keys
				// Keys saved before Mute and Favorites existed: M mutes
				// and F favorites, unless the key already does something.
				for act, key := range map[string]string{"mute": "M", "favorite": "F"} {
					if _, has := set[act]; has {
						continue
					}
					free := true
					for _, list := range set {
						for _, k := range strings.Split(list, ",") {
							free = free && strings.TrimSpace(k) != key
						}
					}
					if free {
						set[act] = key
					}
				}
			}
		}
	}
	out := map[string]string{}
	for act, list := range set {
		t := keyActions[act]
		if t == "" {
			continue
		}
		for _, k := range strings.Split(list, ",") {
			if k = strings.TrimSpace(k); k != "" {
				out[k] = t
			}
		}
	}
	return out
}

// SetKeys writes the keyboard's SAM keys (action -> "Enter,P"; an empty
// list leaves the action without a key). Each key must be one NewKey can
// name, and a key may serve one action only.
func SetKeys(dir string, keys map[string]string) error {
	seen := map[string]string{}
	clean := map[string]string{}
	for act, list := range keys {
		if keyActions[act] == "" {
			return errors.New("unknown action " + act)
		}
		var ks []string
		for _, k := range strings.Split(list, ",") {
			k = NormKey(k)
			if k == "" {
				continue
			}
			if !KnownKey(k) {
				return errors.New("unknown key " + k)
			}
			if o, dup := seen[k]; dup && o != act {
				return errors.New(k + " is used twice")
			}
			seen[k] = act
			ks = append(ks, k)
		}
		clean[act] = strings.Join(ks, ",")
	}
	return editCustom(dir, func(m map[string]json.RawMessage) error {
		b, err := json.Marshal(struct {
			Name string            `json:"name"`
			Keys map[string]string `json:"keys"`
		}{"Keyboard", clean})
		if err != nil {
			return err
		}
		m[KeyboardID] = b
		return nil
	})
}

// NormKey writes a key as NewKey names it: "enter" -> "Enter", "p" -> "P",
// "pageup" or "page up" -> "Page Up".
func NormKey(k string) string {
	k = strings.TrimSpace(k)
	if k == "" {
		return ""
	}
	low := strings.ReplaceAll(strings.ToLower(k), " ", "")
	for u := 0x04; u <= 0x52; u++ {
		n := usageName(byte(u))
		if strings.ReplaceAll(strings.ToLower(n), " ", "") == low {
			return n
		}
	}
	return k
}

// KnownKey says whether NewKey can report this key name.
func KnownKey(k string) bool {
	for u := 0x04; u <= 0x52; u++ {
		if n := usageName(byte(u)); n == k && !strings.HasPrefix(n, "key 0x") {
			return true
		}
	}
	return false
}

// AllPadsID is the custom file's entry for the buttons every pad uses
// unless it has its own entry ({"all": {"name": "All gamepads", "label":
// {"start": "Start", "next": "Select", "prev": "L", "ignore": "R"}}}),
// asked 2026-12-17 so a tester need not set up each pad on its own. The
// buttons are kept by their names in MiSTer's definition (A, B, X, Y, L,
// R, Select, Start), as a number means another button on another pad. No
// pad has this id, so the pad maps never use it directly.
const AllPadsID = "all"

// PadLabels are the names the all-pads setup picks from, in MiSTer's order.
func PadLabels() []string { return MisterButtonLabels() }

// LoadAllPads returns the all-pads setup, action -> button name, or nil
// when the user set none.
func LoadAllPads(dir string) map[Action]string {
	b, err := os.ReadFile(dir + "/sam_controllers.custom.json")
	if err != nil {
		return nil
	}
	var m map[string]struct {
		Label map[string]string `json:"label"`
	}
	if json.Unmarshal(b, &m) != nil {
		return nil
	}
	e, ok := m[AllPadsID]
	if !ok || len(e.Label) == 0 {
		return nil
	}
	out := map[Action]string{}
	for a, l := range e.Label {
		if keyActions[a] != "" && l != "" {
			out[Action(a)] = l
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// SetAllPads writes the all-pads setup (action -> button name). Start and
// Next are needed; a name must be one of PadLabels and serve one action.
func SetAllPads(dir string, labels map[string]string) error {
	known := map[string]bool{}
	for _, l := range PadLabels() {
		known[l] = true
	}
	seen := map[string]string{}
	clean := map[string]string{}
	for act, l := range labels {
		if keyActions[act] == "" {
			return errors.New("unknown action " + act)
		}
		if l == "" {
			continue
		}
		if !known[l] {
			return errors.New("unknown button " + l)
		}
		if o, dup := seen[l]; dup && o != act {
			return errors.New(l + " is used twice")
		}
		seen[l] = act
		clean[act] = l
	}
	if clean["start"] == "" || clean["next"] == "" {
		return errors.New("start and next need a button")
	}
	return editCustom(dir, func(m map[string]json.RawMessage) error {
		b, err := json.Marshal(struct {
			Name  string            `json:"name"`
			Label map[string]string `json:"label"`
		}{"All gamepads", clean})
		if err != nil {
			return err
		}
		m[AllPadsID] = b
		return nil
	})
}
