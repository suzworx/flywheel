package flywheel

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// ErrAlreadyLanded is wrapped in the error LandTask returns when the task was
// already landed with the same commit: landing is a no-op and the caller
// reports success.
var ErrAlreadyLanded = errors.New("already landed")

// CommitOK reports whether s looks like a commit id: 7 to 40 hex characters.
func CommitOK(s string) bool {
	if len(s) < 7 || len(s) > 40 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// LandTaskWithException records a landed event for task after enforcing T5, T7 and T9: only
// a task whose derived status is passed may land (unless an exception is provided),
// and an already-landed task may only repeat its recorded commit. T7 gating on first-article
// audits is enforced when enabled in config. An exception permits landing a task whose status
// is not passed, provided the exception is recorded first. T9 enforces that untriaged signals
// must be explicitly recorded via --allow-untriaged with a reason, or the landing is refused
// (exit 6). On success the excepted event (if any), allow_untriaged event (if any), followed
// by the landed event is appended and the derived state refreshed.
//
// When leadImplemented is set, the landing is recorded as lead-implemented
// (the flag on the landed event) and the reason is put in the event's note,
// prefixed "lead-implemented: "; an operator-supplied note, when present, is
// kept first and the reason appended after "; " (issue #198).
//
// An exception must carry evidence (the exception string) and a lead session;
// it must not come from a worker session. A plain landing records session on
// the landed event, and a worker session refuses it (rule T4) the same way.
// If exception is non-empty but the conditions are not met, a RuleRefusal or
// plain error is returned.
func LandTaskWithException(dir, task, commit, note string, leadImplemented bool, reason, exception, session, allowUntriaged string) error {
	return landTask(dir, task, commit, note, leadImplemented, reason, exception, session, allowUntriaged, nil)
}

// landAdvance moves the integration branch for a landing whose commit is
// not known yet (the land queue's fast-forward, #345 review). landTask calls
// it under the dispatch and feedback locks, after every landing rule has
// passed and before anything is appended; it returns the landed commit and
// an undo that restores the branch should the append fail.
type landAdvance func() (commit string, undo func() error, err error)

// landTask is LandTaskWithException with an optional advance: when advance
// is set, commit is ignored and the landing records the commit advance
// returns, so no rule can refuse a landing after the branch has moved.
func landTask(dir, task, commit, note string, leadImplemented bool, reason, exception, session, allowUntriaged string, advance landAdvance) error {
	return landTaskGroup(dir, task, commit, note, leadImplemented, reason, exception, session, allowUntriaged, advance, "")
}

// landTaskGroup is landTask whose landed event carries group (GroupTask of
// the group the task lands under, issue #775), or no group when "", and
// session (the lead session recording the landing, or "" when none).
func landTaskGroup(dir, task, commit, note string, leadImplemented bool, reason, exception, session, allowUntriaged string, advance landAdvance, group string) error {
	if dir == "" {
		dir = "."
	}
	if advance == nil && !CommitOK(commit) {
		return fmt.Errorf("commit %q is not 7 to 40 hex characters", commit)
	}
	// The dispatch lock: the log is read, T5/T4 are checked and the excepted
	// and landed events are appended under .flywheel/dispatch.lock — the same
	// lock Run and RecordAmended take — so two concurrent landings can never
	// both pass the already-landed check, and nothing lands between an
	// exception and the landing it permits.
	release, err := acquireRepoLock(dir, "dispatch.lock", defaultRepoLockTimings())
	if err != nil {
		return err
	}
	defer release()
	// The feedback lock too, so T9 decides from a ledger no learning can
	// change mid-decision (a learning appended between the read and the
	// append would otherwise make the refusal, or the recorded override,
	// stale). Lock order: dispatch.lock, then feedback.lock — no code path
	// takes them the other way round (feedback writers never take the
	// dispatch lock, and a mixed log --json batch takes them one after the
	// other, never nested).
	releaseFeedback, err := acquireFeedbackLock(dir)
	if err != nil {
		return err
	}
	defer releaseFeedback()
	events, err := ReadEvents(dir)
	if err != nil {
		return err
	}
	// The effective landed commit: a land_corrected event supersedes the
	// landed one (issue #673), so re-landing the corrected commit is a no-op.
	landed, _, _ := landedCommit(events, task)
	if landed != "" {
		if advance == nil && landed == commit {
			return fmt.Errorf("%s already landed %s: %w", task, commit, ErrAlreadyLanded)
		}
		return &RuleRefusal{Rule: "T5", Fix: fmt.Sprintf("task %s already landed with commit %s; refusing to re-land with %s", task, landed, commit)}
	}
	status := ""
	for _, t := range Derive(events).Tasks {
		if t.ID == task {
			status = t.Status
			break
		}
	}

	// T7 (opt-in): the unit's worker line must have a conforming audit and
	// no open nonconformance. Decided here, under the dispatch lock that
	// AuditTask also takes to append, so no audit can slip in between this
	// read and the landing (#317 review).
	cfg, _, err := LoadConfig(dir)
	if err != nil {
		return err
	}
	var t7 *RuleRefusal
	if cfg.Audit != nil && cfg.Audit.FirstArticle {
		t7 = T7Refusal(events, task)
	}

	if exception == "" {
		// Normal landing: a recorded session must be the lead's, not a worker's
		// (rule T4), then require passed status and T7 audit gating
		if session != "" && workerSessions(events, task)[session] {
			return &RuleRefusal{Rule: "T4", Fix: fmt.Sprintf("session %q is a worker session for %s; a landing is recorded by the lead", session, task)}
		}
		if status != "passed" {
			return &RuleRefusal{Rule: "T5", Fix: fmt.Sprintf("task %s is not passed (status %q); land only after a passing inspection: flywheel inspect %s --verdict pass --session <session>", task, status, task)}
		}
		if t7 != nil {
			return t7
		}
		// stacked (issue #414): a unit whose base landed as a squash still
		// carries the pre-squash commits; it must be rebased first. An
		// exception landing may override it.
		if base, landedAs, baseTask, ok := SquashedBase(dir, events, task); ok {
			return &RuleRefusal{Rule: "stacked", Fix: stackedFix(task, base, landedAs, baseTask)}
		}
		// group (issue #420): a cross-unit defect the group review found
		// blocks the unit it was routed to, and every unit of its goal.
		if r := groupRefusal(events, task); r != nil {
			return r
		}
	} else {
		// Exception landing: covers a task that is not passed (T5), or a
		// passed task T7 refuses (#317 review).
		if status == "" {
			return &RuleRefusal{Rule: "T5", Fix: fmt.Sprintf("task %s has no events; an exception only covers a task in the ledger", task)}
		}
		if session == "" {
			return fmt.Errorf("an exception requires a session")
		}
		if status == "passed" && t7 == nil {
			return &RuleRefusal{Rule: "T5", Fix: fmt.Sprintf("task %s is passed; land it without --exception", task)}
		}
		workers := workerSessions(events, task)
		if workers[session] {
			return &RuleRefusal{Rule: "T4", Fix: fmt.Sprintf("session %q is a worker session for %s; an exception must come from the lead", session, task)}
		}
	}

	// T9: check untriaged signals on this task
	var mine []SignalView
	for _, s := range UntriagedSignals(events) {
		if s.Task == task {
			mine = append(mine, s)
		}
	}
	if len(mine) > 0 && allowUntriaged == "" {
		return &RuleRefusal{Rule: "T9", Fix: fmt.Sprintf("task %s has %d untriaged signal(s) (%s); triage them with flywheel feedback add --task %s ... --signals <signal>, or land with --allow-untriaged <reason>", task, len(mine), signalNames(mine), task)}
	}
	if len(mine) == 0 && allowUntriaged != "" {
		return &RuleRefusal{Rule: "T9", Fix: fmt.Sprintf("task %s has no untriaged signals; land it without --allow-untriaged", task)}
	}

	// The commit must exist, be on the integration branch and touch the
	// unit's files (issue #673). The land queue's advance is exempt: it makes
	// the commit from the unit's own branch, so there is nothing to check.
	if advance == nil {
		if err := verifyLandCommit(dir, task, commit, events); err != nil {
			return err
		}
	}

	var undo func() error
	if advance != nil {
		if commit, undo, err = advance(); err != nil {
			return err
		}
	}

	if leadImplemented {
		suffix := "lead-implemented: " + reason
		if note != "" {
			note = note + "; " + suffix
		} else {
			note = suffix
		}
	}

	// Resolve the tree of the commit being landed with the same
	// normalisation treeHash applies to a worktree — flywheel's own
	// bookkeeping (.flywheel/ and flywheel.md) removed — so the landed tree
	// equals the tree a validate pass inspected for the same content. It is
	// computed in a throwaway index seeded from the commit; the shared index
	// is never touched. A commit that is not in this repository cannot
	// resolve; the landed event then records an empty tree rather than
	// failing (on that or any other landedTree error), because landing must
	// not become refusable for a reporting field.
	tree, _ := landedTree(dir, commit)

	// Prefix the landed note with exception if provided
	if exception != "" {
		suffix := "exception: " + exception
		if note != "" {
			note = note + "; " + suffix
		} else {
			note = suffix
		}
	}

	// An exception, allow_untriaged, and the landing it permits are appended in one write
	// (AppendEvents): a failure can never leave events without their
	// landing for a later landing to reuse.
	batch := []Event{{Task: task, Kind: "landed", Commit: commit, Tree: tree, Note: note, LeadImplemented: leadImplemented, Group: group, Session: session}}
	if len(mine) > 0 && allowUntriaged != "" {
		batch = append([]Event{{Task: task, Kind: "allow_untriaged", Commit: commit, Note: allowUntriaged, Signals: signalList(mine)}}, batch...)
	}
	if exception != "" {
		excReason := "status " + status
		if status == "passed" && t7 != nil {
			excReason = "status passed; T7 refused"
		}
		batch = append([]Event{{Task: task, Kind: "excepted", Commit: commit, Session: session, Note: exception, Reason: excReason}}, batch...)
	}
	if err := AppendEvents(dir, batch); err != nil {
		if undo != nil {
			if uerr := undo(); uerr != nil {
				return fmt.Errorf("append landed for %s: %w (and restoring the branch failed: %v)", task, err, uerr)
			}
		}
		return fmt.Errorf("append landed for %s: %w", task, err)
	}
	if _, err := WriteState(dir); err != nil {
		return fmt.Errorf("refresh state for %s: %w", task, err)
	}
	return nil
}

// LandTask records a landed event for task after enforcing T5 and T9: only a task
// whose derived status is passed may land, and an already-landed task may only
// repeat its recorded commit. T9 enforces that untriaged signals must be explicitly
// recorded via --allow-untriaged with a reason, or the landing is refused (exit 6).
// On success the landed event is appended and the derived state refreshed.
//
// When leadImplemented is set, the landing is recorded as lead-implemented
// (the flag on the landed event) and the reason is put in the event's note,
// prefixed "lead-implemented: "; an operator-supplied note, when present, is
// kept first and the reason appended after "; " (issue #198).
func LandTask(dir, task, commit, note string, leadImplemented bool, reason string) error {
	return LandTaskWithException(dir, task, commit, note, leadImplemented, reason, "", "", "")
}

// groupRefusal refuses a landing (rule group, issue #420) while an open
// blocking integration finding (openIntegrationFindings) is on the task, or
// on its goal's group task group:<goal> when it was planned under a goal.
func groupRefusal(events []Event, task string) *RuleRefusal {
	owners := []string{task}
	if goal := taskGoal(events, task); goal != "" {
		owners = append(owners, GroupTask(goal))
	}
	var open []string
	for _, owner := range owners {
		for _, f := range openIntegrationFindings(events, owner) {
			open = append(open, fmt.Sprintf("%s on %s (%s:%d)", f.Finding, owner, f.Path, f.LineNo))
		}
	}
	if len(open) == 0 {
		return nil
	}
	return &RuleRefusal{Rule: "group", Fix: fmt.Sprintf("task %s has %d open blocking integration finding(s): %s; correct them and re-run flywheel review --group, or dismiss one with flywheel review <task> --dismiss <id> --session <lead> --note <why>", task, len(open), strings.Join(open, ", "))}
}

// signalNames returns a human-readable list of untriaged signals in comma-separated
// format: "<attempt> <signal>, <attempt> <signal>, ...".
func signalNames(sigs []SignalView) string {
	var parts []string
	for _, s := range sigs {
		parts = append(parts, s.Attempt+" "+s.Signal)
	}
	return strings.Join(parts, ", ")
}

// signalList returns the condition names from signals, in order, without duplicates.
func signalList(sigs []SignalView) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range sigs {
		if !seen[s.Signal] {
			seen[s.Signal] = true
			out = append(out, s.Signal)
		}
	}
	return out
}

// landedTree returns the tree id of commit with flywheel's own bookkeeping
// (.flywheel/ and flywheel.md) removed, mirroring treeHash's normalisation so
// the landed tree is comparable with the tree a validate pass measured. It is
// computed in a temporary GIT_INDEX_FILE, the way treeHash creates and
// disposes of it: git read-tree the commit, git rm --cached the bookkeeping,
// git write-tree; the shared git index is never touched. A commit that does
// not resolve in this repository returns errCommitNotFound (wrapped); any
// other failure returns an error naming the step and carrying git's own
// message (issue #907), so a broken step is never reported as a missing
// commit.
func landedTree(dir, commit string) (string, error) {
	tmp, err := os.CreateTemp("", "fw-index-*")
	if err != nil {
		return "", fmt.Errorf("temporary index for commit %s: %w", commit, err)
	}
	idx := tmp.Name()
	tmp.Close()
	os.Remove(idx)
	defer os.Remove(idx)
	if _, err := gitRun(dir, idx, []string{"read-tree", commit}); err != nil {
		// Only a failed read-tree asks whether the commit resolves, so a
		// landing that succeeds spends no extra git process on it (Ship's
		// git-process budget).
		if _, cerr := gitRead(dir, []string{"cat-file", "-e", commit + "^{commit}"}); cerr != nil {
			return "", fmt.Errorf("%w: %s", errCommitNotFound, commit)
		}
		return "", fmt.Errorf("read-tree %s: %w", commit, err)
	}
	if _, err := gitRun(dir, idx, []string{"rm", "-r", "-f", "--cached", "--ignore-unmatch", "--", ".flywheel", "flywheel.md"}); err != nil {
		return "", fmt.Errorf("rm --cached of the bookkeeping in commit %s: %w", commit, err)
	}
	out, err := gitRun(dir, idx, []string{"write-tree"})
	if err != nil {
		return "", fmt.Errorf("write-tree of commit %s: %w", commit, err)
	}
	return strings.TrimSpace(out), nil
}

// errCommitNotFound is landedTree's error for a commit that does not resolve
// in the repository (issue #907).
var errCommitNotFound = errors.New("commit not found")
