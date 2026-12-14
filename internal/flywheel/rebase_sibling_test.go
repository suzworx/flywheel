package flywheel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRebaseUnitSiblingWorktree checks RebaseUnit acts on a unit whose fw/<task>
// is checked out in a sibling worktree (git worktree add -b fw/<task> <dir>)
// rather than under .flywheel/worktrees: the squash-merged base is rebased away
// and a rebased event is recorded.
func TestRebaseUnitSiblingWorktree(t *testing.T) {
	t.Parallel()
	dir, base, squash := stackedRepo(t)
	git(t, dir, []string{"worktree", "remove", "--force", filepath.Join(dir, ".flywheel", "worktrees", "B")})
	git(t, dir, []string{"branch", "-D", "fw/B"})
	sib := filepath.Join(t.TempDir(), "sib")
	git(t, dir, []string{"worktree", "add", "-q", "-b", "fw/B", sib, base})
	if err := os.WriteFile(filepath.Join(sib, "b.go"), []byte("package x // B\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, sib, []string{"add", "b.go"})
	git(t, sib, []string{"commit", "-m", "B r1", "-m", "Flywheel-Task: B"})

	newBase, conflicts, err := RebaseUnit(dir, "B", "")
	if err != nil || len(conflicts) != 0 || newBase != squash {
		t.Fatalf("RebaseUnit() = %q, %v, %v; want %q, none, nil", newBase, conflicts, err, squash)
	}
	if in, err := isAncestor(dir, "main", "fw/B"); err != nil || !in {
		t.Fatalf("main is an ancestor of fw/B = %v, %v; want true, nil", in, err)
	}
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	last := events[len(events)-1]
	if last.Kind != "rebased" || last.Task != "B" || last.Base != squash || last.Note != "was "+base+", onto main" {
		t.Fatalf("last event = %+v, want rebased B onto %s with note was <old>, onto main", last, squash)
	}
}

// TestRebaseUnitNoWorktree checks RebaseUnit refuses a unit whose fw/<task>
// branch exists but is checked out in no worktree, naming both places it looked.
func TestRebaseUnitNoWorktree(t *testing.T) {
	t.Parallel()
	dir, _, _ := stackedRepo(t)
	git(t, dir, []string{"worktree", "remove", "--force", filepath.Join(dir, ".flywheel", "worktrees", "B")})
	_, _, err := RebaseUnit(dir, "B", "")
	if err == nil || !strings.Contains(err.Error(), "unit B has no worktree on fw/B (neither ") ||
		!strings.Contains(err.Error(), "one in git worktree list); flywheel rebase acts only there") {
		t.Fatalf("RebaseUnit() err = %v, want the no-worktree error for fw/B", err)
	}
}
