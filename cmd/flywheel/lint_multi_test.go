package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/suzworx/flywheel/internal/flywheel"
)

// lintNoOwnsBrief writes a brief with no owns: header (a problem) to dir/name.
func lintNoOwnsBrief(t *testing.T, dir, name string) string {
	t.Helper()
	body := "needs: none\ngate: exit 0\n\n# TASK: no owns\n\n## Checks\nrun the gates.\n\n## Rules\n- At most one write per response.\n"
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatalf("write brief: %v", err)
	}
	return p
}

// TestLintMultipleClean checks lint takes two clean briefs, prints a count
// line for each in the order given, and exits 0.
func TestLintMultipleClean(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	a := lintProbeBrief(t, dir, "a.md", "exit 0")
	b := lintProbeBrief(t, dir, "b.md", "exit 0")
	out, code := runLintProcess(t, a, b, "--dir", dir)
	if code != 0 {
		t.Fatalf("lint of two clean briefs: exit %d, want 0\n%s", code, out)
	}
	for _, p := range []string{a, b} {
		if !strings.Contains(out, "lint: "+p+": 0 problems, ") {
			t.Errorf("lint output lacks the count line for %s:\n%s", p, out)
		}
	}
	if strings.Index(out, a) > strings.Index(out, b) {
		t.Errorf("briefs linted out of order:\n%s", out)
	}
}

// TestLintMultipleProblem checks one clean brief and one with a problem exit
// 1, and both briefs are still reported.
func TestLintMultipleProblem(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	clean := lintProbeBrief(t, dir, "clean.md", "exit 0")
	bad := lintNoOwnsBrief(t, dir, "bad.md")
	out, code := runLintProcess(t, clean, bad, "--dir", dir)
	if code != 1 {
		t.Fatalf("lint of a clean and a bad brief: exit %d, want 1\n%s", code, out)
	}
	if !strings.Contains(out, "lint: "+clean+": 0 problems, ") {
		t.Errorf("clean brief not reported:\n%s", out)
	}
	if !strings.Contains(out, "lint: "+bad+": problem: ") {
		t.Errorf("bad brief's problem not reported:\n%s", out)
	}
}

// TestLintMultipleMissing checks a missing brief prints an error, the next
// brief is still linted, and the exit status is 1.
func TestLintMultipleMissing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	clean := lintProbeBrief(t, dir, "clean.md", "exit 0")
	missing := filepath.Join(dir, "missing.md")
	out, code := runLintProcess(t, missing, clean, "--dir", dir)
	if code != 1 {
		t.Fatalf("lint of a missing and a clean brief: exit %d, want 1\n%s", code, out)
	}
	if !strings.Contains(out, "flywheel lint: ") {
		t.Errorf("missing brief's error not printed:\n%s", out)
	}
	if !strings.Contains(out, "lint: "+clean+": 0 problems, ") {
		t.Errorf("clean brief after a missing one not linted:\n%s", out)
	}
}

// TestLintMultipleProbeUsage checks --probe with two briefs is a usage error
// (exit 2) that runs no gate and records nothing.
func TestLintMultipleProbeUsage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	a := lintProbeBrief(t, dir, "a.md", "echo x > marker; exit 0")
	b := lintProbeBrief(t, dir, "b.md", "echo x > marker; exit 0")
	out, code := runLintProcess(t, a, b, "--probe", "--task", "T1", "--dir", dir)
	if code != 2 {
		t.Fatalf("lint --probe of two briefs: exit %d, want 2\n%s", code, out)
	}
	if !strings.Contains(out, "--probe lints exactly one brief") {
		t.Errorf("usage message missing:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "marker")); err == nil {
		t.Errorf("a usage error ran a gate: marker exists")
	}
	if evs, err := flywheel.ReadEvents(dir); err != nil || len(evs) != 0 {
		t.Errorf("a usage error recorded %d events (err %v), want 0", len(evs), err)
	}
}

// TestLintNoBrief checks lint with no brief is a usage error (exit 2).
func TestLintNoBrief(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	out, code := runLintProcess(t, "--dir", dir)
	if code != 2 || !strings.Contains(out, "at least one brief is required") {
		t.Errorf("lint with no brief: exit %d, stderr %q; want exit 2 and the usage message", code, out)
	}
}
