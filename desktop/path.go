package main

import (
	"path/filepath"
	"strings"
)

// pathMarker precedes the PATH a login shell prints, so whatever its profile echoes
// before it is ignored.
const pathMarker = "__FLYWHEEL_PATH__"

// shellPath is the PATH in a login shell's output: the text after the last pathMarker,
// "" when there is none.
func shellPath(out string) string {
	i := strings.LastIndex(out, pathMarker)
	if i < 0 {
		return ""
	}
	return strings.TrimSpace(out[i+len(pathMarker):])
}

// MergePath is current with the login shell's PATH entries in front and every extra
// directory not already present at the end; entries keep their first position,
// duplicates and empty entries are dropped. sep is the list separator.
func MergePath(sep, login, current string, extra []string) string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		key := filepath.Clean(p)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, p)
	}
	for _, list := range []string{login, current} {
		for _, p := range strings.Split(list, sep) {
			add(p)
		}
	}
	for _, p := range extra {
		add(p)
	}
	return strings.Join(out, sep)
}
