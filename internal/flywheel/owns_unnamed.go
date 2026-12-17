package flywheel

import (
	"os"
	"path/filepath"
	"strings"
)

// runNames returns a lookup that reports whether any of task's run files
// (<dir>/.flywheel/runs/<task>.<attempt>.jsonl, every attempt) names abs
// (issue #1039). A worker that writes into a sibling worktree has to name
// the file's absolute path in a tool call, and every tool call is in its run
// files, so a sibling change no run file names is not the worker's: the lead
// working in the main checkout while a worktree unit runs must not fail that
// unit's owns check. The run files are read once, on the first call. ok is
// false when no run file exists or one cannot be read: the caller then fails
// closed and keeps the path outside. Matching is case-insensitive on every OS
// and separator-blind: at load the text is lower-cased, every JSON-escaped
// backslash pair becomes "/" and then every remaining backslash becomes "/";
// abs is lower-cased with every backslash turned into "/". A path written with
// forward slashes, backslashes, JSON-escaped backslashes or any mix of them
// therefore matches. The load also turns JSON escapes such as \n into /n,
// which only adds matches: more matches mean more outside, the safe side.
func runNames(dir, task string) func(abs string) (named bool, ok bool) {
	var (
		loaded bool
		text   string
		readOK bool
	)
	load := func() {
		loaded = true
		runs := filepath.Join(dir, ".flywheel", "runs")
		entries, err := os.ReadDir(runs)
		if err != nil {
			return
		}
		var b strings.Builder
		found := false
		for _, e := range entries {
			if e.IsDir() || !isRunFileOf(e.Name(), task) {
				continue
			}
			data, err := os.ReadFile(filepath.Join(runs, e.Name()))
			if err != nil {
				return
			}
			found = true
			b.Write(data)
			b.WriteByte('\n')
		}
		s := strings.ToLower(b.String())
		s = strings.ReplaceAll(s, `\\`, "/")
		s = strings.ReplaceAll(s, `\`, "/")
		text, readOK = s, found
	}
	return func(abs string) (bool, bool) {
		if !loaded {
			load()
		}
		if !readOK {
			return false, false
		}
		needle := strings.ReplaceAll(strings.ToLower(abs), `\`, "/")
		return strings.Contains(text, needle), true
	}
}

// isRunFileOf reports whether name is exactly task + "." + <attempt> +
// ".jsonl" with a non-empty attempt id of letters and digits (r1, c2), so
// task "a" never claims "a-b.r1.jsonl".
func isRunFileOf(name, task string) bool {
	rest, ok := strings.CutPrefix(name, task+".")
	if !ok {
		return false
	}
	attempt, ok := strings.CutSuffix(rest, ".jsonl")
	if !ok || attempt == "" {
		return false
	}
	for _, r := range attempt {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}
