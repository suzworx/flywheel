package flywheel

import (
	"errors"
	"testing"
)

// TestImprovementValidate: a full improvement and a full outcome pass Validate;
// a missing cause, a bad id, a non-numeric expected, an unknown verdict, an
// outcome without a measured value and a note carrying a metric each fail.
func TestImprovementValidate(t *testing.T) {
	t.Parallel()
	full := Event{Kind: "improvement", ID: "I-1", Session: "lead", Cause: "c", Change: "x", Metric: "m", Expected: "90"}
	outcome := Event{Kind: "improvement_outcome", ID: "I-1", Session: "lead", Verdict: "kept", Measured: "95"}
	cases := []struct {
		name string
		e    Event
		ok   bool
	}{
		{"full improvement", full, true},
		{"full outcome", outcome, true},
		{"missing cause", Event{Kind: "improvement", ID: "I-1", Session: "lead", Change: "x", Metric: "m", Expected: "90"}, false},
		{"bad id", Event{Kind: "improvement", ID: "I-x", Session: "lead", Cause: "c", Change: "x", Metric: "m", Expected: "90"}, false},
		{"expected not a number", Event{Kind: "improvement", ID: "I-1", Session: "lead", Cause: "c", Change: "x", Metric: "m", Expected: "fast"}, false},
		{"outcome verdict maybe", Event{Kind: "improvement_outcome", ID: "I-1", Session: "lead", Verdict: "maybe", Measured: "9"}, false},
		{"outcome without measured", Event{Kind: "improvement_outcome", ID: "I-1", Session: "lead", Verdict: "kept"}, false},
		{"note carrying a metric", Event{Kind: "note", Note: "n", Metric: "m"}, false},
	}
	for _, c := range cases {
		err := Validate(c.e)
		if c.ok && err != nil {
			t.Errorf("%s: Validate() = %v, want nil", c.name, err)
		}
		if !c.ok && err == nil {
			t.Errorf("%s: Validate() = nil, want an error", c.name)
		}
	}
}

// TestAddImprovement: a task with no landed event is refused (rule
// retro-not-landed), an unknown goal is refused (rule improvement-goal), and
// after task T1 lands two adds return I-1 and I-2 (no task, then T1).
func TestAddImprovement(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := AppendEvent(dir, Event{Task: "T1", Kind: "landed"}); err != nil {
		t.Fatal(err)
	}
	base := ImprovementOptions{Session: "lead", Cause: "c", Change: "x", Metric: "m", Expected: "90"}
	var rf *RuleRefusal
	o := base
	o.Task = "T2"
	if _, err := AddImprovement(dir, o); !errors.As(err, &rf) || rf.Rule != "retro-not-landed" {
		t.Fatalf("AddImprovement() for an unlanded task error = %v, want rule retro-not-landed", err)
	}
	o = base
	o.Goal = "G9"
	if _, err := AddImprovement(dir, o); !errors.As(err, &rf) || rf.Rule != "improvement-goal" {
		t.Fatalf("AddImprovement() for an unknown goal error = %v, want rule improvement-goal", err)
	}
	o = base
	o.Task = "T1"
	id, err := AddImprovement(dir, o)
	if err != nil || id != "I-1" {
		t.Fatalf("AddImprovement() = %q, %v; want I-1", id, err)
	}
	id, err = AddImprovement(dir, base)
	if err != nil || id != "I-2" {
		t.Fatalf("AddImprovement() second = %q, %v; want I-2", id, err)
	}
}

// TestRecordImprovementOutcome: an unknown id is refused (rule
// improvement-unknown); I-1 kept with Measured 95 shows as kept with I-2 still
// open; a second outcome on I-1 is refused (rule improvement-closed).
func TestRecordImprovementOutcome(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	base := ImprovementOptions{Session: "lead", Cause: "c", Change: "x", Metric: "m", Expected: "90"}
	for range 2 {
		if _, err := AddImprovement(dir, base); err != nil {
			t.Fatal(err)
		}
	}
	var rf *RuleRefusal
	if err := RecordImprovementOutcome(dir, ImprovementOutcomeOptions{ID: "I-9", Session: "lead", Verdict: "kept", Measured: "95"}); !errors.As(err, &rf) || rf.Rule != "improvement-unknown" {
		t.Fatalf("RecordImprovementOutcome() unknown id error = %v, want rule improvement-unknown", err)
	}
	if err := RecordImprovementOutcome(dir, ImprovementOutcomeOptions{ID: "I-1", Session: "lead", Verdict: "kept", Measured: "95"}); err != nil {
		t.Fatalf("RecordImprovementOutcome() I-1 error = %v", err)
	}
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	views := Improvements(events)
	if len(views) != 2 || views[0].ID != "I-1" || views[0].Status != "kept" || views[0].Measured != "95" ||
		views[1].ID != "I-2" || views[1].Status != "open" {
		t.Fatalf("Improvements() = %+v, want I-1 kept at 95 and I-2 open", views)
	}
	if err := RecordImprovementOutcome(dir, ImprovementOutcomeOptions{ID: "I-1", Session: "lead", Verdict: "dropped", Measured: "80"}); !errors.As(err, &rf) || rf.Rule != "improvement-closed" {
		t.Fatalf("RecordImprovementOutcome() second outcome error = %v, want rule improvement-closed", err)
	}
}
