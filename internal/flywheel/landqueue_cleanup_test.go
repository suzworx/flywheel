package flywheel

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// lockedWorktreeErr is the error Windows gives when another process holds the
// worktree folder open.
var lockedWorktreeErr = errors.New("The process cannot access the file because it is being used by another process")

// landGitRemove runs the real worktree removal through the landing's git.
func landGitRemove(dir, wt string) (string, error) {
	return removeWorktree(dir, wt, false, func(wd string, args []string) (string, error) { return landGit(wd, args...) })
}

// TestLandMergeCleanupWarns checks that a worktree the OS keeps open does not
// fail a landing that was recorded: the removal is retried with doubling
// waits and then left to the lead as a warning (the landing stands).
func TestLandMergeCleanupWarns(t *testing.T) {
	t.Parallel()
	dir, wt := landMergeSetup(t)
	attempts := 0
	var slept []time.Duration
	res, err := LandMerge("T1", LandMergeOptions{
		Dir: dir,
		removeWorktree: func(string, string) (string, error) {
			attempts++
			return "", lockedWorktreeErr
		},
		sleep: func(d time.Duration) { slept = append(slept, d) },
	})
	if err != nil {
		t.Fatalf("LandMerge() error = %v, want nil: the landing was recorded", err)
	}
	if res.Commit == "" {
		t.Errorf("LandMerge() Commit is empty, want the landed commit")
	}
	found := false
	for _, w := range res.Warnings {
		if strings.Contains(w, wt) && strings.Contains(w, "flywheel worktree remove") {
			found = true
		}
	}
	if !found {
		t.Errorf("Warnings = %q, want a worktree warning naming %s and flywheel worktree remove", res.Warnings, wt)
	}
	if attempts != 5 {
		t.Errorf("removal attempts = %d, want 5", attempts)
	}
	want := []time.Duration{200 * time.Millisecond, 400 * time.Millisecond, 800 * time.Millisecond, 1600 * time.Millisecond}
	if !slices.Equal(slept, want) {
		t.Errorf("sleeps = %v, want %v", slept, want)
	}
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	landed := false
	for _, e := range events {
		if e.Task == "T1" && e.Kind == "landed" {
			landed = true
		}
	}
	if !landed {
		t.Errorf("the ledger has no landed event for T1, want the landing recorded")
	}
}

// TestLandMergeCleanupRetrySucceeds checks that a removal which succeeds on a
// retry leaves no warning and removes the worktree folder.
func TestLandMergeCleanupRetrySucceeds(t *testing.T) {
	t.Parallel()
	dir, wt := landMergeSetup(t)
	attempts := 0
	var slept []time.Duration
	res, err := LandMerge("T1", LandMergeOptions{
		Dir: dir,
		removeWorktree: func(d, w string) (string, error) {
			attempts++
			if attempts <= 2 {
				return "", lockedWorktreeErr
			}
			return landGitRemove(d, w)
		},
		sleep: func(d time.Duration) { slept = append(slept, d) },
	})
	if err != nil {
		t.Fatalf("LandMerge() error = %v, want nil", err)
	}
	if len(res.Warnings) != 0 {
		t.Errorf("Warnings = %q, want none after a successful retry", res.Warnings)
	}
	if attempts != 3 {
		t.Errorf("removal attempts = %d, want 3", attempts)
	}
	if want := []time.Duration{200 * time.Millisecond, 400 * time.Millisecond}; !slices.Equal(slept, want) {
		t.Errorf("sleeps = %v, want %v", slept, want)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Errorf("worktree %s still exists after the retried removal (stat error %v)", wt, err)
	}
}
