package flywheel

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// RetroBaseline is the first retro's numbers, measured from the project's own
// ledger by init --factory and kept in .flywheel/retro/baseline.json so the
// first retro has something to compare against. Durations are seconds, 0 when
// nothing was measured. Named apart from Baseline, the model price table.
type RetroBaseline struct {
	Generated     string `json:"generated"`
	Units         int    `json:"units"`
	PlanToLandP50 int64  `json:"plan_to_land_p50"`
	BuildP50      int64  `json:"build_p50"`
	Deliveries    int    `json:"deliveries"`
	CIP50         int64  `json:"ci_p50"`
	DeployP50     int64  `json:"deploy_p50"`
	DeliveryP50   int64  `json:"delivery_p50"`
}

// baselineAttempt names one dispatched attempt of a unit.
type baselineAttempt struct{ task, attempt string }

// MeasureBaseline measures the baseline from events in ledger order: a unit's
// first planned event to its first landed event, a dispatched attempt to the
// next finished event of the same attempt, and per goal the last note of each
// delivery step. now stamps Generated. Unparseable events are skipped.
func MeasureBaseline(events []Event, now time.Time) RetroBaseline {
	b := RetroBaseline{Generated: now.Format(time.RFC3339)}
	planned := make(map[string]time.Time)
	landed := make(map[string]bool)
	dispatched := make(map[baselineAttempt]time.Time)
	goalSteps := make(map[string]map[string]time.Time)
	goalLast := make(map[string]time.Time)
	var planToLand, build, ci, deploy, delivery []time.Duration
	for _, e := range events {
		ts, err := time.Parse(time.RFC3339Nano, e.TS)
		if err != nil {
			continue
		}
		switch e.Kind {
		case "planned":
			if _, ok := planned[e.Task]; !ok {
				planned[e.Task] = ts
			}
		case "landed":
			if !landed[e.Task] {
				landed[e.Task] = true
				if p, ok := planned[e.Task]; ok {
					planToLand = append(planToLand, ts.Sub(p))
				}
			}
		case "dispatched":
			dispatched[baselineAttempt{e.Task, e.Attempt}] = ts
		case "finished":
			k := baselineAttempt{e.Task, e.Attempt}
			if d, ok := dispatched[k]; ok {
				build = append(build, ts.Sub(d))
				delete(dispatched, k)
			}
		case "note":
			step, ok := deliveryStep(e.Note)
			if !ok || e.GoalID == "" {
				continue
			}
			if goalSteps[e.GoalID] == nil {
				goalSteps[e.GoalID] = make(map[string]time.Time)
			}
			goalSteps[e.GoalID][step] = ts
			if ts.After(goalLast[e.GoalID]) {
				goalLast[e.GoalID] = ts
			}
		}
	}
	for goal, steps := range goalSteps {
		if m, ok := steps["merge"]; ok {
			if d, ok := steps["deploy"]; ok {
				deploy = append(deploy, d.Sub(m))
			}
		}
		pr, ok := steps["pr"]
		if !ok {
			continue
		}
		b.Deliveries++
		if c, ok := steps["ci"]; ok {
			ci = append(ci, c.Sub(pr))
		}
		delivery = append(delivery, goalLast[goal].Sub(pr))
	}
	b.Units = len(landed)
	b.PlanToLandP50 = medianSeconds(planToLand)
	b.BuildP50 = medianSeconds(build)
	b.CIP50 = medianSeconds(ci)
	b.DeployP50 = medianSeconds(deploy)
	b.DeliveryP50 = medianSeconds(delivery)
	return b
}

// deliveryStep is the step a "delivery: <step> <result>" note names.
func deliveryStep(note string) (string, bool) {
	rest, ok := strings.CutPrefix(note, "delivery: ")
	if !ok {
		return "", false
	}
	step, _, _ := strings.Cut(rest, " ")
	return step, step != ""
}

// medianSeconds is the median of ds in whole seconds: the mean of the two
// middle values for an even count, 0 for none. Negative durations are skipped.
func medianSeconds(ds []time.Duration) int64 {
	var s []int64
	for _, d := range ds {
		if d >= 0 {
			s = append(s, int64(d/time.Second))
		}
	}
	if len(s) == 0 {
		return 0
	}
	slices.Sort(s)
	mid := len(s) / 2
	if len(s)%2 == 1 {
		return s[mid]
	}
	return (s[mid-1] + s[mid]) / 2
}

// MeasuredBudgets returns a copy of ws whose delivery budget is the measured
// delivery median rounded up to the whole minute, and one note per change. A
// project with no measured delivery keeps every budget.
func MeasuredBudgets(b RetroBaseline, ws []Workshop) ([]Workshop, []string) {
	out := slices.Clone(ws)
	if b.Deliveries < 1 {
		return out, []string{"no deliveries measured; default budgets kept"}
	}
	if b.DeliveryP50 <= 0 {
		return out, []string{"no delivery time measured; default budgets kept"}
	}
	budget := fmt.Sprintf("%dm", (b.DeliveryP50+59)/60)
	var notes []string
	for i := range out {
		if out[i].Name != "delivery" || out[i].Budget == budget {
			continue
		}
		notes = append(notes, fmt.Sprintf("delivery %s -> %s, the median of %d deliveries", out[i].Budget, budget, b.Deliveries))
		out[i].Budget = budget
	}
	return out, notes
}

// WriteBaseline writes b as indented JSON to dir's .flywheel/retro/baseline.json,
// atomically. The baseline is derived, so it is always rewritten.
func WriteBaseline(dir string, b RetroBaseline) error {
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return fmt.Errorf("encode retro baseline: %w", err)
	}
	retro := filepath.Join(dir, ".flywheel", "retro")
	if err := atomicWrite(retro, "baseline.json", "baseline-*.tmp", append(data, '\n')); err != nil {
		return fmt.Errorf("write %s: %w", filepath.Join(retro, "baseline.json"), err)
	}
	return nil
}
