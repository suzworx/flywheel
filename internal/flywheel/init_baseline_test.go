package flywheel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// baselineNow is the clock MeasureBaseline stamps the baseline with.
var baselineNow = time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)

// baselineEvents is a ledger of two landed units and two delivered goals. Unit
// u1 plans to lands in 600s and builds in 120s, u2 in 1800s and 240s. Goal g1
// runs pr to ci in 240s, merge to deploy in 120s and pr to its last delivery
// note in 480s; goal g2 runs pr to ci in 360s and to its last note in 600s.
var baselineEvents = []Event{
	{TS: "2026-12-01T10:00:00Z", Kind: "planned", Task: "u1"},
	{TS: "2026-12-01T10:00:00Z", Kind: "planned", Task: "u2"},
	{TS: "2026-12-01T10:01:00Z", Kind: "dispatched", Task: "u1", Attempt: "a1"},
	{TS: "2026-12-01T10:03:00Z", Kind: "finished", Task: "u1", Attempt: "a1"},
	{TS: "2026-12-01T10:05:00Z", Kind: "dispatched", Task: "u2", Attempt: "a2"},
	{TS: "2026-12-01T10:09:00Z", Kind: "finished", Task: "u2", Attempt: "a2"},
	{TS: "2026-12-01T10:10:00Z", Kind: "landed", Task: "u1"},
	{TS: "2026-12-01T10:30:00Z", Kind: "landed", Task: "u2"},
	{TS: "2026-12-01T11:00:00Z", Kind: "note", GoalID: "g1", Note: "delivery: pr ok"},
	{TS: "2026-12-01T11:04:00Z", Kind: "note", GoalID: "g1", Note: "delivery: ci ok"},
	{TS: "2026-12-01T11:05:00Z", Kind: "note", GoalID: "g1", Note: "delivery: merge ok"},
	{TS: "2026-12-01T11:06:00Z", Kind: "note", GoalID: "g1", Note: "delivery: verify ok"},
	{TS: "2026-12-01T11:07:00Z", Kind: "note", GoalID: "g1", Note: "delivery: deploy ok: released"},
	{TS: "2026-12-01T11:08:00Z", Kind: "note", GoalID: "g1", Note: "delivery: met"},
	{TS: "2026-12-01T12:00:00Z", Kind: "note", GoalID: "g2", Note: "delivery: pr ok"},
	{TS: "2026-12-01T12:06:00Z", Kind: "note", GoalID: "g2", Note: "delivery: ci ok"},
	{TS: "2026-12-01T12:10:00Z", Kind: "note", GoalID: "g2", Note: "delivery: met"},
	{TS: "not a time", Kind: "landed", Task: "u3"},
	{TS: "2026-12-01T12:20:00Z", Kind: "note", GoalID: "g3", Note: "a plain note"},
}

// TestMeasureBaseline checks the medians over two units and two delivered
// goals, and that an unparseable event and a plain note are skipped.
func TestMeasureBaseline(t *testing.T) {
	t.Parallel()
	got := MeasureBaseline(baselineEvents, baselineNow)
	want := RetroBaseline{
		Generated:     "2026-12-13T09:00:00Z",
		Units:         2,
		PlanToLandP50: 1200,
		BuildP50:      180,
		Deliveries:    2,
		CIP50:         300,
		DeployP50:     120,
		DeliveryP50:   540,
	}
	if got != want {
		t.Errorf("MeasureBaseline = %+v, want %+v", got, want)
	}
}

// TestMeasureBaselineEmpty checks an empty ledger measures zeros.
func TestMeasureBaselineEmpty(t *testing.T) {
	t.Parallel()
	got := MeasureBaseline(nil, baselineNow)
	want := RetroBaseline{Generated: "2026-12-13T09:00:00Z"}
	if got != want {
		t.Errorf("MeasureBaseline(nil) = %+v, want %+v", got, want)
	}
}

// TestMeasuredBudgets checks a measured delivery median rounds up to the
// whole minute, and a project without deliveries keeps the defaults.
func TestMeasuredBudgets(t *testing.T) {
	t.Parallel()
	defaults := DefaultWorkshops()

	ws, notes := MeasuredBudgets(RetroBaseline{Deliveries: 2, DeliveryP50: 150}, defaults)
	if got := ws[6].Budget; got != "3m" || ws[6].Name != "delivery" {
		t.Errorf("delivery budget = %q, want 3m", got)
	}
	if want := []string{"delivery 2m -> 3m, the median of 2 deliveries"}; !reflect.DeepEqual(notes, want) {
		t.Errorf("notes = %q, want %q", notes, want)
	}
	if defaults[6].Budget != "2m" {
		t.Errorf("MeasuredBudgets changed the input slice: %+v", defaults[6])
	}

	ws, notes = MeasuredBudgets(RetroBaseline{}, defaults)
	if !reflect.DeepEqual(ws, defaults) {
		t.Errorf("budgets without deliveries = %+v, want the defaults", ws)
	}
	if want := []string{"no deliveries measured; default budgets kept"}; !reflect.DeepEqual(notes, want) {
		t.Errorf("notes without deliveries = %q, want %q", notes, want)
	}
}

// TestWriteBaseline checks the baseline is written as indented JSON that
// reads back to the same numbers.
func TestWriteBaseline(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	b := MeasureBaseline(baselineEvents, baselineNow)
	if err := WriteBaseline(dir, b); err != nil {
		t.Fatalf("WriteBaseline: %v", err)
	}
	path := filepath.Join(dir, ".flywheel", "retro", "baseline.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var back RetroBaseline
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if back != b {
		t.Errorf("baseline read back = %+v, want %+v", back, b)
	}
	if !json.Valid(data) || data[len(data)-1] != '\n' {
		t.Errorf("baseline is not indented JSON with a final newline:\n%s", data)
	}
}
