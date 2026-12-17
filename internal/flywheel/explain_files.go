package flywheel

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ExplainFile is one file a unit changed, with git's line counts; Added and
// Deleted are -1 for a binary file.
type ExplainFile struct {
	Path    string `json:"path"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
}

const (
	// explainGitTimeout bounds each git call explain makes.
	explainGitTimeout = 30 * time.Second
	// briefTextCap caps Explanation.BriefText.
	briefTextCap = 64 << 10
	// titleCap caps Explanation.Title, in runes.
	titleCap = 120
)

// ErrNoChange is ExplainDiff's error when the unit has no change to show.
var ErrNoChange = errors.New("no change to show")

// ExplainIn is Explain plus the fields read from dir: the brief's title and
// text (from the recorded brief path, relative to dir) and the unit's changed
// files. A missing brief or an unreadable change leaves those fields empty;
// it never fails the explanation.
func ExplainIn(dir string, events []Event, task string) (Explanation, error) {
	x, err := Explain(events, task)
	if err != nil {
		return x, err
	}
	if x.Brief != "" {
		if b, err := os.ReadFile(resolveBriefPath(dir, x.Brief)); err == nil {
			x.Title = UnitTitle(task, b)
			x.BriefText = capUTF8(b, briefTextCap)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), explainGitTimeout)
	defer cancel()
	if c, err := unitChange(ctx, dir, events, x); err == nil {
		if files, err := c.numstat(ctx); err == nil {
			x.Files = files
		}
	}
	return x, nil
}

// ExplainDiff returns the unit's change as a unified patch: its landed
// commit against its parent, else its worktree against its base. The error
// wraps ErrNoChange when there is nothing to show.
func ExplainDiff(dir string, events []Event, task string) (string, error) {
	x, err := Explain(events, task)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), explainGitTimeout)
	defer cancel()
	c, err := unitChange(ctx, dir, events, x)
	if err != nil {
		return "", err
	}
	out, err := gitReadCtx(ctx, c.wd, []string{"diff", c.from, c.to})
	if err != nil {
		return "", fmt.Errorf("diff %s: %w", c.what, err)
	}
	if out == "" {
		return "", fmt.Errorf("%w: %s changed nothing", ErrNoChange, c.what)
	}
	return out, nil
}

// change names two trees to diff in a repository, and what they are.
type change struct {
	wd, from, to, what string
}

// unitChange resolves the unit's change: a landed commit against its first
// parent (the empty tree for a root commit), else its worktree's content
// against the unit's base, hashed with a temporary index (treeHashCtx).
func unitChange(ctx context.Context, dir string, events []Event, x Explanation) (change, error) {
	if x.Commit != "" {
		what := "landed commit " + x.Commit
		if _, err := gitReadCtx(ctx, dir, []string{"rev-parse", "--verify", "--quiet", x.Commit + "^{commit}"}); err != nil {
			return change{}, fmt.Errorf("%s: %w", what, err)
		}
		from := x.Commit + "^"
		if _, err := gitReadCtx(ctx, dir, []string{"rev-parse", "--verify", "--quiet", from}); err != nil {
			empty, err := gitReadCtx(ctx, dir, []string{"hash-object", "-t", "tree", "--stdin"})
			if err != nil {
				return change{}, fmt.Errorf("%s: empty tree: %w", what, err)
			}
			from = strings.TrimSpace(empty)
		}
		return change{wd: dir, from: from, to: x.Commit, what: what}, nil
	}
	wt := filepath.Join(dir, ".flywheel", "worktrees", x.Task)
	if !dirExists(wt) {
		wt = recordedWorkdir(events, x.Task)
	}
	base := UnitBase(events, x.Task)
	if base == "" {
		base = dispatchBase(events, x.Task, "")
	}
	if wt == "" || base == "" || !dirExists(wt) {
		return change{}, fmt.Errorf("%w: task %s has no landed commit and no dispatched worktree with a base", ErrNoChange, x.Task)
	}
	what := "worktree " + wt
	tree, err := treeHashCtx(ctx, wt)
	if err != nil {
		return change{}, fmt.Errorf("%s: %w", what, err)
	}
	return change{wd: wt, from: base, to: tree, what: what}, nil
}

// numstat lists the change's files with git's added and deleted line counts;
// renames show as a delete and an add, binary files as -1 and -1.
func (c change) numstat(ctx context.Context) ([]ExplainFile, error) {
	out, err := gitReadCtx(ctx, c.wd, []string{"diff", "--numstat", "-z", "--no-renames", c.from, c.to})
	if err != nil {
		return nil, fmt.Errorf("numstat %s: %w", c.what, err)
	}
	files := []ExplainFile{}
	for _, rec := range strings.Split(out, "\x00") {
		parts := strings.SplitN(strings.TrimLeft(rec, "\n"), "\t", 3)
		if len(parts) != 3 {
			continue
		}
		files = append(files, ExplainFile{Path: parts[2], Added: numstatCount(parts[0]), Deleted: numstatCount(parts[1])})
	}
	return files, nil
}

// numstatCount parses one numstat count; git's "-" (binary) is -1.
func numstatCount(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return -1
	}
	return n
}

// boilerplateOpeners start the standing instructions many briefs open their
// body with; a line starting with one is never a brief's title.
var boilerplateOpeners = []string{"work only in", "read agents.md", "you are", "stay inside"}

// briefBodyTitle is a brief's one-line name for people, before UnitTitle
// strips the task id and caps it: (1) its `title:` header line; else (2) its first Markdown heading
// (`#` to `###`) outside a code fence, a leading "TASK:" dropped; else (3)
// its first prose line after the header block (the leading `key: value`
// lines and their indented continuations) that is not a boilerplate opener;
// else "".
func briefBodyTitle(b []byte) string {
	if h, err := ParseBriefHeaderBytes(b); err == nil && h.Title != "" {
		return strings.TrimSpace(h.Title)
	}
	lines := strings.Split(string(b), "\n")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	inFence := false
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if h, ok := markdownHeading(t); ok {
			return strings.TrimSpace(h)
		}
	}
	inHeader, inFence := true, false
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") {
			inFence, inHeader = !inFence, false
			continue
		}
		if t == "" || inFence {
			continue
		}
		if inHeader && (line[0] == ' ' || line[0] == '\t' || isHeaderLine(line)) {
			continue
		}
		inHeader = false
		if strings.HasPrefix(t, "#") || isBoilerplate(t) {
			continue
		}
		return strings.TrimSpace(t)
	}
	return ""
}

// UnitTitle is task's title from its brief's bytes b: briefBodyTitle with a
// leading "<task>:" or "<task> -" (the id matched case-sensitively) dropped,
// capped at titleCap runes. flywheel explain and flywheel state --json share
// it, so both name a unit the same way.
func UnitTitle(task string, b []byte) string {
	t := briefBodyTitle(b)
	if task != "" {
		if rest, ok := strings.CutPrefix(t, task); ok {
			r := strings.TrimLeft(rest, " ")
			var stripped string
			switch {
			case strings.HasPrefix(rest, ":"):
				stripped = rest[1:]
			case r != rest && (strings.HasPrefix(r, ":") || strings.HasPrefix(r, "-")):
				stripped = r[1:]
			}
			if s := strings.TrimSpace(stripped); s != "" {
				t = s
			}
		}
	}
	return capTitle(t)
}

// FillTaskTitles sets each task's Title from its brief (UnitTitle), one file
// read per task and no git; a missing or unreadable brief leaves "".
func FillTaskTitles(dir string, st *State) {
	for i := range st.Tasks {
		ts := &st.Tasks[i]
		if ts.Brief == "" {
			continue
		}
		if b, err := os.ReadFile(resolveBriefPath(dir, ts.Brief)); err == nil {
			ts.Title = UnitTitle(ts.ID, b)
		}
	}
}

// markdownHeading returns a `#`, `##` or `###` heading's text with a leading
// "TASK:" (or "TASK ") dropped; ok is false for any other line or an empty
// heading.
func markdownHeading(t string) (string, bool) {
	n := len(t) - len(strings.TrimLeft(t, "#"))
	if n < 1 || n > 3 || len(t) == n || (t[n] != ' ' && t[n] != '\t') {
		return "", false
	}
	h := strings.TrimSpace(t[n:])
	if rest, ok := strings.CutPrefix(h, "TASK"); ok && (rest == "" || rest[0] == ':' || rest[0] == ' ') {
		h = strings.TrimSpace(strings.TrimPrefix(rest, ":"))
	}
	return h, h != ""
}

// isBoilerplate reports whether t opens with a boilerplateOpeners phrase.
func isBoilerplate(t string) bool {
	l := strings.ToLower(t)
	for _, o := range boilerplateOpeners {
		if strings.HasPrefix(l, o) {
			return true
		}
	}
	return false
}

// capTitle trims t and caps it at titleCap runes.
func capTitle(t string) string {
	t = strings.TrimSpace(t)
	if r := []rune(t); len(r) > titleCap {
		t = strings.TrimSpace(string(r[:titleCap]))
	}
	return t
}

// isHeaderLine reports whether line is a brief header line: cutKey's
// `key: value` with a key of one lowercase token (owns, gate[quiet],
// live-gate), never a prose sentence that happens to hold a colon.
func isHeaderLine(line string) bool {
	key, _, ok := cutKey(line)
	if !ok {
		return false
	}
	if base, _, found := gateMarker(key); found {
		key = base
	}
	for i, r := range key {
		if !(r >= 'a' && r <= 'z' || i > 0 && (r >= '0' && r <= '9' || r == '-' || r == '_')) {
			return false
		}
	}
	return true
}

// capUTF8 returns b as a string cut to at most n bytes, never inside a rune.
func capUTF8(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	for n > 0 && !utf8.RuneStart(b[n]) {
		n--
	}
	return string(b[:n])
}
