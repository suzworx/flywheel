package flywheel

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// dlvForge is a DeliverForge: checks answers each Checks call in turn (the
// last repeats), and merges are recorded by PR number.
type dlvForge struct {
	pr      PullRequest
	found   bool
	checks  []ChecksState
	calls   int
	created int
	merged  []int
}

func (f *dlvForge) PR(string) (PullRequest, bool, error) { return f.pr, f.found, nil }

func (f *dlvForge) CreatePR(base, head, title, body string, draft bool) (PullRequest, error) {
	f.created++
	f.pr = PullRequest{Number: 7, URL: "https://example.test/pull/7", State: "OPEN"}
	return f.pr, nil
}

func (f *dlvForge) Checks(int) (ChecksState, error) {
	i := min(f.calls, len(f.checks)-1)
	f.calls++
	return f.checks[i], nil
}

func (f *dlvForge) Merge(n int, title, message string) error {
	f.merged = append(f.merged, n)
	return nil
}

func (f *dlvForge) PRState(int) (string, string, error) { return f.pr.State, "", nil }

// dlvGH records every gh call; "run list" answers with runs in turn, one JSON
// array per call (the last repeats).
type dlvGH struct {
	runs  []string
	lists int
	calls [][]string
}

func (g *dlvGH) run(args ...string) ([]byte, error) {
	g.calls = append(g.calls, args)
	if len(args) < 2 || args[0] != "run" || args[1] != "list" || len(g.runs) == 0 {
		return nil, nil
	}
	i := min(g.lists, len(g.runs)-1)
	g.lists++
	return []byte(g.runs[i]), nil
}

// dlvShell records every command; out and fail answer each command by its text.
type dlvShell struct {
	out   map[string]string
	fail  map[string]error
	calls []string
}

func (s *dlvShell) run(dir, command string) (string, error) {
	s.calls = append(s.calls, command)
	return s.out[command], s.fail[command]
}

// dlvClock is the injected clock: Sleep advances it and counts the sleeps.
type dlvClock struct {
	now    time.Time
	sleeps int
}

func (c *dlvClock) Now() time.Time { return c.now }

func (c *dlvClock) Sleep(d time.Duration) {
	c.sleeps++
	c.now = c.now.Add(d)
}

// deliverRig is a repo with a config (deliver block dc) and the goal G1 active,
// with fakes for the forge, gh, the shell and the clock.
type deliverRig struct {
	dir   string
	forge *dlvForge
	gh    *dlvGH
	sh    *dlvShell
	clk   *dlvClock
}

func newDeliverRig(t *testing.T, dc *DeliverConfig) *deliverRig {
	t.Helper()
	dir := t.TempDir()
	cfg := DefaultConfig()
	cfg.Deliver = dc
	if err := WriteConfig(dir, cfg); err != nil {
		t.Fatalf("WriteConfig() error = %v", err)
	}
	if err := AppendEvent(dir, Event{Kind: "goal", Goal: &GoalSpec{ID: "G1", Title: "Ship it", Status: "active"}}); err != nil {
		t.Fatalf("AppendEvent() error = %v", err)
	}
	return &deliverRig{
		dir:   dir,
		forge: &dlvForge{checks: []ChecksState{{Head: "abc123", Passed: []string{"build"}}}},
		gh:    &dlvGH{},
		sh:    &dlvShell{out: map[string]string{}, fail: map[string]error{}},
		clk:   &dlvClock{now: time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)},
	}
}

func (r *deliverRig) deliver() (DeliverResult, error) {
	return Deliver(r.dir, "G1", DeliverOptions{
		Branch: "fw/g1", Forge: r.forge, GH: r.gh.run, Shell: r.sh.run,
		Now: r.clk.Now, Sleep: r.clk.Sleep, Poll: 30 * time.Second,
	})
}

// deliverSteps is each recorded step as "step result", in order.
func deliverSteps(res DeliverResult) []string {
	var out []string
	for _, s := range res.Steps {
		out = append(out, s.Step+" "+s.Result)
	}
	return out
}

// deliveryNotes counts the "delivery:" notes the ledger holds for G1.
func deliveryNotes(t *testing.T, dir string) int {
	t.Helper()
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	n := 0
	for _, e := range events {
		if e.Kind == "note" && e.GoalID == "G1" && strings.HasPrefix(e.Note, "delivery: ") {
			n++
		}
	}
	return n
}

// goalStatus is G1's status as the ledger folds it.
func goalStatus(t *testing.T, dir string) string {
	t.Helper()
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	for _, g := range Goals(events) {
		if g.ID == "G1" {
			return g.Status
		}
	}
	t.Fatal("goal G1 missing from the ledger")
	return ""
}

func TestDeliverHappyPath(t *testing.T) {
	t.Parallel()
	r := newDeliverRig(t, &DeliverConfig{
		CIWorkflow: "ci.yml", Deploy: "deploy-cmd", Smoke: "smoke-cmd",
		Verify: &DeliverVerify{Command: "verify-cmd", Expect: "healthy"},
	})
	r.gh.runs = []string{`[{"status":"completed","conclusion":"success","url":"https://example.test/run/1"}]`}
	r.sh.out["verify-cmd"] = "service healthy\n"

	res, err := r.deliver()
	if err != nil {
		t.Fatalf("Deliver() error = %v", err)
	}
	want := []string{"pr ok", "ci ok", "merge ok", "deploy ok", "smoke ok", "verify ok", "met ok"}
	if got := deliverSteps(res); !slices.Equal(got, want) {
		t.Errorf("steps = %v, want %v", got, want)
	}
	if res.PR != 7 || res.Steps[0].Note != "#7 opened" {
		t.Errorf("PR = %d, first step note %q; want #7 opened", res.PR, res.Steps[0].Note)
	}
	wantGH := []string{"run", "list", "--workflow", "ci.yml", "--commit", "abc123", "--json", "status,conclusion,url", "--limit", "20"}
	if len(r.gh.calls) == 0 || !slices.Equal(r.gh.calls[0], wantGH) {
		t.Errorf("gh calls = %v, want first %v", r.gh.calls, wantGH)
	}
	if !slices.Equal(r.forge.merged, []int{7}) {
		t.Errorf("merged = %v, want [7]", r.forge.merged)
	}
	if got := deliveryNotes(t, r.dir); got != 7 {
		t.Errorf("delivery notes = %d, want 7", got)
	}
	if got := goalStatus(t, r.dir); got != "met" {
		t.Errorf("goal status = %q, want met", got)
	}
}

func TestDeliverCIPollsUntilGreen(t *testing.T) {
	t.Parallel()
	r := newDeliverRig(t, &DeliverConfig{CIWorkflow: "ci.yml"})
	r.gh.runs = []string{
		`[{"status":"in_progress","conclusion":"","url":"https://example.test/run/2"}]`,
		`[{"status":"completed","conclusion":"success","url":"https://example.test/run/2"}]`,
	}
	res, err := r.deliver()
	if err != nil {
		t.Fatalf("Deliver() error = %v", err)
	}
	if r.clk.sleeps != 1 {
		t.Errorf("sleeps = %d, want 1 (one pending poll)", r.clk.sleeps)
	}
	if got := res.Steps[1]; got.Step != "ci" || got.Result != "ok" {
		t.Errorf("ci step = %+v, want ok", got)
	}
}

func TestDeliverCIFailureStopsBeforeMerge(t *testing.T) {
	t.Parallel()
	r := newDeliverRig(t, &DeliverConfig{CIWorkflow: "ci.yml", Deploy: "deploy-cmd"})
	r.gh.runs = []string{`[{"status":"completed","conclusion":"failure","url":"https://example.test/run/9"}]`}

	res, err := r.deliver()
	if !errors.Is(err, ErrDeliverCI) {
		t.Fatalf("Deliver() error = %v, want ErrDeliverCI", err)
	}
	if want := []string{"pr ok", "ci fail"}; !slices.Equal(deliverSteps(res), want) {
		t.Errorf("steps = %v, want %v", deliverSteps(res), want)
	}
	if len(r.forge.merged) != 0 || len(r.sh.calls) != 0 {
		t.Errorf("merged = %v, shell calls = %v; want neither", r.forge.merged, r.sh.calls)
	}
	if got := goalStatus(t, r.dir); got != "active" {
		t.Errorf("goal status = %q, want active", got)
	}
}

func TestDeliverCITimeout(t *testing.T) {
	t.Parallel()
	r := newDeliverRig(t, &DeliverConfig{CIWorkflow: "ci.yml", CITimeout: "1m"})
	r.gh.runs = []string{`[{"status":"in_progress","conclusion":"","url":"https://example.test/run/3"}]`}

	_, err := r.deliver()
	if !errors.Is(err, ErrDeliverCI) {
		t.Fatalf("Deliver() error = %v, want ErrDeliverCI", err)
	}
	if r.clk.sleeps != 2 {
		t.Errorf("sleeps = %d, want 2 (a 1m timeout at a 30s poll)", r.clk.sleeps)
	}
	if len(r.forge.merged) != 0 {
		t.Errorf("merged = %v, want none", r.forge.merged)
	}
}

func TestDeliverDeployFailure(t *testing.T) {
	t.Parallel()
	r := newDeliverRig(t, &DeliverConfig{Deploy: "deploy-cmd", Smoke: "smoke-cmd"})
	r.sh.out["deploy-cmd"] = "pushing image\nboom\n"
	r.sh.fail["deploy-cmd"] = errors.New("exit status 1")

	res, err := r.deliver()
	if !errors.Is(err, ErrDeliverDeploy) {
		t.Fatalf("Deliver() error = %v, want ErrDeliverDeploy", err)
	}
	if want := []string{"pr ok", "ci ok", "merge ok", "deploy fail"}; !slices.Equal(deliverSteps(res), want) {
		t.Errorf("steps = %v, want %v", deliverSteps(res), want)
	}
	if got := res.Steps[3].Note; got != "boom" {
		t.Errorf("deploy detail = %q, want the last output line boom", got)
	}
	if got := goalStatus(t, r.dir); got != "active" {
		t.Errorf("goal status = %q, want active", got)
	}
}

func TestDeliverVerifyLacksExpectedText(t *testing.T) {
	t.Parallel()
	r := newDeliverRig(t, &DeliverConfig{Verify: &DeliverVerify{Command: "verify-cmd", Expect: "healthy"}})
	r.sh.out["verify-cmd"] = "service down\n"

	_, err := r.deliver()
	if !errors.Is(err, ErrDeliverCheck) {
		t.Fatalf("Deliver() error = %v, want ErrDeliverCheck", err)
	}
	if got := goalStatus(t, r.dir); got != "active" {
		t.Errorf("goal status = %q, want active", got)
	}
}

func TestDeliverReusesOpenPRAndSkipsMerge(t *testing.T) {
	t.Parallel()
	r := newDeliverRig(t, &DeliverConfig{Merge: "none"})
	r.forge.found = true
	r.forge.pr = PullRequest{Number: 3, URL: "https://example.test/pull/3", State: "OPEN"}
	r.forge.checks = []ChecksState{{Head: "h1", Passed: []string{"build"}}}

	res, err := r.deliver()
	if err != nil {
		t.Fatalf("Deliver() error = %v", err)
	}
	if r.forge.created != 0 {
		t.Errorf("CreatePR calls = %d, want 0 for a reused PR", r.forge.created)
	}
	if res.Steps[0].Note != "#3 reused" {
		t.Errorf("pr note = %q, want #3 reused", res.Steps[0].Note)
	}
	want := []string{"pr ok", "ci ok", "merge skip", "deploy skip", "smoke skip", "verify skip", "met ok"}
	if got := deliverSteps(res); !slices.Equal(got, want) {
		t.Errorf("steps = %v, want %v", got, want)
	}
	if len(r.forge.merged) != 0 {
		t.Errorf("merged = %v, want none with merge none", r.forge.merged)
	}
}

func TestDeliverConfigProblems(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		dc   DeliverConfig
		want string
	}{
		"ci timeout": {DeliverConfig{CITimeout: "soon"}, "deliver.ci_timeout"},
		"merge":      {DeliverConfig{Merge: "pancake"}, "deliver.merge"},
		"verify":     {DeliverConfig{Verify: &DeliverVerify{}}, "deliver.verify.command"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, ".flywheel"), 0o755); err != nil {
				t.Fatalf("MkdirAll() error = %v", err)
			}
			cfg := DefaultConfig()
			cfg.Deliver = &tc.dc
			b, err := json.Marshal(cfg)
			if err != nil {
				t.Fatalf("json.Marshal() error = %v", err)
			}
			if err := os.WriteFile(filepath.Join(dir, ".flywheel", "config.json"), b, 0o644); err != nil {
				t.Fatalf("WriteFile() error = %v", err)
			}
			_, _, err = LoadConfig(dir)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("LoadConfig() error = %v, want it to name %q", err, tc.want)
			}
		})
	}
}
