package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestToolroomScaffoldExitCodes: a scaffold writes and exits 0, the same
// scaffold again exits 6, an unknown kind and one positional exit 2.
func TestToolroomScaffoldExitCodes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"first scaffold", []string{"skill", "lint-go", "--dir", dir}, 0},
		{"same scaffold again", []string{"skill", "lint-go", "--dir", dir}, 6},
		{"unknown kind", []string{"widget", "lint-go", "--dir", dir}, 2},
		{"one positional", []string{"skill", "--dir", dir}, 2},
	}
	for _, c := range cases {
		var out, errb strings.Builder
		if got := toolroomMain(append([]string{"scaffold"}, c.args...), &out, &errb); got != c.want {
			t.Errorf("%s: exit %d, want %d; stderr %q", c.name, got, c.want, errb.String())
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".claude", "skills", "lint-go", "SKILL.md")); err != nil {
		t.Errorf("scaffold did not write the skill: %v", err)
	}
}

// TestToolroomScaffoldPrintsPath: a successful scaffold prints "wrote <path>".
func TestToolroomScaffoldPrintsPath(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var out, errb strings.Builder
	if code := toolroomMain([]string{"scaffold", "agent", "reviewer", "--dir", dir}, &out, &errb); code != 0 {
		t.Fatalf("scaffold exit %d; stderr %s", code, errb.String())
	}
	if want := "wrote .claude/agents/reviewer.md\n"; out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
}
