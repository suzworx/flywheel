package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/suzworx/flywheel/internal/flywheel"
)

// TestMain narrows ledgerRoot when the test process runs inside a task
// worktree: the package's flag tests pass relative dirs ("X", ".") that must
// not depend on where go test runs (F10, epic #960). A dir inside that
// worktree then resolves to itself; every other dir keeps the real lookup.
// Outside a task worktree ledgerRoot is untouched. The worktree top is the
// process's own git top level, so a sibling worktree (git worktree add -b
// fw/<T> ../fw-<T>) is narrowed too; the .flywheel/worktrees path is the
// fallback when git cannot say.
func TestMain(m *testing.M) {
	if root, task, err := flywheel.LedgerRoot("."); err == nil && task != "" {
		top := filepath.Join(root, ".flywheel", "worktrees", task)
		if out, err := exec.Command("git", "-C", ".", "rev-parse", "--show-toplevel").Output(); err == nil {
			if abs, err := filepath.Abs(strings.TrimSpace(string(out))); err == nil {
				top = filepath.Clean(abs)
			}
		}
		orig := ledgerRoot
		ledgerRoot = func(dir string) (string, string, error) {
			abs, err := filepath.Abs(dir)
			if err != nil {
				return orig(dir)
			}
			abs = filepath.Clean(abs)
			if abs == top || strings.HasPrefix(abs+string(filepath.Separator), top+string(filepath.Separator)) {
				return abs, "", nil
			}
			return orig(dir)
		}
	}
	os.Exit(m.Run())
}

// TestLedgerRootNarrowedInsideTaskWorktree checks that the narrowing in
// TestMain never hides a task worktree outside the process's own: a real
// worktree of a temp repo still resolves to its main checkout (issue #395).
func TestLedgerRootNarrowedInsideTaskWorktree(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	gitInitRepo(t, repo)
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "a.txt")
	run("commit", "-q", "-m", "init")
	wt := filepath.Join(repo, ".flywheel", "worktrees", "T1")
	run("worktree", "add", "-q", wt, "-b", "fw/T1")

	root, task, err := ledgerRoot(wt)
	if err != nil {
		t.Fatal(err)
	}
	if root != repo || task != "T1" {
		t.Errorf("ledgerRoot(%q) = (%q, %q), want (%q, %q)", wt, root, task, repo, "T1")
	}
}
