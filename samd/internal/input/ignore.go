package input

import (
	"sort"
	"strings"
)

// Ignore is the set of devices SAM never reads: the ini's
// ignore_input_devices list (vendor_product IDs) and, always, light guns.
// A light gun reports its aim all the time, as mouse, joystick and, through
// a shared HID node, keyboard reports, so it would keep SAM from ever
// starting on its own (issue: a GUN4IR, 2341:8046).
type Ignore struct {
	ids map[string]bool
}

// ParseIgnore reads the ini's list. Each entry is a USB vendor and product
// ID in hex, as "2341_8046" or "2341:8046" (an "0x" prefix and upper case
// are fine); entries are separated by commas, spaces or semicolons. Entries
// that are not an ID are skipped.
func ParseIgnore(s string) Ignore {
	ig := Ignore{ids: map[string]bool{}}
	for _, f := range strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '"' || r == '(' || r == ')'
	}) {
		if id := NormID(f); id != "" {
			ig.ids[id] = true
		}
	}
	return ig
}

// NormID turns "2341:8046", "0x2341_0x8046" or "2341_8046" into the form
// Device.ID gives ("2341_8046"), or "" if it is not a vendor:product pair.
func NormID(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	v, p, ok := strings.Cut(strings.ReplaceAll(s, ":", "_"), "_")
	if !ok {
		return ""
	}
	v, p = hex4(v), hex4(p)
	if v == "" || p == "" {
		return ""
	}
	return v + "_" + p
}

func hex4(s string) string {
	s = strings.TrimPrefix(s, "0x")
	if s == "" || len(s) > 4 {
		return ""
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return ""
		}
	}
	return strings.Repeat("0", 4-len(s)) + s
}

// IDs returns the list's entries, sorted.
func (ig Ignore) IDs() []string {
	var out []string
	for id := range ig.ids {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// Listed is true when the ini's list names the device.
func (ig Ignore) Listed(d Device) bool {
	return ig.ids != nil && d.ID() != "" && ig.ids[d.ID()]
}

// Skips is true for a device SAM must not read: listed, or a light gun.
func (ig Ignore) Skips(d Device) bool {
	return ig.Listed(d) || d.LightGun()
}

// LightGun is true for GUN4IR guns: by name, or by their USB IDs (the
// Arduino vendor 2341 with GUN4IR's products 8042 to 8049, one per player
// slot). Their aim moves all the time while the gun points at the screen.
func (d Device) LightGun() bool {
	if strings.Contains(strings.ToLower(d.Name), "gun4ir") {
		return true
	}
	if d.Vendor == "2341" && len(d.Product) == 4 && d.Product >= "8042" && d.Product <= "8049" {
		return true
	}
	return false
}

// Listing is a device for the menu: one entry per USB vendor_product, with the
// kinds of input its parts give and why SAM skips it ("" when it doesn't).
type Listing struct {
	ID    string
	Name  string
	Kinds []string // "pad", "keyboard", "mouse"
	Skip  string   // "", "listed" or "light gun"
}

// List returns the physical input devices with an ID, merged by ID in the
// order they appear, plus each ID on the ini's list that is not connected
// (so the menu can still take it off).
func List(devs []Device, ig Ignore) []Listing {
	var out []Listing
	at := map[string]int{}
	for _, d := range devs {
		id := d.ID()
		if id == "" || id == "0000_0000" || d.Virtual() {
			continue
		}
		i, ok := at[id]
		if !ok {
			i = len(out)
			at[id] = i
			out = append(out, Listing{ID: id, Name: d.Name})
			switch {
			case ig.Listed(d):
				out[i].Skip = "listed"
			case d.LightGun():
				out[i].Skip = "light gun"
			}
		}
		l := &out[i]
		// The shortest name is usually the device's own, without " Mouse"
		// or " Keyboard" that composite parts add.
		if len(d.Name) < len(l.Name) && d.Name != "" {
			l.Name = d.Name
		}
		add := func(k string) {
			for _, have := range l.Kinds {
				if have == k {
					return
				}
			}
			l.Kinds = append(l.Kinds, k)
		}
		if d.Handler("js") != "" && !d.MotionSensor() {
			add("pad")
		}
		if d.Keyboard() {
			add("keyboard")
		}
		if d.Handler("mouse") != "" {
			add("mouse")
		}
	}
	for _, id := range ig.IDs() {
		if _, ok := at[id]; !ok {
			at[id] = len(out)
			out = append(out, Listing{ID: id, Name: "(not connected)", Skip: "listed"})
		}
	}
	return out
}
