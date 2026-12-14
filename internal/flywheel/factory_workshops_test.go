package flywheel

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// workshopTestConfig is the three-workshop floor the tests share: intake
// (wip 1), design (budget 2m) and build.
func workshopTestConfig() Config {
	return Config{Workshops: []Workshop{
		{Name: "intake", WIP: 1},
		{Name: "design", Budget: "2m"},
		{Name: "build"},
	}}
}

// workshopTestEvents moves A from intake to build and B into intake, skips C
// at design, escapes A at build, and plans U1 (in flight) and U2 (landed) at
// build.
func workshopTestEvents() []Event {
	return []Event{
		{Kind: "transferred", Task: "A", From: "intake", To: "build"},
		{Kind: "transferred", Task: "B", To: "intake"},
		{Kind: "skipped", Task: "C", Workshop: "design"},
		{Kind: "escape", Task: "A", Workshop: "build"},
		{Kind: "planned", Task: "U1", Header: &BriefHeader{Workshop: "build"}},
		{Kind: "planned", Task: "U2", Header: &BriefHeader{Workshop: "build"}},
	}
}

// workshopTestUnits are the floor units for workshopTestEvents: U1 is in
// flight, U2 has landed.
func workshopTestUnits() []Unit {
	return []Unit{
		{Task: "U1", Stage: "building"},
		{Task: "U2", Stage: "landed"},
	}
}

// testFloorWorkshop returns the entry named name, failing the test when absent.
func testFloorWorkshop(t *testing.T, ws []FloorWorkshop, name string) FloorWorkshop {
	t.Helper()
	for _, w := range ws {
		if w.Name == name {
			return w
		}
	}
	t.Fatalf("no workshop %q in %+v", name, ws)
	return FloorWorkshop{}
}

func TestWorkshopsBuildCounts(t *testing.T) {
	t.Parallel()
	ws := buildWorkshops(workshopTestConfig(), workshopTestEvents(), workshopTestUnits())
	if len(ws) != 3 {
		t.Fatalf("buildWorkshops returned %d workshops, want 3", len(ws))
	}
	for i, name := range []string{"intake", "design", "build"} {
		if ws[i].Name != name {
			t.Errorf("entry %d is %q, want %q (config order)", i, ws[i].Name, name)
		}
	}
	intake := testFloorWorkshop(t, ws, "intake")
	if got := strings.Join(intake.Items, ","); got != "B" || intake.Units != 0 || intake.Skipped != 0 || intake.Escapes != 0 {
		t.Errorf("intake = items %q units %d skipped %d escapes %d, want B, 0, 0, 0", got, intake.Units, intake.Skipped, intake.Escapes)
	}
	design := testFloorWorkshop(t, ws, "design")
	if len(design.Items) != 0 || design.Units != 0 || design.Skipped != 1 || design.Escapes != 0 {
		t.Errorf("design = items %v units %d skipped %d escapes %d, want none, 0, 1, 0", design.Items, design.Units, design.Skipped, design.Escapes)
	}
	build := testFloorWorkshop(t, ws, "build")
	if got := strings.Join(build.Items, ","); got != "A" || build.Units != 1 || build.Skipped != 0 || build.Escapes != 1 {
		t.Errorf("build = items %q units %d skipped %d escapes %d, want A, 1, 0, 1 (landed U2 not counted)", got, build.Units, build.Skipped, build.Escapes)
	}
	for _, w := range ws {
		if w.Over {
			t.Errorf("%s: Over = true with %d items, want false", w.Name, len(w.Items))
		}
	}
}

func TestWorkshopsOverWIP(t *testing.T) {
	t.Parallel()
	events := append(workshopTestEvents(), Event{Kind: "transferred", Task: "D", To: "intake"})
	ws := buildWorkshops(workshopTestConfig(), events, workshopTestUnits())
	intake := testFloorWorkshop(t, ws, "intake")
	if !intake.Over || strings.Join(intake.Items, ",") != "B,D" {
		t.Errorf("intake = %+v, want Over with items B,D against wip 1", intake)
	}
	if testFloorWorkshop(t, ws, "build").Over {
		t.Error("build: Over = true, want false (no WIP limit)")
	}
}

func TestWorkshopsNoneConfigured(t *testing.T) {
	t.Parallel()
	if ws := buildWorkshops(Config{}, workshopTestEvents(), workshopTestUnits()); ws != nil {
		t.Errorf("buildWorkshops with no workshops = %+v, want nil", ws)
	}
}

func TestWorkshopsRenderText(t *testing.T) {
	t.Parallel()
	events := append(workshopTestEvents(), Event{Kind: "transferred", Task: "D", To: "intake"})
	f := Floor{
		Dir:       "/repo",
		Refreshed: time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC),
		Workshops: buildWorkshops(workshopTestConfig(), events, workshopTestUnits()),
	}
	var buf bytes.Buffer
	RenderText(&buf, f, 100, false)
	out := buf.String()
	for _, want := range []string{"\nworkshops\n", "build", "escapes 1", "OVER WIP"} {
		if !strings.Contains(out, want) {
			t.Errorf("render output missing %q:\n%s", want, out)
		}
	}

	var bare bytes.Buffer
	RenderText(&bare, Floor{Dir: "/repo", Refreshed: f.Refreshed}, 100, false)
	if strings.Contains(bare.String(), "\nworkshops\n") {
		t.Error("render output has a workshops section when Workshops is empty")
	}
}

func TestWorkshopsRenderJSON(t *testing.T) {
	t.Parallel()
	refreshed := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	f := Floor{Dir: "/repo", Refreshed: refreshed, Workshops: buildWorkshops(workshopTestConfig(), workshopTestEvents(), workshopTestUnits())}
	var buf bytes.Buffer
	RenderJSON(&buf, f)
	var parsed map[string]any
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("JSON unmarshal error: %v", err)
	}
	list, ok := parsed["workshops"].([]any)
	if !ok || len(list) != 3 {
		t.Fatalf("JSON workshops = %v, want 3 entries", parsed["workshops"])
	}
	if build := list[2].(map[string]any); build["name"] != "build" || build["escapes"] != float64(1) || build["units"] != float64(1) {
		t.Errorf("JSON build entry = %v, want name build, escapes 1, units 1", build)
	}

	var bare bytes.Buffer
	RenderJSON(&bare, Floor{Dir: "/repo", Refreshed: refreshed})
	var parsedBare map[string]any
	if err := json.Unmarshal(bare.Bytes(), &parsedBare); err != nil {
		t.Fatalf("JSON unmarshal error: %v", err)
	}
	if _, ok := parsedBare["workshops"]; ok {
		t.Error("JSON has a 'workshops' key when Workshops is empty")
	}
}
