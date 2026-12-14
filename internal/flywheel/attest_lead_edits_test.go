package flywheel

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// leadEditSetup is attestSetup for the lead's own edits: task T1 (owns a.go) is
// dispatched to worker-1 with dir recorded as its workdir (attestSetup records
// none, and leadEditBefore needs one), and a commit changes a.go and README.md.
// It returns the flywheel dir and that commit.
func leadEditSetup(t *testing.T) (string, string) {
	t.Helper()
	dir, err := initTask(t, []string{"true"})
	if err != nil {
		t.Fatal(err)
	}
	if err := AppendEvent(dir, Event{TS: "2026-09-12T00:01:00Z", Task: "T1", Kind: "dispatched", Attempt: "r1", Session: "worker-1", Workdir: dir}); err != nil {
		t.Fatalf("append dispatched: %v", err)
	}
	for _, p := range []string{"a.go", "README.md"} {
		if err := os.WriteFile(filepath.Join(dir, p), []byte("package x // "+p+"\n"), 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
		git(t, dir, []string{"add", p})
	}
	git(t, dir, []string{"commit", "-m", "unit"})
	return dir, git(t, dir, []string{"rev-parse", "HEAD"})
}

// appendREADMEClaim records a lead_edit that declares README.md as the lead's
// own edit, with the given session, workdir and TS.
func appendREADMEClaim(t *testing.T, dir, session, workdir, ts string) {
	t.Helper()
	if err := AppendEvent(dir, Event{TS: ts, Task: "T1", Kind: "lead_edit", Session: session, Owns: []string{"README.md"}, Workdir: workdir}); err != nil {
		t.Fatalf("append lead_edit: %v", err)
	}
}

// assertREADMERefused fails unless Attest refuses the commit with T3 naming
// README.md and the claim hint, and appends no external reading.
func assertREADMERefused(t *testing.T, dir, commit string) {
	t.Helper()
	_, err := Attest(dir, "T1", commit, "https://ci.example/run/7", "lead-1")
	var r *RuleRefusal
	if !errors.As(err, &r) || r.Rule != "T3" || !strings.Contains(r.Fix, "README.md") || !strings.Contains(r.Fix, "a lead's own edit is accepted once claimed") {
		t.Fatalf("Attest() error = %v, want a T3 refusal naming README.md with the claim hint", err)
	}
	assertNoExternal(t, dir)
}

// TestAttestAcceptsLeadEdit: a lead's claim of README.md, made in the unit's
// workdir before the commit, lets the merge attest; the owns_checked event
// records the path as the lead's.
func TestAttestAcceptsLeadEdit(t *testing.T) {
	t.Parallel()
	dir, commit := leadEditSetup(t)
	appendREADMEClaim(t, dir, "lead-1", dir, "2026-09-12T00:02:00Z")
	if _, err := Attest(dir, "T1", commit, "https://ci.example/run/7", "lead-1"); err != nil {
		t.Fatalf("Attest() error = %v", err)
	}
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("read events: %v", err)
	}
	for _, e := range events {
		if e.Kind == "owns_checked" && e.Source == "external" {
			if !slices.Contains(e.Attributed, "README.md -> lead lead-1") {
				t.Errorf("owns_checked attributed = %v, want README.md -> lead lead-1", e.Attributed)
			}
			return
		}
	}
	t.Error("no external owns_checked event")
}

// TestAttestRefusesREADMEWithoutClaim: with no claim README.md stays outside
// the owns and T3 names it with the claim hint.
func TestAttestRefusesREADMEWithoutClaim(t *testing.T) {
	t.Parallel()
	dir, commit := leadEditSetup(t)
	assertREADMERefused(t, dir, commit)
}

// TestAttestRefusesREADMEClaimInOtherWorkdir: a claim naming another directory
// does not cover the unit's workdir.
func TestAttestRefusesREADMEClaimInOtherWorkdir(t *testing.T) {
	t.Parallel()
	dir, commit := leadEditSetup(t)
	appendREADMEClaim(t, dir, "lead-1", t.TempDir(), "2026-09-12T00:02:00Z")
	assertREADMERefused(t, dir, commit)
}

// TestAttestRefusesREADMEClaimByWorker: a claim from the unit's own worker
// session is not the lead's edit.
func TestAttestRefusesREADMEClaimByWorker(t *testing.T) {
	t.Parallel()
	dir, commit := leadEditSetup(t)
	appendREADMEClaim(t, dir, "worker-1", dir, "2026-09-12T00:02:00Z")
	assertREADMERefused(t, dir, commit)
}

// TestAttestRefusesREADMEClaimAfterCommit: a claim recorded after the commit's
// committer time does not qualify.
func TestAttestRefusesREADMEClaimAfterCommit(t *testing.T) {
	t.Parallel()
	dir, commit := leadEditSetup(t)
	appendREADMEClaim(t, dir, "lead-1", dir, "2099-01-01T00:00:00Z")
	assertREADMERefused(t, dir, commit)
}
