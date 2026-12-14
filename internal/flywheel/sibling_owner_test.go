package flywheel

import (
	"path/filepath"
	"testing"
)

// TestTaskWorktreeOwnerSiblingBranch checks that a sibling worktree of the
// same repository outside .flywheel/worktrees (git worktree add ../fw-T2)
// whose checked-out branch is fw/<T> is T's task worktree while T is
// dispatched and unlanded in the main ledger (epic #960); a sibling on
// another branch, or on fw/<T> for a T the ledger never dispatched, is not.
func TestTaskWorktreeOwnerSiblingBranch(t *testing.T) {
	t.Parallel()
	parent := t.TempDir()
	dir := filepath.Join(parent, "main")
	landRepo(t, dir)
	if _, err := Init(dir, false); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	for _, e := range []Event{
		{TS: "2026-12-13T00:00:00Z", Task: "T2", Kind: "planned", Brief: "brief.txt"},
		{TS: "2026-12-13T00:01:00Z", Task: "T2", Kind: "dispatched", Attempt: "r1"},
	} {
		if err := AppendEvent(dir, e); err != nil {
			t.Fatalf("append %s: %v", e.Kind, err)
		}
	}
	sib := filepath.Join(parent, "fw-T2")
	git(t, dir, []string{"worktree", "add", "-q", "-b", "fw/T2", sib})
	other := filepath.Join(parent, "fw-other")
	git(t, dir, []string{"worktree", "add", "-q", "-b", "feature/x", other})
	ghost := filepath.Join(parent, "fw-T9")
	git(t, dir, []string{"worktree", "add", "-q", "-b", "fw/T9", ghost})
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := taskWorktreeOwner(dir, events, sib); got != "T2" {
		t.Errorf("taskWorktreeOwner(sibling on fw/T2) = %q, want T2", got)
	}
	if got := taskWorktreeOwner(dir, events, other); got != "" {
		t.Errorf("taskWorktreeOwner(sibling on feature/x) = %q, want none", got)
	}
	if got := taskWorktreeOwner(dir, events, ghost); got != "" {
		t.Errorf("taskWorktreeOwner(sibling on fw/T9, never dispatched) = %q, want none", got)
	}
}
