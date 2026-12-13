package flywheel

import (
	"os"
	"path/filepath"
	"testing"
)

// statusRepo is a temp repository with a .flywheel/ dir.
func statusRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".flywheel"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// statusTree writes a tree at dir/rel holding a SKILL.md with content, and returns its path.
func statusTree(t *testing.T, dir, rel, content string) string {
	t.Helper()
	tree := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return tree
}

// statusKey is the ledger key of tree in dir.
func statusKey(t *testing.T, dir, tree string) string {
	t.Helper()
	key, err := ToolPathKey(dir, tree)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// statusVet appends the scan of tree and, when verdict is set, its tool_vetted verdict.
func statusVet(t *testing.T, dir, tree, verdict string) {
	t.Helper()
	sha, err := TreeHash(tree)
	if err != nil {
		t.Fatal(err)
	}
	key := statusKey(t, dir, tree)
	if err := AppendEvent(dir, Event{Kind: "tool_scanned", Path: key, SHA256: sha}); err != nil {
		t.Fatal(err)
	}
	if verdict != "" {
		ev := Event{Kind: "tool_vetted", Path: key, SHA256: sha, Verdict: verdict, Session: "s1", Note: "reviewed"}
		if err := AppendEvent(dir, ev); err != nil {
			t.Fatal(err)
		}
	}
}

// statusInstall copies the tree at src to dir/dest, records the install and returns the copy.
func statusInstall(t *testing.T, dir, src, dest string) string {
	t.Helper()
	sha, err := TreeHash(src)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(src, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	to := statusTree(t, dir, dest, string(b))
	ev := Event{Kind: "tool_installed", Path: statusKey(t, dir, src), SHA256: sha, Paths: []string{dest}}
	if err := AppendEvent(dir, ev); err != nil {
		t.Fatal(err)
	}
	return to
}

// statusOf is ToolStatus of dir, failing the test on error.
func statusOf(t *testing.T, dir string) []ToolItem {
	t.Helper()
	items, err := ToolStatus(dir)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

// statusItem is the item with key, failing the test when there is none.
func statusItem(t *testing.T, items []ToolItem, key string) ToolItem {
	t.Helper()
	for _, it := range items {
		if it.Key == key {
			return it
		}
	}
	t.Fatalf("no item %s in %+v", key, items)
	return ToolItem{}
}

// TestToolStatusStates: each tree reports the state its events give, and an
// untouched installed copy is not drifted.
func TestToolStatusStates(t *testing.T) {
	t.Parallel()
	dir := statusRepo(t)
	statusVet(t, dir, statusTree(t, dir, "tools/vetted", "# v\n"), "")
	statusVet(t, dir, statusTree(t, dir, "tools/approved", "# a\n"), "approve")
	statusVet(t, dir, statusTree(t, dir, "tools/rejected", "# r\n"), "reject")
	installed := statusTree(t, dir, "tools/installed", "# i\n")
	statusVet(t, dir, installed, "approve")
	statusInstall(t, dir, installed, "skills/installed")

	items := statusOf(t, dir)
	want := map[string]string{
		"tools/vetted": "vetted", "tools/approved": "approved",
		"tools/rejected": "rejected", "tools/installed": "installed",
	}
	if len(items) != len(want) {
		t.Fatalf("got %d items, want %d: %+v", len(items), len(want), items)
	}
	for _, it := range items {
		if it.State != want[it.Key] {
			t.Errorf("%s state %q, want %q", it.Key, it.State, want[it.Key])
		}
		if it.Changed {
			t.Errorf("%s changed though its tree is untouched", it.Key)
		}
	}
	in := statusItem(t, items, "tools/installed").Installs
	if len(in) != 1 || in[0].Drift || in[0].Current != in[0].SHA256 || in[0].Dest != "skills/installed" {
		t.Errorf("installs %+v, want one clean install at skills/installed", in)
	}
}

// TestToolStatusDrift: an installed copy edited after install drifts with its
// current hash; a deleted copy drifts with Current "".
func TestToolStatusDrift(t *testing.T) {
	t.Parallel()
	dir := statusRepo(t)
	src := statusTree(t, dir, "tools/skill", "# s\n")
	statusVet(t, dir, src, "approve")
	dest := statusInstall(t, dir, src, "skills/skill")

	if err := os.WriteFile(filepath.Join(dest, "SKILL.md"), []byte("# edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	in := statusItem(t, statusOf(t, dir), "tools/skill").Installs[0]
	if !in.Drift || in.Current == "" || in.Current == in.SHA256 {
		t.Errorf("edited install %+v, want drift with a new current hash", in)
	}
	if err := os.RemoveAll(dest); err != nil {
		t.Fatal(err)
	}
	in = statusItem(t, statusOf(t, dir), "tools/skill").Installs[0]
	if !in.Drift || in.Current != "" {
		t.Errorf("deleted install %+v, want drift with Current \"\"", in)
	}
}

// TestToolStatusChangedAfterApprove: a source edited after its approval is changed.
func TestToolStatusChangedAfterApprove(t *testing.T) {
	t.Parallel()
	dir := statusRepo(t)
	src := statusTree(t, dir, "tools/skill", "# s\n")
	statusVet(t, dir, src, "approve")
	if err := os.WriteFile(filepath.Join(src, "SKILL.md"), []byte("# s\nchanged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	it := statusItem(t, statusOf(t, dir), "tools/skill")
	if !it.Changed || it.Source == it.Approved || it.State != "approved" {
		t.Errorf("item %+v, want changed, approved, with a source hash other than the approved one", it)
	}
}

// TestToolStatusNoEvents: a ledger with no tool events gives an empty, non-nil list.
func TestToolStatusNoEvents(t *testing.T) {
	t.Parallel()
	items := statusOf(t, statusRepo(t))
	if items == nil || len(items) != 0 {
		t.Errorf("items %+v, want an empty non-nil slice", items)
	}
}
