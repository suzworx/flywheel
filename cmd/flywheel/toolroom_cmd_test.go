package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/suzworx/flywheel/internal/flywheel"
)

// toolroomFixture is a temp repository whose only marker is a go.mod.
func toolroomFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestToolroomProfileCommand: profile --dir writes profile.json and exits 0,
// printing one line per category and the write note; --json prints JSON that
// parses to the profile, with the write note on stderr.
func TestToolroomProfileCommand(t *testing.T) {
	t.Parallel()
	dir := toolroomFixture(t)
	var out, errb strings.Builder
	if code := toolroomMain([]string{"profile", "--dir", dir}, &out, &errb); code != 0 {
		t.Fatalf("profile = %d; stderr %s", code, errb.String())
	}
	if _, err := os.Stat(filepath.Join(dir, ".flywheel", "toolroom", "profile.json")); err != nil {
		t.Errorf("profile.json not written: %v", err)
	}
	for _, want := range []string{"stacks: go (root)", "tests: go-test (root)", "ui: none", "docs: none", profileWrote} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
	out.Reset()
	errb.Reset()
	if code := toolroomMain([]string{"profile", "--json", "--dir", dir}, &out, &errb); code != 0 {
		t.Fatalf("profile --json = %d; stderr %s", code, errb.String())
	}
	var p flywheel.Profile
	if err := json.Unmarshal([]byte(out.String()), &p); err != nil || len(p.Stacks) != 1 || p.Stacks[0].Name != "go" {
		t.Errorf("profile --json = %q (err %v), want the go stack", out.String(), err)
	}
	if !strings.Contains(errb.String(), profileWrote) {
		t.Errorf("stderr = %q, want the write note", errb.String())
	}
}

// TestToolroomUsageExits: no subcommand, an unknown one and a stray argument
// are usage errors (exit 2) that write nothing, and the usage names profile.
func TestToolroomUsageExits(t *testing.T) {
	t.Parallel()
	dir := toolroomFixture(t)
	var out, errb strings.Builder
	for _, args := range [][]string{nil, {"bogus"}, {"profile", "extra", "--dir", dir}} {
		if code := toolroomMain(args, &out, &errb); code != 2 {
			t.Errorf("toolroomMain(%v) = %d, want 2; stderr %s", args, code, errb.String())
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".flywheel")); err == nil {
		t.Error("a usage error wrote .flywheel")
	}
	if !strings.Contains(toolroomUsageLines(), "flywheel toolroom profile [--json] [--dir DIR]") {
		t.Errorf("usage lines %q do not name profile", toolroomUsageLines())
	}
}

// TestToolroomProfileLineOrder: the stacks line prints each directory's base
// stack first and then its frameworks alphabetically, whatever the list order
// within the directory: "python+fastapi (agent), node+react+vite (web)".
func TestToolroomProfileLineOrder(t *testing.T) {
	t.Parallel()
	p := flywheel.Profile{Stacks: []flywheel.Detected{
		{Name: "fastapi", Dir: "agent", Evidence: "agent/pyproject.toml"},
		{Name: "python", Dir: "agent", Evidence: "agent/pyproject.toml"},
		{Name: "vite", Dir: "web", Evidence: "web/package.json"},
		{Name: "react", Dir: "web", Evidence: "web/package.json"},
		{Name: "node", Dir: "web", Evidence: "web/package.json"},
	}}
	want := "stacks: python+fastapi (agent), node+react+vite (web)"
	if got := profileLines(p)[0]; got != want {
		t.Errorf("stacks line = %q, want %q", got, want)
	}
}
