package flywheel

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// planAndDispatchInWorkdir is planAndDispatch for a holder whose dispatched
// event records a Workdir, as a dispatch into its own worktree does. The
// directory is created because recordedWorkdir reports a gone worktree as "".
func planAndDispatchInWorkdir(t *testing.T, dir, task, brief, workdir string) {
	t.Helper()
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		t.Fatalf("MkdirAll() %s: %v", workdir, err)
	}
	if err := AppendEvent(dir, Event{TS: "2026-09-12T00:00:00Z", Task: task, Kind: "planned", Brief: brief}); err != nil {
		t.Fatalf("AppendEvent() planned %s: %v", task, err)
	}
	if err := AppendEvent(dir, Event{TS: now().UTC().Format(time.RFC3339Nano), Task: task, Kind: "dispatched", Attempt: "r1", Workdir: workdir}); err != nil {
		t.Fatalf("AppendEvent() dispatched %s: %v", task, err)
	}
}

// TestRunOwnsCollisionNamesHolderWorktree checks the owns refusal names the
// worktree the in-flight holder was dispatched into, and suggests ordering
// this unit after it with needs:.
func TestRunOwnsCollisionNamesHolderWorktree(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, err := Init(dir, false); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	holderWorkdir := filepath.Join(dir, "wt-T1")
	planAndDispatchInWorkdir(t, dir, "T1", ownsBrief(t, dir, "b1.txt", "shared.go"), holderWorkdir)
	planOnly(t, dir, "T2", ownsBrief(t, dir, "b2.txt", "shared.go"))
	if err := WriteConfig(dir, simConfig(fixturePath("clean.jsonl", t))); err != nil {
		t.Fatalf("WriteConfig() error = %v", err)
	}
	_, err := Run(dir, RunOptions{Task: "T2"})
	var r *RuleRefusal
	if !errors.As(err, &r) || r.Rule != "owns" {
		t.Fatalf("Run() error = %v, want a RuleRefusal owns", err)
	}
	if !strings.Contains(r.Fix, "in worktree "+holderWorkdir) {
		t.Errorf("refusal fix = %q, want it naming the holder worktree %q", r.Fix, holderWorkdir)
	}
	if !strings.Contains(r.Fix, "needs: T1") {
		t.Errorf("refusal fix = %q, want it suggesting needs: T1", r.Fix)
	}
}

// TestRunOwnsCollisionWithoutHolderWorkdir checks the owns refusal keeps the
// status-only text when the holder recorded no worktree, and still suggests
// needs:.
func TestRunOwnsCollisionWithoutHolderWorkdir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, err := Init(dir, false); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	planAndDispatch(t, dir, "T1", ownsBrief(t, dir, "b1.txt", "shared.go"))
	planOnly(t, dir, "T2", ownsBrief(t, dir, "b2.txt", "shared.go"))
	if err := WriteConfig(dir, simConfig(fixturePath("clean.jsonl", t))); err != nil {
		t.Fatalf("WriteConfig() error = %v", err)
	}
	_, err := Run(dir, RunOptions{Task: "T2"})
	var r *RuleRefusal
	if !errors.As(err, &r) || r.Rule != "owns" {
		t.Fatalf("Run() error = %v, want a RuleRefusal owns", err)
	}
	if strings.Contains(r.Fix, "in worktree") {
		t.Errorf("refusal fix = %q, want no worktree named for a holder without a Workdir", r.Fix)
	}
	if !strings.Contains(r.Fix, "owns collision with T1 (dispatched):") {
		t.Errorf("refusal fix = %q, want the status-only owns collision text", r.Fix)
	}
	if !strings.Contains(r.Fix, "needs: T1") {
		t.Errorf("refusal fix = %q, want it suggesting needs: T1", r.Fix)
	}
}
