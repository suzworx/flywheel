package flywheel

import (
	"errors"
	"strings"
	"testing"
)

// TestWorkshopEventValidate checks each workshop kind validates when complete,
// refuses each missing field, and refuses From, To and Workshop on a kind that
// may not carry it (docs/design/workshops.md, rules WS1, WS2 and WS5).
func TestWorkshopEventValidate(t *testing.T) {
	t.Parallel()
	valid := []Event{
		{Task: "T1", Kind: "transferred", To: "build"},
		{Task: "T1", Kind: "transferred", From: "intake", To: "build", Path: "brief.md", SHA256: "abc"},
		{Task: "T1", Kind: "skipped", Workshop: "qc", Note: "no UI change", Session: "s1"},
		{Task: "T1", Kind: "escape", Workshop: "qc", Note: "broke login", From: "build"},
		{Task: "T1", Kind: "escape", Workshop: "qc", Note: "broke login"},
	}
	for _, e := range valid {
		if err := Validate(e); err != nil {
			t.Errorf("Validate(%+v) = %v, want nil", e, err)
		}
	}
	invalid := []struct {
		name string
		e    Event
		want string
	}{
		{"transferred without to", Event{Task: "T1", Kind: "transferred", From: "intake"}, "transferred event must carry a task and a to workshop different from from"},
		{"transferred to its own from", Event{Task: "T1", Kind: "transferred", From: "build", To: "build"}, "transferred event must carry a task and a to workshop different from from"},
		{"transferred without a task", Event{Kind: "transferred", To: "build"}, "does not match"},
		{"skipped without workshop", Event{Task: "T1", Kind: "skipped", Note: "n", Session: "s1"}, "skipped event must carry a task, a workshop, a note (the reason) and a session"},
		{"skipped without note", Event{Task: "T1", Kind: "skipped", Workshop: "qc", Session: "s1"}, "skipped event must carry a task, a workshop, a note (the reason) and a session"},
		{"skipped without session", Event{Task: "T1", Kind: "skipped", Workshop: "qc", Note: "n"}, "skipped event must carry a task, a workshop, a note (the reason) and a session"},
		{"escape without workshop", Event{Task: "T1", Kind: "escape", Note: "defect"}, "escape event must carry a task, a workshop"},
		{"escape without note", Event{Task: "T1", Kind: "escape", Workshop: "qc"}, "escape event must carry a task, a workshop"},
		{"to on skipped", Event{Task: "T1", Kind: "skipped", Workshop: "qc", Note: "n", Session: "s1", To: "build"}, `event kind "skipped" cannot carry to`},
		{"from on skipped", Event{Task: "T1", Kind: "skipped", Workshop: "qc", Note: "n", Session: "s1", From: "intake"}, `event kind "skipped" cannot carry from`},
		{"workshop on transferred", Event{Task: "T1", Kind: "transferred", To: "build", Workshop: "qc"}, `event kind "transferred" cannot carry workshop`},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := Validate(tt.e)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Validate() = %v, want an error containing %q", err, tt.want)
			}
		})
	}
}

// TestWorkshopEventDerive checks a transferred or skipped event never changes
// a task's status, and that one for an item id no plan names adds no task.
func TestWorkshopEventDerive(t *testing.T) {
	t.Parallel()
	st := Derive([]Event{
		{Task: "T1", Kind: "planned", Brief: "b.md", TS: "2026-12-13T10:00:00Z"},
		{Task: "T1", Kind: "transferred", To: "build", TS: "2026-12-13T10:01:00Z"},
		{Task: "U9", Kind: "transferred", To: "build", TS: "2026-12-13T10:02:00Z"},
		{Task: "U9", Kind: "skipped", Workshop: "qc", Note: "n", Session: "s1", TS: "2026-12-13T10:03:00Z"},
	})
	if len(st.Tasks) != 1 || st.Tasks[0].ID != "T1" {
		t.Fatalf("Tasks = %+v, want only T1", st.Tasks)
	}
	if got := st.Tasks[0].Status; got != "planned" {
		t.Errorf("T1 status = %q, want planned (a transfer moves no status)", got)
	}
	if got := st.Counts["planned"]; got != 1 {
		t.Errorf("Counts[planned] = %d, want 1", got)
	}
}

// TestWorkshopItemWorkshop checks ItemWorkshop reports the To of the item's
// latest transfer in ledger order, and "" for an item never transferred.
func TestWorkshopItemWorkshop(t *testing.T) {
	t.Parallel()
	events := []Event{
		{Task: "T1", Kind: "transferred", To: "intake"},
		{Task: "T1", Kind: "transferred", From: "intake", To: "build"},
		{Task: "T1", Kind: "escape", Workshop: "qc", Note: "defect", From: "build"},
		{Task: "T2", Kind: "planned", Brief: "b.md"},
	}
	if got := ItemWorkshop(events, "T1"); got != "build" {
		t.Errorf("ItemWorkshop(T1) = %q, want build", got)
	}
	if got := ItemWorkshop(events, "T2"); got != "" {
		t.Errorf("ItemWorkshop(T2) = %q, want empty (never transferred)", got)
	}
	if got := ItemWorkshop(nil, "T1"); got != "" {
		t.Errorf("ItemWorkshop(nil) = %q, want empty", got)
	}
}

// TestWorkshopCheckEvent checks CheckWorkshopEvent: configured names are
// required when workshops are configured, any name is accepted without them,
// a transfer out of the wrong workshop is a RuleRefusal, and a first transfer
// accepts any From.
func TestWorkshopCheckEvent(t *testing.T) {
	t.Parallel()
	cfg := Config{Workshops: []Workshop{{Name: "intake"}, {Name: "build"}, {Name: "qc"}}}
	moved := []Event{{Task: "T1", Kind: "transferred", To: "build"}}

	err := CheckWorkshopEvent(cfg, nil, Event{Task: "T1", Kind: "transferred", To: "nowhere"})
	if err == nil || !strings.Contains(err.Error(), `workshop "nowhere" is not configured (workshops: intake, build, qc)`) {
		t.Errorf("unknown name = %v, want a not-configured error naming the workshops", err)
	}
	if err := CheckWorkshopEvent(Config{}, nil, Event{Task: "T1", Kind: "skipped", Workshop: "anything", Note: "n", Session: "s1"}); err != nil {
		t.Errorf("no workshops configured: CheckWorkshopEvent() = %v, want nil", err)
	}

	err = CheckWorkshopEvent(cfg, moved, Event{Task: "T1", Kind: "transferred", From: "intake", To: "qc"})
	var refusal *RuleRefusal
	if !errors.As(err, &refusal) || refusal.Rule != "transfer" {
		t.Errorf("transfer from intake while in build = %v, want a RuleRefusal with rule transfer", err)
	}
	if err := CheckWorkshopEvent(cfg, moved, Event{Task: "T1", Kind: "transferred", From: "build", To: "qc"}); err != nil {
		t.Errorf("transfer from build while in build = %v, want nil", err)
	}
	if err := CheckWorkshopEvent(cfg, nil, Event{Task: "T1", Kind: "transferred", From: "qc", To: "build"}); err != nil {
		t.Errorf("first transfer from qc = %v, want nil (an item with no transfer accepts any From)", err)
	}
	if err := CheckWorkshopEvent(cfg, nil, Event{Task: "T1", Kind: "note", Note: "n"}); err != nil {
		t.Errorf("non-workshop kind = %v, want nil", err)
	}
}
