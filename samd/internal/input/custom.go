package input

import (
	"encoding/json"
	"errors"
	"os"
)

// SetCustom puts one pad's buttons (start, next, prev, ignore) into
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
