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
	if c.RBFDir != "" {
		fmt.Fprintf(&b, "    <rbf>%s/%s</rbf>\n", escapeAttr(c.RBFDir), escapeAttr(c.MGLCore))
	} else {
		fmt.Fprintf(&b, "    <rbf>%s</rbf>\n", escapeAttr(c.MGLCore))
	}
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

// ForMGL names the SAM core an MGL's game is for, as SAM would have played
// it directly: rbf is the MGL's <rbf> ("_Console/NES", "_Console/
// NESZapper_20240101.rbf"), setname its <setname>, file the game it loads
// (empty when none). The core file's name picks the core, the setname or
// the file's extension tells cores that share one apart (gb / gbc, sms /
// gg). A core file SAM doesn't know (NESZapper) goes by the extension,
// then by the known core its name starts with. Unknown: the core file's
// name in lower case, never "mgls".
func ForMGL(rbf, setname, file string) string {
	base := rbfName(rbf)
	if base == "" {
		return ""
	}
	byExt := func(ids []string) []string {
		var out []string
		for _, id := range ids {
			if c := table[id]; file != "" && len(c.Exts) > 0 && c.HasExt(file) {
				out = append(out, id)
			}
		}
		return out
	}
	var named []string
	for _, id := range IDs() {
		if c := table[id]; id != "mgls" && c.MGLCore != "" && strings.EqualFold(c.MGLCore, base) {
			named = append(named, id)
		}
	}
	if len(named) > 1 {
		for _, id := range named {
			if setname != "" && strings.EqualFold(table[id].SetName, setname) {
				return id
			}
		}
		if e := byExt(named); len(e) > 0 {
			named = e
		}
		// no setname: the core's own system (nes, not fds; sms, not gg)
		for _, id := range named {
			if strings.EqualFold(id, table[id].MGLCore) {
				return id
			}
		}
		for _, id := range named {
			if table[id].SetName == "" {
				return id
			}
		}
	}
	if len(named) > 0 {
		return named[0]
	}
	var all []string
	for _, id := range IDs() {
		if k := table[id].Kind(); id != "mgls" && k == KindROM {
			all = append(all, id)
		}
	}
	prefixed := func(ids []string) string {
		best := ""
		for _, id := range ids {
			m := table[id].MGLCore
			if len(base) < len(m) || !strings.EqualFold(base[:len(m)], m) {
				continue
			}
			// the longest name wins; on a tie the core's own system
			if b := table[best].MGLCore; len(m) > len(b) || len(m) == len(b) && strings.EqualFold(id, m) {
				best = id
			}
		}
		return best
	}
	if e := byExt(all); len(e) == 1 {
		return e[0]
	} else if len(e) > 1 {
		if id := prefixed(e); id != "" {
			return id
		}
		return e[0]
	}
	if id := prefixed(all); id != "" {
		return id
	}
	return strings.ToLower(base)
}

// WithRBF returns a copy of c with optional ini overrides applied:
//   - pathRBF (<core>pathrbf / pathrbf_<core>): RBF folder (e.g. "_Unstable"),
//     or a full .rbf file path (e.g. "_Unstable/Saturn_Dual.rbf").
//   - rbf (<core>rbf / rbf_<core>): RBF name ("Saturn_Dual") or folder/name
//     ("_Unstable/Saturn_Dual", with or without ".rbf" or "/media/fat/").
//
// When the RBF name itself changes, LaunchName updates to match so per-core
// mute targets the custom core's config files.
func (c Core) WithRBF(pathRBF, rbf string) Core {
	origCore := c.MGLCore
	clean := func(s string) string {
		s = strings.TrimSpace(s)
		s = strings.ReplaceAll(s, `\`, "/")
		if strings.HasPrefix(strings.ToLower(s), "/media/fat/") {
			s = s[len("/media/fat/"):]
		}
		return strings.Trim(s, "/")
	}
	stripExt := func(s string) (string, bool) {
		if strings.HasSuffix(strings.ToLower(s), ".rbf") {
			return s[:len(s)-4], true
		}
		return s, false
	}
	if p := clean(pathRBF); p != "" {
		if noExt, hadExt := stripExt(p); hadExt {
			if i := strings.LastIndexByte(noExt, '/'); i >= 0 {
				c.RBFDir, c.MGLCore = noExt[:i], noExt[i+1:]
			} else if noExt != "" {
				c.MGLCore = noExt
			}
		} else {
			c.RBFDir = p
		}
	}
	if r := clean(rbf); r != "" {
		r, _ = stripExt(r)
		if i := strings.LastIndexByte(r, '/'); i >= 0 {
			c.RBFDir, c.MGLCore = r[:i], r[i+1:]
		} else if r != "" {
			c.MGLCore = r
		}
	}
	if c.MGLCore != origCore && c.MGLCore != "" {
		c.LaunchName = rbfName(c.MGLCore)
	}
	if c.ID == "gba" && strings.Contains(strings.ToLower(c.MGLCore), "accuracy") {
		// GBA_MiSTer's accuracy branch (borders core) declares "FS1,GBA,Load,..."
		// (ioctl index 1) instead of master's "FS,GBA,Load,..." (index 0).
		c.Index = 1
	}
	return c
}

// rbfName is the core file's name in an MGL's <rbf>, without folder,
// extension or build date: "_Console/Genesis_20240101.rbf" is "Genesis".
func rbfName(rbf string) string {
	b := strings.TrimSpace(rbf)
	if i := strings.LastIndexAny(b, `/\`); i >= 0 {
		b = b[i+1:]
	}
	if strings.HasSuffix(strings.ToLower(b), ".rbf") {
		b = b[:len(b)-4]
	}
	if i := strings.LastIndexByte(b, '_'); i >= 0 && len(b)-i == 9 && strings.Trim(b[i+1:], "0123456789") == "" {
		b = b[:i]
	}
	return b
}
