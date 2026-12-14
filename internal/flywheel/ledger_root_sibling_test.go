package flywheel

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLedgerRootSiblingTaskWorktree checks that a sibling worktree of the
// main checkout (outside .flywheel/worktrees/) with fw/<task> checked out
// maps to the main checkout's ledger when that ledger plans the task: the
// sibling's own .flywheel holds a stale committed copy of the ledger, so
// `lint --probe --task T1 --dir <sibling>` used to record its probes there.
// A sibling on fw/<task> whose task the main ledger never planned, a sibling
// on another branch and the main checkout itself map to themselves.
func TestLedgerRootSiblingTaskWorktree(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	if _, err := Init(repo, false); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	initRepo(t, repo)
	parent := t.TempDir()
	sib := filepath.Join(parent, "fw-T1")
	git(t, repo, []string{"worktree", "add", "-b", "fw/T1", sib, "HEAD"})
	unplanned := filepath.Join(parent, "fw-T2")
	git(t, repo, []string{"worktree", "add", "-b", "fw/T2", unplanned, "HEAD"})
	other := filepath.Join(parent, "feature")
	git(t, repo, []string{"worktree", "add", "-b", "feature", other, "HEAD"})
	if err := AppendEvent(repo, Event{Task: "T1", Kind: "planned", Brief: "b.txt"}); err != nil {
		t.Fatalf("AppendEvent() error = %v", err)
	}
	sub := filepath.Join(sib, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{sib, sub} {
		root, task, err := LedgerRoot(d)
		if err != nil || !samePath(root, repo) || task != "T1" {
			t.Errorf("LedgerRoot(%s) = (%q, %q, %v), want (%q, T1, nil)", d, root, task, err, repo)
		}
	}
	for _, d := range []string{unplanned, other, repo} {
		root, task, err := LedgerRoot(d)
		if err != nil || !samePath(root, d) || task != "" {
			t.Errorf("LedgerRoot(%s) = (%q, %q, %v), want itself and no task", d, root, task, err)
		}
	}
}
