package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/suzworx/flywheel/internal/flywheel"
)

// statusApprove vets and approves the tree at tree in dir.
func statusApprove(t *testing.T, dir, tree string) {
	t.Helper()
	if code, _, errs := runToolroomCmd("vet", tree, "--dir", dir); code != 0 {
		t.Fatalf("vet exit %d; stderr %s", code, errs)
	}
	if code, _, errs := runToolroomCmd("approve", tree, "--verdict", "approve", "--session", "s1", "--note", "reviewed", "--dir", dir); code != 0 {
		t.Fatalf("approve exit %d; stderr %s", code, errs)
	}
}

// statusInstall copies the tree at tree to dir/skills/skill and records the
// install in the ledger, as toolroom install does. It returns the copy's dir.
func statusInstall(t *testing.T, dir, tree string) string {
	t.Helper()
	sha, err := flywheel.TreeHash(tree)
	if err != nil {
		t.Fatal(err)
	}
	key, err := flywheel.ToolPathKey(dir, tree)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(tree, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "skills", "skill")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "SKILL.md"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	ev := flywheel.Event{Kind: "tool_installed", Path: key, SHA256: sha, Paths: []string{"skills/skill"}}
	if err := flywheel.AppendEvent(dir, ev); err != nil {
		t.Fatal(err)
	}
	return dest
}

// TestToolroomStatusEmpty: a ledger with no Tool room events prints the empty
// line and exits 0; --json prints an empty array.
func TestToolroomStatusEmpty(t *testing.T) {
	t.Parallel()
	dir, _ := approveTestRepo(t)
	code, out, errs := runToolroomCmd("status", "--dir", dir)
	if code != 0 || out != "no Tool room items\n" {
		t.Errorf("status exit %d, stdout %q, stderr %s; want 0 and the empty line", code, out, errs)
	}
	code, out, errs = runToolroomCmd("status", "--json", "--dir", dir)
	if code != 0 || strings.TrimSpace(out) != "[]" {
		t.Errorf("status --json exit %d, stdout %q, stderr %s; want 0 and []", code, out, errs)
	}
}

// TestToolroomStatusDrift: an installed tree edited after install shows drift
// in the text report, and --json parses to the same drifted install.
func TestToolroomStatusDrift(t *testing.T) {
	t.Parallel()
	dir, tree := approveTestRepo(t)
	statusApprove(t, dir, tree)
	dest := statusInstall(t, dir, tree)
	if err := os.WriteFile(filepath.Join(dest, "SKILL.md"), []byte("# edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, out, errs := runToolroomCmd("status", "--dir", dir)
	if code != 0 {
		t.Fatalf("status exit %d; stderr %s", code, errs)
	}
	for _, want := range []string{"installed toolroom/skill ", "  -> skills/skill drift", "1 items, 1 drifted"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout %q missing %q", out, want)
		}
	}

	code, out, errs = runToolroomCmd("status", "--json", "--dir", dir)
	if code != 0 {
		t.Fatalf("status --json exit %d; stderr %s", code, errs)
	}
	var items []flywheel.ToolItem
	if err := json.Unmarshal([]byte(out), &items); err != nil {
		t.Fatalf("status --json output %q does not parse: %v", out, err)
	}
	if len(items) != 1 || len(items[0].Installs) != 1 || !items[0].Installs[0].Drift {
		t.Errorf("json items %+v, want one item with one drifted install", items)
	}
}

// TestToolroomStatusUsage: a positional argument exits 2.
func TestToolroomStatusUsage(t *testing.T) {
	t.Parallel()
	dir, _ := approveTestRepo(t)
	if code, _, errs := runToolroomCmd("status", "extra", "--dir", dir); code != 2 {
		t.Errorf("status with a positional argument exit %d, want 2; stderr %q", code, errs)
	}
}
