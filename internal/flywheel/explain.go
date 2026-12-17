package flywheel

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

// ExplainEntry is one line of a task's timeline: when, which kind, the
// attempt when the event carries one, and a one-line human summary.
type ExplainEntry struct {
	TS      string `json:"ts"`
	Kind    string `json:"kind"`
	Attempt string `json:"attempt,omitempty"`
	Line    string `json:"line"`
}

// Explanation is a task's whole story folded from the event log.
type Explanation struct {
	Task   string `json:"task"`
	Status string `json:"status"`
	// Title is the brief's first line after its header (ExplainIn), "" when
	// there is no brief file to read.
	Title        string   `json:"title"`
	Brief        string   `json:"brief,omitempty"`
	BriefSHA256  string   `json:"brief_sha256,omitempty"`
	Owns         []string `json:"owns,omitempty"`
	Needs        []string `json:"needs,omitempty"`
	Gates        []string `json:"gates,omitempty"`
	GoalID       string   `json:"goal_id,omitempty"`
	Planner      string   `json:"planner,omitempty"`
	PlannerModel string   `json:"planner_model,omitempty"`
	Attempts     []string `json:"attempts,omitempty"`
	Steps        int      `json:"steps"`
	Cost         float64  `json:"cost"`
	Commit       string   `json:"commit,omitempty"`
	Tree         string   `json:"tree,omitempty"`
	Superseded   []string `json:"superseded,omitempty"` // landed commits a land_corrected replaced (issue #673)
	// SkillsLoaded and SkillsNotLoaded split the skills the latest claude
	// dispatch named by whether the worker's stream loaded them (issue #695);
	// both empty when the unit is not checkable.
	SkillsLoaded    []string `json:"skills_loaded,omitempty"`
	SkillsNotLoaded []string `json:"skills_not_loaded,omitempty"`
	// BriefText is the brief file's text, capped at 64 KiB, and Files the
	// unit's changed files with line counts (ExplainIn): the desktop app
	// reads both here, never from the files itself.
	BriefText string         `json:"brief_text,omitempty"`
	Files     []ExplainFile  `json:"files"`
	Timeline  []ExplainEntry `json:"timeline"`
}

// explainLine formats one event as a one-line human summary.
func explainLine(e Event) string {
	switch e.Kind {
	case "planned":
		line := fmt.Sprintf("planned brief %s", e.Brief)
		if e.Session != "" {
			line += fmt.Sprintf(" by %s", e.Session)
		}
		if e.Model != "" {
			line += fmt.Sprintf(" (%s)", e.Model)
		}
		if e.GoalID != "" {
			line += fmt.Sprintf(" for goal %s", e.GoalID)
		}
		return line

	case "amended":
		line := fmt.Sprintf("amended brief %s", e.Brief)
		if e.Note != "" {
			line += fmt.Sprintf(": %s", e.Note)
		}
		return line

	case "dispatched":
		// The agent the claude worker ran as (issue #755).
		agent := ""
		if e.Agent != "" {
			agent = " as agent " + e.Agent
		}
		if r := e.Route; r != nil {
			line := words("dispatched", e.Attempt, "to", e.Adapter, e.Model, "routed", r.Pick, "by", r.Objective)
			if r.Basis == "kind" {
				line += " on " + r.Kind
			}
			return line + agent
		}
		return words("dispatched", e.Attempt, "to", e.Adapter, e.Model) + agent

	case "started":
		return words("started", e.Attempt, "session", e.Session)

	case "worker_plan":
		return fmt.Sprintf("worker plan recorded (%s)", e.Path)

	case "no-plan", "off-course":
		line := fmt.Sprintf("%s on %s", e.Kind, e.Attempt)
		if e.Note != "" {
			line += fmt.Sprintf(": %s", e.Note)
		}
		return line

	case "finished":
		var rc string
		if e.RC != nil {
			rc = fmt.Sprintf("%d", *e.RC)
		} else {
			rc = "?"
		}
		line := fmt.Sprintf("finished %s rc=%s reason=%s steps=%d cost=$%.4f", e.Attempt, rc, e.Reason, e.Steps, e.Cost)
		if len(e.Wrote) > 0 {
			line += fmt.Sprintf(" wrote %d files", len(e.Wrote))
		}
		return line

	case "report":
		path := ""
		if e.Path != "" {
			path = "(" + e.Path + ")"
		}
		return words("report", e.Attempt, path)

	case "validated":
		return validatedLine(e, nil)

	case "gate_probed":
		// A pre-dispatch probe on the base tree (issue #544).
		if e.RC != nil && *e.RC == 0 {
			return fmt.Sprintf("gate %s probed on the base tree: pass", e.Gate)
		}
		line := fmt.Sprintf("gate %s probed on the base tree: fail rc=%s", e.Gate, rcText(e.RC))
		if e.Reason != "" {
			line += ": " + e.Reason
		}
		return line

	case "owns_checked":
		line := "owns check: ok"
		if len(e.Outside) > 0 {
			line = fmt.Sprintf("owns check: outside %s", strings.Join(e.Outside, ", "))
		}
		if len(e.FixLines) > 0 {
			line += "; removes fix lines: " + strings.Join(e.FixLines, ", ")
		}
		return line

	case "inspected":
		line := fmt.Sprintf("inspected %s by %s", e.Verdict, e.Session)
		if e.Persona != "" {
			line += fmt.Sprintf(" (%s)", e.Persona)
		}
		return line

	case "reviewed":
		line := fmt.Sprintf("reviewed %s by %s", e.Verdict, e.Session)
		if e.Model != "" {
			line += fmt.Sprintf(" (%s)", e.Model)
		}
		return line
	case "review_finding":
		return fmt.Sprintf("%s finding %s at %s:%d: %s", e.Severity, e.Finding, e.Path, e.LineNo, e.Title)
	case "finding_response":
		line := fmt.Sprintf("finding %s %s", e.Finding, e.Verdict)
		if e.Session != "" {
			line += " by " + e.Session
		}
		if e.Note != "" {
			line += ": " + e.Note
		}
		return line

	case "signal":
		return words("signal", e.Signal, "on", e.Attempt)

	case "learning":
		return fmt.Sprintf("learning %s %s", e.Severity, e.Title)

	case "note":
		// A journal line (issue #409): the text is the whole event.
		return "note: " + e.Note

	case "blocked", "lost":
		line := fmt.Sprintf("%s %s: %s", e.Kind, e.Attempt, e.Reason)
		if e.Note != "" {
			line += fmt.Sprintf(" %s", e.Note)
		}
		return line

	case "landed":
		line := fmt.Sprintf("landed %s", e.Commit)
		if e.Tree != "" {
			line += fmt.Sprintf(" tree %s", hash8(e.Tree))
		}
		if e.Note != "" {
			line += fmt.Sprintf(" — %s", e.Note)
		}
		return line

	case "land_corrected":
		// A correction supersedes the landed commit (issue #673).
		line := fmt.Sprintf("landing corrected to %s by %s", e.Commit, e.Session)
		if e.Tree != "" {
			line += fmt.Sprintf(" tree %s", hash8(e.Tree))
		}
		return line + " — " + e.Note

	default:
		line := e.Kind
		if e.Attempt != "" {
			line += fmt.Sprintf(" %s", e.Attempt)
		}
		if e.Note != "" {
			line += fmt.Sprintf(": %s", e.Note)
		}
		return line
	}
}

// validatedLine formats a validated event; base is the task's failed probe of
// the same gate command on the base tree before dispatch (issue #544), or nil,
// and a failed gate that has one says so.
func validatedLine(e Event, base *Event) string {
	var line string
	if e.RC != nil && *e.RC == 0 {
		line = fmt.Sprintf("gate %s: pass", e.Gate)
	} else if e.Reason == "inconclusive" {
		line = fmt.Sprintf("gate %s: inconclusive", e.Gate)
	} else {
		line = fmt.Sprintf("gate %s: fail rc=%s", e.Gate, rcText(e.RC))
		if base != nil {
			line += fmt.Sprintf(" (also failed on the base tree before dispatch, exit %s)", rcText(base.RC))
		}
	}
	if e.DurationMS > 0 {
		line += fmt.Sprintf(" in %dms", e.DurationMS)
	}
	if e.Tree != "" {
		line += fmt.Sprintf(" tree %s", hash8(e.Tree))
	}
	if e.Path != "" {
		line += fmt.Sprintf(" (%s)", e.Path)
	}
	return line
}

// rcText renders an exit code, "?" when the event carries none.
func rcText(rc *int) string {
	if rc == nil {
		return "?"
	}
	return fmt.Sprintf("%d", *rc)
}

// Explain folds a task's events from the ledger into one Explanation.
// Returns an error if there are no events for the task.
func Explain(events []Event, task string) (Explanation, error) {
	var taskEvents []Event
	for _, e := range derivationOrder(events) {
		if e.Task == task {
			taskEvents = append(taskEvents, e)
		}
	}

	if len(taskEvents) == 0 {
		return Explanation{}, fmt.Errorf("no events for task %s", task)
	}

	s := Derive(events)
	explanation := Explanation{
		Task:     task,
		Files:    []ExplainFile{},
		Timeline: []ExplainEntry{},
	}

	// Get status from derived state
	for _, ts := range s.Tasks {
		if ts.ID == task {
			explanation.Status = ts.Status
			break
		}
	}

	// Get info from planned event (first one) and amended event (latest one)
	var latestPlanOrAmend *Event
	firstPlanned := true
	for i, e := range taskEvents {
		if e.Kind == "planned" || e.Kind == "amended" {
			latestPlanOrAmend = &taskEvents[i]
			if e.Kind == "planned" && firstPlanned {
				explanation.GoalID = e.GoalID
				explanation.Planner = e.Session
				explanation.PlannerModel = e.Model
				firstPlanned = false
			}
		}
	}

	if latestPlanOrAmend != nil {
		explanation.Brief = latestPlanOrAmend.Brief
		explanation.Owns = latestPlanOrAmend.Owns
		explanation.Needs = NeedTargets(latestPlanOrAmend.Needs...) // a legacy ["none"] is no dependency (#310 review)
		if latestPlanOrAmend.Header != nil {
			explanation.Gates = latestPlanOrAmend.Header.Gates
			explanation.BriefSHA256 = latestPlanOrAmend.Header.SHA256
		}
	}

	// Collect attempts in order
	seen := map[string]bool{}
	for _, e := range taskEvents {
		if e.Kind == "dispatched" && e.Attempt != "" && !seen[e.Attempt] {
			seen[e.Attempt] = true
			explanation.Attempts = append(explanation.Attempts, e.Attempt)
		}
	}

	// Sum steps and cost from finished events
	for _, e := range taskEvents {
		if e.Kind == "finished" {
			explanation.Steps += e.Steps
			explanation.Cost += e.Cost
		}
	}

	// Commit and tree of the effective landing: a land_corrected event
	// supersedes the landed one (issue #673).
	explanation.Commit, explanation.Tree, explanation.Superseded = landedCommit(taskEvents, task)

	// The skills the brief named, split by whether the claude worker's stream
	// loaded them (issue #695).
	if named, missing, ok := skillsCheck(events, task); ok {
		for _, n := range named {
			if !slices.Contains(missing, n) {
				explanation.SkillsLoaded = append(explanation.SkillsLoaded, n)
			}
		}
		explanation.SkillsNotLoaded = missing
	}

	// Build timeline; a failed gate that already failed on the base tree
	// before dispatch says so (issue #544).
	probeFails := baseProbeFailures(events, task)
	for _, e := range taskEvents {
		line := explainLine(e)
		if p, ok := probeFails[e.Command]; ok && e.Kind == "validated" {
			line = validatedLine(e, &p)
		}
		entry := ExplainEntry{
			TS:      e.TS,
			Kind:    e.Kind,
			Attempt: e.Attempt,
			Line:    line,
		}
		explanation.Timeline = append(explanation.Timeline, entry)
	}

	return explanation, nil
}

// RenderExplanation writes x as Markdown to w.
func RenderExplanation(w io.Writer, x Explanation) error {
	var b strings.Builder

	// Header
	fmt.Fprintf(&b, "# %s — %s\n\n", x.Task, x.Status)

	// Summary section
	if x.Brief != "" {
		fmt.Fprintf(&b, "- brief: %s", x.Brief)
		if x.BriefSHA256 != "" {
			fmt.Fprintf(&b, " (sha256 %s)", hash8(x.BriefSHA256))
		}
		fmt.Fprintf(&b, "\n")
	}

	if len(x.Owns) > 0 {
		fmt.Fprintf(&b, "- owns: %s\n", strings.Join(x.Owns, ", "))
	}

	if len(x.Needs) > 0 {
		fmt.Fprintf(&b, "- needs: %s\n", strings.Join(x.Needs, ", "))
	}

	if len(x.Gates) > 0 {
		fmt.Fprintf(&b, "- gates: %d\n", len(x.Gates))
	}

	if x.Planner != "" {
		fmt.Fprintf(&b, "- planner: %s", x.Planner)
		if x.PlannerModel != "" {
			fmt.Fprintf(&b, " (%s)", x.PlannerModel)
		}
		fmt.Fprintf(&b, "\n")
	}

	if x.GoalID != "" {
		fmt.Fprintf(&b, "- goal: %s\n", x.GoalID)
	}

	if len(x.Attempts) > 0 {
		fmt.Fprintf(&b, "- attempts: %s\n", strings.Join(x.Attempts, ", "))
	}

	fmt.Fprintf(&b, "- steps: %d, cost: $%.4f\n", x.Steps, x.Cost)

	if len(x.SkillsLoaded) > 0 {
		fmt.Fprintf(&b, "- skills loaded: %s\n", strings.Join(x.SkillsLoaded, ", "))
	}
	if len(x.SkillsNotLoaded) > 0 {
		fmt.Fprintf(&b, "- skills-not-loaded: %s\n", strings.Join(x.SkillsNotLoaded, ", "))
	}

	if x.Commit != "" {
		fmt.Fprintf(&b, "- landed: %s", x.Commit)
		if x.Tree != "" {
			fmt.Fprintf(&b, " (tree %s)", hash8(x.Tree))
		}
		if len(x.Superseded) > 0 {
			fmt.Fprintf(&b, " (corrected; superseded %s)", strings.Join(x.Superseded, ", "))
		}
		fmt.Fprintf(&b, "\n")
	}

	fmt.Fprintf(&b, "\n## Timeline\n\n")

	// Timeline entries
	for _, e := range x.Timeline {
		fmt.Fprintf(&b, "- `%s` **%s** %s\n", e.TS, e.Kind, e.Line)
	}

	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("write explanation: %w", err)
	}
	return nil
}

// hash8 returns the first 8 characters of a hash for display, or the whole
// string when it is shorter (verify.go's short cuts to 12 for its own report).
func hash8(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

// words joins the non-empty parts with single spaces, so a line never shows a
// double space where an event lacks a field (a started event carries no
// attempt, for instance).
func words(parts ...string) string {
	out := parts[:0:0]
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " ")
}
