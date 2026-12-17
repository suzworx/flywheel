package flywheel

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// wantLandRefusal checks that err is a land refusal whose fix names path.
func wantLandRefusal(t *testing.T, err error, path string) {
	t.Helper()
	var r *RuleRefusal
	if !errors.As(err, &r) || r.Rule != "land" {
		t.Fatalf("LandMerge() error = %v, want a land refusal", err)
	}
	if !strings.Contains(r.Fix, path) {
		t.Errorf("refusal fix = %q, want it to name %s", r.Fix, path)
	}
}

// TestLandMergeUntrackedIntegrationIgnored checks that an untracked folder in
// the integration checkout does not block a landing that does not touch it,
// and that the folder is still there afterwards.
func TestLandMergeUntrackedIntegrationIgnored(t *testing.T) {
	t.Parallel()
	dir, _ := landMergeSetup(t)
	tool := filepath.Join(dir, ".impeccable", "state.json")
	if err := os.MkdirAll(filepath.Dir(tool), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(tool, []byte("{}\n"), 0o644); err != nil {
		t.Fatalf("write state.json: %v", err)
	}
	if _, err := LandMerge("T1", LandMergeOptions{Dir: dir}); err != nil {
		t.Fatalf("LandMerge() error = %v, want the landing to go through", err)
	}
	if _, err := os.Stat(tool); err != nil {
		t.Errorf("untracked file gone after the landing: %v", err)
	}
}

// TestLandMergeUntrackedOverwriteRefused checks that an untracked file in the
// integration checkout at a path the landing adds is refused, naming the path,
// with nothing recorded and the integration branch where it was.
func TestLandMergeUntrackedOverwriteRefused(t *testing.T) {
	t.Parallel()
	dir, _ := landMergeSetup(t)
	if err := os.WriteFile(filepath.Join(dir, "feature.go"), []byte("package other\n"), 0o644); err != nil {
		t.Fatalf("write feature.go: %v", err)
	}
	before := git(t, dir, []string{"rev-parse", "HEAD"})
	_, err := LandMerge("T1", LandMergeOptions{Dir: dir})
	wantLandRefusal(t, err, "feature.go")
	if after := git(t, dir, []string{"rev-parse", "HEAD"}); after != before {
		t.Errorf("main moved from %s to %s on a refused landing", before, after)
	}
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	for _, e := range events {
		if e.Task == "T1" && e.Kind == "landed" {
			t.Errorf("the ledger records a landing of T1, want nothing recorded")
		}
	}
	if content, err := os.ReadFile(filepath.Join(dir, "feature.go")); err != nil || string(content) != "package other\n" {
		t.Errorf("untracked feature.go = %q, %v; want it untouched", content, err)
	}
}

// TestLandMergeTrackedIntegrationRefused checks that a modified tracked file
// in the integration checkout still refuses the landing.
func TestLandMergeTrackedIntegrationRefused(t *testing.T) {
	t.Parallel()
	dir, _ := landMergeSetup(t)
	if err := os.WriteFile(filepath.Join(dir, "other.go"), []byte("package changed\n"), 0o644); err != nil {
		t.Fatalf("write other.go: %v", err)
	}
	_, err := LandMerge("T1", LandMergeOptions{Dir: dir})
	wantLandRefusal(t, err, "other.go")
	var r *RuleRefusal
	if errors.As(err, &r) && !strings.Contains(r.Fix, "uncommitted changes") {
		t.Errorf("refusal fix = %q, want the uncommitted changes message", r.Fix)
	}
}

// TestLandMergeUntrackedWorktreeRefused checks that an untracked file in the
// unit's own worktree still refuses the landing, so worker output is not left
// behind.
func TestLandMergeUntrackedWorktreeRefused(t *testing.T) {
	t.Parallel()
	dir, wt := landMergeSetup(t)
	if err := os.WriteFile(filepath.Join(wt, "scratch.txt"), []byte("left over\n"), 0o644); err != nil {
		t.Fatalf("write scratch.txt: %v", err)
	}
	_, err := LandMerge("T1", LandMergeOptions{Dir: dir})
	wantLandRefusal(t, err, "scratch.txt")
}
