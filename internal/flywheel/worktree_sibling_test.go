package flywheel

import (
	"os"
	"path/filepath"
	"testing"
)

// siblingRepo makes a main checkout M with a commit, a .flywheel ledger and a
// planned event for T1, and returns M.
func siblingRepo(t *testing.T) string {
	t.Helper()
	m := t.TempDir()
	if _, err := Init(m, false); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	initRepo(t, m)
	if err := AppendEvent(m, Event{TS: "2026-09-19T00:00:00Z", Task: "T1", Kind: "planned", Brief: "brief.txt"}); err != nil {
		t.Fatalf("AppendEvent() error = %v", err)
	}
	return m
}

// TestLedgerRootSibling checks that a sibling worktree on fw/<T> maps to the
// main checkout's ledger when that ledger planned T (the sibling's committed
// .flywheel is stale). A sibling on an unplanned fw/<T> or on another branch,
// and the main checkout itself, stay their own roots (#395, #479).
func TestLedgerRootSibling(t *testing.T) {
	t.Parallel()
	m := siblingRepo(t)
	sib := filepath.Join(t.TempDir(), "sib")
	git(t, m, append(gitInitFlags(), "worktree", "add", "-b", "fw/T1", sib))
	sub := filepath.Join(sib, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{sib, sub} {
		root, task, err := LedgerRoot(d)
		if err != nil || !samePath(root, m) || task != "T1" {
			t.Errorf("LedgerRoot(%s) = (%q, %q, %v), want (%q, T1, nil)", d, root, task, err, m)
		}
	}

	other := filepath.Join(t.TempDir(), "other")
	git(t, m, append(gitInitFlags(), "worktree", "add", "-b", "fw/T2", other))
	if root, task, err := LedgerRoot(other); err != nil || !samePath(root, other) || task != "" {
		t.Errorf("LedgerRoot(fw/T2 sibling) = (%q, %q, %v), want (%q, \"\", nil)", root, task, err, other)
	}

	topic := filepath.Join(t.TempDir(), "topic")
	git(t, m, append(gitInitFlags(), "worktree", "add", "-b", "topic", topic))
	if root, task, err := LedgerRoot(topic); err != nil || !samePath(root, topic) || task != "" {
		t.Errorf("LedgerRoot(topic sibling) = (%q, %q, %v), want (%q, \"\", nil)", root, task, err, topic)
	}

	if root, task, err := LedgerRoot(m); err != nil || !samePath(root, m) || task != "" {
		t.Errorf("LedgerRoot(main) = (%q, %q, %v), want (%q, \"\", nil)", root, task, err, m)
	}
}
