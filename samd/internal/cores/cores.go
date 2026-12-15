// Package cores holds what SAM knows about each MiSTer core: names, ROM
// extensions and how to launch a game on it.
package cores

import (
	"fmt"
	"sort"
	"strings"
)

// Core describes one SAM core.
type Core struct {
	ID         string   // SAM's short name, as in corelist
	Pretty     string   // shown in logs, the monitor and on tty2oled
	Exts       []string // ROM extensions a picked game must have
	SkipBIOS   bool     // press a key after load to skip a BIOS or warning screen
	LaunchName string   // name main mutes and loads input maps by
	TTYPic     string   // tty2oled picture name
	RBFDir     string   // _Console, _Computer or _Arcade
	MGLCore    string   // core file name without date
	SetName    string   // MGL <setname>, if any
	Delay      int      // MGL file delay
	Index      int      // MGL file slot index
	Type       string   // MGL file type: f (file) or s (disc)
}

// Kind says which launcher a core needs.
type Kind int

const (
	KindROM       Kind = iota // generic: write an MGL around the ROM
	KindMRA                   // arcade, stv, laserdisc: load the .mra directly
	KindOwnMGL                // ao486, x68k, mgls: the list holds ready MGLs
	KindAmiga                 // amiga: MegaAGS/AmigaVision boot file
	KindAmigaCD32             // amigacd32: CD path patched into the core config
)

// Kind returns the launcher a core needs.
func (c Core) Kind() Kind {
	switch c.ID {
	case "arcade", "stv", "laserdisc":
		return KindMRA
	case "ao486", "x68k", "mgls":
		return KindOwnMGL
	case "amiga":
		return KindAmiga
	case "amigacd32":
		return KindAmigaCD32
	}
	return KindROM
}

// Disc is true for CD-based cores, whose games are never loaded from zips.
func (c Core) Disc() bool {
	switch c.ID {
	case "saturn", "psx", "megacd", "neogeocd", "tgfx16cd", "cdi", "amigacd32", "3do":
		return true
	}
	return false
}

// HasExt reports whether path ends in one of the core's ROM extensions.
// Cores without a list accept anything, as main does.
func (c Core) HasExt(path string) bool {
	if len(c.Exts) == 0 {
		return true
	}
	lower := strings.ToLower(path)
	for _, e := range c.Exts {
		if strings.HasSuffix(lower, e) {
			return true
		}
	}
	return false
}

// Get returns a core by SAM name.
func Get(id string) (Core, bool) {
	c, ok := table[strings.ToLower(strings.TrimSpace(id))]
	return c, ok
}

// IDs lists every known core, sorted.
func IDs() []string {
	out := make([]string, 0, len(table))
	for id := range table {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// MGL returns the MGL main writes to /tmp/SAM_Game.mgl for a ROM: a closed
// root element and an XML-escaped path, with the core's slot index.
func (c Core) MGL(rompath string) string {
	index := c.Index
	// SuperGrafx games have their own slot in the TurboGrafx core.
	if c.ID == "tgfx16" && strings.HasSuffix(strings.ToLower(rompath), ".sgx") {
		index = 1
	}
	var b strings.Builder
	b.WriteString("<mistergamedescription>\n")
	fmt.Fprintf(&b, "    <rbf>%s/%s</rbf>\n", c.RBFDir, c.MGLCore)
	if c.SetName != "" {
		fmt.Fprintf(&b, "    <setname>%s</setname>\n", c.SetName)
	}
	fmt.Fprintf(&b, "    <file delay=\"%d\" type=\"%s\" index=\"%d\" path=\"%s\"/>\n",
		c.Delay, c.Type, index, escapeAttr("../../../../.."+rompath))
	b.WriteString("</mistergamedescription>\n")
	return b.String()
}

var attrEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

func escapeAttr(s string) string { return attrEscaper.Replace(s) }
