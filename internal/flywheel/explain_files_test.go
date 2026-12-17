package flywheel

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestExplainInLandedUnit checks a landed unit's title, brief text, numstat
// files (a binary file as -1/-1) and patch, and that a root commit diffs
// against the empty tree.
func TestExplainInLandedUnit(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	initRepo(t, dir)
	root := git(t, dir, []string{"rev-parse", "HEAD"})
	writeTestFile(t, dir, "a.go", "package x\n\nfunc F() {}\n")
	writeTestFile(t, dir, "bin.dat", "\x00\x01\x02")
	git(t, dir, []string{"add", "a.go", "bin.dat"})
	git(t, dir, []string{"commit", "-m", "work"})
	head := git(t, dir, []string{"rev-parse", "HEAD"})
	brief := "owns: a.go, bin.dat\nneeds: none\ngate: go build ./...\n  continued\n\n# TASK: add F to the package\n\nWork: details.\n"
	writeTestFile(t, dir, ".flywheel/briefs/T1.txt", brief)
	events := []Event{
		{TS: "2026-12-17T10:00:00Z", Task: "T1", Kind: "planned", Brief: ".flywheel/briefs/T1.txt", Owns: []string{"a.go", "bin.dat"}},
		{TS: "2026-12-17T10:05:00Z", Task: "T1", Kind: "landed", Commit: head},
		{TS: "2026-12-17T10:06:00Z", Task: "R", Kind: "planned", Brief: "missing.txt"},
		{TS: "2026-12-17T10:07:00Z", Task: "R", Kind: "landed", Commit: root},
	}
	x, err := ExplainIn(dir, events, "T1")
	if err != nil {
		t.Fatalf("ExplainIn: %v", err)
	}
	if x.Title != "add F to the package" {
		t.Errorf("Title = %q, want %q", x.Title, "add F to the package")
	}
	if x.BriefText != brief {
		t.Errorf("BriefText = %q, want the brief file's text", x.BriefText)
	}
	want := []ExplainFile{{Path: "a.go", Added: 2, Deleted: 0}, {Path: "bin.dat", Added: -1, Deleted: -1}}
	if !slices.Equal(x.Files, want) {
		t.Errorf("Files = %+v, want %+v", x.Files, want)
	}
	patch, err := ExplainDiff(dir, events, "T1")
	if err != nil {
		t.Fatalf("ExplainDiff: %v", err)
	}
	for _, s := range []string{"diff --git a/a.go b/a.go", "+func F() {}", "bin.dat"} {
		if !strings.Contains(strings.ReplaceAll(patch, "\r\n", "\n"), s) {
			t.Errorf("patch lacks %q:\n%s", s, patch)
		}
	}

	r, err := ExplainIn(dir, events, "R")
	if err != nil {
		t.Fatalf("ExplainIn root: %v", err)
	}
	if r.Title != "" || r.BriefText != "" {
		t.Errorf("missing brief: Title %q, BriefText %q; want both empty", r.Title, r.BriefText)
	}
	if wantRoot := []ExplainFile{{Path: "a.go", Added: 1, Deleted: 0}}; !slices.Equal(r.Files, wantRoot) {
		t.Errorf("root commit Files = %+v, want %+v", r.Files, wantRoot)
	}
}

// TestExplainInNoChange checks a unit with no brief and no commit: title "",
// files [] (never null) and --diff's ErrNoChange.
func TestExplainInNoChange(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	events := []Event{{TS: "2026-12-17T10:00:00Z", Task: "T1", Kind: "planned"}}
	x, err := ExplainIn(dir, events, "T1")
	if err != nil {
		t.Fatalf("ExplainIn: %v", err)
	}
	if x.Title != "" || x.Files == nil || len(x.Files) != 0 {
		t.Errorf("Title %q, Files %#v; want \"\" and an empty non-nil slice", x.Title, x.Files)
	}
	if _, err := ExplainDiff(dir, events, "T1"); !errors.Is(err, ErrNoChange) {
		t.Errorf("ExplainDiff error = %v, want ErrNoChange", err)
	}
}

// TestExplainInWorktree checks a dispatched, unlanded unit: its worktree's
// edits and new files against its base, with the shared index untouched.
func TestExplainInWorktree(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	wt := t.TempDir()
	initRepo(t, wt)
	base := git(t, wt, []string{"rev-parse", "HEAD"})
	writeTestFile(t, wt, "a.go", "package y\n")
	writeTestFile(t, wt, "new.go", "package x\n\nvar V = 1\n")
	events := []Event{
		{TS: "2026-12-17T10:00:00Z", Task: "T1", Kind: "planned"},
		{TS: "2026-12-17T10:01:00Z", Task: "T1", Kind: "dispatched", Attempt: "r1", Workdir: wt, Base: base},
	}
	x, err := ExplainIn(dir, events, "T1")
	if err != nil {
		t.Fatalf("ExplainIn: %v", err)
	}
	want := []ExplainFile{{Path: "a.go", Added: 1, Deleted: 1}, {Path: "new.go", Added: 3, Deleted: 0}}
	if !slices.Equal(x.Files, want) {
		t.Errorf("Files = %+v, want %+v", x.Files, want)
	}
	if out := git(t, wt, []string{"status", "--porcelain"}); !strings.Contains(out, "?? new.go") {
		t.Errorf("shared index changed: status %q, want new.go still untracked", out)
	}
	if out := git(t, wt, []string{"diff", "--cached", "--name-only"}); out != "" {
		t.Errorf("shared index changed: staged %q, want nothing", out)
	}
	patch, err := ExplainDiff(dir, events, "T1")
	if err != nil || !strings.Contains(patch, "+var V = 1") {
		t.Errorf("ExplainDiff = %q, %v; want the new file's line", patch, err)
	}
}

// TestExplainBriefBodyTitle checks the title skips the header block (continuations
// included), never mistakes prose with a colon for a header, and caps.
func TestExplainBriefBodyTitle(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("x", 130)
	cases := []struct{ name, in, want string }{
		{"title header wins", "owns: a\ntitle: Ship the widget\ngate: go test\n\n# TASK: other\n", "Ship the widget"},
		{"first title line", "title: One\ntitle: Two\n", "One"},
		{"heading", "owns: a\ngate[quiet]: go test\n\n# TASK: do it\n", "do it"},
		{"heading anywhere", "owns: a\n\nWork only in the worktree.\n\n## Goal\n", "Goal"},
		{"task without colon", "### TASK fix land\n", "fix land"},
		{"h4 is not a heading", "owns: a\n\n#### deep\nReal line\n", "Real line"},
		{"fenced comment", "owns: a\n\n```sh\n# not a title\n```\nAfter the fence\n", "After the fence"},
		{"boilerplate skipped", "owns: a\n\nWork only in the current working directory (rules: x).\nRead AGENTS.md first.\nYou are a worker.\nStay inside owns.\nMake land warn on cleanup.\n", "Make land warn on cleanup."},
		{"prose with colon", "owns: a\n\nWire it (rules: none).\n", "Wire it (rules: none)."},
		{"continuation", "owns: a,\n  b\nkind: fix\nFirst line\n", "First line"},
		{"header only", "owns: a\nneeds: none\n", ""},
		{"only boilerplate", "owns: a\n\nWork only in here.\n", ""},
		{"crlf", "owns: a\r\n\r\nTitle\r\n", "Title"},
		{"capped", long + "\n", long[:120]},
	}
	for _, c := range cases {
		if got := UnitTitle("", []byte(c.in)); got != c.want {
			t.Errorf("%s: UnitTitle = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestExplainCapUTF8 checks the brief text cap never splits a rune.
func TestExplainCapUTF8(t *testing.T) {
	t.Parallel()
	if got := capUTF8([]byte("aé"), 2); got != "a" {
		t.Errorf("capUTF8 = %q, want %q", got, "a")
	}
	if got := capUTF8([]byte("abc"), 5); got != "abc" {
		t.Errorf("capUTF8 = %q, want %q", got, "abc")
	}
}

// TestExplainTitleHeaderKey checks `title:` is header metadata: parsed into
// Title (the first line winning) and never an owns entry or a gate.
func TestExplainTitleHeaderKey(t *testing.T) {
	t.Parallel()
	h, err := ParseBriefHeaderBytes([]byte("owns: a.go\ntitle: Ship it: now\ntitle: later\ngate: go build ./...\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if h.Title != "Ship it: now" {
		t.Errorf("Title = %q, want %q", h.Title, "Ship it: now")
	}
	if !slices.Equal(h.Owns, []string{"a.go"}) || !slices.Equal(h.Gates, []string{"go build ./..."}) {
		t.Errorf("Owns %v, Gates %v; want [a.go] and [go build ./...]", h.Owns, h.Gates)
	}
}

// TestExplainTitleLintsClean checks flywheel lint accepts a `title:` line:
// the same brief with and without one lints to the same result.
func TestExplainTitleLintsClean(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTestFile(t, dir, "a.go", "package x\n")
	body := "owns: a.go\nneeds: none\ngate: go build ./...\n\n# TASK: build it\n\nDo it.\n\n## Checks\n\nReport the gates.\n"
	writeTestFile(t, dir, "plain.txt", body)
	writeTestFile(t, dir, "titled.txt", "title: Build the thing\n"+body)
	plain, err := LintBrief(dir, filepath.Join(dir, "plain.txt"))
	if err != nil {
		t.Fatalf("lint plain: %v", err)
	}
	titled, err := LintBrief(dir, filepath.Join(dir, "titled.txt"))
	if err != nil {
		t.Fatalf("lint titled: %v", err)
	}
	if !slices.Equal(plain.Problems, titled.Problems) || !slices.Equal(plain.Warnings, titled.Warnings) {
		t.Errorf("lint with title: %+v; without: %+v; want the same", titled, plain)
	}
}

// TestExplainUnitTitleStripsTaskID checks UnitTitle drops a leading
// "<task>:" or "<task> -" (case-sensitive) and nothing else.
func TestExplainUnitTitleStripsTaskID(t *testing.T) {
	t.Parallel()
	cases := []struct{ task, in, want string }{
		{"land-warn", "# TASK: land-warn: warn on cleanup\n", "warn on cleanup"},
		{"land-warn", "# land-warn - warn on cleanup\n", "warn on cleanup"},
		{"land-warn", "# land-warn : spaced colon\n", "spaced colon"},
		{"land-warn", "# Land-warn: other case\n", "Land-warn: other case"},
		{"land", "# landing: a longer word\n", "landing: a longer word"},
		{"fix", "# fix-foo-bar is hyphenated\n", "fix-foo-bar is hyphenated"},
		{"T1", "# T1:\n", "T1:"},
		{"T1", "title: T1: from the header\n", "from the header"},
	}
	for _, c := range cases {
		if got := UnitTitle(c.task, []byte(c.in)); got != c.want {
			t.Errorf("UnitTitle(%q, %q) = %q, want %q", c.task, c.in, got, c.want)
		}
	}
}

// TestExplainFillTaskTitles checks state --json's titles: the brief's
// title with the task id dropped, "" for a missing brief, and none in the
// persisted .flywheel/state.json.
func TestExplainFillTaskTitles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTestFile(t, dir, ".flywheel/briefs/T1.txt", "owns: a.go\ngate: go build ./...\n\n# TASK: T1: add the widget\n")
	if err := AppendEvents(dir, []Event{
		{Task: "T1", Kind: "planned", Brief: ".flywheel/briefs/T1.txt"},
		{Task: "T2", Kind: "planned", Brief: ".flywheel/briefs/missing.txt"},
	}); err != nil {
		t.Fatalf("append: %v", err)
	}
	st, err := WriteState(dir)
	if err != nil {
		t.Fatalf("WriteState: %v", err)
	}
	FillTaskTitles(dir, &st)
	got := map[string]string{}
	for _, ts := range st.Tasks {
		got[ts.ID] = ts.Title
	}
	if got["T1"] != "add the widget" || got["T2"] != "" {
		t.Errorf("titles = %v, want T1 %q and T2 empty", got, "add the widget")
	}
	b, err := os.ReadFile(filepath.Join(dir, ".flywheel", "state.json"))
	if err != nil {
		t.Fatalf("read state.json: %v", err)
	}
	if strings.Contains(string(b), `"title"`) {
		t.Errorf("state.json carries a title:\n%s", b)
	}
}
