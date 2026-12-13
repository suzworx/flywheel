package flywheel

import (
	"fmt"
	"slices"
)

// ImprovementView is one improvement a retro opened: the cause of an overrun,
// the change made for it, the metric that change should move and its target.
// Status is open until an improvement_outcome closes it as kept or dropped.
type ImprovementView struct {
	ID       string `json:"id"`
	Task     string `json:"task,omitempty"`
	Goal     string `json:"goal_id,omitempty"`
	Cause    string `json:"cause"`
	Change   string `json:"change"`
	Metric   string `json:"metric"`
	Expected string `json:"expected"`
	Session  string `json:"session"`
	OpenedAt string `json:"opened_at"`
	Status   string `json:"status"`
	Measured string `json:"measured,omitempty"`
	ClosedAt string `json:"closed_at,omitempty"`
	Outcome  string `json:"note,omitempty"`
}

// Improvements folds the event log into one ImprovementView per improvement
// event, in log order. Each view takes the latest improvement_outcome that
// names its ID; an outcome naming an unknown ID is skipped.
func Improvements(events []Event) []ImprovementView {
	var out []ImprovementView
	index := map[string]int{}
	for _, e := range events {
		if e.Kind != "improvement" {
			continue
		}
		index[e.ID] = len(out)
		out = append(out, ImprovementView{
			ID: e.ID, Task: e.Task, Goal: e.GoalID, Cause: e.Cause, Change: e.Change,
			Metric: e.Metric, Expected: e.Expected, Session: e.Session, OpenedAt: e.TS, Status: "open",
		})
	}
	for _, e := range events {
		if e.Kind != "improvement_outcome" {
			continue
		}
		i, ok := index[e.ID]
		if !ok {
			continue
		}
		out[i].Status = e.Verdict
		out[i].Measured = e.Measured
		out[i].ClosedAt = e.TS
		out[i].Outcome = e.Note
	}
	return out
}

// NextImprovementID returns the next I-N id: one more than the improvement
// events in the log, without zero padding.
func NextImprovementID(events []Event) string {
	n := 0
	for _, e := range events {
		if e.Kind == "improvement" {
			n++
		}
	}
	return fmt.Sprintf("I-%d", n+1)
}

// ImprovementOptions is one `flywheel retro improve` record: the task and goal it
// belongs to (both optional), the session, the cause, the change, the metric
// it should move, its expected value and a note.
type ImprovementOptions struct {
	Task     string
	Goal     string
	Session  string
	Cause    string
	Change   string
	Metric   string
	Expected string
	Note     string
}

// AddImprovement appends an improvement event and returns its new id. The
// feedback lock is held across read, id and append. A non-empty Task must have
// a landed event (rule retro-not-landed), and a non-empty Goal must have a goal
// event with that id (rule improvement-goal).
func AddImprovement(dir string, o ImprovementOptions) (string, error) {
	release, err := acquireFeedbackLock(dir)
	if err != nil {
		return "", err
	}
	defer release()
	events, err := ReadEvents(dir)
	if err != nil {
		return "", err
	}
	if o.Task != "" && !slices.ContainsFunc(events, func(e Event) bool { return e.Task == o.Task && e.Kind == "landed" }) {
		return "", &RuleRefusal{Rule: "retro-not-landed", Fix: fmt.Sprintf("task %s has no landed event; land it first: flywheel land %s --commit <sha>", o.Task, o.Task)}
	}
	if o.Goal != "" && !slices.ContainsFunc(events, func(e Event) bool { return e.Kind == "goal" && e.Goal != nil && e.Goal.ID == o.Goal }) {
		return "", &RuleRefusal{Rule: "improvement-goal", Fix: fmt.Sprintf("goal %s has no goal event; record it first with flywheel goal", o.Goal)}
	}
	id := NextImprovementID(events)
	ev := Event{
		Task: o.Task, Kind: "improvement", ID: id, Session: o.Session, GoalID: o.Goal,
		Cause: o.Cause, Change: o.Change, Metric: o.Metric, Expected: o.Expected, Note: o.Note,
	}
	if err := Validate(ev); err != nil {
		return "", fmt.Errorf("improvement %s: %w", id, err)
	}
	if err := AppendEvent(dir, ev); err != nil {
		return "", fmt.Errorf("append improvement %s: %w", id, err)
	}
	if _, err := WriteState(dir); err != nil {
		return "", fmt.Errorf("refresh state for improvement %s: %w", id, err)
	}
	return id, nil
}

// ImprovementOutcomeOptions is one `flywheel retro outcome` record: the
// improvement it judges, the session, the verdict kept or dropped, the measured
// value of its metric and a note.
type ImprovementOutcomeOptions struct {
	ID       string
	Session  string
	Verdict  string
	Measured string
	Note     string
}

// RecordImprovementOutcome appends an improvement_outcome event for an open
// improvement, under the same feedback lock as AddImprovement. An unknown id is
// rule improvement-unknown; an improvement already closed is rule
// improvement-closed.
func RecordImprovementOutcome(dir string, o ImprovementOutcomeOptions) error {
	release, err := acquireFeedbackLock(dir)
	if err != nil {
		return err
	}
	defer release()
	events, err := ReadEvents(dir)
	if err != nil {
		return err
	}
	var v *ImprovementView
	views := Improvements(events)
	for i := range views {
		if views[i].ID == o.ID {
			v = &views[i]
			break
		}
	}
	if v == nil {
		return &RuleRefusal{Rule: "improvement-unknown", Fix: fmt.Sprintf("no improvement %s in the log; check the id", o.ID)}
	}
	if v.Status != "open" {
		return &RuleRefusal{Rule: "improvement-closed", Fix: fmt.Sprintf("improvement %s is already %s, closed at %s; open a new improvement instead", o.ID, v.Status, v.ClosedAt)}
	}
	ev := Event{Kind: "improvement_outcome", ID: o.ID, Session: o.Session, Verdict: o.Verdict, Measured: o.Measured, Note: o.Note}
	if err := Validate(ev); err != nil {
		return fmt.Errorf("improvement outcome %s: %w", o.ID, err)
	}
	if err := AppendEvent(dir, ev); err != nil {
		return fmt.Errorf("append improvement outcome %s: %w", o.ID, err)
	}
	if _, err := WriteState(dir); err != nil {
		return fmt.Errorf("refresh state for improvement outcome %s: %w", o.ID, err)
	}
	return nil
}
