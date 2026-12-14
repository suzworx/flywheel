package flywheel

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// r2Repo is a temp repository with a .flywheel/ dir and a tree holding SKILL.md,
// returning the repository dir and the tree path.
func r2Repo(t *testing.T) (dir, tree string) {
	t.Helper()
	dir = t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".flywheel"), 0o755); err != nil {
		t.Fatal(err)
	}
	tree = filepath.Join(dir, "toolroom", "skill")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "SKILL.md"), []byte("# Skill\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, tree
}

// r2Scan records a tool_scanned event for tree under session, failing the test on error.
func r2Scan(t *testing.T, dir, tree, session string) {
	t.Helper()
	sha, err := TreeHash(tree)
	if err != nil {
		t.Fatal(err)
	}
	if err := RecordToolScan(dir, tree, sha, session); err != nil {
		t.Fatal(err)
	}
}

// TestToolApproveSameSessionRefused: the session that scanned the tree cannot
// approve it without a reason, and the refusal names rule tool-reviewer-not-independent.
func TestToolApproveSameSessionRefused(t *testing.T) {
	t.Parallel()
	dir, tree := r2Repo(t)
	r2Scan(t, dir, tree, "a")
	_, err := ToolApprove(dir, ToolApproveOptions{Path: tree, Verdict: "approve", Session: "a", Note: "n"})
	var rr *RuleRefusal
	if !errors.As(err, &rr) || rr.Rule != "tool-reviewer-not-independent" {
		t.Fatalf("approve as the scanner: err %v, want rule tool-reviewer-not-independent", err)
	}
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := LatestToolEvent(events, "tool_vetted", "toolroom/skill"); ok {
		t.Error("a refused approve recorded a tool_vetted event")
	}
}

// TestToolApproveOtherSession: a different session approves the scanned tree.
func TestToolApproveOtherSession(t *testing.T) {
	t.Parallel()
	dir, tree := r2Repo(t)
	r2Scan(t, dir, tree, "a")
	if _, err := ToolApprove(dir, ToolApproveOptions{Path: tree, Verdict: "approve", Session: "b", Note: "n"}); err != nil {
		t.Fatalf("approve as another session: %v", err)
	}
}

// TestToolApproveSameSessionReason: the scanner approves with a reason, the
// reason is recorded on the tool_vetted event.
func TestToolApproveSameSessionReason(t *testing.T) {
	t.Parallel()
	dir, tree := r2Repo(t)
	r2Scan(t, dir, tree, "a")
	_, err := ToolApprove(dir, ToolApproveOptions{
		Path: tree, Verdict: "approve", Session: "a", Note: "n", SameSessionReason: "solo session",
	})
	if err != nil {
		t.Fatalf("approve with a reason: %v", err)
	}
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	ev, ok := LatestToolEvent(events, "tool_vetted", "toolroom/skill")
	if !ok {
		t.Fatal("no tool_vetted event recorded")
	}
	if ev.Reason != "solo session" {
		t.Errorf("tool_vetted Reason = %q, want %q", ev.Reason, "solo session")
	}
}

// TestToolApproveAnyScanCounts: an author who scanned once is still the author
// even when a later scan came from another session.
func TestToolApproveAnyScanCounts(t *testing.T) {
	t.Parallel()
	dir, tree := r2Repo(t)
	r2Scan(t, dir, tree, "a")
	r2Scan(t, dir, tree, "b")
	_, err := ToolApprove(dir, ToolApproveOptions{Path: tree, Verdict: "approve", Session: "a", Note: "n"})
	var rr *RuleRefusal
	if !errors.As(err, &rr) || rr.Rule != "tool-reviewer-not-independent" {
		t.Fatalf("approve as an earlier scanner: err %v, want rule tool-reviewer-not-independent", err)
	}
}

// TestToolApproveScanWithoutSessionNeverBlocks: a scan recorded with no session
// does not make any reviewer dependent.
func TestToolApproveScanWithoutSessionNeverBlocks(t *testing.T) {
	t.Parallel()
	dir, tree := r2Repo(t)
	r2Scan(t, dir, tree, "")
	if _, err := ToolApprove(dir, ToolApproveOptions{Path: tree, Verdict: "approve", Session: "a", Note: "n"}); err != nil {
		t.Fatalf("approve after a scan without a session: %v", err)
	}
}
