package flywheel

import (
	"strings"
	"testing"
)

// TestLandPRSkipsUnitLandedEarlier checks that a PR whose commits carry the
// trailer of a unit that already landed on another commit (an earlier unit
// whose commits the PR's branch still holds, e.g. stacked on it or merged in
// from main) skips that unit instead of refusing it, so the PR's own units
// land and the command exits 0 (epic #960).
// not parallel: replaces the package variable ghPRView.
func TestLandPRSkipsUnitLandedEarlier(t *testing.T) {
	dir, sha := landPRSetup(t, "a.go")
	earlier := git(t, dir, []string{"rev-parse", "HEAD~1"})
	for _, e := range []Event{
		{TS: "2026-09-12T00:03:00Z", Task: "T2", Kind: "inspected", Verdict: "pass", Session: "lead-0", Commit: earlier},
		{TS: "2026-09-12T00:04:00Z", Task: "T2", Kind: "landed", Commit: earlier},
	} {
		if err := AppendEvent(dir, e); err != nil {
			t.Fatalf("append %s: %v", e.Kind, err)
		}
	}
	fakePR(t, "MERGED", sha, "SUCCESS", "T2", "T1")
	res, err := LandPR(dir, 9, "lead-1", "")
	if err != nil {
		t.Fatalf("LandPR() error = %v", err)
	}
	if got := outcomes(res); got != "T2=skipped,T1=landed" {
		t.Fatalf("outcomes = %s, want T2=skipped,T1=landed", got)
	}
	for _, u := range res.Units {
		if u.Task == "T2" && !strings.Contains(u.Detail, "already landed") {
			t.Errorf("T2 detail = %q, want it to say already landed", u.Detail)
		}
	}
}
