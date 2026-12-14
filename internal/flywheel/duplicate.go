package flywheel

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"unicode"
)

// duplicateStopWords are title words too common to say two briefs describe
// the same work: function words, and words every flywheel brief uses.
var duplicateStopWords = map[string]bool{
	"with": true, "from": true, "that": true, "this": true, "when": true,
	"without": true, "into": true, "each": true, "every": true, "uses": true,
	"used": true, "make": true, "makes": true, "flywheel": true, "unit": true,
	"units": true, "task": true,
}

// BriefTitle returns the title of a brief: the text after `# TASK` on the
// first line starting with it, with the leading ':' and spaces trimmed. It
// returns "" when no line starts with `# TASK`.
func BriefTitle(content []byte) string {
	for _, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if rest, ok := strings.CutPrefix(line, "# TASK"); ok {
			return strings.TrimSpace(strings.TrimLeft(rest, ": "))
		}
	}
	return ""
}

// titleWords returns the distinctive words of a brief title, lowercased. A
// task id prefix ending in ':' is dropped, words under four characters and
// stop words are dropped, and a trailing "s" is folded off longer words so
// "worktrees" and "worktree" match.
func titleWords(title string) map[string]bool {
	words := map[string]bool{}
	if first, rest, ok := strings.Cut(strings.TrimSpace(title), " "); ok && strings.HasSuffix(first, ":") {
		title = rest
	}
	isWordRune := func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }
	for _, w := range strings.FieldsFunc(strings.ToLower(title), isWordRune) {
		if len(w) < 4 {
			continue
		}
		if len(w) > 4 {
			w = strings.TrimSuffix(w, "s")
		}
		if duplicateStopWords[w] {
			continue
		}
		words[w] = true
	}
	return words
}

// sharedWords returns the words both sets hold, sorted.
func sharedWords(a, b map[string]bool) []string {
	var out []string
	for w := range a {
		if b[w] {
			out = append(out, w)
		}
	}
	sort.Strings(out)
	return out
}

// plainOwnsEntries returns the owns entries that are not negated ("!path").
func plainOwnsEntries(owns []string) []string {
	var out []string
	for _, o := range owns {
		if _, neg := negatedEntry(o); !neg {
			out = append(out, o)
		}
	}
	return out
}

// sharedOwns returns the owns paths that a and b both cover, sorted and
// deduplicated. It uses the collision rule of ownsCollisionWith: an entry
// is shared when the other list contains it (equal, a directory prefix, or
// a shell pattern), checked both ways, ignoring negated entries. Flywheel's
// own .flywheel paths are never reported, since every owns list covers them.
func sharedOwns(a, b []string) []string {
	plainA, plainB := plainOwnsEntries(a), plainOwnsEntries(b)
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		if !seen[p] && !isFlywheelOwnPath(p) {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, p := range plainA {
		if ownsContains(plainB, p) {
			add(p)
		}
	}
	for _, p := range plainB {
		if ownsContains(plainA, p) {
			add(p)
		}
	}
	sort.Strings(out)
	return out
}

// DuplicateWarnings returns a warning for each other in-flight task whose
// brief looks like the same work as task's brief h with title. In-flight
// means a derived status other than landed or withdrawn; a task with no
// planned brief, or whose brief or header cannot be read, is skipped. A
// warning is raised when the two briefs share owns paths and at least two
// title words, or when they share at least three title words covering 60%
// of the smaller word set. It only warns: a refusal would stop work that is
// sometimes legitimately overlapping. The warnings are sorted by task id.
func DuplicateWarnings(dir string, events []Event, task string, h BriefHeader, title string) []string {
	st := Derive(events)
	mine := titleWords(title)
	var others []TaskState
	for _, ts := range st.Tasks {
		if ts.ID == task || ts.Status == "landed" || ts.Status == "withdrawn" || ts.Brief == "" {
			continue
		}
		others = append(others, ts)
	}
	sort.Slice(others, func(i, j int) bool { return others[i].ID < others[j].ID })

	var warnings []string
	for _, ts := range others {
		oh, _, err := AttemptBrief(dir, events, ts.ID)
		if err != nil {
			continue
		}
		content, err := os.ReadFile(resolveBriefPath(dir, ts.Brief))
		if err != nil {
			continue
		}
		theirs := titleWords(BriefTitle(content))
		shared := sharedWords(mine, theirs)
		paths := sharedOwns(h.Owns, oh.Owns)
		smaller := min(len(mine), len(theirs))
		overlapping := len(paths) > 0 && len(shared) >= 2
		similar := len(shared) >= 3 && 5*len(shared) >= 3*smaller
		if !overlapping && !similar {
			continue
		}
		msg := fmt.Sprintf("warning: %s (%s) may be the same work: shared title words %s", ts.ID, ts.Status, strings.Join(shared, ", "))
		if len(paths) > 0 {
			msg += "; shared owns " + strings.Join(paths, ", ")
		}
		msg += "; check before building, or order it with needs: " + ts.ID
		warnings = append(warnings, msg)
	}
	return warnings
}
