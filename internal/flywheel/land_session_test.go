package flywheel

import (
	"errors"
	"testing"
)

// TestLandTaskRecordsLeadSession checks a plain --commit landing records the
// lead session that landed it on the landed event.
func TestLandTaskRecordsLeadSession(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	appendPassed(t, dir, "T1")
	if err := LandTaskWithException(dir, "T1", "abc1234", "", false, "", "", "lead-1", ""); err != nil {
		t.Fatalf("LandTaskWithException() error = %v", err)
	}
	landed := landedEvents(t, dir, "T1")
	if len(landed) != 1 {
		t.Fatalf("landed events = %d, want 1", len(landed))
	}
	if landed[0].Session != "lead-1" {
		t.Errorf("landed Session = %q, want %q", landed[0].Session, "lead-1")
	}
}

// TestLandTaskWithoutSessionRecordsNone checks a landing given no session
// records an empty session on the landed event.
func TestLandTaskWithoutSessionRecordsNone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	appendPassed(t, dir, "T1")
	if err := LandTask(dir, "T1", "abc1234", "", false, ""); err != nil {
		t.Fatalf("LandTask() error = %v", err)
	}
	landed := landedEvents(t, dir, "T1")
	if len(landed) != 1 {
		t.Fatalf("landed events = %d, want 1", len(landed))
	}
	if landed[0].Session != "" {
		t.Errorf("landed Session = %q, want empty", landed[0].Session)
	}
}

// TestLandTaskRefusedForWorkerSession checks a plain landing whose session is
// a worker session of the task is refused with rule T4 and appends nothing.
func TestLandTaskRefusedForWorkerSession(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	appendPassed(t, dir, "T1")
	if err := AppendEvent(dir, Event{TS: "2026-09-14T10:00:30Z", Task: "T1", Kind: "started", Session: "w1", Attempt: "r1"}); err != nil {
		t.Fatalf("append started: %v", err)
	}
	err := LandTaskWithException(dir, "T1", "abc1234", "", false, "", "", "w1", "")
	if !IsRuleRefusal(err) {
		t.Fatalf("LandTaskWithException() error = %v, want a rule refusal", err)
	}
	var r *RuleRefusal
	if !errors.As(err, &r) || r.Rule != "T4" {
		t.Errorf("refusal = %v, want rule T4", err)
	}
	if len(landedEvents(t, dir, "T1")) != 0 {
		t.Error("landed event appended despite the refusal")
	}
}
