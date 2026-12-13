package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestToolroomInstallFlow: vet with --dir, approve, then install exits 0, prints
// the tool_installed line and leaves the tree under the skills dir.
func TestToolroomInstallFlow(t *testing.T) {
	t.Parallel()
	dir, tree := approveTestRepo(t)
	if code, _, errs := runToolroomCmd("vet", tree, "--dir", dir); code != 0 {
		t.Fatalf("vet exit %d; stderr %s", code, errs)
	}
	if code, _, errs := runToolroomCmd("approve", tree, "--verdict", "approve", "--session", "s1", "--note", "reviewed", "--dir", dir); code != 0 {
		t.Fatalf("approve exit %d; stderr %s", code, errs)
	}
	code, out, errs := runToolroomCmd("install", tree, "--as", "skill", "--dir", dir)
	if code != 0 {
		t.Fatalf("install exit %d; stderr %s", code, errs)
	}
	if !strings.HasPrefix(out, "tool_installed ") || !strings.HasSuffix(out, " .flywheel/toolroom/skills/skill\n") {
		t.Errorf("stdout %q, want a tool_installed line naming .flywheel/toolroom/skills/skill", out)
	}
	if _, err := os.Stat(filepath.Join(dir, ".flywheel", "toolroom", "skills", "skill", "SKILL.md")); err != nil {
		t.Errorf("installed SKILL.md missing: %v", err)
	}
}

// TestToolroomInstallWithoutApprove: installing a tree no approve recorded
// exits 6 and installs nothing.
func TestToolroomInstallWithoutApprove(t *testing.T) {
	t.Parallel()
	dir, tree := approveTestRepo(t)
	code, _, errs := runToolroomCmd("install", tree, "--as", "skill", "--dir", dir)
	if code != 6 {
		t.Fatalf("install without approve exit %d, want 6; stderr %s", code, errs)
	}
	if !strings.Contains(errs, "tool-not-approved") {
		t.Errorf("stderr %q should name the tool-not-approved refusal", errs)
	}
	if _, err := os.Stat(filepath.Join(dir, ".flywheel", "toolroom", "skills")); !os.IsNotExist(err) {
		t.Errorf("a refused install created the skills dir (%v)", err)
	}
}

// TestToolroomInstallUsage: a missing path, two paths or a missing --as is a usage error, exit 2.
func TestToolroomInstallUsage(t *testing.T) {
	t.Parallel()
	dir, tree := approveTestRepo(t)
	for _, args := range [][]string{
		{"install", "--as", "skill", "--dir", dir},
		{"install", tree, tree, "--as", "skill", "--dir", dir},
		{"install", tree, "--dir", dir},
	} {
		if code, _, errs := runToolroomCmd(args...); code != 2 {
			t.Errorf("install %v exit %d, want 2; stderr %s", args, code, errs)
		}
	}
}
