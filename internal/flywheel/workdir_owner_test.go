package flywheel

import "testing"

// A unit run with `flywheel run --workdir <sibling>` records that sibling as
// its Workdir; the owns check must find that unit for paths in the sibling
// (issue: sibling worktrees charged to the unit validating elsewhere).

func TestWorkdirOwnerFindsDispatchedTask(t *testing.T) {
	t.Parallel()
	w := t.TempDir()
	events := []Event{
		{Task: "B", Attempt: "r1", Kind: "dispatched", Workdir: w},
		{Task: "A", Attempt: "r1", Kind: "dispatched"},
	}
	if got := workdirTaskOwner(events, w); got != "B" {
		t.Fatalf("workdirTaskOwner(B's workdir) = %q, want B", got)
	}
	if got := taskWorktreeOwner(t.TempDir(), events, w); got != "B" {
		t.Fatalf("taskWorktreeOwner(other dir, B's workdir) = %q, want B", got)
	}
	if got := workdirTaskOwner(events, t.TempDir()); got != "" {
		t.Fatalf("workdirTaskOwner(unnamed dir) = %q, want empty", got)
	}
}

func TestWorkdirOwnerLandedOrRedispatched(t *testing.T) {
	t.Parallel()
	w := t.TempDir()
	landed := []Event{
		{Task: "B", Attempt: "r1", Kind: "dispatched", Workdir: w},
		{Task: "B", Attempt: "r1", Kind: "landed"},
	}
	if got := workdirTaskOwner(landed, w); got != "" {
		t.Fatalf("landed B: workdirTaskOwner = %q, want empty", got)
	}

	w2 := t.TempDir()
	redispatched := []Event{
		{Task: "B", Attempt: "r1", Kind: "dispatched", Workdir: w},
		{Task: "B", Attempt: "r2", Kind: "dispatched", Workdir: w2},
	}
	if got := workdirTaskOwner(redispatched, w); got != "" {
		t.Fatalf("B moved to %s: old workdir owner = %q, want empty", w2, got)
	}
	if got := workdirTaskOwner(redispatched, w2); got != "B" {
		t.Fatalf("B moved to new workdir: owner = %q, want B", got)
	}
	if got := workdirTaskOwner(redispatched, t.TempDir()); got != "" {
		t.Fatalf("path no dispatched event names: owner = %q, want empty", got)
	}
}
