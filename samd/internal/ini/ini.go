// Package ini reads MiSTer_SAM.ini, which is a bash file of key=value lines.
// Only plain assignments are understood; anything else is ignored, the same
// as a value bash would not set from a simple "source".
package ini

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// Values holds the assignments of an ini file. Later lines win, as in bash.
type Values map[string]string

// Load reads path. A missing file gives empty values and no error.
func Load(path string) (Values, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return Values{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(bufio.NewScanner(f)), nil
}

// Parse reads key=value lines from s.
func Parse(s *bufio.Scanner) Values {
	v := Values{}
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		line = strings.TrimPrefix(line, "declare -g ")
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := line[:eq]
		if !validKey(key) {
			continue
		}
		v[key] = value(line[eq+1:])
	}
	return v
}

func validKey(k string) bool {
	for i, c := range k {
		if c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (i > 0 && c >= '0' && c <= '9') {
			continue
		}
		return false
	}
	return true
}

// value strips quotes and a trailing comment the way bash would for the
// simple forms the ini uses: "x", 'x', or a bare word.
func value(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if raw[0] == '(' {
		// A bash array, such as exclude=( readme unsupported bios ).
		if end := strings.IndexByte(raw, ')'); end > 0 {
			return "(" + strings.TrimSpace(raw[1:end]) + ")"
		}
	}
	if q := raw[0]; q == '"' || q == '\'' {
		if end := strings.IndexByte(raw[1:], q); end >= 0 {
			return raw[1 : end+1]
		}
		return raw[1:]
	}
	if i := strings.IndexAny(raw, " \t"); i >= 0 {
		raw = raw[:i]
	}
	return raw
}

// Bool is true for yes/true/1 in any case.
func (v Values) Bool(key string, def bool) bool {
	s, ok := v[key]
	if !ok || s == "" {
		return def
	}
	switch strings.ToLower(s) {
	case "yes", "true", "1", "y", "on":
		return true
	case "no", "false", "0", "n", "off":
		return false
	}
	return def
}

// Int returns the value as a number, or def when unset or not a number.
func (v Values) Int(key string, def int) int {
	n, err := strconv.Atoi(v[key])
	if err != nil {
		return def
	}
	return n
}

// List returns a bash array value "( a b c )" as its words, or a quoted
// comma list "a,b,c" as its items. Empty items are dropped.
func (v Values) List(key string) []string {
	s := strings.TrimSpace(v[key])
	var parts []string
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		parts = strings.Fields(s[1 : len(s)-1])
		for i, p := range parts {
			parts[i] = strings.Trim(p, `"'`)
		}
	} else {
		parts = strings.Split(s, ",")
	}
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Lower returns the value in lower case, as bash's declare -l would.
func (v Values) Lower(key, def string) string {
	s, ok := v[key]
	if !ok {
		return def
	}
	return strings.ToLower(s)
}
