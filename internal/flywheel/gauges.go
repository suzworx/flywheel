package flywheel

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// ValidateOptions configures one validation pass.
type ValidateOptions struct {
	Dir     string // flywheel root; default "."
	Workdir string // git working tree the gates run in; default Dir
	// Carry lists repo-relative paths (from the repeatable --carry flag)
	// copied from Dir into Workdir before the gates run, satisfying the
	// brief's declared needs-state: paths in an isolated Workdir (#136).
	Carry []string
	// Live runs the brief's declared live-gate: lines too, after the
	// ordinary gates: the lead's verification pass, never a worker's own
	// mocked run (issue #152).
	Live bool
	// resourceTimings, when non-nil, adjusts each resource lock's timings
	// before it is taken (issue #697): tests inject the clock, the sleep and
	// the poll hook through it, so no test sleeps for real.
	resourceTimings func(*repoLockTimings)
}

// GateOut reports one gate run.
type GateOut struct {
	Gate        string
	Command     string
	RC          int
	DurationMS  int64
	LogPath     string
	HostBlocked bool
	// Inconclusive is true when the gate failed for a reason attributable
	// entirely to a changed path outside the unit's owns (issue #162): another
	// unit's half-written file, not this unit's own work.
	Inconclusive bool
	// Note carries the persistent-host-block message when HostBlocked is true
	// because the rerun was blocked too, or the "blocked by <paths>" message
	// when Inconclusive is true, or the "masked: ..." message when Masked is
	// true; empty otherwise.
	Note string
	// Masked is true when the gate's own status was 0 (its filter's) while an
	// earlier stage of its last pipeline failed (issue #704); RC then carries
	// that stage's status.
	Masked bool
	// Live is true for a live-gate: entry (issue #152), false for an
	// ordinary gate: entry.
	Live bool
	// VsBase is a vs-base gate's comparison against the unit's base (issue
	// #788); RC is 0 and Note says so when it passed on it.
	VsBase *VsBaseReading
}

// FileShape reports one changed file's measured shape: its repo-relative path,
// its line count and, for Markdown files only, the number of ATX heading lines
// (a line whose first non-space characters are one to six '#' followed by a
// space). It is a reading, not a gate: a short file is a fact the lead can see
// at a glance, never an error (issue #130). Headings is omitted from JSON when
// zero.
type FileShape struct {
	Path     string `json:"path"`
	Lines    int    `json:"lines"`
	Headings int    `json:"headings,omitempty"`
}

// GaugeResult reports a full validation pass: the tree hash, one entry per
// gate, and the paths found outside owns.
type GaugeResult struct {
	Tree       string
	Attempt    string
	BriefPaths []string // the base brief, then a delta when the attempt has one
	Gates      []GateOut
	Outside    []string
	// Churn labels, by path, each bare Outside path whose change from the
	// dispatch base is "line endings only" or "whitespace only" (issue #647):
	// a hint for the lead to restore it, never an excuse — OwnsOK still counts
	// it.
	Churn map[string]string
	// ChurnBase is the dispatch base Churn was measured against, the commit to
	// restore the labelled paths from; set only when Churn is.
	ChurnBase string
	// Attributed lists, sorted, "<path> -> <task>" entries for every changed
	// path that sits outside this task's owns but inside another task's owns
	// while that task is in flight (issue #117), and, for a changed path in
	// another worktree that an in-flight task there owns,
	// "<worktree path>: <path> -> <task>" (issue #200): the lead's
	// stray-file review can skip it, but it never counts toward OwnsOK's
	// outside set. A path no in-flight task owns but a lead_edit event covers
	// is attributed "<path> -> lead <session>" instead (issue #228), and the
	// claim covers it only while the path's content still hashes to the value
	// the claim recorded (issue #258).
	Attributed []string
	// Ignored lists, sorted, owned paths git ignores, so they can never be
	// committed (issue #363): an explicitly owned one fails the owns check,
	// one merely under an owned directory (build output, for instance) is a
	// warning.
	Ignored []string
	// Files lists the measured shape of every changed path inside the unit's
	// owns, sorted by path; paths outside owns and flywheel's own bookkeeping
	// are never measured (issue #130). A reading, never a gate.
	Files   []FileShape
	GatesOK bool
	OwnsOK  bool
	// LiveDeclared is how many live-gate: lines the brief declared, set
	// whether or not this pass ran them (issue #152).
	LiveDeclared int
	// LiveRun is true when this pass ran the declared live gates (Live was
	// set on ValidateOptions).
	LiveRun bool
	// Refused carries the needs-state refusal message (issue #136) when
	// validation stopped before running any gate because a brief-declared
	// needs-state: path was neither present in an isolated Workdir nor
	// carried; Gates, Outside and Attributed are all empty in that case.
	Refused string
	// GatesUnrun copies the attempt's latest finished event's gates_unrun:
	// the gate ids the worker never ran itself (issue #365). A reading, never
	// a gate.
	GatesUnrun []string
	// GatesStale copies the same event's gates_stale: the gate ids the worker
	// did not rerun after its last write (issue #948). A reading, never a gate.
	GatesStale []string
	// SkillsNotLoaded are the skills the unit's claude dispatch named that
	// its stream never loaded (skillsNotLoaded, issue #695), set only when
	// skills.require_loaded is on. Not part of OK(): flywheel validate exits
	// 5 on it, and inspect refuses a pass with rule skills-not-loaded.
	SkillsNotLoaded []string `json:"skills_not_loaded,omitempty"`
	// Stacked is the warning, also the owns_checked note, when the unit's
	// base landed on main as a squash (issue #414): "base <sha7> (unit <T>)
	// was squash-merged as <sha7>; run: flywheel rebase <task>". A reading,
	// never a gate: the owns check still runs.
	Stacked string
	// BaseDrift is set when the unit's branch forks from a newer integration
	// commit than its recorded base, i.e. it was rebased outside flywheel
	// (issue #672): "recorded <sha7>, branch forks from <sha7>; record it:
	// flywheel log --task <task> --kind rebased --base <fork>". A reading,
	// never a gate: OwnsOK and the measured paths do not change.
	BaseDrift string `json:"base_drift,omitempty"`
	// Markers lists, sorted, "<path>:<line>" for every git conflict marker
	// line in a changed path, owned or not (conflictMarkers, issue #698): any
	// fails the pass, and the owns_checked event records them.
	Markers []string
	// Dropped lists, sorted, "<path>: <line>" for every line the integration
	// commits the branch merged (unit base..fork) added to a changed owned file
	// that the tree no longer holds (droppedUpstream, issue #770): any fails
	// the pass, and the owns_checked event records them.
	Dropped []string `json:"dropped,omitempty"`
	// FixLines lists, sorted, "<path>: <n> line(s) from fix <sha12> <subject>"
	// for lines of changed owned files that an earlier fix commit added and the
	// unit removed (removedFixLines, issue #940). A reading, never a gate: OK(),
	// the exit code and inspect do not change, so a deliberate removal lands.
	FixLines []string `json:"fix_lines,omitempty"`
	// Pending is set when integration commits the branch has not merged yet
	// (fork..integration ref) touch owned files (pendingUpstream, issue #770):
	// "<n> integration commit(s) since the unit's base touch owned files ...:
	// merge <ref> before landing". A reading, never a gate.
	Pending string `json:"pending,omitempty"`
	// Staged lists the files the brief's stage: lines copied before the gates
	// (applyStage, issue #781); the owns_checked event records them.
	Staged []StagedFile `json:"staged,omitempty"`
	// StagingLeft lists the From paths of this pass's staged files, still in
	// the tree (issue #781): flywheel unstage removes them before landing. A
	// reading, never a failure.
	StagingLeft []string `json:"staging_left,omitempty"`
}

// baseDrift is GaugeResult.BaseDrift for task in wd measured against the
// integration ref (integrationRef, resolved once by the caller), or "" when
// ref is "" or the branch forks at recorded.
func baseDrift(wd, task, recorded, ref string) string {
	if ref == "" || recorded == "" {
		return ""
	}
	mb, drifted := effectiveBase(wd, recorded, ref)
	if !drifted {
		return ""
	}
	return fmt.Sprintf("recorded %s, branch forks from %s; record it: flywheel log --task %s --kind rebased --base %s", short7(recorded), short7(mb), task, mb)
}

// OK reports whether the whole pass succeeds: every gate passed and nothing
// sits outside owns, no changed file holds a conflict marker, and no merged
// integration line was dropped.
func (r GaugeResult) OK() bool {
	return r.Refused == "" && r.GatesOK && r.OwnsOK && len(r.Markers) == 0 && len(r.Dropped) == 0
}

// attemptGateReadings returns the GatesUnrun and GatesStale of the latest
// finished event of task's attempt in events, or nil when there is none
// (issues #365, #948).
func attemptGateReadings(events []Event, task, attempt string) (unrun, stale []string) {
	for _, e := range events {
		if e.Task == task && e.Kind == "finished" && e.Attempt == attempt {
			unrun, stale = e.GatesUnrun, e.GatesStale
		}
	}
	return unrun, stale
}

// hostBlocked is the Windows Smart App Control message that intermittently
// blocks a freshly built unsigned binary. It is a host problem, not a code
// failure; the gate is rerun once before giving up.
const hostBlocked = "An Application Control policy has blocked this file"

// hostBlockNote builds the note recorded on a validated event and printed by
// `flywheel validate` when a gate's rerun is blocked too: naming the file
// Smart App Control rejected (empty when the output does not parse) and
// pointing at the compile-then-run gate form or CI, never the security
// setting, because rerunning again cannot help.
func hostBlockNote(out []byte) string {
	return "persistent host block: " + parseBlockedFile(out) +
		"; compile then run (go test -c -o <dir>/x.test.exe <pkg> && <dir>/x.test.exe) or run the gate in CI"
}

// parseBlockedFile extracts the path named in a host-block message: the text
// between "fork/exec " and ": An Application Control policy has blocked this
// file" (first occurrence). Empty when it does not parse.
func parseBlockedFile(out []byte) string {
	s := string(out)
	start := strings.Index(s, "fork/exec ")
	if start < 0 {
		return ""
	}
	start += len("fork/exec ")
	suffix := ": " + hostBlocked
	end := strings.Index(s[start:], suffix)
	if end < 0 {
		return ""
	}
	return s[start : start+end]
}

// ValidateTask loads the task's planned brief, hashes the exact tree with a
// throwaway git index, runs each declared gate with bash (cmd /C on Windows,
// sh elsewhere), records one validated event per gate, checks the owns
// boundary, and records an owns_checked event. The shared git index and
// working tree are never touched.
func ValidateTask(dir, task string, o ValidateOptions) (GaugeResult, error) {
	if o.Dir == "" {
		o.Dir = "."
	}
	events, err := ReadEvents(o.Dir)
	if err != nil {
		return GaugeResult{}, err
	}
	wd := o.Workdir
	if wd == "" {
		if recorded := recordedWorkdir(events, task); recorded != "" {
			wd = recorded
		} else {
			wd = o.Dir
		}
	}
	// A relative --workdir names a place against the process's current
	// directory; normalise it (and the comparison against dir) to absolute form
	// so the "differs from dir" test below and the recorded provenance both
	// stay true when the ledger is read from elsewhere (issue #244).
	wd = absPath(wd)
	header, briefPaths, err := AttemptBrief(o.Dir, events, task)
	if err != nil {
		return GaugeResult{}, err
	}
	// Needs-env (issue #534): a variable the effective brief names that is
	// unset or empty refuses before any gate runs or evidence is written.
	if r := needsEnvRefusal(header.NeedsEnv); r != nil {
		return GaugeResult{}, r
	}
	// Stage (issue #781): an invalid stage: line refuses before any gate.
	if r := stageRefusal(header); r != nil {
		return GaugeResult{}, r
	}
	// Full suite (issue #652): with lint.full_suite_required set, an effective
	// brief (re-planned after dispatch, say) whose gates miss a full-suite want
	// refuses as run does. An unreadable config skips this check.
	cfg, _, cfgErr := LoadConfig(o.Dir)
	if cfgErr == nil {
		if r := fullSuiteRefusal(o.Dir, cfg.Lint, header.Kind, header.Gates, header.Owns); r != nil {
			return GaugeResult{}, r
		}
		// Required gates (issue #751): refuse as run does.
		if r := requiredGatesRefusal(cfg.Lint, header.Gates, header.Owns); r != nil {
			return GaugeResult{}, r
		}
		// Required live gates (issue #845): refuse as run does, with or
		// without --live.
		if r := requiredLiveGatesRefusal(cfg.Lint, header.LiveGates, header.Owns); r != nil {
			return GaugeResult{}, r
		}
		// Required observes (issue #848): refuse as run does.
		if r := requiredObservesRefusal(cfg.Lint, header.Observes, header.Owns); r != nil {
			return GaugeResult{}, r
		}
		// Owns companions (issue #785): refuse as run does.
		if r := ownsCompanionsRefusal(cfg.Lint, header.Owns); r != nil {
			return GaugeResult{}, r
		}
	}
	if len(header.Gates) == 0 {
		return GaugeResult{}, fmt.Errorf("brief %s declares no gate: lines; add a `gate:` line to the brief header", briefPaths[0])
	}
	attempt := ""
	for _, e := range events {
		if e.Task == task && e.Attempt != "" {
			attempt = e.Attempt
		}
	}
	if attempt == "" {
		attempt = "r1"
	}
	// An isolated Workdir does not hold machine state outside the repo (a
	// database, a local stack, git-ignored env files); with no --workdir the
	// tree is the repo and needs-state: is satisfied by definition (#136).
	if !samePath(wd, o.Dir) {
		if err := carryPaths(o.Dir, wd, o.Carry); err != nil {
			return GaugeResult{}, err
		}
		// Needs-state "(install)" (issue #769): a lockfile that moved since the
		// last install (a merge, a rebase, the worker's own dependency change)
		// re-runs it before the first gate, so no gate runs on stale
		// dependencies; a failed install refuses before any gate.
		if len(header.NeedsStateInstall) > 0 {
			timeout, terr := cfg.SetupTimeoutDuration()
			if cfgErr != nil || terr != nil {
				timeout, _ = Config{}.SetupTimeoutDuration()
			}
			install, note, ierr := installNeedsState(o.Dir, wd, task, header.NeedsStateInstall, timeout)
			if !strings.HasPrefix(install, "up to date (") {
				const why = "validate: lockfile changed since the last install"
				ev := Event{Task: task, Kind: "worktree_setup", Attempt: attempt, Installed: header.NeedsStateInstall, Install: install, Note: why}
				if ierr != nil {
					ev.Note = why + "\n" + clipSetupNote(note)
				}
				if err := AppendEvent(o.Dir, ev); err != nil {
					return GaugeResult{}, err
				}
				if ierr != nil {
					return GaugeResult{}, ierr
				}
			}
		}
		if refusal := missingNeedsState(wd, header.NeedsState); refusal != "" {
			return GaugeResult{Refused: refusal}, nil
		}
		// Module resolution (issue #829): before any gate, re-check that the
		// tree (a run --worktree unit's recorded workdir included) resolves its
		// own node_modules, not the main checkout's; a refusal under
		// worktree.strict_links runs no gate.
		if err := validateModules(o.Dir, wd, task, attempt, cfg); err != nil {
			return GaugeResult{}, err
		}
	}
	// Stage (issue #781): copy each staged file to its destination before the
	// tree is hashed, so the reading's tree holds the applied destinations,
	// and treat a destination as owned through its owned staged source.
	staged, err := applyStage(wd, header.Stage)
	if err != nil {
		return GaugeResult{}, err
	}
	if len(staged) > 0 {
		if err := AppendEvent(o.Dir, Event{Task: task, Kind: "staged", Attempt: attempt, Staged: staged, Workdir: workdirField(wd, o.Dir)}); err != nil {
			return GaugeResult{}, err
		}
	}
	// A destination stays owned through the files earlier passes staged and
	// flywheel unstage recorded, after its staging copy is gone.
	owns := measuredOwns(header.Owns, staged, events, task)
	tree, err := treeHash(wd)
	if err != nil {
		return GaugeResult{}, err
	}
	evDir := filepath.Join(o.Dir, ".flywheel", "evidence", task, attempt)
	if err := os.MkdirAll(evDir, 0o755); err != nil {
		return GaugeResult{}, fmt.Errorf("create %s: %w", evDir, err)
	}

	var res GaugeResult
	res.Tree = tree
	res.Attempt = attempt
	res.BriefPaths = briefPaths
	res.GatesOK = true
	res.GatesUnrun, res.GatesStale = attemptGateReadings(events, task, attempt)
	res.Staged = staged
	for _, f := range staged {
		res.StagingLeft = append(res.StagingLeft, f.From)
	}
	// An unreadable config leaves cfg zero, which keeps the check on.
	if cfg.SkillsRequireLoaded() {
		res.SkillsNotLoaded, _ = skillsNotLoaded(events, task)
	}
	// one owner lookup per pass, from the pass's snapshot, never per gate
	// (issue #365).
	owner := pathOwners(o.Dir, events, task)
	// the host gate lock's wait budget (issue #411); an unreadable config
	// keeps the 30m default rather than failing the pass.
	quietWait, _ := Limits{}.QuietWaitDuration()
	if cfgErr == nil {
		if d, derr := cfg.Limits.QuietWaitDuration(); derr == nil && d > 0 {
			quietWait = d
		}
	}

	// every gate sees the unit's base as FLYWHEEL_BASE (issue #470): the
	// attempt commit has already moved HEAD past the unit's work.
	base := UnitBase(events, task)
	// a lead-built unit (lead-declared) has no dispatched base: use its planned one.
	if base == "" && leadBuilt(events, task) {
		base = leadBuiltBase(events, task)
	}
	// a vs-base gate (issue #788) carries the brief's fail-match and
	// needs-state into its base worktree; nil for any other gate. It compares
	// against leadBuiltBase: a lead-built unit has no dispatched base, only
	// the base it was planned on (issue #798).
	vsBase := leadBuiltBase(events, task)
	vsSpec := func(marked []int, n int) *vsBaseSpec {
		if !isQuiet(marked, n) {
			return nil
		}
		timeout, terr := cfg.SetupTimeoutDuration()
		if cfgErr != nil || terr != nil {
			timeout, _ = Config{}.SetupTimeoutDuration()
		}
		return &vsBaseSpec{Base: vsBase, FailMatch: header.FailMatch, Links: header.NeedsStateLink, Copies: header.NeedsStateCopy,
			Installs: header.NeedsStateInstall, SetupTimeout: timeout}
	}
	// the resource lock directory (issue #697), resolved with one git call by
	// the first gate that holds a resource lock, never without a resources:
	// line.
	lockDir := ""
	for i, gate := range header.Gates {
		n := strconv.Itoa(i + 1)
		// HEAD is resolved per reading, not hoisted above the loop: a gate can
		// take minutes and another process can move HEAD meanwhile, so
		// resolving once per pass would record a history position no reading
		// was taken at (issue #240).
		commit := headCommit(wd)
		holds := holdsResources(header.Resources, header.ResourceGates, i+1)
		out, err := resourceGate(o.Dir, wd, task, attempt, tree, commit, header.Resources, &lockDir, n, gate, false, holds, quietWait, o.resourceTimings, func(resNote string) (GateOut, error) {
			return hostGate(o.Dir, wd, task, attempt, tree, commit, base, owns, n, n, gate, false, isQuiet(header.QuietGates, i+1), quietWait, owner, resNote, vsSpec(header.VsBaseGates, i+1), header.NeedsEnv)
		})
		if err != nil {
			return GaugeResult{}, err
		}
		res.Gates = append(res.Gates, out)
		if out.RC != 0 || out.HostBlocked {
			res.GatesOK = false
		}
	}
	res.LiveDeclared = len(header.LiveGates)
	res.LiveRun = o.Live
	if o.Live {
		for i, gate := range header.LiveGates {
			n := strconv.Itoa(i + 1)
			// same per-reading resolution as the ordinary gates: HEAD moves
			// between readings, so each live gate carries the commit current
			// at the moment it ran, never one hoisted from the pass start
			// (issue #240).
			commit := headCommit(wd)
			holds := holdsResources(header.Resources, header.ResourceLiveGates, i+1)
			out, err := resourceGate(o.Dir, wd, task, attempt, tree, commit, header.Resources, &lockDir, "live"+n, gate, true, holds, quietWait, o.resourceTimings, func(resNote string) (GateOut, error) {
				return hostGate(o.Dir, wd, task, attempt, tree, commit, base, owns, "live"+n, "live-"+n, gate, true, isQuiet(header.QuietLiveGates, i+1), quietWait, owner, resNote, vsSpec(header.VsBaseLiveGates, i+1), header.NeedsEnv)
			})
			if err != nil {
				return GaugeResult{}, err
			}
			res.Gates = append(res.Gates, out)
			if out.RC != 0 || out.HostBlocked {
				res.GatesOK = false
			}
		}
	}
	// resolved right before the owns check, at the moment THIS reading is
	// taken, for the same reason the gates resolve per reading: the check runs
	// after every gate, so hoisting the resolution to the pass start would
	// record a history position no reading was taken at (issue #240).
	commit := headCommit(wd)
	return finishValidate(o.Dir, wd, task, attempt, tree, commit, owns, header.NeedsState, events, res)
}

// hostGate runs one gate under the host gate lock (issue #411). A quiet gate
// first waits, up to wait, for an idle host (waitQuietGate); when the host
// never goes idle nothing runs and the reading is recorded inconclusive with
// the note "host busy: <tasks>", never a failure. An ordinary gate holds a
// shared marker while it runs, after waiting the same budget for another
// process's quiet gate to end (gateTurn). base is the unit's base commit
// (UnitBase), exported to the gate as FLYWHEEL_BASE (issue #470). resNote
// (from resourceGate; may be empty) is joined to the reading's note. vs is
// the vs-base spec (issue #788), nil for an ordinary gate.
func hostGate(dir, wd, task, attempt, tree, commit, base string, owns []string, gateID, logSuffix, gate string, live, quiet bool, wait time.Duration, owner func(string) string, resNote string, vs *vsBaseSpec, needsEnv []string) (GateOut, error) {
	if quiet {
		release, busy, err := waitQuietGate(dir, task, gateID, wait, now, quietSleep)
		if err != nil {
			return GateOut{}, err
		}
		defer release()
		if len(busy) > 0 {
			note := quietBusyNote(busy)
			ev := Event{
				Task: task, Kind: "validated", Attempt: attempt, Gate: gateID, Command: gate,
				Tree: tree, Commit: commit, Reason: "inconclusive", Note: note,
				Persona: "supervisor", Workdir: workdirField(wd, dir),
			}
			if err := AppendEvent(dir, ev); err != nil {
				return GateOut{}, err
			}
			return GateOut{Gate: gateID, Command: gate, RC: -1, Inconclusive: true, Note: note, Live: live}, nil
		}
		return runAndRecordGate(dir, wd, task, attempt, tree, commit, base, owns, gateID, logSuffix, gate, live, owner, "", resNote, vs, needsEnv)
	}
	release, note, err := gateTurn(dir, task, gateID, wait, now, quietSleep)
	if err != nil {
		return GateOut{}, err
	}
	defer release()
	return runAndRecordGate(dir, wd, task, attempt, tree, commit, base, owns, gateID, logSuffix, gate, live, owner, note, resNote, vs, needsEnv)
}

// resourceGate runs one gate through run under the brief's resource locks
// (issue #697) when holds is set; otherwise it runs it untouched. The locks
// are taken in sorted name order, waiting up to wait, and released in
// reverse after run has recorded the reading, on every path. A wait of at
// least 1s reaches run as the note "waited <dur> for resource <name>
// (<holder>)". When a lock stays held past wait the gate never runs: its
// reading is recorded inconclusive, like a busy quiet gate, with the note
// "resource busy: <name> held by <holder>". *lockDir is resolved once per
// pass (one git call) from the validated tree wd. tune (may be nil) adjusts
// the lock timings; tests inject the clock through it.
func resourceGate(dir, wd, task, attempt, tree, commit string, resources []string, lockDir *string, gateID, gate string, live, holds bool, wait time.Duration, tune func(*repoLockTimings), run func(resNote string) (GateOut, error)) (GateOut, error) {
	if !holds {
		return run("")
	}
	if *lockDir == "" {
		*lockDir = resourceLockDir(wd)
	}
	timings := resourceLockTimings(task, gateID, wait)
	if tune != nil {
		tune(&timings)
	}
	// a lock another holder has is recorded as a resource_wait before the
	// wait starts, so the factory shows it live; the reading ends it.
	onWait := func(name, holder string) error {
		ev := Event{
			Task: task, Kind: "resource_wait", Attempt: attempt, Gate: gateID, Command: gate,
			Persona: "supervisor", Workdir: workdirField(wd, dir),
			Note: "waiting for resource " + name + " (" + holder + ")",
		}
		if err := AppendEvent(dir, ev); err != nil {
			return fmt.Errorf("record resource_wait: %w", err)
		}
		return nil
	}
	release, note, busy, err := acquireResources(*lockDir, resources, timings, onWait)
	defer release()
	if err != nil {
		return GateOut{}, err
	}
	if busy != "" {
		ev := Event{
			Task: task, Kind: "validated", Attempt: attempt, Gate: gateID, Command: gate,
			Tree: tree, Commit: commit, Reason: "inconclusive", Note: busy,
			Persona: "supervisor", Workdir: workdirField(wd, dir),
		}
		if err := AppendEvent(dir, ev); err != nil {
			return GateOut{}, err
		}
		return GateOut{Gate: gateID, Command: gate, RC: -1, Inconclusive: true, Note: busy, Live: live}, nil
	}
	return run(note)
}

// runAndRecordGate runs one declared gate — ordinary or live — through the
// path every gate shares: runGate, a rerun when the host blocks the first
// attempt, the evidence log write at
// ".flywheel/evidence/<task>/<attempt>/gate-<logSuffix>.log", and a
// validated event carrying gateID as its Gate field. live sets GateOut.Live
// (issue #152); the recorded reading is otherwise identical to an ordinary
// gate's. owner (pathOwners, built once per pass; may be nil) names the
// in-flight unit owning each path an inconclusive note lists (issue #365).
// hostNote (from hostGate; may be empty) is recorded as the note when the
// reading carries no other (issue #411). resNote (a resource lock wait,
// issue #697; may be empty) is joined with "; " to whatever note results.
func runAndRecordGate(dir, wd, task, attempt, tree, commit, base string, owns []string, gateID, logSuffix, gate string, live bool, owner func(string) string, hostNote, resNote string, vs *vsBaseSpec, needsEnv []string) (GateOut, error) {
	res, ev, err := measureGate(dir, wd, task, attempt, tree, commit, base, owns, gateID, logSuffix, gate, live, owner, hostNote, resNote, vs, needsEnv)
	if err != nil {
		return GateOut{}, err
	}
	if err := AppendEvent(dir, ev); err != nil {
		return GateOut{}, err
	}
	return res, nil
}

// measureGate is runAndRecordGate up to the append: it runs the gate, writes
// its evidence log and returns the validated event unrecorded, so validate
// --group (issue #775) can tag it with its group before recording it. vs
// (nil for an ordinary gate) makes it a vs-base gate (issue #788): a plain
// failure is compared against base (compareVsBase).
func measureGate(dir, wd, task, attempt, tree, commit, base string, owns []string, gateID, logSuffix, gate string, live bool, owner func(string) string, hostNote, resNote string, vs *vsBaseSpec, needsEnv []string) (GateOut, Event, error) {
	logRel := ".flywheel/evidence/" + task + "/" + attempt + "/gate-" + logSuffix + ".log"
	logPath := filepath.Join(dir, logRel)
	allow, err := gateEnvAllowFor(dir, needsEnv)
	if err != nil {
		return GateOut{}, Event{}, err
	}
	rc, dur, out, stages, err := runGateStagesEnv(wd, gate, base, allow)
	if err != nil {
		return GateOut{}, Event{}, err
	}
	blocked := strings.Contains(string(out), hostBlocked)
	if blocked {
		rc2, dur2, out2, stages2, err2 := runGateStagesEnv(wd, gate, base, allow)
		if err2 != nil {
			return GateOut{}, Event{}, err2
		}
		rc, dur, out, stages = rc2, dur2, out2, stages2
		blocked = strings.Contains(string(out), hostBlocked)
	}
	// A masked pipeline (issue #704) reads as its first failing stage.
	idx, status, masked := maskedStage(rc, stages)
	if masked {
		rc = status
	}
	if err := os.WriteFile(logPath, out, 0o644); err != nil {
		return GateOut{}, Event{}, fmt.Errorf("write %s: %w", logPath, err)
	}
	sum := sha256.Sum256(out)
	rcPtr := new(int)
	*rcPtr = rc
	ev := Event{
		TS: "", Task: task, Kind: "validated", Attempt: attempt,
		Gate: gateID, Command: gate, Tree: tree, Commit: commit, RC: rcPtr,
		DurationMS: dur, SHA256: hex.EncodeToString(sum[:]), Path: logRel,
		Persona: "supervisor", Workdir: workdirField(wd, dir),
	}
	var note string
	inconclusive := false
	if blocked {
		ev.Reason = "host-blocked"
		note = hostBlockNote(out)
		ev.Note = note
	} else if masked {
		ev.Reason = "masked"
		note = maskedNote(idx, len(stages), status)
		ev.Note = note
	} else if rc != 0 {
		if paths := inconclusivePaths(wd, owns, out); len(paths) > 0 {
			inconclusive = true
			note = inconclusiveNote(paths, owner)
			ev.Reason = "inconclusive"
			ev.Note = note
		}
	}
	// A vs-base gate's plain failure is judged against the unit's base (issue
	// #788): on a pass the reading's RC is the gate's verdict, 0, and the raw
	// code stays in vs_base.rc.
	var vsReading *VsBaseReading
	if vs != nil && !blocked && !masked && !inconclusive && rc != 0 {
		pass, reading, vnote, err := compareVsBase(dir, task, attempt, logSuffix, gate, rc, out, vs, allow)
		if err != nil {
			return GateOut{}, Event{}, err
		}
		vsReading, ev.VsBase = reading, reading
		note, ev.Note = vnote, vnote
		if pass {
			rc, *rcPtr = 0, 0
			ev.Reason = "vs-base"
		}
	}
	if note == "" && hostNote != "" {
		note = hostNote
		ev.Note = note
	}
	if resNote != "" {
		note = joinNotes(note, resNote)
		ev.Note = note
	}
	return GateOut{
		Gate: gateID, Command: gate, RC: rc, DurationMS: dur,
		LogPath: logRel, HostBlocked: blocked, Inconclusive: inconclusive, Note: note,
		Masked: masked, Live: live, VsBase: vsReading,
	}, ev, nil
}

// finishValidate runs the owns check, records owns_checked, refreshes derived
// state, and returns the result. A changed path outside owns is excused when
// it was in the dispatched baseline and its content is unchanged: the lead or
// another worker left it dirty before this unit started. A path matching a
// declared needs-state: entry is excused the same way flywheel's own
// bookkeeping is (issue #136): it is machine state the harness carried in,
// never the unit's own work, whether or not this run actually carried it.
// When the task's dispatched event carries a worktrees snapshot (issue #87),
// every other worktree's current changed paths are compared against it too:
// a path that is new or whose sha changed is never excused by this task's
// own owns list, except flywheel's own bookkeeping (issue #186), which that
// worktree's factory view rewrites on every state refresh and is never
// anyone's work. Such a path is outside, listed as "<worktree path>:
// <path>", unless an in-flight task in that worktree's own event log owns it
// (issue #200): then it is attributed as "<worktree path>: <path> ->
// <task>" instead. A candidate path no in-flight task owns is attributed
// "<path> -> lead <session>" when a lead_edit event declared for it by a
// non-worker session before this reading covers it (issue #228): the lead's
// own mid-wave edit, declared after the fact, never a worker's stray. A
// claim covers p only while p's current content still hashes to the value
// recorded on the event (or the path is still absent, for a deletion
// marker): the lead declared that edit, not the file forever (issue #258).
// A sibling path nothing else attributes is attributed "<worktree path>:
// <path> -> not in the unit's runs" when the unit has readable run files and
// none names its absolute path (issue #1039); with none it stays outside.
// When the unit runs in its own worktree, a change in the main checkout is
// the lead's tree, not the worker's: it is attributed "<main>: <path> -> lead
// (main checkout)" only when the unit has readable run files and none names
// its absolute path (issue #1039); without them it fails closed and stays
// outside.
func finishValidate(dir, wd, task, attempt, tree, commit string, owns, needsState []string, events []Event, res GaugeResult) (GaugeResult, error) {
	unitBase, intRef := dispatchBase(events, task, attempt), ""
	if unitBase != "" {
		intRef = integrationRef(wd)
	}
	changed, fork, merged, err := unitChangedPathsWalk(wd, unitBase, task, intRef)
	if err != nil {
		return GaugeResult{}, err
	}
	base := baselineFor(events, task)
	var candidates []string
	var baselined []string
	for _, p := range changed {
		if !ownsContains(owns, p) && !ownsContains(needsState, p) {
			if bh, ok := base[p]; ok && fileSHA(wd, p) == bh {
				baselined = append(baselined, p)
				continue
			}
			candidates = append(candidates, p)
		}
	}
	// Re-read the log here, immediately before the attribution: gates take
	// minutes, and a lead_edit appended while they ran must qualify for this
	// reading (issue #258). The fresh slice feeds the claim lookup only; the
	// snapshot passed in stays authoritative for the attempt and brief
	// resolution above, which must be stable across the pass.
	fresh, err := ReadEvents(dir)
	if err != nil {
		return GaugeResult{}, fmt.Errorf("re-read %s before owns check: %w", dir, err)
	}
	reading := now()
	attributed, outside := attributeOutside(dir, task, wd, events, fresh, candidates, reading)
	if snap := worktreesFor(events, task); snap != nil {
		wtPaths := make([]string, 0, len(snap))
		for p := range snap {
			wtPaths = append(wtPaths, p)
		}
		sort.Strings(wtPaths)
		unitNames := runNames(dir, task)
		for _, wtPath := range wtPaths {
			wtBase := snap[wtPath]
			wtChanged, err := changedPaths(wtPath)
			if err != nil {
				continue
			}
			taskOwner := taskWorktreeOwner(dir, fresh, wtPath)
			landedOwner, landedAt := "", ""
			if taskOwner == "" {
				landedOwner, landedAt = landedTaskTree(dir, fresh, wtPath)
			}
			for _, p := range wtChanged {
				if isFlywheelOwnPath(p) {
					continue
				}
				if bh, ok := wtBase[p]; !ok || fileSHA(wtPath, p) != bh {
					if taskOwner != "" {
						attributed = append(attributed, wtPath+": "+p+" -> "+taskOwner)
						continue
					}
					if owner := worktreeOwner(wtPath, p, reading); owner != "" {
						attributed = append(attributed, wtPath+": "+p+" -> "+owner)
						continue
					}
					if s := siblingClaim(fresh, task, wtPath, p, reading); s != "" {
						attributed = append(attributed, wtPath+": "+p+" -> lead "+s)
						continue
					}
					if landedOwner != "" && landedBlobMatches(wtPath, landedAt, p) {
						attributed = append(attributed, wtPath+": "+p+" -> "+landedOwner)
						continue
					}
					// The main checkout of a worktree unit is the lead's tree while
					// the unit runs in its own (issue #1039). It needs readable run
					// files that do not name its absolute path; a run file that
					// names it, or no readable run file at all, keeps it outside:
					// it fails closed, like the sibling rule below.
					named, namedOK := unitNames(filepath.Join(wtPath, p))
					if !samePath(wd, dir) && samePath(wtPath, dir) && namedOK && !named {
						attributed = append(attributed, wtPath+": "+p+" -> lead (main checkout)")
						continue
					}
					if namedOK && !named {
						attributed = append(attributed, wtPath+": "+p+" -> not in the unit's runs")
						continue
					}
					outside = append(outside, wtPath+": "+p)
				}
			}
		}
	}
	sort.Strings(attributed)
	// Owned paths git ignores never reach a commit, however green the gates
	// (issue #363); a failed reading is skipped, never fatal.
	if ignored, err := ignoredOwned(wd, owns); err == nil {
		res.Ignored = ignored
		for _, p := range ignored {
			if explicitlyOwned(owns, p) {
				outside = append(outside, p+" (git-ignored)")
			}
		}
	}
	// A path the attempt commit left out (issue #477) is not on fw/<task>:
	// while it is still changed here the owns check fails, naming it once
	// under its reason instead of as a bare outside path, even when a
	// baseline or a claim would excuse it.
	if left := leftUncommitted(wd, events, task); len(left) > 0 {
		named := make(map[string]bool, len(left))
		for _, p := range left {
			named[p] = true
		}
		var kept []string
		for _, p := range outside {
			if !named[p] {
				kept = append(kept, p)
			}
		}
		outside = append(kept, LeftUncommittedPrefix+strings.Join(left, ", "))
	}
	res.Outside = outside
	if b := dispatchBase(events, task, attempt); b != "" {
		if res.Churn = outsideChurn(wd, b, outside); res.Churn != nil {
			res.ChurnBase = b
		}
		// Only a walk that did not start at b can have drifted: the clean
		// case costs no git process (TestShipGitProcessBudget).
		if fork != "" && !strings.EqualFold(fork, b) {
			res.BaseDrift = baseDrift(wd, task, b, intRef)
		}
	}
	res.Attributed = attributed
	res.OwnsOK = len(outside) == 0
	res.Files = measureFiles(wd, owns, changed)
	// Every changed path, owned or not: a marker committed anywhere breaks the
	// tree (issue #698).
	res.Markers = conflictMarkers(wd, changed)
	// Integration lines a hand merge dropped, and integration commits not yet
	// merged, on owned files (issue #770). A git error skips the reading; a
	// branch that merged nothing (fork == unitBase) costs no git process.
	// Flywheel's own paths are derived, so a line lost there is not the unit's
	// (issue #945).
	var ownedChanged []string
	for _, p := range changed {
		if ownsContains(owns, p) && !isFlywheelOwnPath(p) {
			ownedChanged = append(ownedChanged, p)
		}
	}
	// A merge commit on the branch keeps the walk's fork at the base while the
	// branch holds integration commits: only then is the merge-base looked up.
	upstream := fork
	if merged && intRef != "" && fork != "" {
		if mb, err := gitRead(wd, []string{"merge-base", "HEAD", intRef}); err == nil && strings.TrimSpace(mb) != "" {
			upstream = strings.TrimSpace(mb)
		}
	}
	if unitBase != "" && upstream != "" && !strings.EqualFold(upstream, unitBase) {
		if dropped, err := droppedUpstream(wd, unitBase, upstream, ownedChanged); err == nil {
			res.Dropped = dropped
		}
	}
	if intRef != "" && upstream != "" {
		if pending, err := pendingUpstream(wd, upstream, intRef, ownedChanged, owns); err == nil {
			res.Pending = pending
		}
	}
	// Lines the unit removed that an earlier fix added (issue #940), measured
	// from what it merged: lines integration removed are not the unit's. A git
	// error skips the reading; a lead-built unit with no dispatch base has none.
	if unitBase != "" {
		from := upstream
		if from == "" {
			from = unitBase
		}
		if fixLines, err := removedFixLines(wd, from, ownedChanged); err == nil {
			res.FixLines = fixLines
		}
	}
	// A base squash-merged under the unit (issue #414) inflates the changed
	// set with the base unit's pre-squash commits: warn, never refuse here.
	if b, landedAs, baseTask, ok := SquashedBase(dir, events, task); ok {
		res.Stacked = stackedFix(task, b, landedAs, baseTask)
	}
	if err := AppendEvent(dir, Event{
		TS: "", Task: task, Kind: "owns_checked", Attempt: attempt,
		Tree: tree, Commit: commit, Outside: outside, Churn: res.Churn, Baselined: baselined, Attributed: attributed,
		Ignored: res.Ignored, Files: res.Files, Markers: res.Markers, Dropped: res.Dropped, FixLines: res.FixLines, Persona: "supervisor", Workdir: workdirField(wd, dir),
		Note: res.Stacked, Staged: res.Staged,
	}); err != nil {
		return GaugeResult{}, err
	}
	_, _ = WriteState(dir)
	return res, nil
}

// LeftUncommittedPrefix starts the one owns outside entry naming the paths
// the attempt commit left uncommitted (issue #477); validate keys its
// recommit hint on it (issue #934).
const LeftUncommittedPrefix = "left uncommitted by the attempt commit: "

// leftUncommitted returns the uncommitted paths of task's latest finished
// event (issue #477), or of a later recommitted event (issue #897), that
// are still changed (dirty or untracked) in wd, in recorded order; nil when
// there are none or wd cannot be read. A recommit with no uncommitted paths
// clears the list; a later finished of a new attempt supersedes it.
func leftUncommitted(wd string, events []Event, task string) []string {
	var recorded []string
	for _, e := range events {
		if e.Task == task && (e.Kind == "finished" || e.Kind == "recommitted") {
			recorded = e.Uncommitted
		}
	}
	if len(recorded) == 0 {
		return nil
	}
	changed, err := changedPaths(wd)
	if err != nil {
		return nil
	}
	dirty := make(map[string]bool, len(changed))
	for _, p := range changed {
		dirty[p] = true
	}
	var left []string
	for _, p := range recorded {
		if dirty[p] {
			left = append(left, p)
		}
	}
	return left
}

// inFlightOwners returns, sorted, every task id other than task whose derived
// status (Derive) is dispatched, running or finished: still working, so a
// path it owns is not blamed on task. landed, passed and rejected (and every
// other status) are excluded.
func inFlightOwners(events []Event, task string) []string {
	st := Derive(events)
	var owners []string
	for _, ts := range st.Tasks {
		if ts.ID == task {
			continue
		}
		switch ts.Status {
		case "dispatched", "running", "finished":
			owners = append(owners, ts.ID)
		}
	}
	sort.Strings(owners)
	return owners
}

// pathOwners resolves, once, the effective owns of every in-flight task other
// than task (inFlightOwners, in its sorted order; a task whose brief cannot be
// read is skipped) and returns a lookup giving the first owner whose owns
// contain p, or "" (issue #365). ValidateTask builds it once per pass from the
// pass's events snapshot and hands it to every gate for the inconclusive note.
func pathOwners(dir string, events []Event, task string) func(p string) string {
	type owned struct {
		task string
		owns []string
	}
	var all []owned
	for _, other := range inFlightOwners(events, task) {
		header, _, err := AttemptBrief(dir, events, other)
		if err != nil {
			continue
		}
		all = append(all, owned{other, header.Owns})
	}
	return func(p string) string {
		for _, o := range all {
			if ownsContains(o.owns, p) {
				return o.task
			}
		}
		return ""
	}
}

// attributeOutside splits changed paths already known to sit outside task's
// own owns (and not excused by the baseline) into attributed entries, sorted
// "<path> -> <task>", and the paths that remain outside because no in-flight
// task's brief owns them (issue #117). A path no in-flight task owns is
// attributed "<path> -> lead <session>" instead when a lead_edit event covers
// it and its claiming session and time both pass the guards below (issue
// #228). Owners are tried in sorted order, so a path two in-flight tasks both
// claim attributes to the alphabetically first. A task whose brief cannot be
// read is skipped rather than erroring: an unreadable brief is never treated
// as an owner. events is the pass's snapshot, kept stable for the owner and
// brief resolution; fresh is the log re-read right before this reading, used
// for the lead_edit claim lookup only, so a claim appended while the gates
// ran still qualifies (issue #258). reading is the moment this owns check
// runs: a lead_edit only covers readings taken strictly after it.
func attributeOutside(dir, task, wd string, events, fresh []Event, candidates []string, reading time.Time) (attributed, outside []string) {
	if len(candidates) == 0 {
		return nil, nil
	}
	owners := inFlightOwners(events, task)
	for _, p := range candidates {
		owner := ""
		for _, other := range owners {
			header, _, err := AttemptBrief(dir, events, other)
			if err != nil {
				continue
			}
			if ownsContains(header.Owns, p) {
				owner = other
				break
			}
		}
		if owner == "" {
			if lead := leadClaimingSession(wd, fresh, task, p, reading); lead != "" {
				owner = "lead " + lead
			}
		}
		if owner == "" {
			outside = append(outside, p)
			continue
		}
		attributed = append(attributed, p+" -> "+owner)
	}
	sort.Strings(attributed)
	return attributed, outside
}

// leadClaimingSession returns the session of the lead_edit event covering
// path p for this reading, or "" when no claim does. Three guards, all
// required (issues #228, #258): the declaring session must not be a worker
// session of the task being validated (workerSessionOf, the same worker-event
// set sessionClash uses for T4); the claim's TS must be strictly before the
// reading's own time — a claim never retroactively blesses a stray an earlier
// validation already reported; and the claim must still be bound to the
// path's content — e.Baseline[p] records the sha256 claim-edit read at claim
// time (or "deleted" when the path was absent then), and p is covered only
// while fileSHA(wd, p) still equals it. A claim with no recorded hash for p
// binds nothing and is ignored: the lead declared one edit, not a permanent
// exemption for the path (issue #258). Matching reuses ownsContains, the same
// rule the sibling-task attribution uses. When several claims cover p, the
// most recent one wins. A claim recorded with a Workdir covers p only when
// that Workdir is wd itself, the unit's own tree (issue #362).
func leadClaimingSession(wd string, events []Event, task, p string, reading time.Time) string {
	return claimingSession(wd, events, p, reading, func(sess string) bool {
		return workerSessionOf(task, events, sess)
	})
}

// claimingSession is leadClaimingSession with the worker guard supplied by
// the caller: isWorker reports a session that may never count as the lead.
// A lead_edit with a non-empty Workdir names paths in a sibling worktree
// (claim-edit --worktree) and is skipped unless that Workdir is wd itself, so
// a sibling claim never excuses the same relative path in the tree being
// checked (issue #362).
func claimingSession(wd string, events []Event, p string, reading time.Time, isWorker func(sess string) bool) string {
	sess := ""
	own, err := filepath.Abs(wd)
	for _, e := range events {
		if e.Kind != "lead_edit" || !ownsContains(e.Owns, p) {
			continue
		}
		if e.Workdir != "" && (err != nil || !isPathEqual(filepath.Clean(filepath.FromSlash(e.Workdir)), filepath.Clean(own))) {
			continue
		}
		want, ok := e.Baseline[p]
		if !ok || fileSHA(wd, p) != want {
			continue
		}
		if isWorker(e.Session) {
			continue
		}
		t, err := time.Parse(time.RFC3339Nano, e.TS)
		if err != nil || !t.Before(reading) {
			continue
		}
		sess = e.Session
	}
	return sess
}

// siblingClaim returns the session of the lead_edit event in the unit's own
// ledger that claims path p (relative to the sibling worktree wtPath) for this
// reading, or "" when none does (issue #362): another session's edit in a
// sibling worktree, declared with claim-edit --worktree. The event's Workdir
// must name wtPath (filepath.Clean of both, compared with isPathEqual), its
// Owns must contain p exactly, its Baseline[p] must still equal p's current
// content in wtPath, its session must not be a worker session of task, and
// its TS must be strictly before the reading. The last matching event wins,
// like claimingSession.
func siblingClaim(events []Event, task, wtPath, p string, reading time.Time) string {
	sess := ""
	for _, e := range events {
		if e.Kind != "lead_edit" || e.Workdir == "" {
			continue
		}
		if !isPathEqual(filepath.Clean(e.Workdir), filepath.Clean(wtPath)) {
			continue
		}
		if !slices.Contains(e.Owns, p) {
			continue
		}
		want, ok := e.Baseline[p]
		if !ok || fileSHA(wtPath, p) != want {
			continue
		}
		if workerSessionOf(task, events, e.Session) {
			continue
		}
		t, err := time.Parse(time.RFC3339Nano, e.TS)
		if err != nil || !t.Before(reading) {
			continue
		}
		sess = e.Session
	}
	return sess
}

// workerSessionOf reports whether sess is a worker session of task: it wrote
// one of the task's started, finished, dispatched, report or worker_plan
// events — the same worker-event set sessionClash uses for T4.
func workerSessionOf(task string, events []Event, sess string) bool {
	for _, e := range events {
		if e.Task == task && e.Session == sess {
			switch e.Kind {
			case "started", "finished", "dispatched", "report", "worker_plan":
				return true
			}
		}
	}
	return false
}

// unlandedOwners returns, sorted, every task in a sibling worktree's own
// ledger that has been dispatched and has not landed: until it lands, a unit
// that ran owns the uncommitted files in its own worktree — including edits
// made after it passed inspection — so they are never charged to a unit
// validating elsewhere (issue #278). A task that was only planned never ran,
// so it accounts for nothing; a landed task no longer owns anything.
func unlandedOwners(events []Event) []string {
	dispatched := map[string]bool{}
	for _, e := range events {
		if e.Kind == "dispatched" {
			dispatched[e.Task] = true
		}
	}
	st := Derive(events)
	var owners []string
	for _, ts := range st.Tasks {
		if dispatched[ts.ID] && ts.Status != "landed" {
			owners = append(owners, ts.ID)
		}
	}
	sort.Strings(owners)
	return owners
}

// taskWorktreeOwner returns T when wtPath is the task worktree
// <abs dir>/.flywheel/worktrees/<T> that `flywheel run --worktree` made
// (TaskWorktree) and T is dispatched and unlanded in the MAIN ledger events,
// else "" (issue #386). A task worktree's ledger lives in the main checkout;
// the copy inside the worktree is a stale snapshot from its branch point, so
// worktreeOwner cannot see T in flight there. Any path in T's worktree is T's
// work. A task worktree <L>/.flywheel/worktrees/<T> of ANOTHER ledger L is
// read against L's own ledger the same way, returning "T (another ledger
// <L>)" (issue #918); an unreadable L attributes nothing. A sibling worktree
// of the same repository checked out on fw/<T> (git worktree add -b fw/<T>
// ../fw-<T>) is T's task worktree too while T is unlanded (epic #960). Once T
// has landed its paths are T's only while they match T's landed tree
// (landedTaskTree, issue #937). Any other path is attributed by
// workdirTaskOwner when a dispatched unit named it as its --workdir.
func taskWorktreeOwner(dir string, events []Event, wtPath string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return workdirTaskOwner(events, wtPath)
	}
	root := filepath.Clean(filepath.Join(abs, ".flywheel", "worktrees"))
	wt := filepath.Clean(wtPath)
	if !isPathEqual(filepath.Dir(wt), root) {
		if t := siblingTaskOwner(abs, wt, events); t != "" {
			return t
		}
		if t := otherLedgerTaskOwner(wt); t != "" {
			return t
		}
		return workdirTaskOwner(events, wtPath)
	}
	for _, t := range unlandedOwners(events) {
		if isPathEqual(filepath.Join(root, t), wt) {
			return t
		}
	}
	return workdirTaskOwner(events, wtPath)
}

// workdirTaskOwner returns the dispatched, unlanded task T whose latest
// dispatched event records wtPath as its Workdir, else "" (a unit run with
// `flywheel run --workdir <sibling>` against the main ledger). Such a unit's
// worktree keeps no ledger that names it, so the dispatch record is the only
// place its ownership shows. When several tasks match, the one whose latest
// dispatched event comes last in the log wins.
func workdirTaskOwner(events []Event, wtPath string) string {
	latest := map[string]int{}
	workdir := map[string]string{}
	for i, e := range events {
		if e.Kind == "dispatched" && e.Task != "" {
			latest[e.Task] = i
			workdir[e.Task] = e.Workdir
		}
	}
	owner, at := "", -1
	for _, t := range unlandedOwners(events) {
		i := latest[t]
		if workdir[t] == "" || !samePath(workdir[t], wtPath) || i <= at {
			continue
		}
		owner, at = t, i
	}
	return owner
}

// siblingTaskOwner returns T when wt is a worktree top level of abs's own
// repository checked out on branch fw/<T>, and T is dispatched and unlanded in
// events, else "" (epic #960). Any git error means wt is not a sibling.
func siblingTaskOwner(abs, wt string, events []Event) string {
	want, err := gitCommonDir(abs)
	if err != nil {
		return ""
	}
	got, err := gitCommonDir(wt)
	if err != nil || !samePath(want, got) {
		return ""
	}
	top, err := gitRead(wt, []string{"rev-parse", "--show-toplevel"})
	if err != nil || !samePath(strings.TrimSpace(top), wt) {
		return ""
	}
	branch, err := gitRead(wt, []string{"symbolic-ref", "-q", "--short", "HEAD"})
	if err != nil {
		return ""
	}
	t, ok := strings.CutPrefix(strings.TrimSpace(branch), "fw/")
	if !ok {
		return ""
	}
	for _, o := range unlandedOwners(events) {
		if o == t {
			return t
		}
	}
	return ""
}

// otherLedgerTaskOwner returns "T (another ledger <L>)" when the cleaned wt
// is <L>/.flywheel/worktrees/<T> and T is dispatched and unlanded in L's
// ledger, else "" (issue #918). A landed T is landedTaskTree's (issue #937).
func otherLedgerTaskOwner(wt string) string {
	parent := filepath.Dir(wt)
	if !isPathEqual(filepath.Base(parent), "worktrees") || !isPathEqual(filepath.Base(filepath.Dir(parent)), ".flywheel") {
		return ""
	}
	ledger := filepath.Dir(filepath.Dir(parent))
	lEvents, err := ReadEvents(ledger)
	if err != nil {
		return ""
	}
	for _, t := range unlandedOwners(lEvents) {
		if isPathEqual(filepath.Join(parent, t), wt) {
			return t + " (another ledger " + filepath.ToSlash(ledger) + ")"
		}
	}
	return ""
}

// landedTaskTree returns, for the task worktree <L>/.flywheel/worktrees/<T>
// that taskWorktreeOwner and otherLedgerTaskOwner recognise, the owner label
// "T (landed)" ("T (landed, another ledger <L>)" for another ledger L) and
// the Tree of T's latest landed event in that ledger: the main ledger events
// when L is dir, else L's own ledger (issue #937). It returns "", "" for any
// other worktree, an unreadable ledger, a task that never landed, or a landed
// event without a tree. A path is T's only when landedBlobMatches agrees.
func landedTaskTree(dir string, events []Event, wtPath string) (string, string) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", ""
	}
	wt := filepath.Clean(wtPath)
	parent := filepath.Dir(wt)
	suffix := ""
	if !isPathEqual(parent, filepath.Clean(filepath.Join(abs, ".flywheel", "worktrees"))) {
		if !isPathEqual(filepath.Base(parent), "worktrees") || !isPathEqual(filepath.Base(filepath.Dir(parent)), ".flywheel") {
			return "", ""
		}
		ledger := filepath.Dir(filepath.Dir(parent))
		if events, err = ReadEvents(ledger); err != nil {
			return "", ""
		}
		suffix = ", another ledger " + filepath.ToSlash(ledger)
	}
	task, tree := "", ""
	for _, e := range events {
		if e.Kind == "landed" && e.Task != "" && isPathEqual(filepath.Join(parent, e.Task), wt) {
			task, tree = e.Task, e.Tree
		}
	}
	if task == "" || tree == "" {
		return "", ""
	}
	return task + " (landed" + suffix + ")", tree
}

// landedBlobMatches reports whether the slash-separated path p in the
// worktree wt has exactly the content of p in the landed tree: git's blob id
// of tree:p equals git hash-object of the file (issue #937). Any git error, a
// path absent from the tree or a deleted file is no match, so an edit made
// after landing stays outside.
func landedBlobMatches(wt, tree, p string) bool {
	want, err := gitRead(wt, []string{"rev-parse", "--verify", "-q", tree + ":" + p})
	if err != nil {
		return false
	}
	got, err := gitRead(wt, []string{"hash-object", "--", p})
	if err != nil {
		return false
	}
	w, g := strings.TrimSpace(want), strings.TrimSpace(got)
	return w != "" && w == g
}

// worktreeOwner reports the task in worktree W whose brief owns the changed
// path p (relative to W) and which was dispatched and has not landed, or ""
// when no such task there owns it (issue #200, #278). It reads W's own event
// log — that worktree's own record of what it is building — so the
// attribution is trustworthy. An unreadable sibling log is never an error: it attributes
// nothing. Owners are tried in unlandedOwners' sorted order, matching
// attributeOutside, and a task whose brief cannot be read is skipped, never
// treated as an owner. A path no brief owner claims is attributed "lead <session>"
// when a lead_edit event covers it in W's ledger, the claim's session is not a
// worker session of that owner, the claim predates the reading, and the path's
// current content still hashes to the claim's Baseline (issue #339). A claim
// counts only while W still has a dispatched, unlanded unit — a claim in a
// worktree with nothing in flight excuses nothing.
func worktreeOwner(W, p string, reading time.Time) string {
	wEvents, err := ReadEvents(W)
	if err != nil {
		return ""
	}
	owners := unlandedOwners(wEvents)
	for _, other := range owners {
		header, _, err := AttemptBrief(W, wEvents, other)
		if err != nil {
			continue
		}
		if ownsContains(header.Owns, p) {
			return other
		}
	}
	// A claim counts only while a unit is in flight here, and never when its
	// session is a worker session of ANY unit in flight here: checking owners
	// one by one would let one unit's worker claim through another (#343
	// review).
	if len(owners) == 0 {
		return ""
	}
	isWorker := func(sess string) bool {
		for _, other := range owners {
			if workerSessionOf(other, wEvents, sess) {
				return true
			}
		}
		return false
	}
	if s := claimingSession(W, wEvents, p, reading, isWorker); s != "" {
		return "lead " + s
	}
	return ""
}

// worktreesFor returns the first dispatched event's worktrees snapshot for
// the task, or nil when that event carries none. Mirrors baselineFor: a
// later dispatched event's snapshot never widens or replaces the first.
func worktreesFor(events []Event, task string) map[string]map[string]string {
	for _, e := range events {
		if e.Task == task && e.Kind == "dispatched" {
			return e.Worktrees
		}
	}
	return nil
}

// treeHash returns the SHA-1 tree id of wd computed with a temporary index
// file, so the shared git index is never mutated: git read-tree HEAD, git
// add -A, git write-tree, then the temp index is removed.
func treeHash(wd string) (string, error) {
	return treeHashCtx(context.Background(), wd)
}

// treeHashCtx is treeHash under ctx: every git call it makes is bounded by
// ctx (flywheel explain hashes a unit's worktree under a deadline).
func treeHashCtx(ctx context.Context, wd string) (string, error) {
	tmp, err := os.CreateTemp("", "fw-index-*")
	if err != nil {
		return "", fmt.Errorf("create temp index: %w", err)
	}
	idx := tmp.Name()
	tmp.Close()
	os.Remove(idx)
	defer os.Remove(idx)
	if _, err := gitRunCtx(ctx, wd, idx, []string{"read-tree", "HEAD"}); err != nil {
		return "", err
	}
	if _, err := gitRunCtx(ctx, wd, idx, []string{"add", "-A"}); err != nil {
		return "", err
	}
	// flywheel's own bookkeeping (flywheel.md and .flywheel/) is never part of
	// a unit's tree: validate writes evidence and refreshes state after
	// measuring, so including them would change the hash between validate and
	// inspect and no reading could ever match its tree.
	if _, err := gitRunCtx(ctx, wd, idx, []string{"rm", "-r", "--cached", "--ignore-unmatch", "--", ".flywheel", "flywheel.md"}); err != nil {
		return "", err
	}
	out, err := gitRunCtx(ctx, wd, idx, []string{"write-tree"})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// gitRun runs git with the throwaway index, returning stdout only. Its stdout
// is data (write-tree); stderr is kept for error messages. A failing git call
// surfaces as an error naming the command.
func gitRun(wd, idx string, args []string) (string, error) {
	return gitRunCtx(context.Background(), wd, idx, args)
}

// gitRunCtx is gitRun under ctx (runCmdSplitCtx).
func gitRunCtx(ctx context.Context, wd, idx string, args []string) (string, error) {
	rc, stdout, stderr, err := runCmdSplitCtx(ctx, wd, gitArgs(args), append(os.Environ(), "GIT_INDEX_FILE="+idx))
	if err != nil {
		return "", fmt.Errorf("git %v: %w", args, err)
	}
	if rc != 0 {
		return "", fmt.Errorf("git %v failed (rc=%d): %s", args, rc, strings.TrimSpace(string(append(stderr, stdout...))))
	}
	return string(stdout), nil
}

// gitArgs prefixes git onto a subcommand's arguments.
func gitArgs(args []string) []string {
	argv := make([]string, 0, len(args)+1)
	argv = append(argv, "git")
	for _, a := range args {
		argv = append(argv, a)
	}
	return argv
}

// runGate runs one gate command through bash -c when bash is on PATH, cmd /C
// on Windows, or sh -c elsewhere. It returns the exit code, elapsed time and
// combined output; a spawn failure (not an exit) is an error. It runs with no
// FLYWHEEL_BASE; runGateBase is the variant for a gate that has a unit.
func runGate(wd, command string) (rc int, durMS int64, out []byte, err error) {
	return runGateBase(wd, command, "")
}

// runGateBase is runGate with FLYWHEEL_BASE=base added to the inherited
// environment (issue #470), so a `git diff --check "$FLYWHEEL_BASE"` gate
// measures the unit's work after the attempt commit moved HEAD. An empty base
// inherits the environment unchanged. A masked pipeline (issue #704: the
// filter passed while an earlier stage failed) reads as that stage's status,
// pipefail semantics, so every caller treats it as failed.
func runGateBase(wd, command, base string) (rc int, durMS int64, out []byte, err error) {
	return runGateBaseEnv(wd, command, base, nil)
}

// runGateBaseEnv is runGateBase with the inherited environment filtered by
// gates.env_allow (gateEnv, issue #809); nil allow inherits it all.
func runGateBaseEnv(wd, command, base string, allow []string) (rc int, durMS int64, out []byte, err error) {
	rc, durMS, out, stages, err := runGateStagesEnv(wd, command, base, allow)
	if err != nil {
		return rc, durMS, out, err
	}
	if _, s, masked := maskedStage(rc, stages); masked {
		rc = s
	}
	return rc, durMS, out, nil
}

// pipestatusTrailer follows the gate under bash: it records the exit status of
// every stage of the gate's last pipeline in $FLYWHEEL_PIPESTATUS_FILE and
// exits with the gate's own status. Both assignment words expand before either
// is assigned, so each sees the gate's last pipeline. It prints nothing.
const pipestatusTrailer = `__fw_rc=$? __fw_ps="${PIPESTATUS[*]}"; printf '%s\n' "$__fw_ps" > "$FLYWHEEL_PIPESTATUS_FILE"; exit $__fw_rc`

// runGateStages runs the gate as runGateBase does, without masking, and also
// returns the exit status of each stage of its last pipeline when the shell is
// bash (nil under sh or cmd, or when the gate exited before its end).
func runGateStages(wd, command, base string) (rc int, durMS int64, out []byte, stages []int, err error) {
	return runGateStagesEnv(wd, command, base, nil)
}

// runGateStagesEnv is runGateStages with the inherited environment filtered
// by gates.env_allow (gateEnv, issue #809) before flywheel's own additions
// (FLYWHEEL_BASE, FLYWHEEL_SLOT, FLYWHEEL_PIPESTATUS_FILE), which a gate
// always sees. nil allow inherits the environment unchanged.
func runGateStagesEnv(wd, command, base string, allow []string) (rc int, durMS int64, out []byte, stages []int, err error) {
	var env []string
	if allow != nil {
		env = gateEnv(os.Environ(), allow)
	}
	if base != "" {
		if env == nil {
			env = os.Environ()
		}
		env = append(env, "FLYWHEEL_BASE="+base)
	}
	// Every gate sees its tree's unit slot as FLYWHEEL_SLOT (issue #697).
	slot, serr := LeaseSlot(wd)
	if serr != nil {
		return 0, 0, nil, nil, fmt.Errorf("gate in %s: %w", wd, serr)
	}
	env = slotEnv(env, slot)
	argv := ShellArgv(command)
	psPath := ""
	if isBashArgv(argv) {
		f, ferr := os.CreateTemp("", "flywheel-pipestatus-*")
		if ferr != nil {
			return 0, 0, nil, nil, fmt.Errorf("pipestatus file: %w", ferr)
		}
		psPath = f.Name()
		f.Close()
		defer os.Remove(psPath)
		if env == nil {
			env = os.Environ()
		}
		env = append(env, "FLYWHEEL_PIPESTATUS_FILE="+filepath.ToSlash(psPath))
		argv = append(argv[:len(argv)-1:len(argv)-1], command+"\n"+pipestatusTrailer)
	}
	t0 := time.Now()
	grc, gout, gerr := runCmd(wd, argv, env)
	dur := time.Since(t0).Milliseconds()
	if gerr != nil {
		return 0, dur, nil, nil, gerr
	}
	if psPath != "" {
		stages = readPipestatus(psPath)
	}
	return grc, dur, gout, stages, nil
}

// isBashArgv reports whether argv runs under bash: argv[0]'s base name,
// lowercased and without .exe, is "bash".
func isBashArgv(argv []string) bool {
	if len(argv) == 0 {
		return false
	}
	name := argv[0]
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	return strings.TrimSuffix(strings.ToLower(name), ".exe") == "bash"
}

// readPipestatus parses the space-separated statuses the trailer wrote. A
// missing, empty or unparsable file yields no stages.
func readPipestatus(path string) []int {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	fields := strings.Fields(string(b))
	stages := make([]int, 0, len(fields))
	for _, f := range fields {
		n, err := strconv.Atoi(f)
		if err != nil {
			return nil
		}
		stages = append(stages, n)
	}
	if len(stages) == 0 {
		return nil
	}
	return stages
}

// maskedStage decides whether a gate is masked (issue #704): its own rc is 0
// while a stage before the last exited non-zero with a status other than 141
// (SIGPIPE: `cmd | head` closing early is normal). It returns the first such
// stage's 1-based index and status.
func maskedStage(rc int, stages []int) (idx, status int, masked bool) {
	if rc != 0 {
		return 0, 0, false
	}
	for i := 0; i < len(stages)-1; i++ {
		if s := stages[i]; s != 0 && s != 141 {
			return i + 1, s, true
		}
	}
	return 0, 0, false
}

// maskedNote is the note recorded on a masked gate's reading.
func maskedNote(idx, n, status int) string {
	return fmt.Sprintf("masked: pipeline stage %d of %d exited %d; the gate's own status was 0 (the filter's)", idx, n, status)
}

// runCmd runs argv in wd with the given environment (nil inherits the caller's
// environment) and returns the exit code and mixed output. Gates keep combined
// output because that is their log; data-bearing git commands use runCmdSplit.
// A spawn failure surfaces as an error.
func runCmd(wd string, argv, env []string) (rc int, out []byte, err error) {
	rc, stdout, stderr, err := runCmdSplit(wd, argv, env)
	if err != nil {
		return rc, nil, err
	}
	return rc, append(stdout, stderr...), nil
}

// runCmdSplit runs argv in wd and returns the exit code and stdout and stderr
// separately, so git commands whose stdout is data can ignore stderr chatter
// (for example git's "LF will be replaced by CRLF" warning on Windows with
// core.autocrlf). A spawn failure surfaces as an error.
func runCmdSplit(wd string, argv, env []string) (rc int, stdout, stderr []byte, err error) {
	return runCmdSplitCtx(context.Background(), wd, argv, env)
}

// runCmdSplitCtx is runCmdSplit under ctx: a cancelled or expired ctx kills
// the command and surfaces as an error naming the context's reason, so a
// caller with a deadline (explain's git diffs) never hangs on git.
func runCmdSplitCtx(ctx context.Context, wd string, argv, env []string) (rc int, stdout, stderr []byte, err error) {
	cmd := exec.CommandContext(ctx, argv[0])
	cmd.Args = argv
	if ctx.Done() != nil {
		// Only a cancellable ctx bounds the pipe drain; runCmdSplit's callers
		// keep the old wait-for-every-writer behaviour.
		cmd.WaitDelay = 5 * time.Second
	}
	cmd.Dir = wd
	if env != nil {
		cmd.Env = env
	}
	var outBuf bytes.Buffer
	var errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if err := cmd.Start(); err != nil {
		return 0, nil, nil, fmt.Errorf("start %v: %w", argv, err)
	}
	// Wait returns an error on a nonzero exit; the exit code is read from
	// ProcessState, so the error is expected and ignored.
	_ = cmd.Wait()
	if ctx.Err() != nil {
		return -1, outBuf.Bytes(), errBuf.Bytes(), fmt.Errorf("run %v: %w", argv, ctx.Err())
	}
	rc = 0
	if cmd.ProcessState != nil {
		rc = cmd.ProcessState.ExitCode()
	}
	return rc, outBuf.Bytes(), errBuf.Bytes(), nil
}

// unitChangedPaths lists the paths the unit changed since its dispatch base
// (issue #332): everything changedPaths reports (uncommitted and untracked),
// plus the paths the branch's own commits since base touched, walking the
// first-parent chain base..HEAD commit by commit (#338 review):
//   - a commit whose Flywheel-Task trailer names other units only is theirs
//     and is skipped (units sharing one branch);
//   - an ordinary commit contributes every path it adds, changes or deletes,
//     with rename detection off so a renamed source counts as deleted;
//   - a merge commit contributes only what differs from all its parents
//     (git diff-tree --cc: conflict resolutions and evil merges), never the
//     files the merged branch brought in.
//
// Paths come NUL-delimited (-z), so git never quotes an unusual name. An
// empty base, or a base git cannot use, falls back to changedPaths alone.
func unitChangedPaths(wd, base, task string) ([]string, error) {
	ref := ""
	if base != "" {
		ref = integrationRef(wd)
	}
	paths, _, err := unitChangedPathsRef(wd, base, task, ref)
	return paths, err
}

// unitChangedPathsRef is unitChangedPaths with the integration ref already
// resolved (finishValidate shares one lookup with baseDrift, issue #672). It
// also returns fork, the first parent of the oldest commit the walk listed
// ("" when it listed none): a fork other than base means the branch may have
// been rebased outside flywheel, found without another git process.
func unitChangedPathsRef(wd, base, task, ref string) (paths []string, fork string, err error) {
	paths, fork, _, err = unitChangedPathsWalk(wd, base, task, ref)
	return paths, fork, err
}

// unitChangedPathsWalk is unitChangedPathsRef that also reports merged, true
// when the walk listed a merge commit: the branch merged other commits (the
// integration branch, say) after fork, so fork alone does not say which
// integration commits it holds (issue #770).
func unitChangedPathsWalk(wd, base, task, ref string) (paths []string, fork string, merged bool, err error) {
	changed, err := changedPaths(wd)
	if err != nil {
		return nil, "", false, err
	}
	if base == "" {
		return changed, "", false, nil
	}
	revArgs := []string{"rev-list", "--first-parent", "--parents", base + "..HEAD"}
	if ref != "" {
		revArgs = append(revArgs, "^"+ref)
	}
	revs, err := gitRead(wd, revArgs)
	if err != nil {
		return changed, "", false, nil
	}
	if lines := strings.Split(strings.TrimSpace(revs), "\n"); len(lines) > 0 {
		if f := strings.Fields(lines[len(lines)-1]); len(f) > 1 {
			fork = f[1]
		}
	}
	seen := make(map[string]bool, len(changed))
	result := append([]string(nil), changed...)
	for _, p := range changed {
		seen[p] = true
	}
	add := func(out string) {
		for _, p := range strings.Split(out, "\x00") {
			if p = strings.TrimSpace(p); p != "" && !seen[p] {
				seen[p] = true
				result = append(result, filepath.ToSlash(p))
			}
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(revs), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		sha := fields[0]
		if len(fields) > 2 {
			merged = true
		}
		if owners, err := gitRead(wd, []string{"log", "-1", "--format=%(trailers:key=Flywheel-Task,valueonly,separator=%x2C)", sha}); err == nil {
			if names := strings.TrimSpace(owners); names != "" {
				mine := false
				for _, n := range strings.Split(names, ",") {
					if strings.TrimSpace(n) == task {
						mine = true
					}
				}
				if !mine {
					continue
				}
			}
		}
		var out string
		if len(fields) > 2 { // a merge: sha plus two or more parents
			out, err = gitRead(wd, []string{"diff-tree", "-r", "-z", "--cc", "--name-only", "--no-commit-id", sha})
		} else {
			out, err = gitRead(wd, []string{"diff-tree", "-r", "-z", "--no-renames", "--name-only", "--no-commit-id", "--root", sha})
		}
		if err == nil {
			add(out)
		}
	}
	return result, fork, merged, nil
}

// dispatchBase returns the unit's base: the Base of the task's latest
// rebased event (issue #414: `flywheel rebase` moved the unit), else the Base
// of its FIRST dispatched event that recorded one, or "". The owns check
// covers the whole unit — every attempt shares its owns — so a correction
// attempt's check still counts what an earlier attempt committed; this
// matches baselineFor, which also reads the first dispatch. attempt is unused
// and kept for the call site's clarity.
func dispatchBase(events []Event, task, attempt string) string {
	_ = attempt
	for i := len(events) - 1; i >= 0; i-- {
		if e := events[i]; e.Task == task && e.Kind == "rebased" && e.Base != "" {
			return e.Base
		}
	}
	for _, e := range events {
		if e.Task == task && e.Kind == "dispatched" && e.Base != "" {
			return e.Base
		}
	}
	return ""
}

// UnitBase returns the commit the unit's work is measured against (issue
// #470), exported to gates and workers as FLYWHEEL_BASE. Only events after the
// task's latest planned event count: the Base of the latest rebased event
// there, else the Base of the FIRST dispatched event there (a correction
// attempt's own base is already past the r1 attempt commit), else "".
func UnitBase(events []Event, task string) string {
	start := 0
	for i, e := range events {
		if e.Task == task && e.Kind == "planned" {
			start = i + 1
		}
	}
	base := ""
	for _, e := range events[start:] {
		if e.Task != task || e.Base == "" {
			continue
		}
		switch {
		case e.Kind == "rebased":
			base = e.Base
		case e.Kind == "dispatched" && base == "":
			base = e.Base
		}
	}
	return base
}

// changedPaths lists every path that differs from HEAD plus untracked files,
// using read-only git commands. Paths are normalised to forward slashes.
func changedPaths(wd string) ([]string, error) {
	var paths []string
	// NUL-delimited and rename detection off (#338 review): exact names, and
	// a renamed file's source is reported as deleted.
	diff, err := gitRead(wd, []string{"diff", "-z", "--no-renames", "--name-only", "HEAD"})
	if err != nil {
		return nil, err
	}
	untracked, err := gitRead(wd, []string{"ls-files", "-z", "--others", "--exclude-standard"})
	if err != nil {
		return nil, err
	}
	for _, out := range []string{diff, untracked} {
		for _, p := range strings.Split(out, "\x00") {
			if p != "" {
				paths = append(paths, filepath.ToSlash(p))
			}
		}
	}
	return paths, nil
}

// integrationRef returns the ref of the integration branch whose commits are
// never the unit's (issue #581: a unit branch that fast-forwarded to main must
// not be charged with main's files): refs/remotes/origin/<B> for a configured
// integration.branch B, else refs/heads/<B>; unconfigured, origin/main, else
// origin/master, else refs/heads/<B> for the local main or master. The first
// that resolves wins; a local branch HEAD is on is skipped (excluding it would
// exclude the unit's own commits), and "" means none.
func integrationRef(wd string) string {
	b, configured := IntegrationBranch(wd)
	var refs []string
	if configured {
		refs = []string{"refs/remotes/origin/" + b}
	} else {
		refs = []string{"refs/remotes/origin/main", "refs/remotes/origin/master"}
	}
	if b != "" {
		refs = append(refs, "refs/heads/"+b)
	}
	cur, _ := gitRead(wd, []string{"rev-parse", "--symbolic-full-name", "HEAD"})
	for _, ref := range refs {
		if ref == strings.TrimSpace(cur) {
			continue
		}
		if _, err := gitRead(wd, []string{"rev-parse", "--verify", "-q", ref + "^{commit}"}); err == nil {
			return ref
		}
	}
	return ""
}

// gitRead runs a read-only git command and returns its stdout, or an error if
// the command fails. Stdout is data (diff, ls-files); stderr chatter is never
// parsed as paths.
func gitRead(wd string, args []string) (string, error) {
	return gitReadCtx(context.Background(), wd, args)
}

// gitReadCtx is gitRead under ctx (runCmdSplitCtx).
func gitReadCtx(ctx context.Context, wd string, args []string) (string, error) {
	rc, stdout, stderr, err := runCmdSplitCtx(ctx, wd, gitArgs(args), nil)
	if err != nil {
		return "", fmt.Errorf("git %v: %w", args, err)
	}
	if rc != 0 {
		return "", fmt.Errorf("git %v failed (rc=%d): %s", args, rc, strings.TrimSpace(string(append(stderr, stdout...))))
	}
	return string(stdout), nil
}

// headCommit returns the workdir's current HEAD commit id, or "" when HEAD
// cannot be resolved: a repo with no commits yet, or git failing for any
// reason. A reading without a commit is still a valid reading; the field is
// additional evidence, never a precondition (issue #196).
func headCommit(wd string) string {
	out, err := gitRead(wd, []string{"rev-parse", "HEAD"})
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// fileSHA returns the SHA-256 hex of the file p inside wd, or "deleted"
// when the file no longer exists.
func fileSHA(wd, p string) string {
	b, err := os.ReadFile(filepath.Join(wd, filepath.FromSlash(p)))
	if err != nil {
		return "deleted"
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// computeBaseline hashes every path changedPaths lists (the same read-only
// git commands the owns check uses) at this moment, for recording on the
// dispatched event. Not a git repo: no baseline.
func computeBaseline(wd string) map[string]string {
	paths, err := changedPaths(wd)
	if err != nil {
		return map[string]string{}
	}
	base := map[string]string{}
	for _, p := range paths {
		base[p] = fileSHA(wd, p)
	}
	return base
}

// baselineFor returns the first dispatched event's baseline for the task,
// whatever its size: an empty map when that event has none. Later dispatched
// events never widen the excuse set.
func baselineFor(events []Event, task string) map[string]string {
	for _, e := range events {
		if e.Task == task && e.Kind == "dispatched" {
			return e.Baseline
		}
	}
	return nil
}

// isFlywheelOwnPath reports whether p is one of flywheel's own bookkeeping
// paths: flywheel.md at the root, or anything under .flywheel/. These are
// never a unit's own work, in this worktree or any other (issue #186).
func isFlywheelOwnPath(p string) bool {
	p = filepath.ToSlash(p)
	if p == "flywheel.md" {
		return true
	}
	return p == ".flywheel" || strings.HasPrefix(p, ".flywheel/")
}

// ownsContains reports whether a changed path is inside the owns boundary.
// flywheel's own files (flywheel.md at the root and anything under .flywheel/)
// are never outside. An entry starting with '!' is negated (issue #388): a
// path is inside when some positive entry matches it (ownsEntryMatches) and
// no negated entry does, so an exception is part of the contract.
func ownsContains(owns []string, p string) bool {
	p = filepath.ToSlash(p)
	if isFlywheelOwnPath(p) {
		return true
	}
	in := false
	for _, o := range owns {
		if neg, ok := negatedEntry(o); ok {
			if ownsEntryMatches(neg, p) {
				return false
			}
			continue
		}
		if ownsEntryMatches(o, p) {
			in = true
		}
	}
	return in
}

// ownsEntryMatches reports whether one owns entry (without any '!') covers p:
// p equals the entry, or starts with an entry ending in '/', or matches the
// entry as a shell pattern.
func ownsEntryMatches(o, p string) bool {
	o, p = filepath.ToSlash(o), filepath.ToSlash(p)
	if o == p {
		return true
	}
	if strings.HasSuffix(o, "/") && strings.HasPrefix(p, o) {
		return true
	}
	m, _ := path.Match(o, p)
	return m
}

// negatedEntry reports whether an owns entry is negated ("!path") and returns
// the entry without its '!'.
func negatedEntry(o string) (string, bool) {
	return strings.CutPrefix(o, "!")
}

// ownsNegated reports whether a negated owns entry covers p.
func ownsNegated(owns []string, p string) bool {
	for _, o := range owns {
		if neg, ok := negatedEntry(o); ok && ownsEntryMatches(neg, p) {
			return true
		}
	}
	return false
}

// ignoredOwned lists, sorted, the paths inside owns that git ignores, so a
// commit would silently skip them (issue #363). --directory collapses a wholly
// ignored directory into one "dir/" entry; such an entry is kept when owns
// covers it, and an owned file that exists inside it is reported by its own
// path. flywheel's own bookkeeping is never reported.
func ignoredOwned(wd string, owns []string) ([]string, error) {
	out, err := gitRead(wd, []string{"ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory"})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, p := range strings.Split(out, "\x00") {
		p = filepath.ToSlash(p)
		if p == "" || isFlywheelOwnPath(strings.TrimSuffix(p, "/")) {
			continue
		}
		if ownsContains(owns, p) {
			seen[p] = true
			continue
		}
		if !strings.HasSuffix(p, "/") {
			continue
		}
		dirOwned := false
		for _, o := range owns {
			o = filepath.ToSlash(o)
			if _, neg := negatedEntry(o); neg || !strings.HasPrefix(o, p) {
				continue
			}
			if isPlainFile(o) {
				if ownsNegated(owns, o) {
					continue
				}
				if _, err := os.Stat(filepath.Join(wd, filepath.FromSlash(o))); err == nil {
					seen[o] = true
				}
				continue
			}
			dirOwned = true
		}
		if dirOwned {
			seen[p] = true
		}
	}
	ignored := make([]string, 0, len(seen))
	for p := range seen {
		ignored = append(ignored, p)
	}
	sort.Strings(ignored)
	return ignored, nil
}

// explicitlyOwned reports whether owns names p itself: an entry equal to p, a
// glob pattern matching p, or, for a directory entry p ("dir/"), a plain file
// entry inside it. A path only under an owned directory is not explicit, and
// a path a negated entry ("!path") covers is not owned at all.
func explicitlyOwned(owns []string, p string) bool {
	p = filepath.ToSlash(p)
	if ownsNegated(owns, p) {
		return false
	}
	for _, o := range owns {
		o = filepath.ToSlash(o)
		if _, neg := negatedEntry(o); neg {
			continue
		}
		if o == p {
			return true
		}
		if strings.ContainsAny(o, "*?[") {
			if m, _ := path.Match(o, p); m {
				return true
			}
			continue
		}
		if strings.HasSuffix(p, "/") && isPlainFile(o) && strings.HasPrefix(o, p) {
			return true
		}
	}
	return false
}

// isPlainFile reports whether an owns entry names one file: neither a
// directory ("dir/") nor a glob pattern.
func isPlainFile(o string) bool {
	return !strings.HasSuffix(o, "/") && !strings.ContainsAny(o, "*?[")
}

// isPathDelim splits a gate's output into path tokens on whitespace or ':',
// matching how compilers and test runners print "file.go:12: message".
func isPathDelim(r rune) bool {
	return r == ':' || unicode.IsSpace(r)
}

// inconclusivePaths scans a failing gate's combined output for repo-relative
// path tokens naming a file that exists in wd, and returns the paths outside
// owns that are also currently changed against HEAD (per changedPaths), in
// first-seen order with duplicates removed. It returns nil the moment the
// output names any path inside owns (issue #162): naming an owns path makes
// the failure ordinary, however many outside paths it also names. It also
// returns nil when no outside changed path is named, or changedPaths fails.
func inconclusivePaths(wd string, owns []string, out []byte) []string {
	changed, err := changedPaths(wd)
	if err != nil {
		return nil
	}
	changedSet := make(map[string]bool, len(changed))
	for _, p := range changed {
		changedSet[p] = true
	}
	seen := make(map[string]bool)
	var outside []string
	for _, tok := range strings.FieldsFunc(string(out), isPathDelim) {
		p := filepath.ToSlash(tok)
		if _, err := os.Stat(filepath.Join(wd, filepath.FromSlash(p))); err != nil {
			continue
		}
		if ownsContains(owns, p) {
			return nil
		}
		if changedSet[p] && !seen[p] {
			seen[p] = true
			outside = append(outside, p)
		}
	}
	return outside
}

// inconclusiveNote builds the note for an inconclusive gate reading: "blocked
// by <paths>", comma-joined, at most five paths, the whole note capped at 200
// characters. A path an in-flight unit owns reads "<path> (owned by <task>)"
// (issue #365), so a shared gate failing on another unit's files names whose
// they are; owner may be nil, and returns "" for an unowned path.
func inconclusiveNote(paths []string, owner func(string) string) string {
	if len(paths) > 5 {
		paths = paths[:5]
	}
	listed := make([]string, len(paths))
	for i, p := range paths {
		listed[i] = p
		if owner != nil {
			if t := owner(p); t != "" {
				listed[i] = p + " (owned by " + t + ")"
			}
		}
	}
	note := "blocked by " + strings.Join(listed, ", ")
	if len(note) > 200 {
		note = note[:200]
	}
	return note
}

// missingNeedsState returns the refusal message for the first declared
// needs-state path (issue #136) not present in wd, or "" when every declared
// path exists (or none are declared). A trailing "/" marks a directory but
// does not change the presence check: os.Stat succeeds for a directory too.
func missingNeedsState(wd string, needsState []string) string {
	for _, p := range needsState {
		rel := strings.TrimSuffix(p, "/")
		if rel == "" {
			continue
		}
		full := filepath.Join(wd, filepath.FromSlash(rel))
		if _, err := os.Stat(full); err != nil {
			return fmt.Sprintf("needs-state %s is not in the workdir; pass --carry %s", p, p)
		}
	}
	return ""
}

// carryPaths copies each carry path from dir into wd before the gates run
// (issue #136), preserving the relative path and creating parent
// directories; a directory is copied recursively. A carried path that does
// not exist under dir is an error naming it.
func carryPaths(dir, wd string, carry []string) error {
	for _, p := range carry {
		rel := strings.TrimSuffix(p, "/")
		src := filepath.Join(dir, filepath.FromSlash(rel))
		if _, err := os.Stat(src); err != nil {
			return fmt.Errorf("carry %s: not found under %s", p, dir)
		}
		dst := filepath.Join(wd, filepath.FromSlash(rel))
		if err := copyPath(src, dst); err != nil {
			return fmt.Errorf("carry %s: %w", p, err)
		}
	}
	return nil
}

// copyPath copies src to dst: a single file is copied directly, a directory
// is walked and copied recursively, both preserving relative structure and
// creating parent directories as needed.
func copyPath(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return copyFileMode(src, dst, info.Mode())
	}
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		return copyFileMode(p, target, fi.Mode())
	})
}

// copyFileMode copies src to dst byte for byte with the given file mode,
// creating dst's parent directory and overwriting an existing dst so a
// repeated carry stays idempotent.
func copyFileMode(src, dst string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

// measureFiles returns the measured shape of every changed path inside the
// unit's owns — the same ownsContains the owns check uses — sorted by path.
// Paths outside owns and flywheel's own bookkeeping are never measured; a file
// that cannot be read is skipped rather than erroring (issue #130).
func measureFiles(wd string, owns []string, changed []string) []FileShape {
	var files []FileShape
	for _, p := range changed {
		if !ownsContains(owns, p) || isFlywheelOwnPath(p) {
			continue
		}
		fs, ok := fileShape(wd, p)
		if !ok {
			continue
		}
		files = append(files, fs)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files
}

// fileShape reads p inside wd and returns its measured shape: the line count
// and, for a Markdown file, the number of ATX heading lines. A file that
// cannot be read (deleted, say) reports ok=false so the caller skips it
// rather than erroring.
func fileShape(wd, p string) (FileShape, bool) {
	b, err := os.ReadFile(filepath.Join(wd, filepath.FromSlash(p)))
	if err != nil {
		return FileShape{}, false
	}
	fs := FileShape{Path: p}
	lines := strings.Split(string(b), "\n")
	switch {
	case len(b) == 0:
		// no lines
	case b[len(b)-1] == '\n':
		fs.Lines = len(lines) - 1
	default:
		fs.Lines = len(lines)
	}
	if strings.HasSuffix(strings.ToLower(p), ".md") {
		for _, line := range lines {
			if isATXHeading(line) {
				fs.Headings++
			}
		}
	}
	return fs, true
}

// isATXHeading reports whether line is a Markdown ATX heading line: its first
// non-space characters are one to six '#' followed by a space. The rule is
// deliberately simple and documented — no fenced-code tracking, no full
// Markdown parsing — so a '#' inside a code block still counts only when the
// whole line is a real ATX heading (issue #130).
func isATXHeading(line string) bool {
	line = strings.TrimLeft(line, " \t")
	if line == "" || line[0] != '#' {
		return false
	}
	h := 0
	for h < len(line) && line[h] == '#' {
		h++
	}
	return h >= 1 && h <= 6 && h < len(line) && line[h] == ' '
}
