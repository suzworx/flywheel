package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Unit is one row of the units list, read from `flywheel state --json`.
type Unit struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Status    string   `json:"status"`
	Attempt   string   `json:"attempt"`
	Model     string   `json:"model"`
	Verdict   string   `json:"verdict"`
	Worker    string   `json:"worker"`
	Owns      []string `json:"owns"`
	Cost      float64  `json:"cost"`
	UpdatedAt string   `json:"updatedAt"`
	Group     string   `json:"group"`
}

// The groups the units list shows, in order.
const (
	GroupNeedsYou    = "needs-you"
	GroupInFlight    = "in-flight"
	GroupInReview    = "in-review"
	GroupLandedToday = "landed-today"
	GroupEarlier     = "earlier"
)

var groupOrder = map[string]int{GroupNeedsYou: 0, GroupInFlight: 1, GroupInReview: 2, GroupLandedToday: 3, GroupEarlier: 4}

// stateFile is the part of `flywheel state --json` the window reads.
type stateFile struct {
	Tasks []struct {
		ID        string   `json:"id"`
		Title     string   `json:"title"`
		Status    string   `json:"status"`
		Attempt   string   `json:"attempt"`
		Model     string   `json:"model"`
		Verdict   string   `json:"verdict"`
		Owns      []string `json:"owns"`
		UpdatedAt string   `json:"updated_at"`
	} `json:"tasks"`
}

type costFile struct {
	Tasks []struct {
		ID   string  `json:"id"`
		Cost float64 `json:"cost"`
	} `json:"tasks"`
}

type configFile struct {
	Workers []struct {
		Name  string `json:"name"`
		Model string `json:"model"`
	} `json:"workers"`
}

// groupOf places a unit by its derived status (internal/flywheel state.go):
//   - needs-you: finished (awaiting validate and inspect), passed (awaiting land),
//     blocked or lost (a decision);
//   - in-flight: planned, dispatched, running;
//   - in-review: needs-correction (sent back, its rework still to come);
//   - landed-today: landed on now's calendar day;
//   - earlier: everything else (landed before today, rejected, withdrawn).
func groupOf(status string, updated time.Time, now time.Time) string {
	switch status {
	case "finished", "passed", "blocked", "lost":
		return GroupNeedsYou
	case "planned", "dispatched", "running":
		return GroupInFlight
	case "needs-correction":
		return GroupInReview
	case "landed":
		if !updated.IsZero() {
			u := updated.In(now.Location())
			if y, m, d := u.Date(); y == now.Year() && m == now.Month() && d == now.Day() {
				return GroupLandedToday
			}
		}
	}
	return GroupEarlier
}

// Units is every unit in the ledger, grouped and newest first within each group.
func (a *App) Units() ([]Unit, error) {
	dir, err := a.needDir()
	if err != nil {
		return nil, err
	}
	raw, err := a.cached(dir, minPoll, "state", "--json")
	if err != nil {
		return nil, err
	}
	var st stateFile
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, fmt.Errorf("read flywheel state --json: %w", err)
	}
	costs := map[string]float64{}
	if raw, err := a.cached(dir, 15*time.Second, "cost", "--json"); err == nil {
		var c costFile
		if json.Unmarshal(raw, &c) == nil {
			for _, t := range c.Tasks {
				costs[t.ID] = t.Cost
			}
		}
	}
	workerOf := map[string]string{}
	if cfg, err := a.config(dir); err == nil {
		for _, w := range cfg.Workers {
			if _, seen := workerOf[w.Model]; !seen && w.Model != "" {
				workerOf[w.Model] = w.Name
			}
		}
	}

	now := a.now()
	units := make([]Unit, 0, len(st.Tasks))
	stamps := make([]time.Time, 0, len(st.Tasks))
	for _, t := range st.Tasks {
		at, _ := time.Parse(time.RFC3339Nano, t.UpdatedAt)
		owns := t.Owns
		if owns == nil {
			owns = []string{}
		}
		units = append(units, Unit{
			Title: t.Title,
			ID:    t.ID, Status: t.Status, Attempt: t.Attempt, Model: t.Model, Verdict: t.Verdict,
			Worker: workerOf[t.Model], Owns: owns, Cost: costs[t.ID], UpdatedAt: t.UpdatedAt,
			Group: groupOf(t.Status, at, now),
		})
		stamps = append(stamps, at)
	}
	idx := make([]int, len(units))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(i, j int) bool {
		a, b := units[idx[i]], units[idx[j]]
		if groupOrder[a.Group] != groupOrder[b.Group] {
			return groupOrder[a.Group] < groupOrder[b.Group]
		}
		if !stamps[idx[i]].Equal(stamps[idx[j]]) {
			return stamps[idx[i]].After(stamps[idx[j]])
		}
		return a.ID < b.ID
	})
	out := make([]Unit, len(units))
	for i, k := range idx {
		out[i] = units[k]
	}
	return out, nil
}

// config is `flywheel config show`, cached; config is not the ledger, but the CLI prints it.
func (a *App) config(dir string) (configFile, error) {
	var cfg configFile
	raw, err := a.cached(dir, 30*time.Second, "config", "show")
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("read flywheel config show: %w", err)
	}
	return cfg, nil
}

// Workers is the worker names in the config, in its order.
func (a *App) Workers() ([]string, error) {
	cfg, err := a.config(a.projectDir())
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(cfg.Workers))
	for _, w := range cfg.Workers {
		names = append(names, w.Name)
	}
	return names, nil
}

// passthrough decodes a flywheel --json object, run in dir, as is.
func (a *App) passthrough(dir string, args ...string) (map[string]any, error) {
	raw, err := a.cached(dir, minPoll, args...)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("read flywheel %v: %w", args, err)
	}
	return m, nil
}

// Unit is `flywheel explain <id> --json`: the unit's brief, gates, attempts and timeline.
func (a *App) Unit(id string) (map[string]any, error) {
	if err := checkID("task id", id); err != nil {
		return nil, err
	}
	return a.passthrough(a.projectDir(), "explain", id, "--json")
}

// Factory is `flywheel factory --json`: lines, staffing, units at their stations.
func (a *App) Factory() (map[string]any, error) {
	dir, err := a.needDir()
	if err != nil {
		return nil, err
	}
	m, err := a.passthrough(dir, "factory", "--json")
	if err != nil {
		return m, err
	}
	if _, ok := m["repo"]; !ok {
		m["repo"] = filepath.Base(dir)
	}
	if _, ok := m["branch"]; !ok {
		m["branch"] = a.branch(dir)
	}
	return m, nil
}

// branch is dir's current git branch, read-only from git, cached with the other reads;
// "" when the directory is not a git checkout.
func (a *App) branch(dir string) string {
	if dir == "" {
		return ""
	}
	a.mu.Lock()
	if a.branchDir == dir && time.Since(a.branchAt) < 30*time.Second {
		b := a.branchName
		a.mu.Unlock()
		return b
	}
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := a.command(ctx, dir, "git", "rev-parse", "--abbrev-ref", "HEAD").Output()
	b := ""
	if err == nil {
		b = strings.TrimSpace(string(out))
	}
	a.mu.Lock()
	a.branchDir, a.branchName, a.branchAt = dir, b, time.Now()
	a.mu.Unlock()
	return b
}

// Cost is `flywheel cost --json`: tokens and dollars per task.
func (a *App) Cost() (map[string]any, error) { return a.passthrough(a.projectDir(), "cost", "--json") }
