package flywheel

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// fakePRBranch replaces ghPRView with a merged, green PR merged as sha whose
// head branch is head; its one commit carries the given trailers (none when
// tasks is empty).
// not parallel: callers replace the package variable ghPRView.
func fakePRBranch(t *testing.T, sha, head string, tasks ...string) {
	t.Helper()
	body := "squash\n\n"
	for _, task := range tasks {
		body += "Flywheel-Task: " + task + "\n"
	}
	pr := map[string]any{
		"number": 9, "url": landPRURL, "state": "MERGED", "headRefName": head,
		"mergeCommit": map[string]any{"oid": sha},
		"commits":     []map[string]any{{"oid": sha, "messageHeadline": "squash", "messageBody": body}},
		"statusCheckRollup": []map[string]any{
			{"__typename": "CheckRun", "name": "test", "status": "COMPLETED", "conclusion": "SUCCESS"},
		},
	}
	out, err := json.Marshal(pr)
	if err != nil {
		t.Fatal(err)
	}
	old := ghPRView
	ghPRView = func(string, int) ([]byte, error) { return out, nil }
	t.Cleanup(func() { ghPRView = old })
}

// taskLandedOn reports whether the log holds a landed event for task on sha.
func taskLandedOn(t *testing.T, dir, task, sha string) bool {
	t.Helper()
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("read events: %v", err)
	}
	for _, e := range events {
		if e.Task == task && e.Kind == "landed" && e.Commit == sha {
			return true
		}
	}
	return false
}

// not parallel: replaces the package variable ghPRView.
func TestLandPRHeadBranchNamesUnit(t *testing.T) {
	dir, sha := landPRSetup(t, "a.go")
	fakePRBranch(t, sha, "fw/T1")
	res, err := LandPR(dir, 9, "lead-1", "")
	if err != nil || outcomes(res) != "T1=landed" {
		t.Fatalf("LandPR() = %s, %v; want T1 landed from fw/T1", outcomes(res), err)
	}
	if !taskLandedOn(t, dir, "T1", sha) {
		t.Errorf("T1 has no landed event on %s", sha)
	}
}

// not parallel: replaces the package variable ghPRView.
func TestLandPRHeadBranchRefused(t *testing.T) {
	cases := []struct{ name, head, want string }{
		{"unknown task", "fw/nope", "fw/nope"},
		{"other branch", "feature/x", "feature/x"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir, sha := landPRSetup(t, "a.go")
			fakePRBranch(t, sha, c.head)
			_, err := LandPR(dir, 9, "lead-1", "")
			var r *RuleRefusal
			if !errors.As(err, &r) || r.Rule != "pr-evidence" || !strings.Contains(r.Fix, c.want) {
				t.Fatalf("LandPR() error = %v, want a pr-evidence refusal naming %q", err, c.want)
			}
		})
	}
}

// not parallel: replaces the package variable ghPRView.
func TestLandPRTrailersWinOverHeadBranch(t *testing.T) {
	dir, sha := landPRSetup(t, "a.go")
	fakePRBranch(t, sha, "fw/T2", "T1")
	res, err := LandPR(dir, 9, "lead-1", "")
	if err != nil || outcomes(res) != "T1=landed" {
		t.Fatalf("LandPR() = %s, %v; want only the trailer unit T1 landed", outcomes(res), err)
	}
	if taskLandedOn(t, dir, "T2", sha) {
		t.Errorf("T2 landed from its head branch although the trailers name T1")
	}
}

func TestPRViewFieldsAskForHeadRefName(t *testing.T) {
	t.Parallel()
	if !strings.Contains(prViewFields, "headRefName") {
		t.Errorf("prViewFields = %q, want headRefName", prViewFields)
	}
}
