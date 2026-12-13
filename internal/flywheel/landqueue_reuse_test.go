package flywheel

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// landReuseSetup is landMergeSetup for a brief whose gate always fails
// (exit 1), so any re-run of the gates refuses the landing. The passed task
// T1 ran in its worktree on fw/T1 and committed feature.go there, then was
// inspected with inspectedTree (treeHash of the worktree when ""). When
// mainAdvances, main moves by an unrelated commit, so the branch is rebased.
func landReuseSetup(t *testing.T, mainAdvances bool, inspectedTree string) (dir, wt string) {
	t.Helper()
	dir = t.TempDir()
	landRepo(t, dir)
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".flywheel/\nflywheel.md\n"), 0o644); err != nil {
		t.Fatalf("write .gitignore: %v", err)
	}
	if _, err := Init(dir, false); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "brief.txt"), []byte("owns: feature.go\nneeds: none\ngate: exit 1\n\n# TASK: test\n"), 0o644); err != nil {
		t.Fatalf("write brief: %v", err)
	}
	if err := AppendEvent(dir, Event{TS: "2026-09-19T00:00:00Z", Task: "T1", Kind: "planned", Brief: "brief.txt"}); err != nil {
		t.Fatalf("append planned: %v", err)
	}
	git(t, dir, []string{"add", "-A"})
	git(t, dir, []string{"commit", "-m", "brief"})
	if err := WriteConfig(dir, simConfig(fixturePath("clean.jsonl", t))); err != nil {
		t.Fatalf("WriteConfig() error = %v", err)
	}
	var err error
	if wt, err = TaskWorktree(dir, "T1"); err != nil {
		t.Fatalf("TaskWorktree() error = %v", err)
	}
	if err := AppendEvent(dir, Event{TS: "2026-09-19T00:01:00Z", Task: "T1", Kind: "dispatched", Attempt: "r1", Workdir: wt}); err != nil {
		t.Fatalf("append dispatched: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wt, "feature.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatalf("write feature.go: %v", err)
	}
	git(t, wt, []string{"add", "-A"})
	git(t, wt, []string{"commit", "-m", "feature"})
	if inspectedTree == "" {
		if inspectedTree, err = treeHash(wt); err != nil {
			t.Fatalf("treeHash(wt) error = %v", err)
		}
	}
	if err := AppendEvent(dir, Event{TS: "2026-09-19T00:02:00Z", Task: "T1", Kind: "inspected", Verdict: "pass", Session: "lead-1", Tree: inspectedTree}); err != nil {
		t.Fatalf("append inspected: %v", err)
	}
	if mainAdvances {
		if err := os.WriteFile(filepath.Join(dir, "other.go"), []byte("package main\n"), 0o644); err != nil {
			t.Fatalf("write other.go: %v", err)
		}
		git(t, dir, []string{"add", "-A"})
		git(t, dir, []string{"commit", "-m", "other"})
	}
	return dir, wt
}

// TestLandMergeReusesInspectedTree: the branch already contains main and its
// tree is the tree inspection measured, so the failing gate is not re-run,
// the landing goes through and its note says the gates were reused.
func TestLandMergeReusesInspectedTree(t *testing.T) {
	t.Parallel()
	dir, _ := landReuseSetup(t, false, "")
	res, err := LandMerge("T1", LandMergeOptions{Dir: dir})
	if err != nil {
		t.Fatalf("LandMerge() error = %v", err)
	}
	if !res.Reused {
		t.Errorf("Reused = false, want true (the tree is the inspected tree)")
	}
	if res.Rebased {
		t.Errorf("Rebased = true, want false (main did not move)")
	}
	landed := landedEvents(t, dir, "T1")
	if len(landed) != 1 {
		t.Fatalf("landed events = %d, want 1", len(landed))
	}
	if !strings.Contains(landed[0].Note, "gates reused") {
		t.Errorf("landed note = %q, want it to name the reused gates", landed[0].Note)
	}
}

// TestLandMergeRefusesOtherInspectedTree: the inspected tree differs from
// the worktree's, so the gates run again, fail, and the landing is refused.
func TestLandMergeRefusesOtherInspectedTree(t *testing.T) {
	t.Parallel()
	dir, _ := landReuseSetup(t, false, "0123456789abcdef0123456789abcdef01234567")
	before := git(t, dir, []string{"rev-parse", "HEAD"})
	res, err := LandMerge("T1", LandMergeOptions{Dir: dir})
	var r *RuleRefusal
	if !errors.As(err, &r) || r.Rule != "land" {
		t.Fatalf("LandMerge() error = %v, want a land refusal", err)
	}
	if res.Reused {
		t.Errorf("Reused = true, want false (the tree is not the inspected tree)")
	}
	if after := git(t, dir, []string{"rev-parse", "HEAD"}); after != before {
		t.Errorf("main moved from %s to %s on a refused landing", before, after)
	}
}

// TestLandMergeRebasedTreeRevalidates: main advanced, so the rebase changes
// the tree away from the pre-rebase tree that inspection measured; the gates
// run again, fail, and the landing is refused.
func TestLandMergeRebasedTreeRevalidates(t *testing.T) {
	t.Parallel()
	dir, _ := landReuseSetup(t, true, "")
	before := git(t, dir, []string{"rev-parse", "HEAD"})
	res, err := LandMerge("T1", LandMergeOptions{Dir: dir})
	var r *RuleRefusal
	if !errors.As(err, &r) || r.Rule != "land" {
		t.Fatalf("LandMerge() error = %v, want a land refusal", err)
	}
	if res.Reused {
		t.Errorf("Reused = true, want false (the rebased tree is not the inspected tree)")
	}
	if after := git(t, dir, []string{"rev-parse", "HEAD"}); after != before {
		t.Errorf("main moved from %s to %s on a refused landing", before, after)
	}
}
