package flywheel

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// InspectOptions configures one inspection.
type InspectOptions struct {
	Dir     string // flywheel root; default "."
	Workdir string // git working tree to hash; default Dir
	Verdict string
	Session string
	Note    string
	// Commit, when set, inspects that commit's tree (landedTree's
	// normalisation, resolved in Workdir or Dir) instead of hashing the
	// working tree, and the inspected event records it (issue #367): a
	// merged commit whose gates were attested passes T3 exactly like a
	// measured tree.
	Commit string
	// Exception records why a lead-built unit over
	// lead_built.max_changed_lines passes (issue #722); an error on a unit
	// that is not lead-built.
	Exception string
	// Group, when set, is the group spec (a goal id or tasks:a,b) the task is
	// inspected under (issue #775): the inspected event carries GroupTask(Group).
	Group string
	// check runs every refusal and returns before anything is appended
	// (InspectGroup's check pass over every member).
	check bool
}

// RuleRefusal is a poka-yoke refusal: the transition rule that fired and the
// fix that clears it. The CLI exits 6 on any RuleRefusal and 1 on other
// errors, so it is distinguished with errors.As.
type RuleRefusal struct {
	Rule string
	Fix  string
}

func (r *RuleRefusal) Error() string {
	return r.Rule + ": " + r.Fix
}

// InspectTask records an inspected event for a task after enforcing the
// transition rules T3, T4 and T8. On success the inspected event is appended
// and the derived state refreshed.
func InspectTask(dir, task string, o InspectOptions) error {
	if o.Dir == "" {
		o.Dir = "."
	}
	// T8: refuse a verdict outside the set, and record persona inspector.
	switch o.Verdict {
	case "pass", "rework", "scrap", "escalate":
	default:
		return &RuleRefusal{Rule: "T8", Fix: fmt.Sprintf("verdict %q is not pass, rework, scrap, or escalate", o.Verdict)}
	}
	if o.Session == "" {
		return &RuleRefusal{Rule: "T4", Fix: "an inspector --session is required"}
	}
	// T4: the inspector's session must differ from every worker session. This
	// runs before the T3 readings check, so a worker-session inspection is
	// refused as T4 even when its readings are also missing.
	events, err := ReadEvents(o.Dir)
	if err != nil {
		return err
	}
	if r := sessionClash(task, events, o.Session); r != "" {
		return &RuleRefusal{Rule: "T4", Fix: r}
	}
	work := wd(o.Workdir, o.Dir, events, task)
	var commitTree string
	if o.Commit != "" {
		if o.Workdir == "" {
			work = o.Dir
		}
		commitTree, err = landedTree(work, o.Commit)
		if errors.Is(err, errCommitNotFound) {
			return fmt.Errorf("inspect %s: commit %s is not in the repository at %s", task, o.Commit, work)
		}
		if err != nil {
			return fmt.Errorf("inspect %s: tree of commit %s: %w", task, o.Commit, err)
		}
	}
	// A unit with no dispatched attempt is lead-built (issue #722): every
	// verdict records its changed lines, and a pass is capped below.
	lead := leadBuilt(events, task)
	if o.Exception != "" && !lead {
		return fmt.Errorf("inspect %s: --exception applies only to a lead-built unit", task)
	}
	var lines int
	// exception is what the event records: the lead's --exception, or the
	// brief's declared lead build (lead-declared).
	exception := o.Exception
	if lead {
		base := leadBuiltBase(events, task)
		if o.Commit != "" {
			lines, err = commitChangedLines(work, base, o.Commit)
		} else {
			lines, err = unitChangedLines(work, base, task)
		}
		if err != nil {
			return fmt.Errorf("inspect %s: count the lead-built unit's changed lines: %w", task, err)
		}
	}
	var tree string
	note := o.Note
	if o.Verdict == "pass" {
		if r := openBlockingRefusal(events, task); r != nil {
			return r
		}
		res := requireReadings(o.Dir, work, task, events, commitTree)
		if res.err != nil {
			return res.err
		}
		if res.refusal.Rule != "" {
			// A commit whose gates passed outside flywheel (CI) has the attest
			// path (issue #367); the --commit refusal names it (issue #871).
			if o.Commit != "" && res.refusal.Rule == "T3" && strings.HasPrefix(res.refusal.Fix, "no passing supervisor validated reading for gate") {
				res.refusal.Fix += fmt.Sprintf("; or, when its gates passed outside flywheel, record them: flywheel attest %s --commit %s --evidence <run URL> --session <own session>", task, o.Commit)
			}
			return &res.refusal
		}
		// Record exactly the tree the T3 check measured, never a second hash
		// taken later: the worktree could have changed in between, and the
		// ledger must not bless a tree no gate ever measured (issue #241).
		tree = res.currentTree
		cfg, _, err := LoadConfig(o.Dir)
		if err != nil {
			return err
		}
		header, _, err := AttemptBrief(o.Dir, events, task)
		if err != nil {
			return err
		}
		if r := redFirstRefusal(events, task, header, cfg.LintRedFirst()); r != nil {
			return r
		}
		// CI failed after every gate in the brief passed (issue #776): the
		// next pass needs a brief with a gate that reproduces it.
		if r := ciEscapeRefusal(events, task, header); r != nil {
			return r
		}
		// A named skill the claude worker never loaded (issue #695); a
		// lead-built unit has no dispatched event, so it is never checkable.
		if cfg.SkillsRequireLoaded() {
			if missing, _ := skillsNotLoaded(events, task); len(missing) > 0 {
				return &RuleRefusal{Rule: "skills-not-loaded", Fix: skillsNotLoadedFix(task, missing)}
			}
		}
		if r := deniedWriteRefusal(work, events, task, time.Now()); r != nil {
			return r
		}
		if r := panelRefusal(events, task, tree, panelFor(events, task, tree, cfg.PanelDimensions()), cfg.ReviewRequired()); r != nil {
			return r
		}
		if lead {
			if _, declared := declaredLeadBuilt(header); declared && exception == "" {
				exception = "declared in brief: built-by: " + header.BuiltBy
			} else if r := leadBuiltRefusal(lines, cfg.LeadBuiltMaxChangedLines(), exception, task); r != nil {
				return r
			}
		}
		if res.readingTree != "" {
			suffix := fmt.Sprintf("reading from tree %s (diff outside owns)", res.readingTree)
			if note != "" {
				note = note + "; " + suffix
			} else {
				note = suffix
			}
		}
	} else if commitTree != "" {
		tree = commitTree
	} else {
		tree, err = hashTree(work)
		if err != nil {
			return err
		}
	}
	if o.check {
		return nil
	}
	group := ""
	if o.Group != "" {
		group = GroupTask(o.Group)
	}
	if err := AppendEvent(o.Dir, Event{
		TS: "", Task: task, Kind: "inspected", Verdict: o.Verdict,
		Tree: tree, Commit: o.Commit, Session: o.Session, Note: note, Persona: "inspector",
		Workdir:   workdirField(work, o.Dir),
		LeadBuilt: lead, ChangedLines: lines, Exception: exception, Group: group,
	}); err != nil {
		return err
	}
	_, _ = WriteState(o.Dir)
	return nil
}

// deniedWriteRefusal refuses a pass (rule denied-write, issue #757) when a
// path whose write the harness denied in any attempt of task changed anyway:
// the path is among the unit's changed paths since its dispatch base (the
// latest finished event's Wrote when git cannot list them) and no lead
// claim-edit covers it (leadClaimingSession at now). A denied write routed
// another way (Bash, an interpreter, a copy) is caught here.
func deniedWriteRefusal(work string, events []Event, task string, now time.Time) *RuleRefusal {
	denied := map[string]bool{}
	var wrote []string
	for _, e := range events {
		if e.Task != task || e.Kind != "finished" {
			continue
		}
		for _, p := range e.DeniedWrites {
			denied[p] = true
		}
		wrote = e.Wrote
	}
	if len(denied) == 0 {
		return nil
	}
	changed, err := unitChangedPaths(work, dispatchBase(events, task, ""), task)
	if err != nil {
		changed = wrote
	}
	var bad []string
	for _, p := range changed {
		if denied[p] && leadClaimingSession(work, events, task, p, now) == "" {
			bad = append(bad, p)
		}
	}
	if len(bad) == 0 {
		return nil
	}
	sort.Strings(bad)
	bad = slices.Compact(bad)
	return &RuleRefusal{Rule: "denied-write", Fix: fmt.Sprintf("the worker's write to %s was denied but it changed anyway (a denied write routed another way); revert it, or apply the content yourself and claim it: flywheel claim-edit --paths %s --session <you>", strings.Join(bad, ", "), strings.Join(bad, ","))}
}

// openBlockingIDs lists the ids of the task's open blocking review findings
// (issue #389), in ledger order.
func openBlockingIDs(events []Event, task string) []string {
	var ids []string
	for _, f := range OpenFindings(events, task) {
		if blockingFinding(f) {
			ids = append(ids, f.Finding)
		}
	}
	return ids
}

// openBlockingRefusal refuses a pass (rule review) while the task has an open
// blocking review finding; a task never reviewed has none.
func openBlockingRefusal(events []Event, task string) *RuleRefusal {
	ids := openBlockingIDs(events, task)
	if len(ids) == 0 {
		return nil
	}
	return &RuleRefusal{Rule: "review", Fix: fmt.Sprintf("open blocking review findings: %s; fix them (flywheel review %s --agent --fix) or dismiss one (flywheel review %s --dismiss <id> --session <you> --note \"<why>\")",
		strings.Join(ids, ", "), task, task)}
}

// panelApplies reports whether a pass of task needs a complete review panel
// (issue #420): review.required is set, or the panel has reviewed the task.
func panelApplies(events []Event, task string, required bool) bool {
	return required || panelReviewed(events, task)
}

// panelRefusal refuses a pass (rule panel) on tree when the panel applies
// and a dimension of panel is not pass on that tree (VerdictMatrix): missing
// (no review of that dimension on this tree) or correct.
func panelRefusal(events []Event, task, tree string, panel []string, required bool) *RuleRefusal {
	if !panelApplies(events, task, required) {
		return nil
	}
	bad := panelIncomplete(VerdictMatrix(events, task, tree, panel), panel)
	if len(bad) == 0 {
		return nil
	}
	return &RuleRefusal{Rule: "panel", Fix: fmt.Sprintf("the review panel is not complete on tree %s: %s; run flywheel review %s --agent --panel --session <reviewer> (add --fix to correct and re-review)",
		tree, strings.Join(bad, ", "), task)}
}

// wd returns the working tree to hash, using recordedWorkdir when workdir is empty,
// defaulting to dir if no workdir was recorded.
func wd(workdir, dir string, events []Event, task string) string {
	if workdir == "" {
		if recorded := recordedWorkdir(events, task); recorded != "" {
			return recorded
		}
		return dir
	}
	return workdir
}

// readingsResult is the outcome of a T3 readings check. currentTree is the
// tree the check actually measured — the tree the inspected event must
// record. readingTree is the tree the accepted reading came from when it
// differs from currentTree (issue #218 relaxation), or "" when currentTree
// itself qualified. refusal is the T3 refusal (Rule non-empty) when the check
// failed; err is a real failure rather than a refusal.
type readingsResult struct {
	currentTree string
	readingTree string
	refusal     RuleRefusal
	err         error
}

// hashTree measures the working tree. It is a package variable so a test can
// rebind it and interleave a worktree change between the readings check and
// the inspected event (issue #241); production code never rebinds it.
var hashTree = treeHash

// requireReadings enforces T3 for a pass verdict. The path is unchanged
// except that the tree measured for the check is returned in currentTree so
// the caller records exactly that tree: a second hash taken later could name
// a tree no gate ever measured (issue #241). When the current tree has no
// complete reading, T3 is relaxed (issue #218): the reading may be taken on
// another tree whose diff from the current tree lies entirely outside the
// unit's owns. The accepted tree is returned in readingTree so the inspected
// event's note can name it. A non-empty refusal.Rule is a refusal. A non-empty
// tree is the tree to check (inspect --commit, issue #367) instead of hashing
// wd.
func requireReadings(dir, wd, task string, events []Event, tree string) readingsResult {
	header, _, err := AttemptBrief(dir, events, task)
	if err != nil {
		if errors.Is(err, errNoPlannedBrief) {
			return readingsResult{refusal: RuleRefusal{Rule: "T3", Fix: "task has no planned brief"}}
		}
		return readingsResult{err: err}
	}
	if len(header.Gates) == 0 {
		return readingsResult{refusal: RuleRefusal{Rule: "T3", Fix: "brief declares no gate: lines; add gate: lines to the brief header"}}
	}
	if tree == "" {
		if tree, err = hashTree(wd); err != nil {
			return readingsResult{err: err}
		}
	}
	latest := latestFinished(events, task)
	t, ok, err := readingsForPass(wd, events, header, task, tree, latest)
	if err != nil {
		return readingsResult{err: err}
	}
	if ok {
		return readingsResult{currentTree: tree, readingTree: t}
	}
	return readingsResult{currentTree: tree, refusal: readingsRefusal(events, header, task, tree, latest)}
}

// readingsOutcome is how a T3 readings check for one inspected pass ended.
type readingsOutcome int

const (
	// readingsOK: every gate and owns_checked reading exists on the ledger's
	// own evidence, or the issue #218 relaxation qualifies another tree.
	readingsOK readingsOutcome = iota
	// readingsViolation: the tree resolves in this repository and no reading
	// qualifies; the pass broke T3.
	readingsViolation
	// readingsInconclusive: the tree cannot be resolved in any repository this
	// verifier can see, so the relaxation cannot be evaluated and a violation
	// is not established (issue #244).
	readingsInconclusive
)

// classifyReadings is the one T3 readings check, shared by inspect (through
// readingsForPass) and verify (through readingsOutcomeFor and ruleT3), so both
// accept exactly the same set of passes. It returns how the check ended for
// tree and, when readingsOK, the tree a pass may rely on: "" when tree itself
// has a complete reading (today's rule), or another tree T when the issue #218
// relaxation qualifies it. An empty tree names no object in any repository, so
// it is a violation before any reading or repository lookup. The strict reading
// check is pure event matching and runs next: a complete reading on the
// ledger's own evidence is readingsOK even when the tree can no longer be
// resolved (issue #244). The relaxation re-checks the diff against the
// repository — the note on an inspected event is never trusted. A tree that no
// longer exists cannot be examined, so it is readingsInconclusive. An
// operational git failure — an invalid workdir or an unreadable repository — is
// an error, not a verdict (issue #244).
func classifyReadings(wd string, events []Event, header BriefHeader, task, tree string, after time.Time) (readingsOutcome, string, error) {
	if tree == "" {
		return readingsViolation, "", nil
	}
	// The latest owns reading of tree wins over an older clean one: markers
	// found once are never excused by a reading taken before the check (issue
	// #698), and neither are paths outside owns (#1016), so the issue #218
	// relaxation never applies while tree's latest owns reading has either.
	if _, found := markersRefusal(events, task, tree, after); found {
		return readingsViolation, "", nil
	}
	if _, found := outsideRefusal(events, task, tree, after); found {
		return readingsViolation, "", nil
	}
	if allReadings(events, header, task, tree, after) {
		return readingsOK, "", nil
	}
	exists, err := treeExists(wd, tree)
	if err != nil {
		return readingsViolation, "", err
	}
	if !exists {
		return readingsInconclusive, "", nil
	}
	other, ok, err := relaxedReadingTree(wd, events, header, task, tree, after)
	if err != nil {
		return readingsViolation, "", err
	}
	if ok {
		return readingsOK, other, nil
	}
	return readingsViolation, "", nil
}

// readingsForPass reports the tree a pass on tree may rely on after the
// boundary: "" with ok when tree itself has a complete reading, another tree T
// with ok when the issue #218 relaxation qualifies it, or ok=false when no
// reading qualifies. An inconclusive tree (one that no longer exists) is not ok.
// It maps classifyReadings' outcome for inspect's requireReadings.
func readingsForPass(wd string, events []Event, header BriefHeader, task, tree string, after time.Time) (string, bool, error) {
	outcome, other, err := classifyReadings(wd, events, header, task, tree, after)
	return other, outcome == readingsOK, err
}

// allReadings reports whether task has, after after, a passing validated
// reading on tree for every gate and live gate the brief header declares, and
// a clean owns_checked on the same tree.
func allReadings(events []Event, header BriefHeader, task, tree string, after time.Time) bool {
	for i := range header.Gates {
		idx := fmt.Sprintf("%d", i+1)
		if !hasPassingValidated(events, task, idx, tree, after) {
			return false
		}
	}
	for i := range header.LiveGates {
		n := i + 1
		idx := fmt.Sprintf("live%d", n)
		if !hasPassingValidated(events, task, idx, tree, after) {
			return false
		}
	}
	for i := range header.Observes {
		if !hasPassingObservation(events, task, i+1, tree, after) {
			return false
		}
	}
	return hasCleanOwnsChecked(events, task, tree, after)
}

// rebaseHint names the rebase that explains a T3 refusal on tree: when the
// task's latest rebased event is at or after its latest validated event and that
// validation ran on another tree, the readings are stale only because the rebase
// moved the tree. It returns the Fix prefix, or "" when no rebase explains it.
func rebaseHint(events []Event, task, tree string) string {
	var validated, rebased Event
	var vt, rt time.Time
	haveV, haveR := false, false
	for _, e := range events {
		if e.Task != task {
			continue
		}
		t, ok := parseTS(e.TS)
		if !ok {
			continue
		}
		switch {
		case e.Kind == "validated" && (!haveV || !t.Before(vt)):
			validated, vt, haveV = e, t, true
		case e.Kind == "rebased" && (!haveR || !t.Before(rt)):
			rebased, rt, haveR = e, t, true
		}
	}
	if !haveV || !haveR || rt.Before(vt) || validated.Tree == tree {
		return ""
	}
	cmd := "flywheel validate " + task
	if wd := recordedWorkdir(events, task); wd != "" {
		cmd += " --workdir " + wd
	}
	return fmt.Sprintf("the tree changed since the last validation only by a rebase onto %s (rebased at %s): the readings are on the old tree; re-validate: %s; then inspect again. ", short7(rebased.Base), rebased.TS, cmd)
}

// readingsRefusal is today's T3 refusal for a pass with no complete reading on
// tree: the first gate, live-gate or owns_checked that is missing. It is
// returned unchanged when no other tree qualifies for the issue #218
// relaxation, and when no rebase explains the missing readings (rebaseHint
// prefixes the Fix).
func readingsRefusal(events []Event, header BriefHeader, task, tree string, after time.Time) RuleRefusal {
	if r, found := markersRefusal(events, task, tree, after); found {
		return r
	}
	hint := rebaseHint(events, task, tree)
	if r, found := outsideRefusal(events, task, tree, after); found {
		return r
	}
	for i := range header.Gates {
		idx := fmt.Sprintf("%d", i+1)
		if !hasPassingValidated(events, task, idx, tree, after) {
			return RuleRefusal{Rule: "T3", Fix: hint + fmt.Sprintf("no passing supervisor validated reading for gate %s on tree %s after the latest finished event; run: flywheel validate %s", idx, tree, task)}
		}
	}
	for i := range header.LiveGates {
		n := i + 1
		idx := fmt.Sprintf("live%d", n)
		if !hasPassingValidated(events, task, idx, tree, after) {
			return RuleRefusal{Rule: "T3", Fix: hint + fmt.Sprintf("no passing supervisor validated reading for live-gate %d on tree %s after the latest finished event; run: flywheel validate %s --live", n, tree, task)}
		}
	}
	for i, obs := range header.Observes {
		n := i + 1
		if !hasPassingObservation(events, task, n, tree, after) {
			return RuleRefusal{Rule: "T3", Fix: hint + fmt.Sprintf("no passing observation for observe %d (%q) on tree %s after the latest finished event; look, then run: flywheel observe %s --check %d --result pass --evidence <photo or reference> --session <lead>", n, obs, tree, task, n)}
		}
	}
	return RuleRefusal{Rule: "T3", Fix: hint + fmt.Sprintf("no clean owns_checked for tree %s after the latest finished event; run: flywheel validate %s", tree, task)}
}

// outsideRefusal is the T3 refusal for a pass whose latest owns_checked on
// tree after after found paths outside owns, naming the first entries and the
// claim-edit command that attributes a lead edit, or ok=false when that
// reading has none (issue #750). Re-running validate never clears such a path.
func outsideRefusal(events []Event, task, tree string, after time.Time) (RuleRefusal, bool) {
	var outside []string
	var latest time.Time
	for _, e := range events {
		if e.Task != task || e.Kind != "owns_checked" || e.Tree != tree {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, e.TS); err == nil && t.After(after) && !t.Before(latest) {
			latest, outside = t, e.Outside
		}
	}
	if len(outside) == 0 {
		return RuleRefusal{}, false
	}
	first := outside
	if len(first) > 5 {
		first = first[:5]
	}
	// A sibling entry reads "<worktree path>: <path>" (issue #362).
	var own []string
	for _, o := range first {
		if !strings.Contains(o, ": ") {
			own = append(own, o)
		}
	}
	claim := ""
	if len(own) > 0 {
		claim = fmt.Sprintf("flywheel claim-edit --paths %s --session <your session>", strings.Join(own, ","))
	} else {
		wt, p, _ := strings.Cut(first[0], ": ")
		claim = fmt.Sprintf("flywheel claim-edit --worktree %s --paths %s --session <your session>", wt, p)
	}
	return RuleRefusal{Rule: "T3", Fix: fmt.Sprintf("the latest owns reading on tree %s found paths outside owns: %s; if the lead made the edit, claim it: %s, then run: flywheel validate %s; if it is the unit's work, add it to the brief's owns:", tree, strings.Join(first, ", "), claim, task)}, true
}

// relaxedReadingTree implements the issue #218 relaxation: when the current
// tree has no complete reading, accept the most recent passing reading on some
// other tree T whose diff from the current tree lies entirely outside the
// unit's owns. All of a task's accepted readings must come from the same T.
func relaxedReadingTree(wd string, events []Event, header BriefHeader, task, tree string, after time.Time) (string, bool, error) {
	cands := map[string]time.Time{}
	for _, e := range events {
		if e.Task != task || e.Tree == "" || e.Tree == tree {
			continue
		}
		t, err := time.Parse(time.RFC3339Nano, e.TS)
		if err != nil || !t.After(after) {
			continue
		}
		qualifies := e.Kind == "validated" && e.Reason != "host-blocked" && e.RC != nil && *e.RC == 0 ||
			e.Kind == "owns_checked" && ownsReadingClean(e)
		if qualifies && externalReadingOK(e) && t.After(cands[e.Tree]) {
			cands[e.Tree] = t
		}
	}
	type cand struct {
		tree string
		at   time.Time
	}
	order := make([]cand, 0, len(cands))
	for tr, at := range cands {
		order = append(order, cand{tr, at})
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].at.After(order[j].at) })
	for _, c := range order {
		if !allReadings(events, header, task, c.tree, after) {
			continue
		}
		exists, err := treeExists(wd, c.tree)
		if err != nil {
			return "", false, err
		}
		if !exists {
			continue
		}
		ok, err := diffOutsideOwns(wd, c.tree, tree, header.Owns)
		if err != nil {
			return "", false, err
		}
		if ok {
			return c.tree, true, nil
		}
	}
	return "", false, nil
}

// diffOutsideOwns reports whether every path that differs between the two tree
// ids lies outside owns. The comparison is a read-only git diff --name-only
// between two tree ids; the shared git index is never touched (issue #218).
func diffOutsideOwns(wd, from, to string, owns []string) (bool, error) {
	out, err := gitRead(wd, []string{"diff", "--name-only", from, to})
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(out, "\n") {
		if p := strings.TrimSpace(line); p != "" && ownsContains(owns, p) {
			return false, nil
		}
	}
	return true, nil
}

// treeExists reports whether the named git object exists in the repository at
// wd, distinguishing a successful lookup that reports the object absent (ok
// false, nil) from an operational git failure — an invalid workdir or an
// unreadable repository — which is an error naming the path, never a verdict
// (issue #244). A tree an old reading names may have been garbage-collected; a
// reading on a tree that cannot be examined never qualifies (issue #218).
func treeExists(wd, tree string) (bool, error) {
	rc, _, stderr, err := runCmdSplit(wd, gitArgs([]string{"cat-file", "-e", tree}), nil)
	if err != nil {
		return false, fmt.Errorf("check tree %s in %s: %w", tree, wd, err)
	}
	if rc == 0 {
		return true, nil
	}
	// rc 1 is git's "object not found" for a well-formed object name, and a
	// short or malformed name reports rc 128 with "Not a valid object name".
	// Both mean the lookup ran but the object is not here. Anything else —
	// "not a git repository", an unresolvable workdir — is an operational
	// failure: the check could not be established at all, so it is an error,
	// not a verdict (issue #244).
	msg := strings.TrimSpace(string(stderr))
	if rc == 1 || strings.Contains(msg, "Not a valid object name") {
		return false, nil
	}
	return false, fmt.Errorf("check tree %s in %s: git cat-file -e failed (rc=%d): %s", tree, wd, rc, msg)
}

// latestFinished returns the latest finished event's timestamp for task, or
// the zero time when there is none.
func latestFinished(events []Event, task string) time.Time {
	var latest time.Time
	for _, e := range events {
		if e.Task != task || e.Kind != "finished" {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, e.TS); err == nil && t.After(latest) {
			latest = t
		}
	}
	return latest
}

// hasPassingValidated reports whether task has, after after, a validated event
// for gate idx on tree whose reading is passing (rc 0 and not host-blocked).
// An external reading counts only when it names its evidence, session and
// commit (issue #367).
func hasPassingValidated(events []Event, task, idx, tree string, after time.Time) bool {
	for _, e := range events {
		if e.Task != task || e.Kind != "validated" || e.Gate != idx || e.Tree != tree {
			continue
		}
		if e.Reason == "host-blocked" || !externalReadingOK(e) {
			continue
		}
		if e.RC == nil || *e.RC != 0 {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, e.TS); err == nil && t.After(after) {
			return true
		}
	}
	return false
}

// hasCleanOwnsChecked reports whether task's latest owns_checked for tree after
// after is clean, with nothing outside. Only the latest counts, the same rule
// outsideRefusal and markersRefusal use: a clean reading followed by one that
// found paths outside owns is not clean.
func hasCleanOwnsChecked(events []Event, task, tree string, after time.Time) bool {
	var latest Event
	var at time.Time
	found := false
	for _, e := range events {
		if e.Task != task || e.Kind != "owns_checked" || e.Tree != tree {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, e.TS); err == nil && t.After(after) && !t.Before(at) {
			at, latest, found = t, e, true
		}
	}
	return found && ownsReadingClean(latest) && externalReadingOK(latest)
}

// ownsReadingClean reports whether an owns_checked event is a clean owns
// reading: nothing outside owns, no conflict marker (issue #698) and no
// dropped integration line (issue #770).
func ownsReadingClean(e Event) bool {
	return len(e.Outside) == 0 && len(e.Markers) == 0 && len(e.Dropped) == 0
}

// markersRefusal is the T3 refusal for a pass whose latest owns_checked on
// tree after after found conflict markers (issue #698) or dropped integration
// lines (issue #770), naming the first entries, or ok=false when that reading
// has neither.
func markersRefusal(events []Event, task, tree string, after time.Time) (RuleRefusal, bool) {
	var markers, dropped []string
	var latest time.Time
	for _, e := range events {
		if e.Task != task || e.Kind != "owns_checked" || e.Tree != tree {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, e.TS); err == nil && t.After(after) && !t.Before(latest) {
			latest, markers, dropped = t, e.Markers, e.Dropped
		}
	}
	firstOf := func(s []string) string {
		if len(s) > 5 {
			s = s[:5]
		}
		return strings.Join(s, ", ")
	}
	if len(markers) > 0 {
		return RuleRefusal{Rule: "T3", Fix: fmt.Sprintf("the latest owns_checked for tree %s found git conflict markers at %s: remove the markers, then run: flywheel validate %s, and inspect again", tree, firstOf(markers), task)}, true
	}
	if len(dropped) > 0 {
		return RuleRefusal{Rule: "T3", Fix: droppedFix(fmt.Sprintf("the latest owns_checked for tree %s found lines the merged integration commits added that the tree dropped (%s)", tree, firstOf(dropped)), dispatchBase(events, task, ""), task)}, true
	}
	return RuleRefusal{}, false
}

// droppedFix is the fix for dropped integration lines (issue #770) after
// what: restore them, or record the merged base so the check moves past them.
// <fork> is the branch's merge-base with the integration branch.
func droppedFix(what, base, task string) string {
	if base == "" {
		base = "<base>"
	}
	return fmt.Sprintf("%s: restore the lines the integration branch added (git diff %s..<fork> -- <path>, <fork> being git merge-base HEAD <integration ref>), or, if the removal is intended, record the merged base (flywheel log --task %s --kind rebased --base <fork>) and re-validate (flywheel validate %s)", what, base, task, task)
}

// sessionClash reports which worker session collides with sess, or "" when
// sess is not a worker session of the task. The worker-event set matches
// verify.go's ruleT4, so an inspector's own inspected events never count:
// only started, finished, dispatched, report and worker_plan events carry
// worker sessions.
func sessionClash(task string, events []Event, sess string) string {
	for _, e := range events {
		if e.Task == task && e.Session == sess {
			switch e.Kind {
			case "started", "finished", "dispatched", "report", "worker_plan":
				return fmt.Sprintf("session %q is a worker session of task %q; use a distinct inspector --session", sess, task)
			}
		}
	}
	return ""
}

// IsRuleRefusal reports whether err is a poka-yoke rule refusal.
func IsRuleRefusal(err error) bool {
	var r *RuleRefusal
	return errors.As(err, &r)
}
