package flywheel

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestClaimingSessionOwnWorkdir checks that a lead_edit recorded with
// claim-edit --worktree naming the tree being checked (a --workdir unit's own
// tree) covers the claimed path there, while a claim naming another tree
// still never does (issue #362, epic #960).
func TestClaimingSessionOwnWorkdir(t *testing.T) {
	t.Parallel()
	wd := t.TempDir()
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(wd, "README.md"), []byte("lead doc edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sha := fileSHA(wd, "README.md")
	ts := "2026-12-13T00:00:00Z"
	reading, _ := time.Parse(time.RFC3339, "2026-12-13T00:05:00Z")
	notWorker := func(string) bool { return false }
	own := []Event{{TS: ts, Kind: "lead_edit", Session: "lead", Owns: []string{"README.md"}, Baseline: map[string]string{"README.md": sha}, Workdir: filepath.ToSlash(wd)}}
	if got := claimingSession(wd, own, "README.md", reading, notWorker); got != "lead" {
		t.Errorf("claim naming the checked tree: claimingSession = %q, want lead", got)
	}
	elsewhere := []Event{{TS: ts, Kind: "lead_edit", Session: "lead", Owns: []string{"README.md"}, Baseline: map[string]string{"README.md": sha}, Workdir: filepath.ToSlash(other)}}
	if got := claimingSession(wd, elsewhere, "README.md", reading, notWorker); got != "" {
		t.Errorf("claim naming another tree: claimingSession = %q, want none", got)
	}
}
