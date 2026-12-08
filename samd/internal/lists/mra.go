package lists

import (
	"io"
	"os"
	"strings"
	"sync"
)

var mraCache sync.Map // path -> orientation

// MRAOrientation reads an MRA's <rotation> tag: "horizontal", "vertical",
// or "" when the file has none or cannot be read. Results are kept for the
// life of samd; an MRA's rotation does not change.
func MRAOrientation(game string) string {
	if !strings.EqualFold(pathExt(game), ".mra") {
		return ""
	}
	if v, ok := mraCache.Load(game); ok {
		return v.(string)
	}
	o := ""
	if f, err := os.Open(game); err == nil {
		b, _ := io.ReadAll(io.LimitReader(f, 64<<10))
		f.Close()
		o = rotation(string(b))
		mraCache.Store(game, o)
	}
	return o
}

// rotation classifies the text of an MRA's <rotation> tag: "horizontal",
// "vertical (cw)", "vertical (ccw)", or degrees.
func rotation(mra string) string {
	l := strings.ToLower(mra)
	i := strings.Index(l, "<rotation>")
	if i < 0 {
		return ""
	}
	v := l[i+len("<rotation>"):]
	if j := strings.Index(v, "<"); j >= 0 {
		v = v[:j]
	}
	v = strings.TrimSpace(v)
	switch {
	case strings.Contains(v, "vertical"), strings.HasPrefix(v, "90"), strings.HasPrefix(v, "270"):
		return "vertical"
	case strings.Contains(v, "horizontal"), v == "0", v == "180":
		return "horizontal"
	}
	return ""
}

func pathExt(p string) string {
	if i := strings.LastIndexByte(p, '.'); i >= 0 && !strings.ContainsRune(p[i:], '/') {
		return p[i:]
	}
	return ""
}
