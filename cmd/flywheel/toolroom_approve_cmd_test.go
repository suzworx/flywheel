package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/suzworx/flywheel/internal/flywheel"
)

// approveTestRepo is a temp repository with a .flywheel/ dir and a tree holding SKILL.md.
func approveTestRepo(t *testing.T) (dir, tree string) {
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

// runToolroomCmd runs toolroomMain on args and returns its exit code and output.
func runToolroomCmd(args ...string) (int, string, string) {
	var out, errb strings.Builder
	code := toolroomMain(args, &out, &errb)
	return code, out.String(), errb.String()
}

// TestToolroomApproveFlow: vet with --dir then approve exits 0, prints the
// tool_vetted line and records a tool_vetted event with the tree's hash.
func TestToolroomApproveFlow(t *testing.T) {
	t.Parallel()
	dir, tree := approveTestRepo(t)
	if code, _, errs := runToolroomCmd("vet", tree, "--dir", dir); code != 0 {
		t.Fatalf("vet exit %d; stderr %s", code, errs)
	}
	code, out, errs := runToolroomCmd("approve", tree, "--verdict", "approve", "--session", "s1", "--note", "reviewed", "--dir", dir)
	if code != 0 {
		t.Fatalf("approve exit %d; stderr %s", code, errs)
	}
	if !strings.HasPrefix(out, "tool_vetted approve ") {
		t.Errorf("stdout %q, want a tool_vetted approve line", out)
	}
	events, err := flywheel.ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	ev, ok := flywheel.LatestToolEvent(events, "tool_vetted", "toolroom/skill")
	if !ok {
		t.Fatal("no tool_vetted event recorded")
	}
	want, err := flywheel.TreeHash(tree)
	if err != nil {
		t.Fatal(err)
	}
	if ev.SHA256 != want || ev.Verdict != "approve" || ev.Session != "s1" || ev.Note != "reviewed" {
		t.Errorf("tool_vetted = %+v; want sha %s, verdict approve, session s1, note reviewed", ev, want)
	}
}

// TestToolroomApproveWithoutVet: approving a tree no vet recorded exits 6 and
// records nothing.
func TestToolroomApproveWithoutVet(t *testing.T) {
	t.Parallel()
	dir, tree := approveTestRepo(t)
	code, _, errs := runToolroomCmd("approve", tree, "--verdict", "approve", "--session", "s1", "--note", "n", "--dir", dir)
	if code != 6 {
		t.Fatalf("approve without vet exit %d, want 6; stderr %s", code, errs)
	}
	if !strings.Contains(errs, "tool-not-vetted") {
		t.Errorf("stderr %q should name the tool-not-vetted refusal", errs)
	}
	events, err := flywheel.ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := flywheel.LatestToolEvent(events, "tool_vetted", "toolroom/skill"); ok {
		t.Error("a refused approve recorded a tool_vetted event")
	}
}

// TestToolroomApproveChangedTree: a tree that changed after its vet exits 6.
func TestToolroomApproveChangedTree(t *testing.T) {
	t.Parallel()
	dir, tree := approveTestRepo(t)
	if code, _, errs := runToolroomCmd("vet", tree, "--dir", dir); code != 0 {
		t.Fatalf("vet exit %d; stderr %s", code, errs)
	}
	if err := os.WriteFile(filepath.Join(tree, "SKILL.md"), []byte("# Skill\nchanged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errs := runToolroomCmd("approve", tree, "--verdict", "approve", "--session", "s1", "--note", "n", "--dir", dir)
	if code != 6 {
		t.Fatalf("approve after a change exit %d, want 6; stderr %s", code, errs)
	}
	if !strings.Contains(errs, "tool-changed-since-vet") {
		t.Errorf("stderr %q should name the tool-changed-since-vet refusal", errs)
	}
}

// TestToolroomApproveUsage: a missing path, a missing flag, a bad verdict or an
// unknown flag exits 2.
func TestToolroomApproveUsage(t *testing.T) {
	t.Parallel()
	dir, tree := approveTestRepo(t)
	cases := []struct {
		name string
		args []string
	}{
		{"no path", []string{"approve", "--verdict", "approve", "--session", "s1", "--note", "n", "--dir", dir}},
		{"missing verdict", []string{"approve", tree, "--session", "s1", "--note", "n", "--dir", dir}},
		{"missing session", []string{"approve", tree, "--verdict", "approve", "--note", "n", "--dir", dir}},
		{"missing note", []string{"approve", tree, "--verdict", "approve", "--session", "s1", "--dir", dir}},
		{"bad verdict", []string{"approve", tree, "--verdict", "pass", "--session", "s1", "--note", "n", "--dir", dir}},
		{"unknown flag", []string{"approve", tree, "--nope"}},
	}
	for _, c := range cases {
		if code, _, errs := runToolroomCmd(c.args...); code != 2 {
			t.Errorf("%s: exit %d, want 2; stderr %q", c.name, code, errs)
		}
	}
}

// TestToolroomApproveSameSession: a vet --session a then approve --session a
// exits 6 (tool-reviewer-not-independent); with --same-session-reason it exits 0.
func TestToolroomApproveSameSession(t *testing.T) {
	t.Parallel()
	dir, tree := approveTestRepo(t)
	if code, _, errs := runToolroomCmd("vet", tree, "--dir", dir, "--session", "a"); code != 0 {
		t.Fatalf("vet exit %d; stderr %s", code, errs)
	}
	code, _, errs := runToolroomCmd("approve", tree, "--verdict", "approve", "--session", "a", "--note", "n", "--dir", dir)
	if code != 6 {
		t.Fatalf("approve as the scanner exit %d, want 6; stderr %s", code, errs)
	}
	if !strings.Contains(errs, "tool-reviewer-not-independent") {
		t.Errorf("stderr %q should name the tool-reviewer-not-independent refusal", errs)
	}
	code, _, errs = runToolroomCmd("approve", tree, "--verdict", "approve", "--session", "a", "--note", "n",
		"--same-session-reason", "solo session", "--dir", dir)
	if code != 0 {
		t.Fatalf("approve with --same-session-reason exit %d, want 0; stderr %s", code, errs)
	}
}

// TestToolroomVetRecordsNothingWithoutFlywheel: vet in a dir with no .flywheel
// still reports, exits 0, and creates no ledger.
func TestToolroomVetRecordsNothingWithoutFlywheel(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	tree := filepath.Join(dir, "skill")
	if err := os.Mkdir(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "SKILL.md"), []byte("# Skill\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := runToolroomCmd("vet", tree, "--dir", dir); code != 0 {
		t.Fatalf("vet exit %d; stderr %s", code, errs)
	}
	if _, err := os.Stat(filepath.Join(dir, ".flywheel")); !os.IsNotExist(err) {
		t.Errorf("vet created .flywheel without one (stat err %v)", err)
	}
}
