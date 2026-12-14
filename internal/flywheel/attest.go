package flywheel

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Attest records gate readings measured outside flywheel (issue #367): a
// named external run — CI on the unit's PR, say — measured commit, and every
// gate passed there. It appends, in one write, a passing validated event per
// gate and live gate of the unit's effective header and a clean owns_checked,
// each on the commit's tree (landedTree's normalisation) with Source
// "external", the evidence, the commit and the attesting session, so a later
// `flywheel inspect --commit` passes T3 on exactly that tree.
//
// An attestation vouches for the unit's own change only: it is refused (T3)
// when the commit changed any path outside the header's owns against its
// first parent. It must come from the lead (T4: a worker session of the task
// is refused), the task must have a dispatched attempt (T5), and the commit
// must be in this repository. It returns the attested tree.
func Attest(dir, task, commit, evidence, session string) (string, error) {
	return AttestScoped(dir, task, commit, evidence, session, nil)
}

// AttestScoped is Attest for a commit that holds several units' changes (a
// squash merge of a multi-unit PR, issue #831): when scope is non-nil, a
// changed path outside the unit's owns is allowed if it is inside the owns of
// another task named in scope, and still refused (T3) when no listed unit owns
// it. A path no listed unit owns is still allowed when the lead claimed it
// as its own edit in the unit's workdir before the commit (leadEditBefore,
// epic #960), recorded in the owns_checked event's Attributed. With a nil
// scope it is exactly Attest.
func AttestScoped(dir, task, commit, evidence, session string, scope []string) (string, error) {
	if dir == "" {
		dir = "."
	}
	if evidence == "" {
		return "", fmt.Errorf("attest %s: --evidence is required (the URL or reference of the run that measured the commit)", task)
	}
	if !CommitOK(commit) {
		return "", fmt.Errorf("attest %s: commit %q is not 7 to 40 hex characters", task, commit)
	}
	if session == "" {
		return "", &RuleRefusal{Rule: "T4", Fix: fmt.Sprintf("an attestation for %s requires the lead's --session", task)}
	}
	release, err := acquireRepoLock(dir, "dispatch.lock", defaultRepoLockTimings())
	if err != nil {
		return "", err
	}
	defer release()
	events, err := ReadEvents(dir)
	if err != nil {
		return "", err
	}
	if workerSessions(events, task)[session] {
		return "", &RuleRefusal{Rule: "T4", Fix: fmt.Sprintf("session %q is a worker session for %s; an attestation must come from the lead", session, task)}
	}
	_, attempt, _ := latestBaseBriefAndAttempt(events, task)
	if attempt == "" {
		return "", &RuleRefusal{Rule: "T5", Fix: fmt.Sprintf("task %s has no dispatched attempt; only a dispatched unit's readings can be attested", task)}
	}
	header, _, err := AttemptBrief(dir, events, task)
	if err != nil {
		return "", fmt.Errorf("attest %s: %w", task, err)
	}
	tree, err := landedTree(dir, commit)
	if errors.Is(err, errCommitNotFound) {
		return "", fmt.Errorf("attest %s: commit %s is not in the repository at %s", task, commit, dir)
	}
	if err != nil {
		return "", fmt.Errorf("attest %s: tree of commit %s: %w", task, commit, err)
	}
	out, err := gitRead(dir, []string{"diff", "--name-only", commit + "^", commit})
	if err != nil {
		return "", fmt.Errorf("attest %s: list the paths commit %s changed: %w", task, commit, err)
	}
	// The owns of the other units in scope: a path one of them owns is that
	// unit's change, vouched for by its own attestation.
	var others [][]string
	for _, other := range scope {
		if other == task {
			continue
		}
		if h, _, err := AttemptBrief(dir, events, other); err == nil {
			others = append(others, h.Owns)
		}
	}
	// attest.lead_paths are the lead's own tracking files (issue #895): skipped
	// like .flywheel/.
	cfg, _, err := LoadConfig(dir)
	if err != nil {
		return "", fmt.Errorf("attest %s: %w", task, err)
	}
	var outside []string
	for _, line := range strings.Split(out, "\n") {
		p := strings.TrimSpace(line)
		if p == "" || p == "flywheel.md" || strings.HasPrefix(p, ".flywheel/") || cfg.attestLeadPath(p) {
			continue
		}
		if ownsContains(header.Owns, p) {
			continue
		}
		owned := false
		for _, owns := range others {
			if ownsContains(owns, p) {
				owned = true
				break
			}
		}
		if !owned {
			outside = append(outside, p)
		}
	}
	// A path outside every owns may still be the lead's own edit, claimed
	// before the commit (epic #960); accepted paths are recorded as Attributed.
	var accepted []string
	if len(outside) > 0 {
		committed := committerTime(dir, commit)
		var still []string
		for _, p := range outside {
			if session := leadEditBefore(events, task, p, committed); session != "" {
				accepted = append(accepted, p+" -> lead "+session)
			} else {
				still = append(still, p)
			}
		}
		outside = still
	}
	sort.Strings(accepted)
	if len(outside) > 0 {
		return "", &RuleRefusal{Rule: "T3", Fix: fmt.Sprintf("commit %s changed paths outside %s's owns (%s); an attestation vouches for the unit's own change only; a lead-maintained file goes in .flywheel/config.json attest.lead_paths; a lead's own edit is accepted once claimed with flywheel claim-edit --worktree <the unit's workdir> --paths <p> --session <lead> before the merge", commit, task, strings.Join(outside, ", "))}
	}

	reading := func(gate, command string) Event {
		return Event{
			Task: task, Kind: "validated", Attempt: attempt, Gate: gate, Command: command,
			Tree: tree, Commit: commit, RC: new(int), Session: session,
			Source: "external", Evidence: evidence, Persona: "supervisor",
		}
	}
	var batch []Event
	for i, g := range header.Gates {
		batch = append(batch, reading(fmt.Sprintf("%d", i+1), g))
	}
	for i, g := range header.LiveGates {
		batch = append(batch, reading(fmt.Sprintf("live%d", i+1), g))
	}
	batch = append(batch, Event{
		Task: task, Kind: "owns_checked", Attempt: attempt, Tree: tree, Commit: commit,
		Session: session, Source: "external", Evidence: evidence, Persona: "supervisor",
		Attributed: accepted,
	})
	if err := AppendEvents(dir, batch); err != nil {
		return "", fmt.Errorf("append attestation for %s: %w", task, err)
	}
	if _, err := WriteState(dir); err != nil {
		return "", fmt.Errorf("refresh state for %s: %w", task, err)
	}
	return tree, nil
}

// committerTime returns the committer time of commit (git's %cI), or the zero
// time when it cannot be read or parsed: no lead claim then qualifies.
func committerTime(dir, commit string) time.Time {
	out, err := gitRead(dir, []string{"log", "-1", "--format=%cI", commit})
	if err != nil {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(out))
	if err != nil {
		return time.Time{}
	}
	return t
}

// leadEditBefore returns the session of the lead_edit event that claims path p
// for task before the time before, or "" when none does (epic #960). A claim
// qualifies when its Owns contain p, its Workdir names task's recorded workdir
// (recordedWorkdir, compared as cleaned paths), its session is set and is not
// a worker session of task, and its TS is strictly before before. No content
// hash is compared: the merge commit is the evidence. The last claim wins.
func leadEditBefore(events []Event, task, p string, before time.Time) string {
	workdir := recordedWorkdir(events, task)
	if workdir == "" {
		return ""
	}
	want := filepath.Clean(filepath.FromSlash(workdir))
	workers := workerSessions(events, task)
	sess := ""
	for _, e := range events {
		if e.Kind != "lead_edit" || e.Workdir == "" || e.Session == "" || !ownsContains(e.Owns, p) {
			continue
		}
		if !isPathEqual(filepath.Clean(filepath.FromSlash(e.Workdir)), want) || workers[e.Session] {
			continue
		}
		t, err := time.Parse(time.RFC3339, e.TS)
		if err != nil || !t.Before(before) {
			continue
		}
		sess = e.Session
	}
	return sess
}
