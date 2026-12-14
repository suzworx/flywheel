package flywheel

import (
	"strings"
	"testing"
	"time"
)

var clockBase = time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)

// clockAt is the fixed timestamp m minutes and s seconds after clockBase.
func clockAt(m, s int) string {
	return clockBase.Add(time.Duration(m)*time.Minute + time.Duration(s)*time.Second).Format(time.RFC3339Nano)
}

func clockBudgets() map[string]time.Duration {
	return map[string]time.Duration{"test": 2 * time.Minute, "build": 5 * time.Minute, "delivery": 2 * time.Minute}
}

// clockGoalEvents is goal G: unit u1 (test) spans 0:00-1:40, unit u2 (an empty
// workshop header, so build) spans 1:40-6:50, and two delivery notes follow.
func clockGoalEvents() []Event {
	return []Event{
		{TS: clockAt(0, 0), Task: "u1", Kind: "planned", GoalID: "G", Header: &BriefHeader{Workshop: "test"}},
		{TS: clockAt(1, 40), Task: "u1", Kind: "finished"},
		{TS: clockAt(1, 40), Task: "u2", Kind: "planned", GoalID: "G", Header: &BriefHeader{}},
		{TS: clockAt(6, 50), Task: "u2", Kind: "finished"},
		{TS: clockAt(7, 0), Kind: "note", GoalID: "G", Note: "delivery: merged"},
		{TS: clockAt(9, 0), Kind: "note", GoalID: "G", Note: "delivery: deployed"},
	}
}

func TestClockWorkshopsAgainstBudget(t *testing.T) {
	t.Parallel()
	r, err := Clock(clockGoalEvents(), "G", clockBudgets())
	if err != nil {
		t.Fatalf("Clock: %v", err)
	}
	if r.Seconds != 540 || r.Budget != 540 || r.Over {
		t.Errorf("report = %d s, budget %d, over %v; want 540 s, budget 540, not over", r.Seconds, r.Budget, r.Over)
	}
	want := []struct {
		name    string
		seconds int64
		over    bool
		last    string
	}{
		{"test", 100, false, "u1"},
		{"build", 310, true, "u2"},
		{"delivery", 120, false, ""},
	}
	if len(r.Workshops) != len(want) {
		t.Fatalf("workshops = %d, want %d: %+v", len(r.Workshops), len(want), r.Workshops)
	}
	for i, w := range want {
		got := r.Workshops[i]
		if got.Name != w.name || got.Seconds != w.seconds || got.Over != w.over || got.Last != w.last {
			t.Errorf("workshop %d = %+v; want name %s, %d s, over %v, last %q", i, got, w.name, w.seconds, w.over, w.last)
		}
	}
	text := r.Text()
	for _, s := range []string{"OVER", "build", "5:10", "\"delivery: deployed\""} {
		if !strings.Contains(text, s) {
			t.Errorf("Text() lacks %q:\n%s", s, text)
		}
	}
}

func TestClockIgnoresAfterTheFactEvents(t *testing.T) {
	t.Parallel()
	events := append(clockGoalEvents(),
		Event{TS: clockAt(66, 50), Task: "u2", Kind: "retro"},
		Event{TS: clockAt(66, 50), Task: "u2", Kind: "signal", Signal: "workshop-over"})
	r, err := Clock(events, "G", clockBudgets())
	if err != nil {
		t.Fatalf("Clock: %v", err)
	}
	if r.Seconds != 540 || r.Budget != 540 || r.Over {
		t.Errorf("report = %d s, budget %d, over %v; want 540 s, budget 540, not over", r.Seconds, r.Budget, r.Over)
	}
	for _, w := range r.Workshops {
		if w.Name == "build" && (w.Seconds != 310 || !w.Over || w.Last != "u2") {
			t.Errorf("build workshop = %+v; want 310 s, over, last u2", w)
		}
	}
}

func TestClockIgnoresOtherGoalsAndNeedsUnits(t *testing.T) {
	t.Parallel()
	events := append(clockGoalEvents(),
		Event{TS: clockAt(0, 0), Task: "x", Kind: "planned", GoalID: "H"},
		Event{TS: clockAt(1, 0), Task: "x", Kind: "finished"})
	r, err := Clock(events, "G", clockBudgets())
	if err != nil {
		t.Fatalf("Clock: %v", err)
	}
	for _, e := range r.Entries {
		if e.Task == "x" {
			t.Errorf("entry for another goal's unit: %+v", e)
		}
	}
	if _, err := Clock(events, "nothing", clockBudgets()); err == nil {
		t.Error("Clock for a goal with no units and no goal event: want error")
	}
}

func TestClockSignalsOncePerGoalWorkshop(t *testing.T) {
	t.Parallel()
	events := clockGoalEvents()
	r, err := Clock(events, "G", clockBudgets())
	if err != nil {
		t.Fatalf("Clock: %v", err)
	}
	signals := ClockSignals(events, r)
	if len(signals) != 1 {
		t.Fatalf("ClockSignals() = %d signals, want 1: %+v", len(signals), signals)
	}
	sig := signals[0]
	if sig.Task != "u2" || sig.Kind != "signal" || sig.Signal != "workshop-over" || !strings.Contains(sig.Note, "workshop build ") {
		t.Errorf("signal = %+v; want workshop-over for build on u2", sig)
	}
	if err := Validate(sig); err != nil {
		t.Errorf("Validate(signal): %v", err)
	}
	again := append(clockGoalEvents(), sig)
	if got := ClockSignals(again, r); len(got) != 0 {
		t.Errorf("ClockSignals with the signal logged = %+v, want none", got)
	}
}

func TestClockDuration(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		seconds int64
		want    string
	}{{38, "0:38"}, {1342, "22:22"}, {3723, "1:02:03"}} {
		if got := ClockDuration(tc.seconds); got != tc.want {
			t.Errorf("ClockDuration(%d) = %q, want %q", tc.seconds, got, tc.want)
		}
	}
}
