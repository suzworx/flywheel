package flywheel

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Tokens is a run's token accounting, summed across the run's steps.
// Output never includes reasoning tokens: Reasoning is counted separately for every adapter.
type Tokens struct {
	Input      int `json:"input"`
	Output     int `json:"output"`
	Reasoning  int `json:"reasoning"`
	CacheRead  int `json:"cache_read"`
	CacheWrite int `json:"cache_write"`
}

// Event is one JSON object per line in .flywheel/events.jsonl. The event log
// is the source of truth; state.json and flywheel.md are derived from it.
type Event struct {
	TS      string `json:"ts"`
	Task    string `json:"task"`
	Kind    string `json:"kind"`
	Session string `json:"session,omitempty"`
	Model   string `json:"model,omitempty"`
	Attempt string `json:"attempt,omitempty"`
	RC      *int   `json:"rc,omitempty"`
	Reason  string `json:"reason,omitempty"`
	// Signal is a signal event's condition name (issue #37): a uniform record
	// of a run condition already detected and recorded under its own kind,
	// so the factory's troubles have one countable shape. Only the signal
	// kind may carry it.
	Signal  string   `json:"signal,omitempty"`
	Verdict string   `json:"verdict,omitempty"`
	Brief   string   `json:"brief,omitempty"`
	Needs   []string `json:"needs,omitempty"`
	Owns    []string `json:"owns,omitempty"`
	// Line is the product line a dispatched attempt belongs to (issue #69).
	Line string `json:"line,omitempty"`
	// Header is the parsed brief header (owns, needs, needs-state, gates,
	// live-gates, exclusive, review, sha256) carried by planned, amended and
	// dispatched events (issue #259): the gate set a pass is measured against
	// lives in the append-only log, not in a mutable file on disk. It is
	// authoritative over the brief file when present; Owns and Needs above
	// remain as a summary for consumers that read them.
	Header *BriefHeader `json:"header,omitempty"`
	// Commit is a landed event's commit id (flywheel land --commit) and the
	// HEAD commit of the workdir a validated/owns_checked reading was taken
	// at (issue #196), and on a finished event of a --worktree unit the
	// commit flywheel made of the attempt on fw/<task> (issue #391): "which
	// commit" has one name in the ledger.
	Commit string `json:"commit,omitempty"`
	// Base is the commit HEAD pointed at in the worker's tree when the attempt was
	// dispatched (issue #332), and on an agent's reviewed event the commit the
	// reviewed diff started from (issue #789).
	Base string `json:"base,omitempty"`
	Note string `json:"note,omitempty"`
	// Checkpoint is an unclean finished event's snapshot commit of the
	// attempt's changed owned files, kept under
	// refs/flywheel/checkpoints/<task>/<attempt> (issue #422).
	Checkpoint string `json:"checkpoint,omitempty"`
	// Uncommitted is a finished event's changed paths the attempt commit on
	// fw/<task> left out because they sit outside the attempt's owns (issue
	// #477), and a recommitted event's paths still outside the amended owns
	// (issue #897); validate fails the owns check while any of the latest
	// list's paths is still changed.
	Uncommitted []string `json:"uncommitted,omitempty"`
	// Paths is a recovered event's tasks the applied actions touched (issue
	// #422), and a worktree_discarded event's discarded paths (issue #851).
	Paths []string `json:"paths,omitempty"`
	// LeadImplemented marks a landed event whose unit the lead implemented
	// directly instead of a worker (issue #198). Omitted on ordinary landings.
	LeadImplemented bool    `json:"lead_implemented,omitempty"`
	Adapter         string  `json:"adapter,omitempty"`
	Worker          string  `json:"worker,omitempty"`  // a dispatched event's resolved worker name (issue #469); omitted on older events
	Variant         string  `json:"variant,omitempty"` // a dispatched event's worker reasoning variant (issue #473); omitted when unset and on older events
	Lead            string  `json:"lead,omitempty"`    // a dispatched event's lead session (flywheel run --session, default $FLYWHEEL_SESSION; issue #472); omitted when unset and on older events, never required
	Path            string  `json:"path,omitempty"`
	SHA256          string  `json:"sha256,omitempty"`
	Tokens          *Tokens `json:"tokens,omitempty"`
	Cost            float64 `json:"cost,omitempty"`
	Steps           int     `json:"steps,omitempty"`
	PeakReasoning   int     `json:"peak_reasoning,omitempty"`
	// Wrote is a finished event's distinct paths written by edit/write tool
	// calls during the attempt, sorted, at most 50 entries; empty when the
	// attempt made no edits (issue #163). It also holds the paths the worker
	// changed in the tree since dispatch (issue #463).
	Wrote []string `json:"wrote,omitempty"`
	// WroteFromTree is the subset of a finished event's Wrote that came only
	// from the tree, not from a tool observation: a shell write, say (issue
	// #463).
	WroteFromTree []string `json:"wrote_from_tree,omitempty"`
	// DeniedWrites is a finished event's worktree-relative, slash-separated,
	// sorted, distinct paths whose Write, Edit, MultiEdit or NotebookEdit the
	// harness denied during the attempt (issue #757).
	DeniedWrites []string `json:"denied_writes,omitempty"`
	// Linked is a worktree_setup event's needs-state "(link)" paths linked
	// from the repo into the task's worktree (issue #430).
	Linked []string `json:"linked,omitempty"`
	// Escaped is a worktree_setup event's entries inside the linked paths
	// that are links resolving into the main checkout (issue #460), and the
	// worktree's own node_modules entries that do the same (issue #819).
	Escaped []string `json:"escaped,omitempty"`
	// Inherited is a worktree_setup event's ancestor node_modules the
	// worktree would resolve packages from, having a package.json but no
	// node_modules of its own (issue #802).
	Inherited string `json:"inherited,omitempty"`
	// Copied is a worktree_setup event's needs-state "(copy)" and
	// worktree.carry paths copied from the repo into the task's worktree:
	// the paths only, never their contents (issue #471).
	Copied []string `json:"copied,omitempty"`
	// Installed is a worktree_setup event's needs-state "(install)" paths,
	// and Install the install command run for them, or "up to date
	// (<lockfile>)" when the lockfile's marker matched (issue #460).
	Installed []string `json:"installed,omitempty"`
	Install   string   `json:"install,omitempty"`
	// Staged is a staged event's, and an owns_checked event's, files the
	// brief's stage: lines copied before the gates (issue #781): from, to,
	// sha256 and copied (false when the destination already held the bytes).
	Staged []StagedFile `json:"staged,omitempty"`
	// Seeded is a dispatched event's staging files flywheel run seeded from
	// their existing destinations before the baseline (issue #898): from the
	// destination, to the staging path, sha256 and copied (always true).
	Seeded []StagedFile `json:"seeded,omitempty"`
	// VsBase is a vs-base gate's comparison against the unit's base (issue
	// #788), set on its validated event when its own reading failed plainly.
	VsBase *VsBaseReading `json:"vs_base,omitempty"`
	// Commands are the shell commands a worker ran, in order, at most 100,
	// each clipped to 300 characters (issue #365).
	Commands []string `json:"commands,omitempty"`
	// GatesUnrun are the gate ids of the attempt's effective header that no
	// recorded command contains (issue #365).
	GatesUnrun []string `json:"gates_unrun,omitempty"`
	// GatesStale are the gate ids a recorded command ran before the worker's
	// last write and none ran after it; disjoint from GatesUnrun (issue #948).
	GatesStale []string `json:"gates_stale,omitempty"`
	// Tree is a content tree hash (treeHash): the measured tree on validated,
	// the probed tree on gate_probed and the worker's tree at dispatch on
	// dispatched (issue #833).
	Tree string `json:"tree,omitempty"`
	// Panel is the panel a panel_scoped event scopes its tree to (issue #459).
	Panel []string `json:"panel,omitempty"`
	// ResetAt is a rate-limited finished event's parsed reset time, RFC 3339
	// (issue #383): the model is paused for every unit until then.
	ResetAt string `json:"reset_at,omitempty"`
	// LimitUtilization, LimitResetAt (RFC 3339) and LimitWindow are the
	// latest rate_limit_event a finished attempt's stream carried: the share
	// of the window used, its exact reset and the window name (issue #417).
	// A model whose latest finish used at least limits.rate_limit_pause_at
	// pauses until LimitResetAt, before the limit hits.
	LimitUtilization float64 `json:"limit_utilization,omitempty"`
	LimitResetAt     string  `json:"limit_reset_at,omitempty"`
	LimitWindow      string  `json:"limit_window,omitempty"`
	// Workdir is the git working tree a validated, owns_checked or inspected
	// reading was taken in, recorded only when it differs from the flywheel
	// root (issue #244): the ledger says where a reading happened, so verify
	// can resolve the tree object in the right repository. Omitted on
	// ordinary same-dir readings, so existing ledgers are unchanged.
	Workdir string `json:"workdir,omitempty"`
	// Slot is a dispatched attempt's unit slot, FLYWHEEL_SLOT (issue #697);
	// 0 when the worker's tree is not in a git repository.
	Slot int `json:"slot,omitempty"`
	// Skills is a dispatched attempt's skills: list, the skills the dispatch
	// prompt told the worker to load (issue #695).
	Skills []string `json:"skills,omitempty"`
	// Agent is a dispatched attempt's agent: name and AgentSHA256 the sha256
	// hex of the agent file it passed to claude --agents (issue #755).
	Agent       string `json:"agent,omitempty"`
	AgentSHA256 string `json:"agent_sha256,omitempty"`
	// SkillsLoaded is a claude attempt's finished event's skills its stream
	// loaded through the Skill tool, in order, each once (issue #695).
	SkillsLoaded []string `json:"skills_loaded,omitempty"`
	// LeadBuilt marks an inspected event of a unit with no dispatched attempt
	// after its latest planned event (issue #722), ChangedLines its changed
	// lines, and Exception why a lead-built pass over
	// lead_built.max_changed_lines was accepted.
	LeadBuilt    bool   `json:"lead_built,omitempty"`
	ChangedLines int    `json:"changed_lines,omitempty"`
	Exception    string `json:"exception,omitempty"`

	Gate       string            `json:"gate,omitempty"`
	Command    string            `json:"command,omitempty"`
	DurationMS int64             `json:"duration_ms,omitempty"`
	Outside    []string          `json:"outside,omitempty"`
	Churn      map[string]string `json:"churn,omitempty"` // owns_checked: outside path -> "line endings only" | "whitespace only" (issue #647)
	Baseline   map[string]string `json:"baseline,omitempty"`
	Baselined  []string          `json:"baselined,omitempty"`
	Attributed []string          `json:"attributed,omitempty"`
	// Ignored lists owned paths git ignores, so never commits (issue #363).
	Ignored []string `json:"ignored,omitempty"`
	// Files is an owns_checked event's measured shape of every changed path
	// inside the unit's owns, sorted by path (issue #130), so a truncated
	// document is visible in the ledger without re-reading the tree.
	Files []FileShape `json:"files,omitempty"`
	// Markers is an owns_checked event's "<path>:<line>" git conflict marker
	// lines in the changed paths (issue #698); a reading with any is not clean.
	Markers []string `json:"markers,omitempty"`
	// Dropped is an owns_checked event's "<path>: <line>" lines the merged
	// integration commits added to a changed owned file that the tree no
	// longer holds (issue #770); a reading with any is not clean.
	Dropped []string `json:"dropped,omitempty"`
	// FixLines is an owns_checked event's "<path>: <n> line(s) from fix <sha12>
	// <subject>" entries for lines the unit removed that an earlier fix commit
	// added (issue #940). A reading, never a gate: it never affects whether a
	// reading is clean.
	FixLines []string `json:"fix_lines,omitempty"`
	// Worktrees is a dispatched event's snapshot of the repo's OTHER
	// worktrees at dispatch time: worktree path -> {path -> sha256} for every
	// path changedPaths reports there (issue #87). Nil when dir is not a git
	// repo or the repo has no other worktrees.
	Worktrees map[string]map[string]string `json:"worktrees,omitempty"`
	Persona   string                       `json:"persona,omitempty"`
	GoalID    string                       `json:"goal_id,omitempty"`
	Goal      *GoalSpec                    `json:"goal,omitempty"`
	// Increment is a dispatched event's increment number when `flywheel run --increment N` sent only
	// increment N of the brief (issue #83); 0 means the whole brief.
	Increment int `json:"increment,omitempty"`
	// Issue is the tracker issue a planned event links to (flywheel brief
	// --from-issue, issue #457); only the planned kind may carry it.
	Issue int `json:"issue,omitempty"`
	// Source "external" marks a validated or owns_checked reading flywheel did
	// not measure (issue #367): flywheel attest records a run elsewhere (CI on
	// the PR, say) that measured a named commit. Such a reading must carry
	// Evidence, Commit and Session. Source "observed" marks a validated
	// reading of an observe: line (issue #842), gate obs<n>: a check only a
	// person can make, recorded by the lead with flywheel observe on the
	// unit's current tree. It must carry Evidence (a photo or reference) and
	// Session. Empty on every reading flywheel measured.
	Source string `json:"source,omitempty"`
	// Learning fields (issue #38): a learning event carries severity, title,
	// observed, evidence, ask and signals; a dismissed event carries id
	// (the learning it targets, ^L-[0-9]+$) and reuses Note for the reason.
	// Evidence is also an external reading's URL or reference of the run that
	// measured it (issue #367).
	// Scope is a learning's audience (issue #409): "flywheel" (the default when
	// empty, so every older learning stays flywheel-scoped) is feedback about
	// flywheel and goes upstream; "project" is the project's own and stays local.
	Scope    string   `json:"scope,omitempty"`
	Severity string   `json:"severity,omitempty"`
	Title    string   `json:"title,omitempty"`
	Observed string   `json:"observed,omitempty"`
	Evidence string   `json:"evidence,omitempty"`
	Ask      string   `json:"ask,omitempty"`
	Signals  []string `json:"signals,omitempty"`
	ID       string   `json:"id,omitempty"`
	// Review finding fields (issue #389): a review_finding event reuses
	// Severity (blocker, major, minor or nit), Title (the claim), Observed (the
	// failure scenario), Ask (the fix hint) and Path (the file), and adds the
	// file line (LineNo: Line and "line" are already the product line), the
	// Category and a stable Finding id <task>-r<round>-<n>.
	LineNo   int    `json:"line_no,omitempty"`
	Category string `json:"category,omitempty"`
	Finding  string `json:"finding,omitempty"`
	// Reanchored fields (issue #436): a reanchored event acknowledges one
	// explained chain break. File is the log file as LogChain.File names it,
	// BreakPrev the break line's dangling prev (full hex); it reuses LineNo
	// (the break line), SHA256 (lineHash of the break line), Reason (reordered
	// or removed) and Note (why).
	File      string `json:"file,omitempty"`
	BreakPrev string `json:"break_prev,omitempty"`
	// Release audit fields (issue #420): a release_audited event names the
	// audited Version (the tag, v0.21.1) and its Checks as "name=status"
	// strings in the order they ran; it reuses Session, Verdict (pass, fail or
	// inconclusive) and Note (the one-line summary).
	Version string   `json:"version,omitempty"`
	Checks  []string `json:"checks,omitempty"`
	// Improvement fields: an improvement event carries its Cause (the overrun's
	// cause), Change (the change it opens), Metric (the number it should move)
	// and Expected (that number's target); an improvement_outcome carries
	// Measured, its reading of Metric. Expected and Measured are numbers
	// ParseFloat accepts. Only the improvement and improvement_outcome kinds may
	// carry them.
	Cause    string `json:"cause,omitempty"`
	Change   string `json:"change,omitempty"`
	Metric   string `json:"metric,omitempty"`
	Expected string `json:"expected,omitempty"`
	Measured string `json:"measured,omitempty"`
	// Health is a health event's snapshot of the factory (issue #528); only the
	// health kind may carry it.
	Health *HealthSnapshot `json:"health,omitempty"`
	// Until is a suspended event's thaw time, RFC 3339 (issue #572): past it
	// the factory is no longer suspended, without an unsuspended event. Empty
	// when the suspension lasts until flywheel resume; only suspended carries it.
	Until string `json:"until,omitempty"`
	// Stop marks a suspended event that also stops every live worker at its
	// next lease tick (flywheel suspend --stop, issue #572): each attempt ends
	// with finished reason "suspended", checkpointed and its session kept, and
	// flywheel resume re-dispatches it. Only suspended carries it.
	Stop bool `json:"stop,omitempty"`
	// Step and Result are a shipped event's ship step (one of ShipSteps) and
	// its outcome (ok, skip or fail) (issue #457); only the shipped kind may
	// carry them. The event reuses Attempt, Commit (fw/<task>'s HEAD after the
	// step) and Note (the reason, conflict paths or failing gates).
	Step   string `json:"step,omitempty"`
	Result string `json:"result,omitempty"`
	// Gates is a ci_failed event's gate commands of the brief the failing
	// tree passed (issue #776); only the ci_failed kind may carry them.
	Gates []string `json:"gates,omitempty"`
	// Route is a dispatched event's routing choice (issue #474); omitted when
	// the worker has no routing block, when --model was given, and on older events.
	Route *RouteChoice `json:"route,omitempty"`
	// Rule is a dispatch_refused event's refusing rule (issue #651): a
	// RuleRefusal's Rule, or dispatch-lock when the dispatch lock could not be
	// taken; only dispatch_refused may carry it.
	Rule string `json:"rule,omitempty"`
	// Group is the group:<id> (GroupTask) a reading or record was made for
	// (issue #775): flywheel validate --group runs a group's gates once on one
	// combined tree and records a reading per member, each tagged with it. Only
	// validated, owns_checked, inspected and landed may carry it.
	Group string `json:"group,omitempty"`
	// Workshop events (docs/design/workshops.md). A transferred event moves
	// item Task from workshop From (empty on its first transfer) to workshop To
	// and may name the handed-over artifact in Path and SHA256. A skipped event
	// names the Workshop skipped and the reason in Note. An escape event names
	// the Workshop whose gauges should have caught the defect, the defect in
	// Note, and optionally From, the workshop that found it.
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
	Workshop string `json:"workshop,omitempty"`
	// Prev is the lineHash of the log's last complete line when this event was
	// appended (issue #57): the tamper-evidence chain `flywheel verify --log`
	// checks. Set by AppendEvents only; any value a caller supplies is overwritten.
	Prev string `json:"prev,omitempty"`
}

// kinds is the set of event kinds understood by Derive.
var kinds = map[string]bool{
	"planned":         true,
	"dispatched":      true,
	"started":         true,
	"worker_plan":     true,
	"no-plan":         true,
	"off-course":      true,
	"finished":        true,
	"report":          true,
	"reviewed":        true,
	"blocked":         true,
	"lost":            true,
	"withdrawn":       true, // a plan taken back (issue #479): task and note required
	"landed":          true,
	"amended":         true,
	"lead_edit":       true,
	"validated":       true,
	"owns_checked":    true,
	"inspected":       true,
	"staffed":         true,
	"session_start":   true,
	"session_command": true,
	"session_end":     true,
	"goal":            true,
	"learning":        true,
	"dismissed":       true,
	"signal":          true,
	"excepted":        true,
	"allow_untriaged": true,
	"audited":         true,
	"probed":          true,
	"sharded":         true,
	"review_finding":  true,
	// finding_response is an answer to one review finding (issue #389): the
	// worker's fixed or disputed, a missing answer the framework records, or a
	// lead's dismissal (disputed, Note "dismissed: ...").
	"finding_response": true,
	"note":             true,
	// rebased records `flywheel rebase` moving a unit onto a new base (issue
	// #414): Base is the new base, Note "was <old>, onto <ref>".
	"rebased": true,
	// land_corrected supersedes the commit a landed event recorded (issue
	// #673): Commit the corrected commit, Tree its landed tree, Note the
	// reason and Session the lead session, all required. The old event stays.
	"land_corrected": true,
	// group_reviewed closes one group review (issue #420): Task group:<id>,
	// Verdict pass or correct, Tree the integration tree, Note the members,
	// conflicts and group gate results.
	"group_reviewed": true,
	// worktree_setup records `flywheel run --worktree` preparing the task's
	// worktree before dispatch (issue #430): Linked, Escaped (issue #460),
	// Copied (issue #471), Installed and Install (issue #460), Inherited
	// (issue #802), RC, DurationMS and Note (the setup output tail).
	"worktree_setup": true,
	// staged records `flywheel validate` applying the brief's stage: lines
	// before the gates (issue #781): Staged the files, Attempt and Workdir.
	"staged": true,
	// unstaged records `flywheel unstage` removing the staging copies validate
	// applied (issue #781): Staged the files whose sources it removed, Workdir.
	"unstaged": true,
	// recovered records `flywheel recover --apply` (issue #422): Note the
	// safe actions applied, Paths the tasks they touched.
	"recovered": true,
	// reanchored acknowledges one explained chain break, append-only (issue
	// #436): File, LineNo, BreakPrev, SHA256, Reason and Note.
	"reanchored": true,
	// release_audited closes one `flywheel audit --release` (issue #420):
	// Version, Checks, Session, Verdict and Note.
	"release_audited": true,
	// health is the controller's periodic record of the factory (issue
	// #528): no task, Health the snapshot (counts, paused models, the
	// oldest in-flight unit, the controller generation and flywheel version).
	"health": true,
	// shipped records one step of `flywheel ship` (issue #457): Step, Result,
	// Attempt, Commit (fw/<task>'s HEAD after the step) and Note.
	"shipped": true,
	// ci_failed records CI failing on a unit's PR after every gate in its
	// brief passed (issue #776): Task, Attempt, Note "<PR ref>: <failing
	// checks>" and Gates (the brief's gate commands at that moment). Written
	// by ship's ci step and by flywheel log; inspect refuses the next pass
	// (rule ci-escape) until the brief gains a gate.
	"ci_failed": true,
	// gate_probed records one gate run on the base tree by `flywheel lint
	// --probe --task` (issue #544): Gate (the 1-based index), Command, RC,
	// DurationMS, Reason (the first output line) and Commit. Informational: it
	// may precede the task's planned event and never changes a task's state.
	"gate_probed": true,
	// panel_scoped records that a small unit's tree needs only Panel, not the
	// configured review panel (issue #459): Task, Tree (the tree the members
	// review), Panel and Note (the changed lines against
	// review.panel_min_lines). panelFor reads it for exactly that tree.
	"panel_scoped": true,
	// suspended freezes the whole factory (issue #572): no task, Session who
	// froze it, Note the reason, Until the optional thaw time. Every dispatch
	// path refuses while it holds (FactorySuspended).
	"suspended": true,
	// unsuspended thaws a suspended factory (issue #572): no task, Session who
	// thawed it and Note.
	"unsuspended": true,
	// dispatch_refused records a flywheel run that returned before dispatched
	// (issue #651): Task, Rule (the refusal's rule, or dispatch-lock) and Note
	// (the refusal text). It never changes a task's status; Derive shows it as
	// TaskState.Refused until a later dispatched.
	"dispatch_refused": true,
	// resource_wait records validate starting to wait for a resource lock
	// another holder has (issue #697): Task, Attempt, Gate, Command, Persona
	// supervisor, Workdir and Note "waiting for resource <name> (<holder>)".
	// It never changes a task's status; the gate's later validated event ends
	// the wait, and the factory shows it live until then.
	"resource_wait": true,
	// worktree_discarded records `flywheel worktree remove --discard` dropping
	// a dirty worktree's edits (issue #851), appended before the removal: no
	// task, Workdir the absolute worktree, Commit its HEAD, Paths every
	// discarded path, Session (all three required) and Note "branch <b>" plus
	// the lead's note.
	"worktree_discarded": true,
	// retro records the lead's retrospective after a landed unit (issue #854):
	// Task, Session and Note required, Paths the agents, briefs or skills the
	// retro changed (repo-relative), empty when it changed none (--none).
	"retro": true,
	// recommitted records `flywheel worktree commit` re-running the attempt
	// commit against the task's current owns (issue #897): Task, Session (both
	// required), Attempt, Commit (omitted when nothing was committed),
	// Uncommitted (the paths still outside owns) and Note. It changes no
	// status; validate's owns check reads its Uncommitted as a finished's.
	"recommitted": true,
	// browser records one `flywheel browser` step: Task the unit, Session, Note
	// the step line, RC 0 or 1, Reason the error's first line. Only a unit whose
	// brief grants `tools: browser` may take one.
	"browser": true,
	// desktop records one `flywheel desktop` step, with the same fields as
	// browser and the same `tools:` grant.
	"desktop": true,
	// transferred moves an item from one workshop to another (rule WS1 of
	// docs/design/workshops.md): Task, To (From empty on its first transfer),
	// and optionally the handed-over Path and SHA256.
	"transferred": true,
	// skipped records the lead skipping a workshop with a reason (rule WS2):
	// Task, Workshop, Note and Session.
	"skipped": true,
	// escape records a defect found downstream that a workshop should have
	// caught (rule WS5): Task, Workshop (the one that should have caught it),
	// Note (the defect) and optionally From (the workshop that found it).
	"escape": true,
	// tool_scanned records `flywheel toolroom vet` reading a fetched tree: Path
	// the tree's key, SHA256 its tree hash, Session optional (the session that
	// read the report, which approve refuses as the reviewer). Task-less.
	"tool_scanned": true,
	// tool_vetted records `flywheel toolroom approve` on a scanned tree: Path,
	// SHA256, Verdict (approve or reject), Session and Note; Reason is set only
	// when the reviewer scanned the tree too (--same-session-reason). Task-less.
	"tool_vetted": true,
	// tool_installed records a vetted tree installed at its one Paths entry:
	// Path, SHA256 and the install dir. Task-less.
	"tool_installed": true,
	// improvement records one change a retro opened for the cause of an overrun:
	// ID I-<n>, Session, Cause, Change, Metric and Expected required; Task and
	// GoalID optional.
	"improvement": true,
	// improvement_outcome records a later retro's verdict on an improvement: ID
	// the improvement, Session, Verdict kept or dropped and Measured required.
	"improvement_outcome": true,
}

// kindList names every kind, sorted, for Validate's unknown-kind error (issue
// #739): built from kinds so the message cannot drift from the map.
var kindList = strings.Join(slices.Sorted(maps.Keys(kinds)), ", ")

// ShipSteps are the steps `flywheel ship` runs, in order (issue #457); a
// shipped event's Step must be one of them. The local half runs preflight
// through gates; the remote half pushes, opens or reuses the PR, waits for
// CI, squash merges, records the landing and closes the issue.
var ShipSteps = []string{"preflight", "commit", "merge-base", "gates", "push", "pr", "ci", "merge", "landed", "closed"}

// shipResults are the outcomes a shipped event's Result may carry.
var shipResults = map[string]bool{"ok": true, "skip": true, "fail": true}

// HealthSnapshot is a health event's record of the factory at its ts (issue
// #528): the unit counts, the models a rate limit pauses, the oldest in-flight
// unit, the controller lock generation and the flywheel version. Finished
// excludes the rate-limited units, which RateLimited counts once (issue #552).
// StaleAfter is the age past which the record is stale, a Go duration such as
// "10m0s" the writer records so every reader agrees; "" from an older writer.
type HealthSnapshot struct {
	Running              int           `json:"running"`
	Stalled              int           `json:"stalled"`
	RateLimited          int           `json:"rate_limited"`
	Finished             int           `json:"finished"`
	StaleAfter           string        `json:"stale_after,omitempty"`
	Andon                int           `json:"andon"`
	PausedModels         []PausedModel `json:"paused_models,omitempty"`
	OldestInFlight       string        `json:"oldest_in_flight,omitempty"` // "T3 42m"; "" when none
	ControllerGeneration int           `json:"controller_generation"`
	Version              string        `json:"version,omitempty"`
}

// PausedModel is one model a rate limit pauses and its reset, RFC 3339.
type PausedModel struct {
	Model   string `json:"model"`
	ResetAt string `json:"reset_at"`
}

// learningScopeOK reports whether s is a learning scope (issue #409): empty
// (flywheel), "flywheel" or "project".
func learningScopeOK(s string) bool {
	return s == "" || s == "flywheel" || s == "project"
}

// FindingSeverities is the set of severities a review_finding event may carry
// (issue #389), most severe first.
var FindingSeverities = []string{"blocker", "major", "minor", "nit"}

// findingSeverityOK reports whether s is one of FindingSeverities.
func findingSeverityOK(s string) bool {
	for _, v := range FindingSeverities {
		if v == s {
			return true
		}
	}
	return false
}

// Signals is the set of condition names a signal event may carry (issue #37):
// no-plan, off-course, no-writes, capped, provider-error, stalled, silent,
// failed-dirty, git-write and permission-denied. no-writes and failed-dirty
// are still derived states in the factory view; run.go emits the others where
// it detects them (git-write when the worktree's git history changed during an
// attempt, issue #314; permission-denied when a clean stop's result line
// carried permission denials, issue #364).
var Signals = map[string]bool{
	"no-plan": true, "off-course": true, "no-writes": true, "capped": true,
	"provider-error": true, "stalled": true, "silent": true, "failed-dirty": true,
	"git-write": true, "permission-denied": true, "workshop-over": true,
}

// severities is the set of severities a learning event may carry.
var severities = map[string]bool{"P0": true, "P1": true, "P2": true}

// learningIDOK reports whether s matches ^L-[0-9]+$.
func learningIDOK(s string) bool {
	if len(s) < 3 || s[0] != 'L' || s[1] != '-' {
		return false
	}
	for i := 2; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// improvementIDOK reports whether s matches ^I-[0-9]+$.
func improvementIDOK(s string) bool {
	if len(s) < 3 || s[0] != 'I' || s[1] != '-' {
		return false
	}
	for i := 2; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// isTaskChar reports whether c is allowed in a task id: ^[A-Za-z0-9._-]+$.
func isTaskChar(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' ||
		c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-'
}

func taskOK(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isTaskChar(s[i]) {
			return false
		}
	}
	return true
}

// attemptOK reports whether s matches ^[rc][0-9]+$: r1 first fresh run,
// c1.. corrections.
func attemptOK(s string) bool {
	if len(s) < 2 || s[0] != 'r' && s[0] != 'c' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// floorLevel reports whether kind may carry an empty task: staffed, lead_edit
// and the three session kinds describe the floor itself rather than a task,
// goal events are validated against Goal instead of Task, probed events
// come from the doctor probe run, sharded events are seal records, and a note
// is a journal line that may or may not name a task (issue #409).
func floorLevel(kind string) bool {
	switch kind {
	case "staffed", "lead_edit", "goal", "session_start", "session_command", "session_end", "probed", "sharded", "note", "recovered", "reanchored", "release_audited", "health", "suspended", "unsuspended", "worktree_discarded", "tool_scanned", "tool_vetted", "tool_installed", "improvement", "improvement_outcome":
		return true
	default:
		return false
	}
}

// externalReadingOK reports whether a reading is sound as to its source: a
// reading flywheel measured always is; an external one (issue #367) must name
// the evidence, the session that attested it and the commit it measured.
// An observed one (issue #842) must name the evidence and the session.
func externalReadingOK(e Event) bool {
	switch e.Source {
	case "external":
		return e.Evidence != "" && e.Session != "" && CommitOK(e.Commit)
	case "observed":
		return e.Evidence != "" && e.Session != ""
	}
	return true
}

// Validate enforces the task pattern, the attempt pattern, the kind set and
// the reviewed-requires-verdict rule. A signal event must carry a Signal from
// the exported Signals set, and no other kind may carry one. staffed,
// lead_edit, session_start, session_command, session_end and probed are
// floor-level events: they may carry an empty task (every other kind requires
// one) but staffed, lead_edit and the two session-boundary kinds must carry a
// session, and session_command must also carry a note.
func Validate(e Event) error {
	// A group's own records (issue #420) carry Task group:<id>.
	if !floorLevel(e.Kind) && !taskOK(e.Task) && !groupTaskOK(e.Task) {
		return fmt.Errorf("event task %q does not match ^[A-Za-z0-9._-]+$", e.Task)
	}
	if e.Kind == "staffed" && e.Session == "" {
		return fmt.Errorf("staffed event must carry a session")
	}
	if e.Kind == "lead_edit" && e.Session == "" {
		return fmt.Errorf("lead_edit event must carry a session")
	}
	if e.Kind == "worktree_discarded" && (e.Workdir == "" || len(e.Paths) == 0 || e.Session == "") {
		return fmt.Errorf("worktree_discarded event must carry a workdir, paths and a session")
	}
	if e.Kind == "retro" && (e.Session == "" || e.Note == "") {
		return fmt.Errorf("retro event must carry a session and a note")
	}
	if e.Kind == "improvement" {
		if !improvementIDOK(e.ID) {
			return fmt.Errorf("improvement event id %q does not match ^I-[0-9]+$", e.ID)
		}
		if e.Session == "" || e.Cause == "" || e.Change == "" || e.Metric == "" {
			return fmt.Errorf("improvement event must carry a session, a cause, a change and a metric")
		}
		if _, err := strconv.ParseFloat(e.Expected, 64); err != nil {
			return fmt.Errorf("improvement event expected %q is not a number", e.Expected)
		}
		if e.Task != "" && !taskOK(e.Task) {
			return fmt.Errorf("event task %q does not match ^[A-Za-z0-9._-]+$", e.Task)
		}
	}
	if e.Kind == "improvement_outcome" {
		if !improvementIDOK(e.ID) {
			return fmt.Errorf("improvement_outcome event id %q does not match ^I-[0-9]+$", e.ID)
		}
		if e.Session == "" || (e.Verdict != "kept" && e.Verdict != "dropped") || e.Measured == "" {
			return fmt.Errorf("improvement_outcome event must carry an improvement id, a session, a verdict of kept or dropped and a measured value")
		}
		if _, err := strconv.ParseFloat(e.Measured, 64); err != nil {
			return fmt.Errorf("improvement_outcome event measured %q is not a number", e.Measured)
		}
	}
	if e.Kind != "improvement" && e.Kind != "improvement_outcome" && (e.Cause != "" || e.Change != "" || e.Metric != "" || e.Expected != "" || e.Measured != "") {
		return fmt.Errorf("event kind %q cannot carry improvement fields", e.Kind)
	}
	if (e.Kind == "session_start" || e.Kind == "session_end") && e.Session == "" {
		return fmt.Errorf("%s event must carry a session", e.Kind)
	}
	if e.Kind == "session_command" {
		if e.Session == "" {
			return fmt.Errorf("session_command event must carry a session")
		}
		if e.Note == "" {
			return fmt.Errorf("session_command event must carry a note")
		}
	}
	if e.Goal != nil && e.Kind != "goal" {
		return fmt.Errorf("event kind %q cannot carry a goal", e.Kind)
	}
	if e.Kind == "goal" {
		if e.Goal == nil {
			return fmt.Errorf("goal event must carry a goal spec")
		}
		if !taskOK(e.Goal.ID) {
			return fmt.Errorf("goal id %q does not match ^[A-Za-z0-9._-]+$", e.Goal.ID)
		}
		if e.Goal.Title == "" {
			return fmt.Errorf("goal event must carry a non-empty title")
		}
		if !goalStatuses[e.Goal.Status] {
			return fmt.Errorf("goal status %q is not one of active, met, failed, abandoned", e.Goal.Status)
		}
	}
	if !kinds[e.Kind] {
		return fmt.Errorf("event kind %q is not one of %s", e.Kind, kindList)
	}
	if (e.Kind == "staged" || e.Kind == "unstaged") && len(e.Staged) == 0 {
		return fmt.Errorf("%s event must carry the staged files", e.Kind)
	}
	if e.Kind == "resource_wait" && (!taskOK(e.Task) || e.Gate == "" || e.Note == "") {
		return fmt.Errorf("resource_wait event must carry a task, a gate and a note")
	}
	if e.Kind == "gate_probed" && (e.Task == "" || e.Gate == "" || e.Command == "" || e.RC == nil) {
		return fmt.Errorf("gate_probed event must carry a task, gate, command and rc")
	}
	if e.Kind == "panel_scoped" && (e.Task == "" || e.Tree == "" || len(e.Panel) == 0) {
		return fmt.Errorf("panel_scoped event must carry a task, tree and a non-empty panel")
	}
	if (e.Kind == "suspended" || e.Kind == "unsuspended") && (e.Session == "" || e.Task != "") {
		return fmt.Errorf("%s event must carry a session and no task", e.Kind)
	}
	if e.Until != "" {
		if e.Kind != "suspended" {
			return fmt.Errorf("event kind %q cannot carry an until", e.Kind)
		}
		if _, err := time.Parse(time.RFC3339, e.Until); err != nil {
			return fmt.Errorf("suspended until %q is not RFC 3339", e.Until)
		}
	}
	if e.Stop && e.Kind != "suspended" {
		return fmt.Errorf("event kind %q cannot carry stop", e.Kind)
	}
	if e.Kind == "shipped" {
		if !slices.Contains(ShipSteps, e.Step) {
			return fmt.Errorf("shipped step %q is not one of %s", e.Step, strings.Join(ShipSteps, ", "))
		}
		if !shipResults[e.Result] {
			return fmt.Errorf("shipped result %q is not one of ok, skip, fail", e.Result)
		}
	} else if e.Step != "" || e.Result != "" {
		return fmt.Errorf("event kind %q cannot carry a step or result", e.Kind)
	}
	if e.Kind == "health" && (e.Health == nil || e.Task != "") {
		return fmt.Errorf("health event must carry a health snapshot and no task")
	}
	if e.Health != nil && e.Kind != "health" {
		return fmt.Errorf("event kind %q cannot carry a health snapshot", e.Kind)
	}
	if e.Kind == "release_audited" {
		if e.Task != "" || e.Session == "" || e.Version == "" || len(e.Checks) == 0 {
			return fmt.Errorf("release_audited event must carry a session, a version and at least one check, and no task")
		}
		if e.Verdict != "pass" && e.Verdict != "fail" && e.Verdict != "inconclusive" {
			return fmt.Errorf("release_audited verdict %q is not one of pass, fail, inconclusive", e.Verdict)
		}
	} else if e.Version != "" || len(e.Checks) > 0 {
		return fmt.Errorf("event kind %q cannot carry a version or checks", e.Kind)
	}
	if e.Kind == "reanchored" {
		if e.Note == "" || e.File == "" || e.BreakPrev == "" || e.SHA256 == "" || e.Task != "" || e.LineNo < 1 {
			return fmt.Errorf("reanchored event must carry a note, file, line_no, break_prev and sha256, and no task")
		}
		if e.Reason != "reordered" && e.Reason != "removed" {
			return fmt.Errorf("reanchored reason %q is not one of reordered, removed", e.Reason)
		}
	} else if e.File != "" || e.BreakPrev != "" {
		return fmt.Errorf("event kind %q cannot carry file or break_prev", e.Kind)
	}
	if e.Kind == "recovered" && (e.Note == "" || e.Task != "") {
		return fmt.Errorf("recovered event must carry a note (the actions applied) and no task (Paths names them)")
	}
	if e.Checkpoint != "" && e.Kind != "finished" {
		return fmt.Errorf("event kind %q cannot carry a checkpoint", e.Kind)
	}
	if len(e.Uncommitted) > 0 && e.Kind != "finished" && e.Kind != "recommitted" {
		return fmt.Errorf("event kind %q cannot carry uncommitted", e.Kind)
	}
	if e.Kind == "recommitted" && (!taskOK(e.Task) || e.Session == "") {
		return fmt.Errorf("recommitted event must carry a task and a session")
	}
	if e.Kind == "tool_scanned" && (e.Task != "" || e.Path == "" || e.SHA256 == "") {
		return fmt.Errorf("tool_scanned event must carry a path and sha256, and no task")
	}
	if e.Kind == "tool_vetted" && (e.Task != "" || e.Path == "" || e.SHA256 == "" || e.Session == "" || e.Note == "" ||
		e.Verdict != "approve" && e.Verdict != "reject") {
		return fmt.Errorf("tool_vetted event must carry a path, sha256, session, note and verdict approve or reject, and no task")
	}
	if e.Kind == "tool_installed" && (e.Task != "" || e.Path == "" || e.SHA256 == "" || len(e.Paths) != 1) {
		return fmt.Errorf("tool_installed event must carry a path, sha256 and one install path, and no task")
	}
	if e.Kind == "group_reviewed" && (!groupTaskOK(e.Task) || e.Verdict != "pass" && e.Verdict != "correct") {
		return fmt.Errorf("group_reviewed event must carry a group:<id> task and verdict pass or correct")
	}
	// An amended event naming an attempt acknowledges that correction's delta
	// is not retained (issue #452): only a correction (c*) can be named, and
	// the why is required. That the attempt was dispatched is checked by
	// flywheel log, which has the events.
	if e.Kind == "amended" && e.Attempt != "" {
		if !isCorrection(e.Attempt) {
			return fmt.Errorf("amended event attempt %q must be a correction attempt (c*)", e.Attempt)
		}
		if e.Note == "" {
			return fmt.Errorf("amended event acknowledging %s must carry a note (why its delta is not retained)", e.Attempt)
		}
	}
	if e.Kind == "withdrawn" && (!taskOK(e.Task) || e.Note == "") {
		return fmt.Errorf("withdrawn event must carry a task and a note (why the plan is taken back)")
	}
	if e.Kind == "ci_failed" && (!taskOK(e.Task) || e.Note == "") {
		return fmt.Errorf("ci_failed event must carry a task and a note (the PR and its failing checks)")
	}
	if e.Kind == "transferred" && (!taskOK(e.Task) || e.To == "" || e.From == e.To) {
		return fmt.Errorf("transferred event must carry a task and a to workshop different from from")
	}
	if e.Kind == "skipped" && (!taskOK(e.Task) || e.Workshop == "" || e.Note == "" || e.Session == "") {
		return fmt.Errorf("skipped event must carry a task, a workshop, a note (the reason) and a session")
	}
	if e.Kind == "escape" && (!taskOK(e.Task) || e.Workshop == "" || e.Note == "") {
		return fmt.Errorf("escape event must carry a task, a workshop (the one that should have caught it) and a note (the defect)")
	}
	if e.To != "" && e.Kind != "transferred" {
		return fmt.Errorf("event kind %q cannot carry to", e.Kind)
	}
	if e.From != "" && e.Kind != "transferred" && e.Kind != "escape" {
		return fmt.Errorf("event kind %q cannot carry from", e.Kind)
	}
	if e.Workshop != "" && e.Kind != "skipped" && e.Kind != "escape" {
		return fmt.Errorf("event kind %q cannot carry workshop", e.Kind)
	}
	if len(e.Gates) > 0 && e.Kind != "ci_failed" {
		return fmt.Errorf("event kind %q cannot carry gates", e.Kind)
	}
	if e.Kind == "dispatch_refused" && (!taskOK(e.Task) || e.Rule == "") {
		return fmt.Errorf("dispatch_refused event must carry a task and a rule")
	}
	if e.Rule != "" && e.Kind != "dispatch_refused" {
		return fmt.Errorf("event kind %q cannot carry a rule", e.Kind)
	}
	if e.Group != "" {
		switch e.Kind {
		case "validated", "owns_checked", "inspected", "landed":
		default:
			return fmt.Errorf("event kind %q cannot carry a group", e.Kind)
		}
		if !groupTaskOK(e.Group) {
			return fmt.Errorf("group %q is not group:<id>", e.Group)
		}
	}
	if e.Kind == "rebased" && (e.Base == "" || e.Note == "") {
		return fmt.Errorf("rebased event must carry a base (the new base) and a note (the old base and onto ref)")
	}
	if e.Kind == "note" {
		if e.Task != "" && !taskOK(e.Task) {
			return fmt.Errorf("event task %q does not match ^[A-Za-z0-9._-]+$", e.Task)
		}
		if e.Note == "" {
			return fmt.Errorf("note event must carry a note")
		}
	}
	if e.Scope != "" && e.Kind != "learning" {
		return fmt.Errorf("event kind %q cannot carry a scope", e.Kind)
	}
	if !learningScopeOK(e.Scope) {
		return fmt.Errorf("learning event scope %q is not one of flywheel, project", e.Scope)
	}
	if e.Kind == "finding_response" {
		if e.Finding == "" {
			return fmt.Errorf("finding_response event must carry the finding id it answers")
		}
		if e.Verdict != "fixed" && e.Verdict != "disputed" {
			return fmt.Errorf("finding_response verdict %q is not one of fixed, disputed", e.Verdict)
		}
	}
	// A panel review (issue #420) keeps persona reviewer — the agent-review
	// checks key on it — and records its dimension in Category, which must
	// then name an embedded persona. persona reviewer:<dimension> is accepted
	// under the same condition.
	if e.Kind == "reviewed" && e.Category != "" && !personaKnown(e.Category) {
		return fmt.Errorf("reviewed category %q is not a review persona (%s)", e.Category, strings.Join(PanelPersonas(), ", "))
	}
	if dim, ok := strings.CutPrefix(e.Persona, "reviewer:"); ok && dim != IntegrationPersona && !personaKnown(dim) {
		return fmt.Errorf("persona %q names no review persona (%s)", e.Persona, strings.Join(PanelPersonas(), ", "))
	}
	if e.Kind == "review_finding" {
		if e.Session == "" || e.Title == "" || e.Path == "" {
			return fmt.Errorf("review_finding event must carry a session, a title (the claim) and a path")
		}
		if !findingSeverityOK(e.Severity) {
			return fmt.Errorf("review_finding severity %q is not one of blocker, major, minor, nit", e.Severity)
		}
		if e.LineNo < 0 {
			return fmt.Errorf("review_finding line %d must be >= 0", e.LineNo)
		}
	}
	if e.Kind == "signal" {
		if e.Signal == "" {
			return fmt.Errorf("signal event must carry a signal")
		}
		if !Signals[e.Signal] {
			return fmt.Errorf("signal %q is not one of no-plan, off-course, no-writes, capped, provider-error, stalled, silent, failed-dirty, git-write, permission-denied", e.Signal)
		}
	}
	if e.Signal != "" && e.Kind != "signal" {
		return fmt.Errorf("event kind %q cannot carry a signal", e.Kind)
	}
	if e.Kind == "sharded" {
		if e.Path != ".flywheel/events.jsonl" {
			return fmt.Errorf("sharded event requires path .flywheel/events.jsonl (got %q)", e.Path)
		}
	}
	if e.Kind == "learning" {
		if !severities[e.Severity] {
			return fmt.Errorf("learning event severity %q is not one of P0, P1, P2", e.Severity)
		}
		if e.Title == "" || e.Observed == "" || e.Evidence == "" || e.Ask == "" {
			return fmt.Errorf("learning event must carry title, observed, evidence, and ask")
		}
	}
	if e.Kind == "dismissed" {
		if !learningIDOK(e.ID) {
			return fmt.Errorf("dismissed event id %q does not match ^L-[0-9]+$", e.ID)
		}
		if e.Note == "" {
			return fmt.Errorf("dismissed event must carry a note")
		}
	}
	if e.Kind == "excepted" {
		if e.Note == "" || e.Session == "" || !CommitOK(e.Commit) {
			return fmt.Errorf("excepted event must carry a note (the evidence), a session and the commit it covers")
		}
	}
	if e.Source != "" {
		if e.Kind != "validated" && e.Kind != "owns_checked" {
			return fmt.Errorf("event kind %q cannot carry a source", e.Kind)
		}
		if e.Source != "external" && e.Source != "observed" {
			return fmt.Errorf("reading source %q is not external or observed", e.Source)
		}
		if e.Source == "observed" {
			if e.Kind != "validated" {
				return fmt.Errorf("event kind %q cannot carry source observed", e.Kind)
			}
			if !externalReadingOK(e) {
				return fmt.Errorf("observed validated event must carry evidence and a session")
			}
		} else if !externalReadingOK(e) {
			return fmt.Errorf("external %s event must carry evidence, a session and the commit it measured", e.Kind)
		}
	}
	if e.Kind == "land_corrected" {
		if !taskOK(e.Task) || e.Note == "" || e.Session == "" || !CommitOK(e.Commit) {
			return fmt.Errorf("land_corrected event must carry a task, a note (the reason), a session and the corrected commit")
		}
	}
	if e.Kind == "allow_untriaged" {
		if e.Note == "" || e.Task == "" || !CommitOK(e.Commit) {
			return fmt.Errorf("allow_untriaged event must carry a task, a note (the reason) and the commit it covers")
		}
	}
	if e.Kind == "audited" {
		if e.Task == "" || e.Session == "" || (e.Verdict != "conforms" && e.Verdict != "nonconformance") {
			return fmt.Errorf("audited event must carry a task, a session and a verdict of conforms or nonconformance")
		}
	}
	if e.Kind == "probed" {
		if e.Model == "" || e.Reason == "" {
			return fmt.Errorf("probed event must carry a model and a reason (the doctor class)")
		}
	}
	if e.Increment < 0 || (e.Increment != 0 && e.Kind != "dispatched") {
		return fmt.Errorf("event increment %d: only a dispatched event may carry one, and it must be >= 1", e.Increment)
	}
	if e.Slot < 0 || (e.Slot != 0 && e.Kind != "dispatched") {
		return fmt.Errorf("event slot %d: only a dispatched event may carry one, and it must be >= 1", e.Slot)
	}
	if len(e.Skills) > 0 && e.Kind != "dispatched" {
		return fmt.Errorf("event skills %v: only a dispatched event may carry them", e.Skills)
	}
	if (e.Agent != "" || e.AgentSHA256 != "") && e.Kind != "dispatched" {
		return fmt.Errorf("event agent and agent_sha256: only a dispatched event may carry them (issue #755)")
	}
	if len(e.SkillsLoaded) > 0 && e.Kind != "finished" {
		return fmt.Errorf("event skills_loaded %v: only a finished event may carry them (issue #695)", e.SkillsLoaded)
	}
	if (e.LeadBuilt || e.ChangedLines != 0 || e.Exception != "") && e.Kind != "inspected" {
		return fmt.Errorf("event lead_built, changed_lines and exception: only an inspected event may carry them (issue #722)")
	}
	if e.ChangedLines < 0 {
		return fmt.Errorf("event changed_lines %d must not be negative", e.ChangedLines)
	}
	if e.Exception != "" && !e.LeadBuilt {
		return fmt.Errorf("event exception: only a lead_built inspected event may carry one")
	}
	if e.Issue < 0 || (e.Issue != 0 && e.Kind != "planned") {
		return fmt.Errorf("event issue %d: only a planned event may carry one, and it must be >= 1", e.Issue)
	}
	if e.Attempt != "" && !attemptOK(e.Attempt) {
		return fmt.Errorf("event attempt %q does not match ^[rc][0-9]+$", e.Attempt)
	}
	// A panel member whose run failed twice is recorded crashed (issue #469):
	// only a dimension's review can crash, so crashed needs a Category.
	if e.Kind == "reviewed" && e.Verdict == "crashed" && e.Category == "" {
		return fmt.Errorf("reviewed verdict crashed must carry the crashed dimension as category")
	}
	if e.Kind == "reviewed" && e.Verdict != "pass" && e.Verdict != "correct" && e.Verdict != "reject" && e.Verdict != "crashed" {
		return fmt.Errorf("reviewed event must carry verdict pass, correct, reject, or crashed (got %q)", e.Verdict)
	}
	if e.Kind == "inspected" && e.Verdict != "pass" && e.Verdict != "rework" && e.Verdict != "scrap" && e.Verdict != "escalate" {
		return fmt.Errorf("inspected event must carry verdict pass, rework, scrap, or escalate (got %q)", e.Verdict)
	}
	if e.Kind == "validated" && (e.Gate == "" || e.Tree == "") {
		return fmt.Errorf("validated event must carry gate and tree")
	}
	return nil
}

// workdirField returns the workdir a reading event should record, or "" when
// the reading was taken in the flywheel root itself (issue #244): a
// validated, owns_checked or inspected event records where its tree was
// measured only when that differs from the repo dir, so ordinary ledgers stay
// unchanged. Both paths are normalised to canonical absolute form before the
// comparison and the recorded value, so a relative --workdir recorded from one
// directory still resolves when the ledger is read from elsewhere: the
// recorded provenance must not depend on the reader's working directory.
func workdirField(wd, dir string) string {
	if samePath(wd, dir) {
		return ""
	}
	return absPath(wd)
}

// absPath returns p normalised to an absolute, canonical path: relative
// inputs are resolved against the process working directory, symlinks are
// followed, and DOS 8.3 short names are expanded — filepath.EvalSymlinks
// does the last two on Windows and Unix alike, so two runs in the same
// directory always record the same string (issue #244). A path that cannot
// be resolved (for instance one that does not exist yet) falls back to its
// absolute, cleaned form; the input is returned unchanged only when it
// cannot even be made absolute.
func absPath(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	if resolved, err := filepath.EvalSymlinks(a); err == nil {
		a = resolved
	}
	return filepath.Clean(a)
}

// marshalEvent encodes e as one JSON line (no trailing newline) with HTML
// escaping off, so notes round-trip byte-for-byte.
func marshalEvent(e Event) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(e); err != nil {
		return nil, err
	}
	line := b.Bytes()
	return line[:len(line)-1], nil
}

// needsNewlinePrefix reports whether path is non-empty and does not end in a
// newline (a torn write from a crash), in which case the next record must be
// prefixed with a newline so it does not splice onto the previous record.
func needsNewlinePrefix(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("stat %s: %w", path, err)
	}
	if info.Size() == 0 {
		return false, nil
	}
	f, err := os.OpenFile(path, os.O_RDONLY, 0)
	if err != nil {
		return false, fmt.Errorf("open %s: %w", path, err)
	}
	if _, err := f.Seek(-1, io.SeekEnd); err != nil {
		f.Close()
		return false, fmt.Errorf("seek %s: %w", path, err)
	}
	var b [1]byte
	if _, err := f.Read(b[:1]); err != nil {
		f.Close()
		return false, fmt.Errorf("read %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return false, fmt.Errorf("close %s: %w", path, err)
	}
	return b[0] != '\n', nil
}

// AppendEvent validates e, stamps TS when empty, and appends one JSON line to
// .flywheel/events.jsonl with a single O_APPEND write. If the file ends in a
// torn (non-newline) byte, the same write is prefixed with a newline.
func AppendEvent(dir string, e Event) error {
	return AppendEvents(dir, []Event{e})
}

// AppendEvents appends a batch of events in one write. Every event gets the
// same defaults and validation as AppendEvent before anything is written, so
// one invalid event appends none; events without a timestamp share one
// instant (kindRank orders same-instant kinds); and all the lines go out in
// a single O_APPEND write. Each event's Prev is set to the lineHash of the
// log's last complete line when appended (issue #57), forming a tamper-evident
// chain checked by `flywheel verify --log`; any Prev value a caller supplies is
// overwritten. Records that must stand or fall together — an excepted event
// and the landing it permits — can then never be split by a failure between
// two separate appends. The stamped instant is strictly after the ts of the
// log's last line (issue #650), so an event never sorts before the one it
// follows when the clock has not moved.
func AppendEvents(dir string, events []Event) error {
	return appendEvents(dir, events, time.Now())
}

// appendEvents is AppendEvents with the clock reading injected, so a test can
// append twice within one clock tick.
func appendEvents(dir string, events []Event, clock time.Time) error {
	if len(events) == 0 {
		return nil
	}
	nowT := clock.UTC()
	// Work on a copy: defaults, timestamps and prev are set here, never on
	// the caller's events. Validate all of them before any write.
	events = append([]Event(nil), events...)
	for i := range events {
		if events[i].Kind == "staffed" && events[i].Persona == "" {
			events[i].Persona = "lead"
		}
		// planned and amended events default to the planner persona, so every
		// ingestion route — the JSON log path and the generic flag path included —
		// records who decided. A value already set wins.
		if (events[i].Kind == "planned" || events[i].Kind == "amended") && events[i].Persona == "" {
			events[i].Persona = "planner"
		}
		if events[i].Kind == "sharded" {
			return fmt.Errorf("the sharded event is written by flywheel log --shard only")
		}
		if err := Validate(events[i]); err != nil {
			return err
		}
	}
	// Check sharded layout and route if needed (before stamping TS)
	if sharded, err := ShardedLayout(dir); err != nil {
		return err
	} else if sharded {
		return appendSharded(dir, events, nowT)
	}
	// Legacy path: create .flywheel, take the lock, re-check the layout, and
	// only then stamp (a diverted batch must reach the shard unstamped).
	dot, err := ledgerEventsRoot(dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dot, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", dot, err)
	}
	release, err := acquireLedgerLock(dir, "events.lock", eventsLockTimings())
	if err != nil {
		return err
	}
	defer release()
	// Re-check layout after acquiring lock (migration may have happened)
	if sharded, err := ShardedLayout(dir); err != nil {
		return err
	} else if sharded {
		return appendSharded(dir, events, nowT)
	}
	path := filepath.Join(dot, "events.jsonl")
	// Serialise "read the last line, then append" (#299 review): without it
	// two writers can chain to the same predecessor and a record no later
	// line references could be removed undetected. The lock is innermost —
	// nothing takes another lock while holding it — and held for one read
	// and one write.
	last, found, err := lastCompleteLineOf(path)
	if err != nil {
		return err
	}
	prev := ""
	var lastTS time.Time
	if found {
		prev = lineHash(last)
		var e Event
		if json.Unmarshal(last, &e) == nil {
			if ts, err := time.Parse(time.RFC3339Nano, e.TS); err == nil {
				lastTS = ts
			}
		}
	}
	// One instant for the whole batch, strictly after the last line (issue
	// #650): a planned in the same clock tick as the finished before it would
	// otherwise tie and kindRank would sort it first. nextStamp ignores a last
	// ts beyond maxClockSkew, as the sharded path does.
	now := nextStamp(nowT, lastTS, time.Time{}).Format(time.RFC3339Nano)
	for i := range events {
		if events[i].TS == "" {
			events[i].TS = now
		}
	}
	var lines [][]byte
	for i := range events {
		events[i].Prev = prev
		line, err := marshalEvent(events[i])
		if err != nil {
			return err
		}
		lines = append(lines, line)
		prev = lineHash(line)
	}
	prefix, err := needsNewlinePrefix(path)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if prefix {
		if _, err := buf.WriteString("\n"); err != nil {
			return fmt.Errorf("buffer: %w", err)
		}
	}
	for _, line := range lines {
		if _, err := buf.Write(line); err != nil {
			return fmt.Errorf("buffer: %w", err)
		}
		if _, err := buf.WriteString("\n"); err != nil {
			return fmt.Errorf("buffer: %w", err)
		}
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	if _, err := f.Write(buf.Bytes()); err != nil {
		f.Close()
		return fmt.Errorf("append %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

// ReadEvents returns the events in .flywheel/events.jsonl. A missing file
// means no events.
// Only complete lines are read: an unterminated tail is a record another
// process is still appending, and is left for the next read.
func ReadEvents(dir string) ([]Event, error) {
	if sharded, err := ShardedLayout(dir); err != nil {
		return nil, err
	} else if sharded {
		return readShardedEvents(dir)
	}
	root, err := ledgerEventsRoot(dir)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(root, legacyLogName)
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []Event{}, nil
		}
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	// Read only complete lines: an unterminated tail is a record another
	// process is still appending (#297 review), never a line to parse.
	if i := bytes.LastIndexByte(b, '\n'); i < len(b)-1 {
		b = b[:i+1]
	}
	return ParseEvents(bytes.NewReader(b), false)
}

// ParseEvents is the shared JSONL parser. Blank lines are skipped; a line
// starting with a git conflict marker is an error naming the line; a line that
// does not decode is an error naming the line. Strict mode rejects unknown
// JSON fields so that typos in flywheel log input surface.
func ParseEvents(r io.Reader, strict bool) ([]Event, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	var events []Event
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		if isConflictMarkerLine(line) {
			return nil, fmt.Errorf("unresolved merge conflict at line %d", n)
		}
		var e Event
		var err error
		if strict {
			dec := json.NewDecoder(bytes.NewReader([]byte(line)))
			dec.DisallowUnknownFields()
			err = dec.Decode(&e)
		} else {
			err = json.Unmarshal([]byte(line), &e)
		}
		if err != nil {
			return nil, fmt.Errorf("malformed line %d: %w", n, err)
		}
		events = append(events, e)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read log: %w", err)
	}
	return events, nil
}
