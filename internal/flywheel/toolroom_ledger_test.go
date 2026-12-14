package flywheel

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// toolRepo is a temp repository with a .flywheel/ dir and a tree holding SKILL.md.
func toolRepo(t *testing.T) (dir, tree string) {
	t.Helper()
	dir = t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".flywheel"), 0o755); err != nil {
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

// TestToolPathKey: a path inside dir keys as its slash-separated path relative
// to dir; a path outside keys as its absolute path with forward slashes.
func TestToolPathKey(t *testing.T) {
	t.Parallel()
	dir, tree := toolRepo(t)
	got, err := ToolPathKey(dir, tree)
	if err != nil {
		t.Fatal(err)
	}
	if want := "toolroom/skill"; got != want {
		t.Errorf("inside key = %q, want %q", got, want)
	}
	outside := t.TempDir()
	got, err = ToolPathKey(dir, outside)
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs(outside)
	if err != nil {
		t.Fatal(err)
	}
	if want = filepath.ToSlash(want); got != want {
		t.Errorf("outside key = %q, want %q", got, want)
	}
}

// TestToolApproveNotVetted: approving a tree no vet recorded is refused with
// rule tool-not-vetted and records nothing.
func TestToolApproveNotVetted(t *testing.T) {
	t.Parallel()
	dir, tree := toolRepo(t)
	_, err := ToolApprove(dir, ToolApproveOptions{Path: tree, Verdict: "approve", Session: "s1", Note: "reviewed"})
	var r *RuleRefusal
	if !errors.As(err, &r) || r.Rule != "tool-not-vetted" {
		t.Fatalf("approve without a scan: err %v, want rule tool-not-vetted", err)
	}
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := LatestToolEvent(events, "tool_vetted", "toolroom/skill"); ok {
		t.Error("a refused approve recorded a tool_vetted event")
	}
}

// TestToolApproveRecorded: after a scan, approve records a tool_vetted event
// with the key, the tree hash, the verdict, the session and the note.
func TestToolApproveRecorded(t *testing.T) {
	t.Parallel()
	dir, tree := toolRepo(t)
	if err := RecordToolScan(dir, tree, mustTreeHash(t, tree), ""); err != nil {
		t.Fatal(err)
	}
	sha, err := ToolApprove(dir, ToolApproveOptions{Path: tree, Verdict: "reject", Session: "s1", Note: "network call"})
	if err != nil {
		t.Fatal(err)
	}
	if want := mustTreeHash(t, tree); sha != want {
		t.Errorf("recorded sha %s, want %s", sha, want)
	}
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	ev, ok := LatestToolEvent(events, "tool_vetted", "toolroom/skill")
	if !ok {
		t.Fatal("no tool_vetted event recorded")
	}
	if ev.SHA256 != sha || ev.Verdict != "reject" || ev.Session != "s1" || ev.Note != "network call" || ev.Task != "" {
		t.Errorf("tool_vetted = %+v; want sha %s, verdict reject, session s1, note set, no task", ev, sha)
	}
}

// TestToolApproveChangedSinceVet: a tree that changed after its scan is refused
// with rule tool-changed-since-vet.
func TestToolApproveChangedSinceVet(t *testing.T) {
	t.Parallel()
	dir, tree := toolRepo(t)
	vetted := mustTreeHash(t, tree)
	if err := RecordToolScan(dir, tree, vetted, ""); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "SKILL.md"), []byte("# Skill\nchanged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := ToolApprove(dir, ToolApproveOptions{Path: tree, Verdict: "approve", Session: "s1", Note: "reviewed"})
	var r *RuleRefusal
	if !errors.As(err, &r) || r.Rule != "tool-changed-since-vet" {
		t.Fatalf("approve after a change: err %v, want rule tool-changed-since-vet", err)
	}
	if now := toolShort(mustTreeHash(t, tree)); !strings.Contains(r.Fix, now) || !strings.Contains(r.Fix, toolShort(vetted)) {
		t.Errorf("fix %q should name the 12-character hashes %s and %s", r.Fix, now, toolShort(vetted))
	}
}

// TestToolApproveBadInput: a verdict other than approve or reject, and a missing
// session or note, are plain errors, not rule refusals.
func TestToolApproveBadInput(t *testing.T) {
	t.Parallel()
	dir, tree := toolRepo(t)
	if err := RecordToolScan(dir, tree, mustTreeHash(t, tree), ""); err != nil {
		t.Fatal(err)
	}
	cases := []ToolApproveOptions{
		{Path: tree, Verdict: "pass", Session: "s1", Note: "n"},
		{Path: tree, Verdict: "approve", Session: "s1"},
		{Path: tree, Verdict: "approve", Note: "n"},
	}
	for _, o := range cases {
		_, err := ToolApprove(dir, o)
		if err == nil || IsRuleRefusal(err) {
			t.Errorf("ToolApprove(%+v) = %v; want a plain error", o, err)
		}
	}
}

// TestToolEventValidate: Validate rejects a tool_vetted with verdict pass and a
// tool_scanned that carries a task, and accepts a well-formed tool_scanned.
func TestToolEventValidate(t *testing.T) {
	t.Parallel()
	bad := []Event{
		{Kind: "tool_vetted", Path: "a", SHA256: "x", Session: "s", Note: "n", Verdict: "pass"},
		{Kind: "tool_scanned", Task: "t1", Path: "a", SHA256: "x"},
		{Kind: "tool_installed", Path: "a", SHA256: "x", Paths: []string{"one", "two"}},
	}
	for _, e := range bad {
		if err := Validate(e); err == nil {
			t.Errorf("Validate(%+v) = nil; want an error", e)
		}
	}
	if err := Validate(Event{Kind: "tool_scanned", Path: "a", SHA256: "x"}); err != nil {
		t.Errorf("Validate(tool_scanned) = %v; want nil", err)
	}
}

// mustTreeHash is TreeHash of tree, failing the test on error.
func mustTreeHash(t *testing.T, tree string) string {
	t.Helper()
	sha, err := TreeHash(tree)
	if err != nil {
		t.Fatal(err)
	}
	return sha
}
