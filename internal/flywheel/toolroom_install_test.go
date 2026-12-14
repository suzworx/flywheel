package flywheel

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// installTestRepo is a temp repository whose config loads, and a tree src/skill
// holding SKILL.md and an executable scripts/run.sh.
func installTestRepo(t *testing.T) (dir, tree string) {
	t.Helper()
	dir = t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".flywheel"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeInstallConfig(t, dir, `{"version":1,"workers":[{"name":"w","adapter":"sim","model":"m"}]}`)
	tree = filepath.Join(dir, "src", "skill")
	if err := os.MkdirAll(filepath.Join(tree, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeInstallFile(t, filepath.Join(tree, "SKILL.md"), "# Skill\n", 0o644)
	writeInstallFile(t, filepath.Join(tree, "scripts", "run.sh"), "#!/bin/sh\necho hi\n", 0o755)
	return dir, tree
}

// writeInstallConfig replaces the repository's .flywheel/config.json with body.
func writeInstallConfig(t *testing.T, dir, body string) {
	t.Helper()
	writeInstallFile(t, filepath.Join(dir, ".flywheel", "config.json"), body, 0o644)
}

// writeInstallFile writes content to path with mode perm.
func writeInstallFile(t *testing.T, path, content string, perm os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatal(err)
	}
}

// vetInstallTree records a scan of tree in dir and a verdict on it.
func vetInstallTree(t *testing.T, dir, tree, verdict string) {
	t.Helper()
	sha, err := TreeHash(tree)
	if err != nil {
		t.Fatal(err)
	}
	if err := RecordToolScan(dir, tree, sha, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := ToolApprove(dir, ToolApproveOptions{Path: tree, Verdict: verdict, Session: "s1", Note: "reviewed"}); err != nil {
		t.Fatal(err)
	}
}

// wantInstallRefusal fails t unless err is a RuleRefusal for rule.
func wantInstallRefusal(t *testing.T, err error, rule string) {
	t.Helper()
	var r *RuleRefusal
	if !IsRuleRefusal(err) || !errors.As(err, &r) || r.Rule != rule {
		t.Fatalf("err = %v, want refusal %s", err, rule)
	}
}

// TestToolInstallApproved: an approved tree installs under the skills dir with
// the same tree hash, and a tool_installed event records it.
func TestToolInstallApproved(t *testing.T) {
	t.Parallel()
	dir, tree := installTestRepo(t)
	vetInstallTree(t, dir, tree, "approve")
	want, err := TreeHash(tree)
	if err != nil {
		t.Fatal(err)
	}
	dest, sha, err := ToolInstall(dir, ToolInstallOptions{Path: tree, Name: "skill"})
	if err != nil {
		t.Fatal(err)
	}
	if dest != ".flywheel/toolroom/skills/skill" || sha != want {
		t.Fatalf("dest %q sha %s; want .flywheel/toolroom/skills/skill and %s", dest, sha, want)
	}
	got, err := TreeHash(filepath.Join(dir, filepath.FromSlash(dest)))
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("installed hash %s, want %s", got, want)
	}
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	ev, ok := LatestToolEvent(events, "tool_installed", "src/skill")
	if !ok || ev.SHA256 != want || len(ev.Paths) != 1 || ev.Paths[0] != dest {
		t.Errorf("tool_installed = %+v, found %v; want sha %s and path %s", ev, ok, want, dest)
	}
}

// TestToolInstallNotApproved: a tree with no verdict is refused and nothing is installed.
func TestToolInstallNotApproved(t *testing.T) {
	t.Parallel()
	dir, tree := installTestRepo(t)
	_, _, err := ToolInstall(dir, ToolInstallOptions{Path: tree, Name: "skill"})
	wantInstallRefusal(t, err, "tool-not-approved")
	if _, statErr := os.Stat(filepath.Join(dir, ".flywheel", "toolroom")); !os.IsNotExist(statErr) {
		t.Errorf("a refused install left %v", statErr)
	}
}

// TestToolInstallRejected: a latest verdict of reject is refused.
func TestToolInstallRejected(t *testing.T) {
	t.Parallel()
	dir, tree := installTestRepo(t)
	vetInstallTree(t, dir, tree, "reject")
	_, _, err := ToolInstall(dir, ToolInstallOptions{Path: tree, Name: "skill"})
	wantInstallRefusal(t, err, "tool-rejected")
}

// TestToolInstallChangedSinceApproval: a tree whose bytes changed after the
// approval no longer hashes to it, so it is refused.
func TestToolInstallChangedSinceApproval(t *testing.T) {
	t.Parallel()
	dir, tree := installTestRepo(t)
	vetInstallTree(t, dir, tree, "approve")
	writeInstallFile(t, filepath.Join(tree, "SKILL.md"), "# Changed\n", 0o644)
	_, _, err := ToolInstall(dir, ToolInstallOptions{Path: tree, Name: "skill"})
	wantInstallRefusal(t, err, "tool-changed-since-approval")
}

// TestToolInstallReplace: a second install of the same name is refused without
// Replace, and with Replace it succeeds and leaves no .old tree behind.
func TestToolInstallReplace(t *testing.T) {
	t.Parallel()
	dir, tree := installTestRepo(t)
	vetInstallTree(t, dir, tree, "approve")
	if _, _, err := ToolInstall(dir, ToolInstallOptions{Path: tree, Name: "skill"}); err != nil {
		t.Fatal(err)
	}
	_, _, err := ToolInstall(dir, ToolInstallOptions{Path: tree, Name: "skill"})
	wantInstallRefusal(t, err, "tool-installed-exists")
	if _, _, err := ToolInstall(dir, ToolInstallOptions{Path: tree, Name: "skill", Replace: true}); err != nil {
		t.Fatalf("install with Replace: %v", err)
	}
	target := filepath.Join(dir, ".flywheel", "toolroom", "skills", "skill")
	if _, statErr := os.Stat(target + ".old"); !os.IsNotExist(statErr) {
		t.Errorf("replace left %s.old behind (%v)", target, statErr)
	}
}

// TestToolInstallSkillsDir: toolroom.skills_dir moves where trees install.
func TestToolInstallSkillsDir(t *testing.T) {
	t.Parallel()
	dir, tree := installTestRepo(t)
	writeInstallConfig(t, dir, `{"version":1,"workers":[{"name":"w","adapter":"sim","model":"m"}],"toolroom":{"skills_dir":".claude/skills"}}`)
	vetInstallTree(t, dir, tree, "approve")
	dest, _, err := ToolInstall(dir, ToolInstallOptions{Path: tree, Name: "skill"})
	if err != nil {
		t.Fatal(err)
	}
	if dest != ".claude/skills/skill" {
		t.Errorf("dest %q, want .claude/skills/skill", dest)
	}
}

// TestToolInstallSkillsDirOutsideRepo: a skills_dir that leaves the repository is a config problem.
func TestToolInstallSkillsDirOutsideRepo(t *testing.T) {
	t.Parallel()
	c := Config{Version: 1, Workers: []Worker{{Name: "w", Adapter: "sim", Model: "m"}}, Toolroom: &ToolroomConfig{SkillsDir: "../x"}}
	err := c.Validate()
	if err == nil || !strings.Contains(err.Error(), "toolroom.skills_dir") {
		t.Errorf("Validate() = %v, want a toolroom.skills_dir problem", err)
	}
}

// TestToolInstallBadName: a name that is not a plain dir name is an error, not a refusal.
func TestToolInstallBadName(t *testing.T) {
	t.Parallel()
	dir, tree := installTestRepo(t)
	vetInstallTree(t, dir, tree, "approve")
	_, _, err := ToolInstall(dir, ToolInstallOptions{Path: tree, Name: "Bad Name"})
	if err == nil || IsRuleRefusal(err) || !strings.Contains(err.Error(), "Bad Name") {
		t.Errorf("ToolInstall with a bad name = %v, want a plain error naming it", err)
	}
}
