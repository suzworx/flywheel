package flywheel

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// DeliverConfig is the deliver block of the config: the commands and settings
// flywheel deliver runs to take a goal from a branch to a deployed build.
// Every command comes from here; nothing product-specific lives in code.
type DeliverConfig struct {
	Base       string         `json:"base,omitempty"`        // PR base; default IntegrationBranch(dir), else "main"
	CIWorkflow string         `json:"ci_workflow,omitempty"` // workflow file (ci.yml) whose runs on the PR head gate the merge; empty = every check on the head
	CITimeout  string         `json:"ci_timeout,omitempty"`  // Go duration, default 45m
	Merge      string         `json:"merge,omitempty"`       // squash (default), merge, rebase or none
	Deploy     string         `json:"deploy,omitempty"`      // shell command; empty = step skipped
	Smoke      string         `json:"smoke,omitempty"`       // shell command; empty = skipped
	Verify     *DeliverVerify `json:"verify,omitempty"`      // production check; nil = skipped
}

// DeliverVerify is the production check of a delivery: Command must exit 0,
// and its output must contain Expect when Expect is set.
type DeliverVerify struct {
	Command string `json:"command"`
	Expect  string `json:"expect,omitempty"` // text the output must contain; empty = exit 0 is enough
}

// Sentinel errors for the failing steps of a delivery; the errors Deliver
// returns wrap one of them with %w.
var (
	ErrDeliverCI     = errors.New("delivery: CI did not pass")
	ErrDeliverDeploy = errors.New("delivery: deploy failed")
	ErrDeliverCheck  = errors.New("delivery: check failed")
	ErrDeliverMerge  = errors.New("delivery: merge failed")
)

// problems lists what is wrong with the deliver block, each prefixed deliver.
// A nil block has none.
func (d *DeliverConfig) problems() []string {
	if d == nil {
		return nil
	}
	var problems []string
	if d.CITimeout != "" {
		if t, err := time.ParseDuration(d.CITimeout); err != nil || t <= 0 {
			problems = append(problems, fmt.Sprintf("deliver.ci_timeout %q must be a positive duration", d.CITimeout))
		}
	}
	switch d.Merge {
	case "", "squash", "merge", "rebase", "none":
	default:
		problems = append(problems, fmt.Sprintf("deliver.merge %q must be squash, merge, rebase or none", d.Merge))
	}
	if d.Verify != nil && strings.TrimSpace(d.Verify.Command) == "" {
		problems = append(problems, "deliver.verify.command must not be empty when deliver.verify is set")
	}
	return problems
}

// DeliverForge is the pull-request half of a forge that Deliver drives.
// GhTracker satisfies it.
type DeliverForge interface {
	PR(branch string) (PullRequest, bool, error)
	CreatePR(base, head, title, body string, draft bool) (PullRequest, error)
	Checks(n int) (ChecksState, error)
	Merge(n int, title, message string) error
	PRState(n int) (string, string, error)
}

var _ DeliverForge = GhTracker{}

// DeliverOptions are the seams Deliver runs through. Zero fields take the real
// defaults: GhTracker, the gh binary, the config's shell, the wall clock and a
// 30s poll; Progress nil discards the progress lines.
type DeliverOptions struct {
	Branch   string
	Title    string
	Body     string
	Forge    DeliverForge
	GH       func(args ...string) ([]byte, error)
	Shell    func(dir, command string) (string, error)
	Now      func() time.Time
	Sleep    func(time.Duration)
	Poll     time.Duration
	Progress io.Writer
}

// deliverGH runs the real gh binary and returns its combined output, which is
// also in the error when it fails.
func deliverGH(args ...string) ([]byte, error) {
	out, err := exec.Command("gh", args...).CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("gh %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

// deliverShell runs command through the gates' shell in dir and returns its
// combined output; a non-zero exit is an error.
func deliverShell(dir, command string) (string, error) {
	argv := ShellArgv(command)
	c := exec.Command(argv[0], argv[1:]...)
	c.Dir = dir
	out, err := c.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// DeliverStep is one recorded step of a delivery: Result is ok, skip or fail.
type DeliverStep struct {
	Step   string `json:"step"`
	Result string `json:"result"`
	Note   string `json:"note,omitempty"`
}

// DeliverResult is what Deliver did for a goal: the PR it reused or opened
// and every step it recorded, in order.
type DeliverResult struct {
	Goal  string        `json:"goal"`
	PR    int           `json:"pr"`
	URL   string        `json:"url,omitempty"`
	Steps []DeliverStep `json:"steps"`
}

// deliverFn runs one step: its result (ok or skip), its detail, and an error
// wrapping the step's sentinel when the step fails.
type deliverFn func() (result, detail string, err error)

// deliverRun is one Deliver call: the goal, its config and the PR facts the
// steps share.
type deliverRun struct {
	dir     string
	goal    GoalView
	dc      DeliverConfig
	o       DeliverOptions
	timeout time.Duration
	res     *DeliverResult
	pr      PullRequest
	// merged is set when the pr step found the PR already merged.
	merged bool
}

// Deliver takes goal from the branch o.Branch to a deployed, verified build:
// it opens or reuses the PR, waits for CI on the PR head, merges, runs the
// configured deploy, smoke and verify commands, and sets the goal met. Each
// step appends one "delivery:" note to the ledger and one DeliverStep; a
// failing step stops the run and returns the error, which wraps its sentinel.
func Deliver(dir, goal string, o DeliverOptions) (DeliverResult, error) {
	res := DeliverResult{Goal: goal}
	cfg, _, err := LoadConfig(dir)
	if err != nil {
		return res, fmt.Errorf("deliver: load config in %s: %w", dir, err)
	}
	events, err := ReadEvents(dir)
	if err != nil {
		return res, fmt.Errorf("deliver: read events in %s: %w", dir, err)
	}
	var g GoalView
	found := false
	for _, v := range Goals(events) {
		if v.ID == goal {
			g, found = v, true
		}
	}
	if !found {
		return res, fmt.Errorf("unknown goal %q", goal)
	}
	if o.Branch == "" {
		return res, errors.New("deliver: a branch is required")
	}
	dc := DeliverConfig{}
	if cfg.Deliver != nil {
		dc = *cfg.Deliver
	}
	timeout := 45 * time.Minute
	if dc.CITimeout != "" {
		if timeout, err = time.ParseDuration(dc.CITimeout); err != nil {
			return res, fmt.Errorf("deliver: ci_timeout: %w", err)
		}
	}
	if dc.Base == "" {
		dc.Base = integrationOrMain(dir)
	}
	if o.Title == "" {
		o.Title = "deliver " + goal
	}
	if o.Forge == nil {
		o.Forge = GhTracker{}
	}
	if o.GH == nil {
		o.GH = deliverGH
	}
	if o.Shell == nil {
		o.Shell = deliverShell
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Sleep == nil {
		o.Sleep = time.Sleep
	}
	if o.Poll <= 0 {
		o.Poll = 30 * time.Second
	}
	if o.Progress == nil {
		o.Progress = io.Discard
	}

	r := &deliverRun{dir: dir, goal: g, dc: dc, o: o, timeout: timeout, res: &res}
	steps := []struct {
		name string
		fn   deliverFn
	}{
		{"pr", r.openPR},
		{"ci", r.waitCI},
		{"merge", r.merge},
		{"deploy", func() (string, string, error) { return r.shell(dc.Deploy, ErrDeliverDeploy) }},
		{"smoke", func() (string, string, error) { return r.shell(dc.Smoke, ErrDeliverCheck) }},
		{"verify", r.verify},
		{"met", r.met},
	}
	for _, s := range steps {
		if err := r.step(s.name, s.fn); err != nil {
			return res, err
		}
	}
	return res, nil
}

// step runs one delivery step and records it. A failing step is recorded as
// fail and its error is returned, so Deliver stops there.
func (r *deliverRun) step(name string, fn deliverFn) error {
	result, detail, stepErr := fn()
	if stepErr != nil {
		result = "fail"
		if detail == "" {
			detail = stepErr.Error()
		}
	}
	if err := r.record(name, result, detail); err != nil {
		return err
	}
	return stepErr
}

// record appends the step's ledger mark, its DeliverStep and its progress line.
func (r *deliverRun) record(step, result, detail string) error {
	note := "delivery: " + step + " " + result
	line := step + " " + result
	if detail != "" {
		note += ": " + detail
		line += ": " + detail
	}
	if err := AppendEvent(r.dir, Event{Kind: "note", GoalID: r.goal.ID, Note: note}); err != nil {
		return fmt.Errorf("deliver %s: record %s: %w", r.goal.ID, step, err)
	}
	r.res.Steps = append(r.res.Steps, DeliverStep{Step: step, Result: result, Note: detail})
	fmt.Fprintf(r.o.Progress, "deliver %s: %s\n", r.goal.ID, line)
	return nil
}

// openPR reuses the PR whose head is the branch, or opens one against the base.
// A PR found already merged skips the ci and merge steps.
func (r *deliverRun) openPR() (string, string, error) {
	pr, found, err := r.o.Forge.PR(r.o.Branch)
	if err != nil {
		return "", "", fmt.Errorf("deliver: find PR for %s: %w", r.o.Branch, err)
	}
	verb := "reused"
	if !found {
		verb = "opened"
		if pr, err = r.o.Forge.CreatePR(r.dc.Base, r.o.Branch, r.o.Title, r.o.Body, false); err != nil {
			return "", "", fmt.Errorf("deliver: open PR for %s: %w", r.o.Branch, err)
		}
	}
	r.pr, r.res.PR, r.res.URL = pr, pr.Number, pr.URL
	r.merged = found && pr.State == "MERGED"
	return "ok", fmt.Sprintf("#%d %s", pr.Number, verb), nil
}

// waitCI polls the PR head's CI until it passes, fails or CITimeout passes.
// Time comes from o.Now and o.Sleep, so tests never wait for real time.
func (r *deliverRun) waitCI() (string, string, error) {
	if r.merged {
		return "skip", "already merged", nil
	}
	deadline := r.o.Now().Add(r.timeout)
	for {
		done, detail, err := r.ciOnce()
		if done {
			if err != nil {
				return "fail", detail, err
			}
			return "ok", detail, nil
		}
		if !r.o.Now().Before(deadline) {
			detail := fmt.Sprintf("timed out after %s", r.timeout)
			return "fail", detail, fmt.Errorf("%w: PR #%d %s", ErrDeliverCI, r.pr.Number, detail)
		}
		r.o.Sleep(r.o.Poll)
	}
}

// ciOnce looks once at the PR head's CI. done is false while it is pending;
// once done, err is nil on a pass and wraps ErrDeliverCI on a failure.
func (r *deliverRun) ciOnce() (done bool, detail string, err error) {
	cs, err := r.o.Forge.Checks(r.pr.Number)
	if err != nil {
		return true, "", fmt.Errorf("%w: checks on PR #%d: %v", ErrDeliverCI, r.pr.Number, err)
	}
	if r.dc.CIWorkflow == "" {
		return checksOnce(cs)
	}
	if cs.Head == "" {
		return false, "", nil // the forge cannot name the head yet: wait
	}
	out, err := r.o.GH("run", "list", "--workflow", r.dc.CIWorkflow, "--commit", cs.Head, "--json", "status,conclusion,url", "--limit", "20")
	if err != nil {
		return true, "", fmt.Errorf("%w: list runs of %s: %v", ErrDeliverCI, r.dc.CIWorkflow, err)
	}
	var runs []struct {
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		URL        string `json:"url"`
	}
	if err := json.Unmarshal(out, &runs); err != nil {
		return true, "", fmt.Errorf("%w: parse runs of %s: %v", ErrDeliverCI, r.dc.CIWorkflow, err)
	}
	// gh lists the newest run first; the newest run is the one that gates.
	if len(runs) == 0 || runs[0].Status != "completed" {
		return false, "", nil
	}
	if runs[0].Conclusion != "success" {
		return true, runs[0].URL, fmt.Errorf("%w: %s concluded %s: %s", ErrDeliverCI, r.dc.CIWorkflow, runs[0].Conclusion, runs[0].URL)
	}
	return true, runs[0].URL, nil
}

// checksOnce reads the checks on the PR head when no workflow gates the merge:
// any failed check fails, any pending check or an empty report waits.
func checksOnce(cs ChecksState) (bool, string, error) {
	if len(cs.Failed) > 0 {
		names := strings.Join(cs.Failed, ", ")
		return true, names, fmt.Errorf("%w: checks failed: %s", ErrDeliverCI, names)
	}
	if len(cs.Pending) > 0 || len(cs.Passed)+len(cs.Skipped)+len(cs.Neutral) == 0 {
		return false, "", nil
	}
	return true, "", nil
}

// merge lands the PR by the configured method (squash by default). A PR that is
// already merged is ok; merge "none" skips the step.
func (r *deliverRun) merge() (string, string, error) {
	mode := r.dc.Merge
	if mode == "none" {
		return "skip", "", nil
	}
	if mode == "" {
		mode = "squash"
	}
	n := r.pr.Number
	state, _, err := r.o.Forge.PRState(n)
	if err != nil {
		return "", "", fmt.Errorf("%w: PR #%d state: %v", ErrDeliverMerge, n, err)
	}
	if state == "MERGED" {
		return "ok", "already merged", nil
	}
	switch mode {
	case "squash":
		err = r.o.Forge.Merge(n, r.o.Title, r.o.Body)
	default:
		_, err = r.o.GH("pr", "merge", fmt.Sprint(n), "--"+mode)
	}
	if err != nil {
		return "", "", fmt.Errorf("%w: PR #%d: %v", ErrDeliverMerge, n, err)
	}
	return "ok", fmt.Sprintf("#%d %s", n, mode), nil
}

// shell runs a deploy or smoke command in the repo; an empty command is skipped
// and a failing one wraps sentinel with its last output line.
func (r *deliverRun) shell(command string, sentinel error) (string, string, error) {
	if command == "" {
		return "skip", "", nil
	}
	out, err := r.o.Shell(r.dir, command)
	if err != nil {
		detail := lastLine(out, err)
		return "fail", detail, fmt.Errorf("%w: %s", sentinel, detail)
	}
	return "ok", "", nil
}

// verify runs the production check; Expect, when set, must appear in its output.
func (r *deliverRun) verify() (string, string, error) {
	v := r.dc.Verify
	if v == nil {
		return "skip", "", nil
	}
	out, err := r.o.Shell(r.dir, v.Command)
	if err != nil {
		detail := lastLine(out, err)
		return "fail", detail, fmt.Errorf("%w: %s", ErrDeliverCheck, detail)
	}
	if v.Expect != "" && !strings.Contains(out, v.Expect) {
		detail := fmt.Sprintf("output lacks %q", v.Expect)
		return "fail", detail, fmt.Errorf("%w: %s", ErrDeliverCheck, detail)
	}
	return "ok", "", nil
}

// met sets the goal met with its latest spec, as flywheel goal set --status
// met does.
func (r *deliverRun) met() (string, string, error) {
	g := r.goal
	err := AppendEvent(r.dir, Event{
		Kind: "goal", Note: "delivered by flywheel deliver",
		Goal: &GoalSpec{ID: g.ID, Title: g.Title, Acceptance: g.Acceptance, Required: g.Required, Status: "met"},
	})
	if err != nil {
		return "", "", fmt.Errorf("deliver %s: set goal met: %w", g.ID, err)
	}
	return "ok", "", nil
}

// lastLine is the last non-empty line of out, or err's text when out has none.
func lastLine(out string, err error) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return last
	}
	return err.Error()
}
