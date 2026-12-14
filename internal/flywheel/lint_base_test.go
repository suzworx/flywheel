package flywheel

import (
	"os"
	"path/filepath"
	"testing"
)

// lintBaseRepo is a repository on main holding a.go, with branch feat adding
// b.go; the checkout is back on main, so b.go exists only on feat.
func lintBaseRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	initGitRepoAt(t, dir)
	writeCommit(t, dir, "a.go")
	git(t, dir, []string{"branch", "-M", "main"})
	git(t, dir, []string{"checkout", "-q", "-b", "feat"})
	writeCommit(t, dir, "b.go")
	git(t, dir, []string{"checkout", "-q", "main"})
	return dir
}

// lintBaseBrief writes a brief owning owns outside the repository and returns its
// path.
func lintBaseBrief(t *testing.T, owns string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "brief.txt")
	brief := "owns: " + owns + "\nneeds: none\ngate: go test ./...\n\n# TASK: x\n\n## Checks\nAt most one write per response.\n"
	if err := os.WriteFile(path, []byte(brief), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestLintBriefBaseEmptyChecksCheckout: with no base, owns resolve against the
// checkout, where b.go (only on feat) does not exist.
func TestLintBriefBaseEmptyChecksCheckout(t *testing.T) {
	t.Parallel()
	dir := lintBaseRepo(t)
	res, err := LintBriefBase(dir, lintBaseBrief(t, "b.go"), "")
	if err != nil {
		t.Fatalf("LintBriefBase() error = %v", err)
	}
	if !hasText(res.Problems, "owns path b.go does not exist under "+dir) {
		t.Errorf("problems = %v, want the owns path b.go does not exist problem", res.Problems)
	}
}

// TestLintBriefBaseResolvesOwnsOnBase: with base feat, owns resolve against
// feat's tree, so b.go is no problem and there is no HEAD warning.
func TestLintBriefBaseResolvesOwnsOnBase(t *testing.T) {
	t.Parallel()
	dir := lintBaseRepo(t)
	res, err := LintBriefBase(dir, lintBaseBrief(t, "b.go"), "feat")
	if err != nil {
		t.Fatalf("LintBriefBase() error = %v", err)
	}
	if hasText(res.Problems, "b.go") {
		t.Errorf("problems = %v, want no owns problem for b.go", res.Problems)
	}
	if hasText(res.Warnings, "checkout HEAD") {
		t.Errorf("warnings = %v, want no HEAD warning with a base", res.Warnings)
	}
}

// TestLintBriefBaseNotACommit: a base that names no commit is a problem, and
// the owns existence checks are skipped.
func TestLintBriefBaseNotACommit(t *testing.T) {
	t.Parallel()
	dir := lintBaseRepo(t)
	res, err := LintBriefBase(dir, lintBaseBrief(t, "b.go"), "nope")
	if err != nil {
		t.Fatalf("LintBriefBase() error = %v", err)
	}
	if !hasText(res.Problems, "--base nope is not a commit in "+dir) {
		t.Errorf("problems = %v, want the --base nope is not a commit problem", res.Problems)
	}
	if hasText(res.Problems, "owns path") {
		t.Errorf("problems = %v, want no owns existence problem when the base is invalid", res.Problems)
	}
}
