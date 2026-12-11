// Package neogeo reads the NeoGeo core's romsets.xml, the list of MAME-style
// romsets (mslug.zip, a Darksoft mslug folder) the core can load. Main's
// file browser shows a zip or folder in the NeoGeo games folder only when
// its name is a romset there (neogeo_scan_xml / neogeo_get_altname in
// Main_MiSTer's support/neogeo/neogeo_loader.cpp); samd lists the same ones.
// A zip whose name is not a game romset (the BIOS: neogeo.zip, a zip of .neo
// files) is never a game.
package neogeo

import (
	"encoding/xml"
	"os"
	"path"
	"strings"
)

// HomeXML is Main's fallback: the romsets.xml in the core's home folder.
const HomeXML = "/media/fat/games/NEOGEO/romsets.xml"

// Set is one romset: its English title, and whether Main hides it.
type Set struct {
	Title string
	Hide  bool
}

// Sets maps lower-case romset names to their sets. A romset with several
// names ("burningfh,brningfh") is listed under each; Main titles one
// found by a later name "Title (name)".
type Sets map[string]Set

// bios names the system sets, never a game whatever an xml says.
var bios = map[string]bool{
	"neogeo": true, "neocdz": true, "neocd": true, "aes": true,
	"unibios": true, "uni-bios": true,
}

// Parse reads a romsets.xml. A missing or damaged file gives no sets.
func Parse(file string) Sets {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var doc struct {
		Sets []struct {
			Name    string  `xml:"name,attr"`
			AltName string  `xml:"altname,attr"`
			Hide    *string `xml:"hide,attr"`
		} `xml:"romset"`
	}
	d := xml.NewDecoder(strings.NewReader(string(data)))
	d.Strict = false
	if err := d.Decode(&doc); err != nil && len(doc.Sets) == 0 {
		return nil
	}
	out := Sets{}
	for _, r := range doc.Sets {
		names := strings.Split(r.Name, ",")
		for i, n := range names {
			n = strings.ToLower(strings.TrimSpace(n))
			if n == "" || bios[n] {
				continue
			}
			t := r.AltName
			if t == "" {
				t = n
			} else if i > 0 {
				t += " (" + n + ")"
			}
			if _, dup := out[n]; !dup {
				out[n] = Set{Title: t, Hide: r.Hide != nil}
			}
		}
	}
	return out
}

// SetName returns the romset name a zip or folder stands for: its base
// name without ".zip", lower case.
func SetName(p string) string {
	b := strings.ToLower(path.Base(p))
	return strings.TrimSuffix(b, ".zip")
}

// Lookup finds a game romset by name. A hidden or unknown name is not one.
func (s Sets) Lookup(name string) (Set, bool) {
	set, ok := s[strings.ToLower(name)]
	if !ok || set.Hide {
		return Set{}, false
	}
	return set, true
}

// For returns the sets for a zip or folder at p (a path under root): the
// nearest romsets.xml in its folder or above, else the home folder's, as
// the game list found it.
func For(root, p string) Sets {
	for d := path.Dir(p); d != "/" && d != "."; d = path.Dir(d) {
		if s := Parse(root + path.Join(d, "romsets.xml")); s != nil {
			return s
		}
	}
	return Parse(root + HomeXML)
}

// IsSetPath reports whether a game path is a romset (a zip or a folder)
// rather than a .neo file or a .neo inside a zip.
func IsSetPath(p string) bool {
	l := strings.ToLower(p)
	if strings.HasSuffix(l, ".neo") {
		return false
	}
	return strings.HasSuffix(l, ".zip") || path.Ext(l) == ""
}
