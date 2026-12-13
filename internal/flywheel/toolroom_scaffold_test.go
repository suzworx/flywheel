package flywheel

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestScaffoldPath: each kind maps to its slash path, and a bad kind or a bad
// name is an error.
func TestScaffoldPath(t *testing.T) {
	t.Parallel()
	want := map[string]string{
		"skill": ".claude/skills/lint-go/SKILL.md",
		"agent": ".claude/agents/lint-go.md",
		"brief": ".flywheel/briefs/templates/lint-go.txt",
	}
	for kind, path := range want {
		got, err := ScaffoldPath(kind, "lint-go")
		if err != nil || got != path {
			t.Errorf("ScaffoldPath(%q) = %q, %v; want %q", kind, got, err, path)
		}
	}
	if _, err := ScaffoldPath("widget", "lint-go"); err == nil || !strings.Contains(err.Error(), "skill, agent, brief") {
		t.Errorf("ScaffoldPath(widget) error = %v, want one naming ScaffoldKinds", err)
	}
	for _, name := range []string{"Bad_Name", "a/b", "", "-lead"} {
		if _, err := ScaffoldPath("skill", name); err == nil {
			t.Errorf("ScaffoldPath(skill, %q) error = nil, want a bad-name error", name)
		}
	}
}

// TestScaffoldTextGo: a go stack with go test lists the stack, and the brief
// gates go test; workshop "" is build.
func TestScaffoldTextGo(t *testing.T) {
	t.Parallel()
	p := Profile{
		Stacks: []Detected{{Name: "go", Dir: "", Evidence: "go.mod"}},
		Tests:  []Detected{{Name: "go-test", Dir: "", Evidence: "go.mod"}},
	}
	skill := ScaffoldText("skill", "lint-go", "", p)
	for _, want := range []string{"name: lint-go", "(build workshop)", "- stack: go (.)", "- tests: go-test", "## Rules", "## Checks"} {
		if !strings.Contains(skill, want) {
			t.Errorf("skill lacks %q:\n%s", want, skill)
		}
	}
	brief := ScaffoldText("brief", "lint-go", "", p)
	for _, want := range []string{"workshop: build\n", "gate: go test ./...\n", `gate: git diff --check "$FLYWHEEL_BASE"`, "# TASK lint-go: TODO"} {
		if !strings.Contains(brief, want) {
			t.Errorf("brief lacks %q:\n%s", want, brief)
		}
	}
}

// TestScaffoldTextEmpty: an empty profile says none detected and gates TODO.
func TestScaffoldTextEmpty(t *testing.T) {
	t.Parallel()
	skill := ScaffoldText("skill", "lint-go", "review", Profile{})
	if !strings.Contains(skill, "- none detected\n") || !strings.Contains(skill, "(review workshop)") {
		t.Errorf("empty skill:\n%s", skill)
	}
	agent := ScaffoldText("agent", "lint-go", "review", Profile{})
	if !strings.Contains(agent, "- none detected\n") || !strings.Contains(agent, "tools: Read, Grep, Glob, Bash") {
		t.Errorf("empty agent:\n%s", agent)
	}
	brief := ScaffoldText("brief", "lint-go", "review", Profile{})
	if !strings.Contains(brief, "gate: TODO\n") || !strings.Contains(brief, "workshop: review\n") {
		t.Errorf("empty brief:\n%s", brief)
	}
}

// TestScaffoldWritesOnce: the first Scaffold writes the file, the second is a
// scaffold-exists refusal and leaves the file as it was.
func TestScaffoldWritesOnce(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	rel, err := Scaffold(dir, "skill", "lint-go", "")
	if err != nil {
		t.Fatalf("Scaffold() error = %v", err)
	}
	if rel != ".claude/skills/lint-go/SKILL.md" {
		t.Errorf("Scaffold() path = %q", rel)
	}
	file := filepath.Join(dir, filepath.FromSlash(rel))
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, append(before, "EDITED\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	edited, _ := os.ReadFile(file)

	_, err = Scaffold(dir, "skill", "lint-go", "")
	var r *RuleRefusal
	if !errors.As(err, &r) || r.Rule != "scaffold-exists" || !strings.Contains(r.Fix, rel) {
		t.Fatalf("second Scaffold() error = %v, want a scaffold-exists refusal naming %s", err, rel)
	}
	after, _ := os.ReadFile(file)
	if string(after) != string(edited) {
		t.Errorf("second Scaffold() changed the file:\n%s", after)
	}
}
