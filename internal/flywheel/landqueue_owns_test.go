package flywheel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLandMergeOwnsIgnoresNewBaseCommits checks that the owns check after
// land --merge's rebase diffs against the integration tip the branch was
// rebased onto, not the old dispatch base: a commit another unit landed on
// the integration branch meanwhile (other.go, outside this unit's owns) is
// on the new base, never this unit's change (F8, epic #960). The branch is
// a local integration branch that is neither main nor on a remote, so no
// integration ref excludes those commits.
func TestLandMergeOwnsIgnoresNewBaseCommits(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	landRepo(t, dir)
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".flywheel/\nflywheel.md\n"), 0o644); err != nil {
		t.Fatalf("write .gitignore: %v", err)
	}
	if _, err := Init(dir, false); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "brief.txt"), []byte("owns: feature.go\nneeds: none\ngate: exit 0\n\n# TASK: test\n"), 0o644); err != nil {
		t.Fatalf("write brief: %v", err)
	}
	if err := AppendEvent(dir, Event{TS: "2026-09-19T00:00:00Z", Task: "T1", Kind: "planned", Brief: "brief.txt"}); err != nil {
		t.Fatalf("append planned: %v", err)
	}
	git(t, dir, []string{"add", "-A"})
	git(t, dir, []string{"commit", "-m", "brief"})
	git(t, dir, []string{"checkout", "-q", "-b", "integ"})
	if err := WriteConfig(dir, simConfig(fixturePath("clean.jsonl", t))); err != nil {
		t.Fatalf("WriteConfig() error = %v", err)
	}
	base := strings.TrimSpace(git(t, dir, []string{"rev-parse", "HEAD"}))
	wt, err := TaskWorktree(dir, "T1")
	if err != nil {
		t.Fatalf("TaskWorktree() error = %v", err)
	}
	if err := AppendEvent(dir, Event{TS: "2026-09-19T00:01:00Z", Task: "T1", Kind: "dispatched", Attempt: "r1", Workdir: wt, Base: base}); err != nil {
		t.Fatalf("append dispatched: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wt, "feature.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatalf("write feature.go: %v", err)
	}
	git(t, wt, []string{"add", "-A"})
	git(t, wt, []string{"commit", "-m", "feature"})
	if err := AppendEvent(dir, Event{TS: "2026-09-19T00:02:00Z", Task: "T1", Kind: "inspected", Verdict: "pass", Session: "lead-1"}); err != nil {
		t.Fatalf("append inspected: %v", err)
	}
	// Another unit lands other.go on the integration branch meanwhile.
	if err := os.WriteFile(filepath.Join(dir, "other.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatalf("write other.go: %v", err)
	}
	git(t, dir, []string{"add", "-A"})
	git(t, dir, []string{"commit", "-m", "other unit"})

	integTip := strings.TrimSpace(git(t, dir, []string{"rev-parse", "HEAD"}))
	result, err := LandMerge("T1", LandMergeOptions{Dir: dir, Onto: "integ"})
	if err != nil {
		t.Fatalf("LandMerge() error = %v (other.go is on the new base, not T1's change)", err)
	}
	if !result.Rebased || result.Commit == "" {
		t.Errorf("result = %+v, want a rebased landing", result)
	}
	if landed := landedEvents(t, dir, "T1"); len(landed) != 1 {
		t.Fatalf("landed events = %d, want 1", len(landed))
	}
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	var rebased []Event
	for _, e := range events {
		if e.Task == "T1" && e.Kind == "rebased" {
			rebased = append(rebased, e)
		}
	}
	if len(rebased) != 1 || rebased[0].Base != integTip {
		t.Errorf("rebased events for T1 = %+v, want exactly one with Base %s", rebased, integTip)
	}
}
