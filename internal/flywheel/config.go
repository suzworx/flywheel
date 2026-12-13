package flywheel

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

const configFileName = "config.json"

var workerNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Line is a product line (issue #69): a named part of the product, the paths
// it covers, and the worker that builds it.
type Line struct {
	Name   string   `json:"name"`
	Worker string   `json:"worker"`         // a worker name in Workers
	Owns   []string `json:"owns,omitempty"` // path entries, matched like a brief's owns:
	WIP    int      `json:"wip,omitempty"`  // units in flight this line may hold; 0 is unlimited (issue #69 follow-up)
}

// RoleConfig is who holds one factory role (issue #69): the agent CLI and model
// that act as lead, inspector or auditor. Session is optional: the name the
// holder registers with flywheel staff.
type RoleConfig struct {
	Adapter string `json:"adapter,omitempty"` // opencode, claude, codex, pi, sim, or "cli" for a person
	Model   string `json:"model,omitempty"`
	Session string `json:"session,omitempty"`
	// Independence is the auditor's independence rule (issue #463): "" (the
	// agent and model must differ from every other role's) or "session" (the
	// same agent and model is allowed; flywheel audit's session check is the
	// independence). Only the auditor may set it.
	Independence string `json:"independence,omitempty"`
}

// StaffingConfig names the factory's roles.
type StaffingConfig struct {
	Lead      *RoleConfig `json:"lead,omitempty"`
	Inspector *RoleConfig `json:"inspector,omitempty"`
	Auditor   *RoleConfig `json:"auditor,omitempty"`
	Reviewer  *RoleConfig `json:"reviewer,omitempty"` // the agent that reads a unit's diff (issue #389)
}

// Config is the project configuration stored in .flywheel/config.json.
type Config struct {
	Version     int                `json:"version"`
	Workers     []Worker           `json:"workers"`
	Lines       []Line             `json:"lines,omitempty"`
	Workshops   []Workshop         `json:"workshops,omitempty"`
	Limits      Limits             `json:"limits,omitempty"`
	Feedback    Feedback           `json:"feedback,omitempty"`
	Lease       *LeaseConfig       `json:"lease,omitempty"`
	Controller  *ControllerConfig  `json:"controller,omitempty"`
	Baseline    *Baseline          `json:"baseline,omitempty"`
	Audit       *AuditPolicy       `json:"audit,omitempty"`
	Log         *LogConfig         `json:"log,omitempty"`
	Staffing    *StaffingConfig    `json:"staffing,omitempty"`
	Review      *ReviewConfig      `json:"review,omitempty"`
	Worktree    *WorktreeConfig    `json:"worktree,omitempty"`
	Lint        *LintConfig        `json:"lint,omitempty"`
	Integration *IntegrationConfig `json:"integration,omitempty"`
	Factory     *FactoryConfig     `json:"factory,omitempty"`
	Ship        *ShipConfig        `json:"ship,omitempty"`
	// Deliver tunes flywheel deliver: the PR, CI, merge, deploy and check steps.
	Deliver *DeliverConfig `json:"deliver,omitempty"`
	// WorkerPolicy is the project's worker command policy (issue #692).
	WorkerPolicy *WorkerPolicy `json:"worker_policy,omitempty"`
	// LeadBuilt caps a unit the lead built with no worker (issue #722).
	LeadBuilt *LeadBuiltConfig `json:"lead_built,omitempty"`
	// Skills enforces the brief's skills: list (issue #695).
	Skills *SkillsConfig `json:"skills,omitempty"`
	// Gates tunes the environment every gate runs in (issue #809).
	Gates *GatesConfig `json:"gates,omitempty"`
	// Attest tunes flywheel attest (issue #895).
	Attest *AttestConfig `json:"attest,omitempty"`
	// Toolroom configures flywheel toolroom install (F5).
	Toolroom *ToolroomConfig `json:"toolroom,omitempty"`
	// Ledger places the event log outside the checkout (issue #464).
	Ledger *LedgerConfig `json:"ledger,omitempty"`
	// Roles maps a factory role (build, test, review, plan, ...) to a worker
	// name (F6): flywheel run staffs a unit with no line and no --worker from
	// its role, and flywheel lint refuses an expensive build or test worker.
	Roles map[string]string `json:"roles,omitempty"`
	// ExpensiveModels lists model-id substrings that mark a model expensive;
	// nil means DefaultExpensiveModels.
	ExpensiveModels []string `json:"expensive_models,omitempty"`
}

// AttestConfig tunes flywheel attest (issue #895).
type AttestConfig struct {
	// LeadPaths are lead-maintained tracking files (a project ledger such as
	// TASKS.md) that attest's T3 path check skips like .flywheel/. Entries
	// match like a brief's owns: entries: an exact path, a prefix ending in
	// "/", or a shell pattern. They widen nothing else.
	LeadPaths []string `json:"lead_paths,omitempty"`
}

// attestLeadPath reports whether p matches an attest.lead_paths entry.
func (c Config) attestLeadPath(p string) bool {
	if c.Attest == nil {
		return false
	}
	for _, e := range c.Attest.LeadPaths {
		if ownsEntryMatches(e, p) {
			return true
		}
	}
	return false
}

// attestLeadPathProblem is why an attest.lead_paths entry is refused, or "".
func attestLeadPathProblem(e string) string {
	switch {
	case strings.TrimSpace(e) == "":
		return "must not be empty"
	case path.IsAbs(e) || filepath.IsAbs(e) || filepath.VolumeName(e) != "" || (len(e) >= 2 && e[1] == ':'):
		return "must be relative to the repository root"
	case slices.Contains(strings.Split(filepath.ToSlash(e), "/"), ".."):
		return "must not have a \"..\" segment"
	case strings.HasPrefix(e, "!"):
		return "must not be negated"
	}
	if _, err := path.Match(e, ""); errors.Is(err, path.ErrBadPattern) {
		return "is not a valid pattern"
	}
	return ""
}

// GatesConfig tunes how gates run (issue #809).
type GatesConfig struct {
	// EnvAllow, when set, runs every gate with a clean environment: only the
	// variables it names (an exact name, or a prefix ending in a single "*")
	// and the OS essentials (gateEnvEssentials) are inherited, so a gate that
	// depends on stray host env fails in validate. Unset inherits everything.
	EnvAllow []string `json:"env_allow,omitempty"`
}

// GateEnvAllow is gates.env_allow, nil when unset (issue #809).
func (c Config) GateEnvAllow() []string {
	if c.Gates == nil {
		return nil
	}
	return c.Gates.EnvAllow
}

// WorkerPolicy holds project-level worker command rules (issue #692).
type WorkerPolicy struct {
	// Deny lists command prefixes as a worker would type them (e.g.
	// "pio run -t upload"). They are appended to every adapter's built-in deny
	// list, never replacing it: Bash(<prefix>:*) for claude, "<prefix>*": "deny"
	// in .flywheel/opencode-worker.json for opencode. codex and pi cannot
	// enforce them, so a run on those adapters is refused while any are set.
	Deny []string `json:"deny,omitempty"`
}

// ShipConfig tunes flywheel ship.
type ShipConfig struct {
	// Signature adds flywheel's signature to what ship lands: a Shipped-by:
	// trailer on its commits and squash merge, and a footer on the PR body.
	// nil means on; false turns it off.
	Signature *bool `json:"signature,omitempty"`
	// Draft opens the PR as a draft and marks it ready for review when ci
	// passes. nil means on; false opens it ready, for hosts or plans without
	// draft PRs (issue #765).
	Draft *bool `json:"draft,omitempty"`
	// RequiredChecks names the checks ship's ci step waits for on the PR's
	// head commit before it merges (issue #640); it may name a commit status.
	// Empty means the check runs (never commit statuses) reported on the head
	// commits of every one of the last 3 pull requests merged into the
	// integration branch; --ignore-check removes a name from either set.
	RequiredChecks []string `json:"required_checks,omitempty"`
}

// ShipRequiredChecks is ship.required_checks, nil when unset.
func (c Config) ShipRequiredChecks() []string {
	if c.Ship == nil {
		return nil
	}
	return c.Ship.RequiredChecks
}

// ShipSignature is ship.signature, true when unset.
func (c Config) ShipSignature() bool {
	return c.Ship == nil || c.Ship.Signature == nil || *c.Ship.Signature
}

// ShipDraft is ship.draft, true when unset (issue #765).
func (c Config) ShipDraft() bool {
	return c.Ship == nil || c.Ship.Draft == nil || *c.Ship.Draft
}

// FactoryConfig tunes the interactive factory view (issue #583 k6).
type FactoryConfig struct {
	// Skin is the view's colours: "dark" (the default when ""), "light", or
	// "none" for no colour (SkinNames).
	Skin string `json:"skin,omitempty"`
}

// FactorySkin is factory.skin, DefaultSkin when unset.
func (c Config) FactorySkin() string {
	if c.Factory == nil || c.Factory.Skin == "" {
		return DefaultSkin
	}
	return c.Factory.Skin
}

// IntegrationConfig names the branch units integrate into (issue #456):
// rebase, stacked detection, review --group, review calibrate, init --ci and
// doctor read it.
type IntegrationConfig struct {
	// Branch is the integration branch; "" means main, else master.
	Branch string `json:"branch,omitempty"`
}

// LintConfig tunes flywheel lint's warnings (issue #462).
type LintConfig struct {
	// FullSuite is the regular expression a gate must match to count as the
	// full test suite; "" means the default for the directory's toolchain.
	FullSuite string `json:"full_suite,omitempty"`
	// FullSuiteRequired makes a brief with no gate matching FullSuite a lint
	// problem, not a warning, and flywheel run and validate refuse it with
	// rule full-suite (issue #652). Opt-in; false keeps the warning.
	FullSuiteRequired bool `json:"full_suite_required,omitempty"`
	// FullSuitePaths maps an owns-path prefix (slash form, e.g. "apps/api/")
	// to the regular expression a gate must match when the brief owns a path
	// under that prefix (issue #652). The longest matching prefix selects an
	// owns path's pattern; when no owns path is under any prefix, FullSuite
	// applies.
	FullSuitePaths map[string]string `json:"full_suite_paths,omitempty"`
	// RequiredGates maps an owns-path prefix (slash form, "" = every brief)
	// to regular expressions (issue #751). Every key that prefixes at least
	// one owns path, and the "" key always, applies: each of its patterns must
	// be matched by at least one gate line, or lint reports a problem and
	// flywheel run and validate refuse with rule required-gates.
	RequiredGates map[string][]string `json:"required_gates,omitempty"`
	// RequiredLiveGates maps an owns-path prefix (slash form, "" = every
	// brief) to regular expressions (issue #845). Every key that prefixes at
	// least one owns path, and the "" key always, applies: each of its
	// patterns must be matched by at least one live-gate line (a gate: line
	// never counts), or lint reports a problem and flywheel run and validate
	// refuse with rule required-live-gates.
	RequiredLiveGates map[string][]string `json:"required_live_gates,omitempty"`
	// RequiredObserves maps an owns-path prefix (slash form, "" = every
	// brief) to regular expressions (issue #848). Every key that prefixes at
	// least one owns path, and the "" key always, applies: each of its
	// patterns must be matched by at least one observe line (a gate: or
	// live-gate: line never counts), or lint reports a problem and flywheel
	// run and validate refuse with rule required-observes.
	RequiredObserves map[string][]string `json:"required_observes,omitempty"`
	// OwnsCompanions maps an owns-path prefix (slash form, "" = every brief)
	// to paths that must also appear in the brief's owns: (issue #785). Every
	// key that prefixes at least one owns path, and the "" key always, applies:
	// each of its companions must be owned (a glob, dir/ prefix or exact entry),
	// or lint reports a problem and flywheel run and validate refuse with rule
	// owns-companions.
	OwnsCompanions map[string][]string `json:"owns_companions,omitempty"`
	// Importers turns the Go importer-coverage warning off when false; nil
	// means on wherever go.mod exists.
	Importers *bool `json:"importers,omitempty"`
	// Kinds lists the values a brief's kind: line may take (issue #475);
	// empty means DefaultKinds.
	Kinds []string `json:"kinds,omitempty"`
	// TestRunners names the JavaScript test runners the repository uses
	// (issue #646): node:test, vitest, jest, mocha, ava, playwright. Non-empty
	// replaces the set flywheel lint detects in package.json.
	TestRunners []string `json:"test_runners,omitempty"`
	// GateCommands names command words a gate may start with that resolve
	// only at gate time (a tool on the gate shell's PATH then, not at lint or
	// dispatch): flywheel lint and run always accept them (issue #662).
	GateCommands []string `json:"gate_commands,omitempty"`
	// RedFirst requires a kind: fix brief to have a gate that fails on the
	// base tree before dispatch, a regression test (issue #648): lint --probe
	// reports a problem and inspect refuses a pass with rule red-first. nil
	// means on; false turns it off.
	RedFirst *bool `json:"red_first,omitempty"`
	// ProbeCI makes lint --probe ask CI about a full-suite gate that fails on
	// the base tree (issue #809): CI green on that commit means the gate
	// depends on the host, a problem with rule host-dependent-gate. nil means
	// on; false turns it off.
	ProbeCI *bool `json:"probe_ci,omitempty"`
	// RetroRequiredSince turns on the retrospective rule (issue #854): an
	// RFC 3339 time; every unit landed at or after it needs a retro event
	// (flywheel retro) before flywheel run dispatches again (rule
	// retro-missing). "" (the default) is off.
	RetroRequiredSince string `json:"retro_required_since,omitempty"`
}

// LintRedFirst is lint.red_first, true when unset (issue #648).
func (c Config) LintRedFirst() bool {
	if c.Lint == nil || c.Lint.RedFirst == nil {
		return true
	}
	return *c.Lint.RedFirst
}

// LintProbeCI is lint.probe_ci, true when unset (issue #809).
func (c Config) LintProbeCI() bool {
	if c.Lint == nil || c.Lint.ProbeCI == nil {
		return true
	}
	return *c.Lint.ProbeCI
}

// LeadBuiltConfig caps a lead-built unit (issue #722): a unit with no
// dispatched attempt after its latest planned event.
type LeadBuiltConfig struct {
	// MaxChangedLines is the most changed lines inspect passes on a
	// lead-built unit without --exception; nil means
	// DefaultLeadBuiltMaxChangedLines.
	MaxChangedLines *int `json:"max_changed_lines,omitempty"`
}

// SkillsConfig sets how the brief's skills: list is enforced (issue #695).
type SkillsConfig struct {
	// RequireLoaded makes validate fail (exit 5) and inspect refuse a pass,
	// rule skills-not-loaded, when a claude worker never loaded a skill its
	// brief named. nil means on; false turns it off.
	RequireLoaded *bool `json:"require_loaded,omitempty"`
}

// SkillsRequireLoaded is skills.require_loaded, true when unset (issue #695).
func (c Config) SkillsRequireLoaded() bool {
	if c.Skills == nil || c.Skills.RequireLoaded == nil {
		return true
	}
	return *c.Skills.RequireLoaded
}

// DefaultLeadBuiltMaxChangedLines is lead_built.max_changed_lines when unset.
const DefaultLeadBuiltMaxChangedLines = 10

// LeadBuiltMaxChangedLines is lead_built.max_changed_lines, 10 when unset
// (issue #722).
func (c Config) LeadBuiltMaxChangedLines() int {
	if c.LeadBuilt == nil || c.LeadBuilt.MaxChangedLines == nil {
		return DefaultLeadBuiltMaxChangedLines
	}
	return *c.LeadBuilt.MaxChangedLines
}

// DefaultKinds is the kind: values flywheel lint allows when lint.kinds is
// unset (issue #475).
var DefaultKinds = []string{"feature", "fix", "refactor", "test", "docs", "chore", "perf"}

// LintKinds is lint.kinds, DefaultKinds when unset.
func (c Config) LintKinds() []string {
	if c.Lint == nil || len(c.Lint.Kinds) == 0 {
		return DefaultKinds
	}
	return c.Lint.Kinds
}

// WorktreeConfig configures `flywheel run --worktree` (issue #430): a setup
// command run in the task's worktree before every dispatch.
type WorktreeConfig struct {
	// Setup is a shell command run (bash -c, cwd the worktree) before the
	// worker starts; it runs on every dispatch, so it must be idempotent.
	Setup string `json:"setup,omitempty"`
	// SetupTimeout bounds Setup, a Go duration; "" means 10m.
	SetupTimeout string `json:"setup_timeout,omitempty"`
	// StrictLinks refuses a dispatch whose needs-state "(link)" paths hold
	// links into the main checkout (issue #460), or whose worktree has a
	// package.json but no node_modules and so inherits the main checkout's
	// through Node's parent lookup (issue #802); false only warns.
	StrictLinks bool `json:"strict_links,omitempty"`
	// Carry lists repo-relative paths copied from the main checkout into the
	// task's worktree on every --worktree dispatch, a git-ignored .env say
	// (issue #471); a brief's needs-state "(copy)" entries are added to it.
	Carry []string `json:"carry,omitempty"`
}

// WorktreeCarry is worktree.carry, nil when unset.
func (c Config) WorktreeCarry() []string {
	if c.Worktree == nil {
		return nil
	}
	return c.Worktree.Carry
}

// StrictLinks is worktree.strict_links, false when unset.
func (c Config) StrictLinks() bool {
	return c.Worktree != nil && c.Worktree.StrictLinks
}

// SetupCommand is worktree.setup, "" when unset.
func (c Config) SetupCommand() string {
	if c.Worktree == nil {
		return ""
	}
	return c.Worktree.Setup
}

// SetupTimeoutDuration parses worktree.setup_timeout ("" means 10 minutes).
func (c Config) SetupTimeoutDuration() (time.Duration, error) {
	if c.Worktree == nil || c.Worktree.SetupTimeout == "" {
		return 10 * time.Minute, nil
	}
	return time.ParseDuration(c.Worktree.SetupTimeout)
}

// ReviewConfig configures the review panel (issue #420): the personas that
// review every unit, one dimension each, and whether a pass needs the panel.
type ReviewConfig struct {
	Panel []PanelMember `json:"panel,omitempty"`
	// Required makes a complete panel a condition of every inspected pass,
	// not only of a task the panel has already reviewed. Default false.
	Required bool `json:"required,omitempty"`
	// GroupGates are shell commands run in a group's integration tree by
	// flywheel review --group (issue #420); each is recorded as a validated
	// event of the group, gate g<n>. Default none.
	GroupGates []string `json:"group_gates,omitempty"`
	// AllowedTools are claude --allowedTools patterns a review agent may use
	// beyond its read-only base, gh issue/pr view and the unit's gate
	// commands (issue #469), e.g. Bash(make lint:*). Default none.
	AllowedTools []string `json:"allowed_tools,omitempty"`
	// PanelMinLines scopes a small unit's configured panel to one reviewer
	// (issue #459): below this many changed lines, flywheel review --panel
	// runs only the correctness member and records a panel_scoped event.
	// Default 0: off.
	PanelMinLines int `json:"panel_min_lines,omitempty"`
}

// ReviewPanelMinLines is review.panel_min_lines; 0 means off.
func (c Config) ReviewPanelMinLines() int {
	if c.Review == nil {
		return 0
	}
	return c.Review.PanelMinLines
}

// groupGatesSep separates review.group_gates and review.allowed_tools on
// config get and set; set also splits on newlines.
const groupGatesSep = ";;"

// ReviewGroupGates is review.group_gates.
func (c Config) ReviewGroupGates() []string {
	if c.Review == nil {
		return nil
	}
	return c.Review.GroupGates
}

// ReviewAllowedTools is review.allowed_tools.
func (c Config) ReviewAllowedTools() []string {
	if c.Review == nil {
		return nil
	}
	return c.Review.AllowedTools
}

// PanelMember is one reviewer on the panel: its persona (the dimension) and
// optionally who runs it — a worker in config, or an adapter and model.
type PanelMember struct {
	Persona string `json:"persona"`
	Adapter string `json:"adapter,omitempty"`
	Model   string `json:"model,omitempty"`
	Worker  string `json:"worker,omitempty"`
}

// ReviewPanel is the configured panel, or DefaultPanel's members when unset.
func (c Config) ReviewPanel() []PanelMember {
	if c.Review != nil && len(c.Review.Panel) > 0 {
		return c.Review.Panel
	}
	out := make([]PanelMember, len(DefaultPanel))
	for i, p := range DefaultPanel {
		out[i] = PanelMember{Persona: p}
	}
	return out
}

// PanelDimensions is the panel's persona names, in order.
func (c Config) PanelDimensions() []string {
	var out []string
	for _, m := range c.ReviewPanel() {
		out = append(out, m.Persona)
	}
	return out
}

// ReviewRequired reports review.required.
func (c Config) ReviewRequired() bool {
	return c.Review != nil && c.Review.Required
}

// Worker configures a single CLI worker.
type Worker struct {
	Name         string `json:"name"`
	Adapter      string `json:"adapter"` // "opencode", "sim", "claude", "codex", or "pi"
	Model        string `json:"model"`
	Variant      string `json:"variant,omitempty"`
	MaxParallel  int    `json:"max_parallel,omitempty"`  // 0 means 1
	StallTimeout int    `json:"stall_timeout,omitempty"` // whole seconds; 0 means the default 600
	// ToolStallTimeout bounds one tool call's open time, read from the
	// stream's tool_progress heartbeats (issue #917); whole seconds, 0 means
	// the default 1800.
	ToolStallTimeout int        `json:"tool_stall_timeout,omitempty"`
	Fallbacks        []Fallback `json:"fallbacks,omitempty"`
	// Routing picks the worker's model per dispatch from the per-model
	// scoreboard (issue #474). Opt-in: no routing block means today's
	// behaviour exactly. Edited in config.json, like fallbacks.
	Routing *Routing `json:"routing,omitempty"`
	// AllowedTools lists the claude adapter's --allowedTools patterns. When
	// empty, allowedTools() resolves to ["Bash"] so a worker can run its own
	// gates (issue #192). An explicitly configured list REPLACES that default;
	// it is not merged with it.
	AllowedTools []string `json:"allowed_tools,omitempty"`
	// DisallowedTools lists the claude adapter's --disallowedTools patterns.
	// When empty, disallowedTools() resolves to the git-write family
	// ("Bash(git commit:*)", "Bash(git push:*)", ...), enforcing the worker
	// permission policy ("workers never commit, stash, reset, checkout or
	// push") at the permission layer (issue #192). An explicitly configured
	// list REPLACES that default; it is not merged with it.
	DisallowedTools []string `json:"disallowed_tools,omitempty"`
	// MCP is the MCP servers a claude worker may load, in the Claude CLI's
	// --mcp-config JSON shape ({"mcpServers": {...}}). When unset the worker
	// loads no MCP server at all (issue #425).
	MCP json.RawMessage `json:"mcp,omitempty"`
	// PermissionMode is the claude adapter's --permission-mode: one of
	// permissionModes; empty means acceptEdits. disallowed_tools is still
	// enforced under every mode, bypassPermissions included (issue #526).
	PermissionMode string `json:"permission_mode,omitempty"`
	// MaxTurns is the claude adapter's --max-turns; 0 means limits.max_turns
	// (issue #459).
	MaxTurns int `json:"max_turns,omitempty"`
	// UnitCostUSD caps what one unit's attempts on this worker spend, in USD;
	// 0 means limits.unit_cost_usd (issue #459).
	UnitCostUSD float64 `json:"unit_cost_usd,omitempty"`
	// AllowUnknownModel skips the model catalog check `flywheel config
	// validate` runs (ModelProblems) for this worker, so a model flywheel's
	// list does not name yet, such as one released after this build, is not
	// a problem (issue #275). Loading a config never checks the catalog.
	AllowUnknownModel bool `json:"allow_unknown_model,omitempty"`
	// ModelsAllowed is the only models the worker may dispatch on (issue
	// #746). Empty means no policy. Validate refuses a model, fallback or
	// routing candidate outside it, and Run refuses (rule models-allowed) a
	// dispatched model outside it, --model included.
	ModelsAllowed []string `json:"models_allowed,omitempty"`
}

// modelAllowed reports whether model may be dispatched on w: true when w has
// no models_allowed list or the list names model (issue #746).
func (w Worker) modelAllowed(model string) bool {
	if len(w.ModelsAllowed) == 0 {
		return true
	}
	model = strings.TrimSpace(model)
	for _, m := range w.ModelsAllowed {
		if strings.TrimSpace(m) == model {
			return true
		}
	}
	return false
}

// modelsAllowedProblems lists w's models_allowed violations, one per model,
// fallback, routing candidate or empty entry outside the list (issue #746).
func (w Worker) modelsAllowedProblems(where string) []string {
	if len(w.ModelsAllowed) == 0 {
		return nil
	}
	var problems []string
	list := fmt.Sprintf("[%s]", strings.Join(w.ModelsAllowed, ", "))
	for j, m := range w.ModelsAllowed {
		if strings.TrimSpace(m) == "" {
			problems = append(problems, fmt.Sprintf("%s: worker %q: models_allowed[%d] must not be empty", where, w.Name, j))
		}
	}
	if w.Model != "" && !w.modelAllowed(w.Model) {
		problems = append(problems, fmt.Sprintf("%s: worker %q: model %q is not in models_allowed %s", where, w.Name, w.Model, list))
	}
	for j, f := range w.Fallbacks {
		if f.Model != "" && !w.modelAllowed(f.Model) {
			problems = append(problems, fmt.Sprintf("%s: worker %q: fallbacks[%d] model %q is not in models_allowed %s", where, w.Name, j, f.Model, list))
		}
	}
	if w.Routing != nil {
		for j, m := range w.Routing.Candidates {
			if m != "" && !w.modelAllowed(m) {
				problems = append(problems, fmt.Sprintf("%s: worker %q: routing.candidates[%d] %q is not in models_allowed %s", where, w.Name, j, m, list))
			}
		}
	}
	return problems
}

// ModelProblems checks each worker's model and fallback models against the
// model catalog (CheckModel), one problem per failure, named like Validate's
// problems. Workers with allow_unknown_model and sim workers are skipped.
// It is `flywheel config validate`'s preflight, never part of Validate, so a
// config naming a model newer than the catalog still loads (issue #275).
func (c Config) ModelProblems() []string {
	var problems []string
	for i, w := range c.Workers {
		if w.AllowUnknownModel || w.Adapter == "sim" {
			continue
		}
		where := fmt.Sprintf("workers[%d]", i)
		if w.Model != "" {
			if err := CheckModel(w.Adapter, w.Model); err != nil {
				problems = append(problems, fmt.Sprintf("%s: worker %q: %v", where, w.Name, err))
			}
		}
		for j, f := range w.Fallbacks {
			if f.Model == "" {
				continue
			}
			if err := CheckModel(w.Adapter, f.Model); err != nil {
				problems = append(problems, fmt.Sprintf("%s: worker %q: fallbacks[%d]: %v", where, w.Name, j, err))
			}
		}
	}
	return problems
}

// unitCostCap returns w's per-unit cost cap in USD: the worker's
// unit_cost_usd when > 0, else limits.unit_cost_usd; 0 means no cap
// (issue #459).
func (c Config) unitCostCap(w Worker) float64 {
	if w.UnitCostUSD > 0 {
		return w.UnitCostUSD
	}
	if c.Limits.UnitCostUSD > 0 {
		return c.Limits.UnitCostUSD
	}
	return 0
}

// parseUnitCost parses a unit_cost_usd value: a non-negative number, 0
// clearing it (issue #459).
func parseUnitCost(key, value string) (float64, error) {
	f, err := strconv.ParseFloat(value, 64)
	if err != nil || f < 0 || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, fmt.Errorf("%s: value %q must be a non-negative number", key, value)
	}
	return f, nil
}

// defaultMaxTurns is the claude --max-turns when neither the worker nor
// limits sets max_turns (issue #459).
const defaultMaxTurns = 200

// maxTurns returns w's claude turn cap: the worker's max_turns when > 0, else
// limits.max_turns when > 0, else defaultMaxTurns (issue #459).
func (c Config) maxTurns(w Worker) int {
	if w.MaxTurns > 0 {
		return w.MaxTurns
	}
	if c.Limits.MaxTurns > 0 {
		return c.Limits.MaxTurns
	}
	return defaultMaxTurns
}

// validateMaxTurns checks MaxTurns: not negative, and set only on a claude
// worker, the one adapter that takes a turn cap (issue #459).
func (w Worker) validateMaxTurns() error {
	if w.MaxTurns < 0 {
		return fmt.Errorf("worker %q: max_turns %d must be >= 0", w.Name, w.MaxTurns)
	}
	if w.MaxTurns > 0 && w.Adapter != "claude" {
		return fmt.Errorf("worker %q: max_turns applies to the claude adapter, not %q", w.Name, w.Adapter)
	}
	return nil
}

// permissionModes are the valid Worker.PermissionMode values; "" means
// defaultPermissionMode (issue #526).
var permissionModes = []string{"acceptEdits", "bypassPermissions", "default", "plan", "dontAsk"}

// defaultPermissionMode is the claude --permission-mode when a worker sets none.
const defaultPermissionMode = "acceptEdits"

// validatePermissionMode checks PermissionMode: empty, or one of
// permissionModes on a claude worker (issue #526).
func (w Worker) validatePermissionMode() error {
	if w.PermissionMode == "" {
		return nil
	}
	if w.Adapter != "claude" {
		return fmt.Errorf("worker %q: permission_mode applies to the claude adapter, not %q", w.Name, w.Adapter)
	}
	for _, m := range permissionModes {
		if w.PermissionMode == m {
			return nil
		}
	}
	return fmt.Errorf("worker %q: permission_mode %q must be one of %s", w.Name, w.PermissionMode, strings.Join(permissionModes, ", "))
}

// permissionMode returns the worker's --permission-mode, acceptEdits when
// unset (issue #526).
func (w Worker) permissionMode() string {
	if w.PermissionMode == "" {
		return defaultPermissionMode
	}
	return w.PermissionMode
}

// validateMCP checks that a set MCP value is a JSON object with an
// "mcpServers" object; an unset value is valid (issue #425).
func (w Worker) validateMCP() error {
	if len(bytes.TrimSpace(w.MCP)) == 0 {
		return nil
	}
	var v map[string]json.RawMessage
	if err := json.Unmarshal(w.MCP, &v); err != nil || v == nil {
		return errors.New("mcp must be a JSON object")
	}
	var servers map[string]json.RawMessage
	raw, ok := v["mcpServers"]
	if !ok {
		return errors.New("mcp must have an \"mcpServers\" object")
	}
	if err := json.Unmarshal(raw, &servers); err != nil || servers == nil {
		return errors.New("mcp.mcpServers must be a JSON object")
	}
	return nil
}

// mcpConfig returns the worker's MCP value as a compact JSON string, or ""
// when unset or invalid (issue #425).
func (w Worker) mcpConfig() string {
	if w.validateMCP() != nil || len(bytes.TrimSpace(w.MCP)) == 0 {
		return ""
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, w.MCP); err != nil {
		return ""
	}
	return buf.String()
}

// defaultStallTimeout applies when a worker's StallTimeout is unset (0).
const defaultStallTimeout = 600 * time.Second

// stallTimeoutDuration returns the worker's configured stall timeout, or the
// default 600s when unset (issue #85).
func (w Worker) stallTimeoutDuration() time.Duration {
	if w.StallTimeout <= 0 {
		return defaultStallTimeout
	}
	return time.Duration(w.StallTimeout) * time.Second
}

// defaultToolStallTimeout applies when a worker's ToolStallTimeout is unset (0).
const defaultToolStallTimeout = 1800 * time.Second

// toolStallTimeoutDuration returns the worker's configured tool stall
// timeout, or the default 1800s when unset (issue #917).
func (w Worker) toolStallTimeoutDuration() time.Duration {
	if w.ToolStallTimeout <= 0 {
		return defaultToolStallTimeout
	}
	return time.Duration(w.ToolStallTimeout) * time.Second
}

// defaultAllowedTools lets a worker run its own gate lines out of the box.
var defaultAllowedTools = []string{"Bash"}

// defaultDisallowedTools implements the worker permission policy at the
// dispatch's permission layer: workers never write the index, a ref or the
// history — no commit, stash, reset, checkout, rebase or merge, and no add,
// rm, restore, tag, branch or other index/ref write — whatever the brief says.
// No fetch or pull either: they write refs and reach the network. This deny list is the guarantee: the PATH git guard may never be reached
// (a shell snapshot can put the real git first, #423), and flywheel detects
// any write that slips through after each attempt. Denying `git branch` also
// denies `git branch --show-current`; workers use `git rev-parse
// --abbrev-ref HEAD`. Read-only git (status, diff, log, show) stays allowed.
// Stash and worktree are denied for their write forms only: `git stash list`,
// `git stash show` and `git worktree list` stay allowed, the same read-only
// forms the git guard allows (issue #916). A stash write that slips through is
// still caught after the attempt (the stash ref in githistory.go).
var defaultDisallowedTools = []string{
	"Bash(git commit:*)", "Bash(git push:*)",
	"Bash(git stash)", "Bash(git stash push:*)", "Bash(git stash pop:*)", "Bash(git stash apply:*)",
	"Bash(git stash drop:*)", "Bash(git stash clear:*)", "Bash(git stash save:*)",
	"Bash(git stash store:*)", "Bash(git stash branch:*)", "Bash(git stash create:*)",
	"Bash(git stash -u:*)", "Bash(git stash -k:*)", "Bash(git stash -p:*)", "Bash(git stash -a:*)",
	"Bash(git stash -m:*)", "Bash(git stash -q:*)", "Bash(git stash -S:*)",
	"Bash(git stash --include-untracked:*)", "Bash(git stash --keep-index:*)",
	"Bash(git stash --no-keep-index:*)", "Bash(git stash --all:*)", "Bash(git stash --patch:*)",
	"Bash(git stash --message:*)", "Bash(git stash --quiet:*)", "Bash(git stash --staged:*)",
	"Bash(git stash --pathspec-from-file:*)", "Bash(git stash --:*)",
	"Bash(git reset:*)", "Bash(git checkout:*)", "Bash(git rebase:*)", "Bash(git merge:*)",
	"Bash(git add:*)", "Bash(git rm:*)", "Bash(git mv:*)", "Bash(git restore:*)",
	"Bash(git update-index:*)", "Bash(git apply:*)", "Bash(git tag:*)", "Bash(git branch:*)",
	"Bash(git switch:*)", "Bash(git cherry-pick:*)", "Bash(git revert:*)", "Bash(git am:*)",
	"Bash(git worktree)", "Bash(git worktree add:*)", "Bash(git worktree remove:*)",
	"Bash(git worktree move:*)", "Bash(git worktree prune:*)", "Bash(git worktree lock:*)",
	"Bash(git worktree unlock:*)", "Bash(git worktree repair:*)",
	"Bash(git clean:*)", "Bash(git notes:*)", "Bash(git replace:*)",
	"Bash(git update-ref:*)", "Bash(git gc:*)", "Bash(git fetch:*)", "Bash(git pull:*)",
}

// allowedTools returns the worker's allowed tool patterns, or the default
// ["Bash"] when unset; an explicitly configured list replaces, never merges
// (issue #192).
func (w Worker) allowedTools() []string {
	if len(w.AllowedTools) == 0 {
		return defaultAllowedTools
	}
	return w.AllowedTools
}

// disallowedTools returns the worker's disallowed tool patterns, or the
// default git-write family when unset; an explicitly configured list
// replaces, never merges (issue #192).
func (w Worker) disallowedTools() []string {
	if len(w.DisallowedTools) == 0 {
		return defaultDisallowedTools
	}
	return w.DisallowedTools
}

// Fallback is a model to fall back to when the worker's model is unavailable.
type Fallback struct {
	Model    string `json:"model"`
	Approved bool   `json:"approved,omitempty"` // standing OK to switch without asking
}

// Routing configures evidence-based model routing (issue #474): flywheel run
// scores each candidate by Objective from the ledger's per-model scoreboard
// and dispatches the best, exploring another candidate with probability
// Explore by a deterministic draw. The worker's own model need not be a
// candidate; with routing set, a fresh run without --model uses a candidate.
type Routing struct {
	Candidates  []string `json:"candidates"`
	Objective   string   `json:"objective"`              // cost_per_accepted, accepted_rate, gate_pass_rate or clean_rate
	Explore     float64  `json:"explore,omitempty"`      // 0..1, the chance of trying a non-best candidate
	MinAttempts int      `json:"min_attempts,omitempty"` // attempts before a candidate is scored; 0 means StatsMinSample
	Seed        string   `json:"seed,omitempty"`         // mixed into the draw
}

// routingObjectives lists the Routing.Objective values.
var routingObjectives = []string{"cost_per_accepted", "accepted_rate", "gate_pass_rate", "clean_rate"}

// Limits caps shared resource use across workers.
type Limits struct {
	PerHost       int      `json:"per_host,omitempty"`
	Budget        *Budget  `json:"budget,omitempty"`
	Breaker       *Breaker `json:"breaker,omitempty"`
	RatePerMinute int      `json:"rate_per_minute,omitempty"` // at most this many dispatches of one model in any 60 seconds; 0 means no limit
	// RateLimitRetries is how many times flywheel run resumes a worker cut
	// off by a provider rate limit; nil means 3, 0 disables (issue #380).
	RateLimitRetries *int `json:"rate_limit_retries,omitempty"`
	// ProviderErrorRetries is how many times flywheel run resumes a worker
	// whose attempt ended with a provider error; nil means 1, 0 disables
	// (issue #830).
	ProviderErrorRetries *int `json:"provider_error_retries,omitempty"`
	// RateLimitMaxWait is the longest flywheel run waits for a rate limit to
	// reset, a Go duration; "" means 5h (issue #380).
	RateLimitMaxWait string `json:"rate_limit_max_wait,omitempty"`
	// RateLimitPauseAt is the share of a rate-limit window (0..1) at which a
	// model is paused until the window resets, before the limit hits: 0 means
	// 0.95, a negative value disables it (issue #417).
	RateLimitPauseAt float64 `json:"rate_limit_pause_at,omitempty"`
	// LostAfter is how long an attempt with no live lease may sit idle (its
	// run file untouched, or no run file since dispatch) before it is marked
	// lost, a Go duration; "" means 24h (issue #402).
	LostAfter string `json:"lost_after,omitempty"`
	// QuietWait is how long a quiet gate waits for the host to go idle (and
	// an ordinary gate waits for a running quiet gate to end), a Go
	// duration; "" means 30m (issue #411).
	QuietWait string `json:"quiet_wait,omitempty"`
	// ShellTimeout is the longest foreground shell command a claude worker
	// may run (BASH_MAX_TIMEOUT_MS), a Go duration; "" means 60m (issue #678).
	ShellTimeout string `json:"shell_timeout,omitempty"`
	// CheckpointEvery is how often an attempt running in its task worktree
	// has its changed owned files checkpointed, a Go duration; "" means 10m,
	// "0" disables it (issue #528).
	CheckpointEvery string `json:"checkpoint_every,omitempty"`
	// MaxTurns is the claude --max-turns for a worker that sets no max_turns;
	// 0 means 200 (issue #459).
	MaxTurns int `json:"max_turns,omitempty"`
	// UnitCostUSD caps what one unit's worker attempts spend, in USD, for a
	// worker that sets no unit_cost_usd; 0 means no cap (issue #459).
	UnitCostUSD float64 `json:"unit_cost_usd,omitempty"`
}

// CheckpointEveryDuration parses CheckpointEvery ("" means 10 minutes, 0
// means no timed checkpoints).
func (l Limits) CheckpointEveryDuration() (time.Duration, error) {
	if l.CheckpointEvery == "" {
		return 10 * time.Minute, nil
	}
	return time.ParseDuration(l.CheckpointEvery)
}

// QuietWaitDuration parses QuietWait ("" means 30 minutes).
func (l Limits) QuietWaitDuration() (time.Duration, error) {
	if l.QuietWait == "" {
		return 30 * time.Minute, nil
	}
	return time.ParseDuration(l.QuietWait)
}

// ShellTimeoutDuration parses ShellTimeout ("" means 60 minutes).
func (l Limits) ShellTimeoutDuration() (time.Duration, error) {
	if l.ShellTimeout == "" {
		return 60 * time.Minute, nil
	}
	return time.ParseDuration(l.ShellTimeout)
}

// LostAfterDuration parses LostAfter ("" means 24 hours).
func (l Limits) LostAfterDuration() (time.Duration, error) {
	if l.LostAfter == "" {
		return 24 * time.Hour, nil
	}
	return time.ParseDuration(l.LostAfter)
}

// RateLimitRetryCount is RateLimitRetries, 3 when unset.
func (l Limits) RateLimitRetryCount() int {
	if l.RateLimitRetries == nil {
		return 3
	}
	return *l.RateLimitRetries
}

// ProviderErrorRetryCount is ProviderErrorRetries, 1 when unset.
func (l Limits) ProviderErrorRetryCount() int {
	if l.ProviderErrorRetries == nil {
		return 1
	}
	return *l.ProviderErrorRetries
}

// RateLimitPauseThreshold is RateLimitPauseAt, 0.95 when unset and 0 (never
// pause) when negative.
func (l Limits) RateLimitPauseThreshold() float64 {
	switch {
	case l.RateLimitPauseAt == 0:
		return 0.95
	case l.RateLimitPauseAt < 0:
		return 0
	}
	return l.RateLimitPauseAt
}

// RateLimitMaxWaitDuration parses RateLimitMaxWait ("" means 5 hours).
func (l Limits) RateLimitMaxWaitDuration() (time.Duration, error) {
	if l.RateLimitMaxWait == "" {
		return 5 * time.Hour, nil
	}
	return time.ParseDuration(l.RateLimitMaxWait)
}

// Budget caps spending and tokens per wave.
type Budget struct {
	WaveCostUSD float64 `json:"wave_cost_usd,omitempty"`
	WaveTokens  int     `json:"wave_tokens,omitempty"` // once recorded input+output+reasoning tokens reach it, new dispatches are refused
}

// Breaker opens the circuit for a model after Errors consecutive provider
// errors (finished attempts with reason "error") and keeps it open for
// Cooldown after the newest one; then one dispatch is let through as a probe
// (issue #46).
type Breaker struct {
	Errors   int    `json:"errors"`   // consecutive provider errors that open it; 0 disables
	Cooldown string `json:"cooldown"` // how long it stays open, a Go duration such as "10m"
}

// CooldownDuration parses Cooldown ("" means 10 minutes).
func (b Breaker) CooldownDuration() (time.Duration, error) {
	if b.Cooldown == "" {
		return 10 * time.Minute, nil
	}
	return time.ParseDuration(b.Cooldown)
}

// Feedback configures how results flow upstream.
type Feedback struct {
	Upstream string `json:"upstream,omitempty"` // owner/repo
	Submit   string `json:"submit,omitempty"`   // "ask" (default) or "never"
}

// LeaseConfig tunes the worker lease that flywheel run writes while a worker
// runs. Both values are Go duration strings; when the block is absent the
// defaults apply: renew_interval 15s, ttl 45s.
type LeaseConfig struct {
	RenewInterval string `json:"renew_interval,omitempty"`
	TTL           string `json:"ttl,omitempty"`
}

const (
	defaultLeaseRenewInterval = 15 * time.Second
	defaultLeaseTTL           = 45 * time.Second
)

// ControllerConfig tunes the controller loop: the tick interval, the lock
// ttl and the intent timeout (unused until the dispatch phase). All three
// are Go duration strings; when the block or a value is absent the defaults apply:
// interval 10s, lock_ttl 30s, intent_timeout 2m.
//
// AutoResume (default on when absent) makes every tick resume the
// rate-limited units whose model's reset has passed, as supervise
// --resume-limited does; Notify is a shell command run once per unit a tick
// started, with FLYWHEEL_RESUMED="<task> <attempt> model=<model>".
//
// HealthStale is the age past which a health event is stale (issue #552), a
// Go duration; empty means twice the recorder's --health-every.
//
// AutoFreeze (default on when absent) makes every tick suspend --stop the
// factory when every worker model is paused by a rate limit, and thaw and
// resume it when the earliest reset passes (AutoFreeze, AutoThaw; issue #572).
type ControllerConfig struct {
	Interval      string `json:"interval,omitempty"`
	LockTTL       string `json:"lock_ttl,omitempty"`
	IntentTimeout string `json:"intent_timeout,omitempty"`
	AutoResume    *bool  `json:"auto_resume,omitempty"`
	Notify        string `json:"notify,omitempty"`
	HealthStale   string `json:"health_stale,omitempty"`
	AutoFreeze    *bool  `json:"auto_freeze,omitempty"`
}

// controllerAutoFreeze reports whether the controller freezes the factory on
// token exhaustion and thaws it: true unless controller.auto_freeze is false.
func (c Config) controllerAutoFreeze() bool {
	return c.Controller == nil || c.Controller.AutoFreeze == nil || *c.Controller.AutoFreeze
}

// controllerHealthStale returns controller.health_stale, else 2*every (an
// unparseable or non-positive value, which Validate rejects, also means 2*every).
func (c Config) controllerHealthStale(every time.Duration) time.Duration {
	if c.Controller != nil {
		if d, err := time.ParseDuration(c.Controller.HealthStale); err == nil && d > 0 {
			return d
		}
	}
	return 2 * every
}

// controllerAutoResume reports whether the controller resumes rate-limited
// units: true unless controller.auto_resume is false.
func (c Config) controllerAutoResume() bool {
	return c.Controller == nil || c.Controller.AutoResume == nil || *c.Controller.AutoResume
}

// controllerNotify returns controller.notify, "" when unset.
func (c Config) controllerNotify() string {
	if c.Controller == nil {
		return ""
	}
	return c.Controller.Notify
}

const (
	defaultControllerInterval      = 10 * time.Second
	defaultControllerLockTTL       = 30 * time.Second
	defaultControllerIntentTimeout = 2 * time.Minute
)

// Baseline prices a frontier model per million tokens, for the frontier-only
// cost comparison in flywheel stats (issue #59): the same tokens the workers
// used, priced as if the frontier model had done the work.
type Baseline struct {
	Model             string  `json:"model"`
	InputPerMTok      float64 `json:"input_per_mtok"`
	OutputPerMTok     float64 `json:"output_per_mtok"`
	CacheReadPerMTok  float64 `json:"cache_read_per_mtok"`
	CacheWritePerMTok float64 `json:"cache_write_per_mtok"`
}

// AuditPolicy opts a factory into audit gates (issue #61).
type AuditPolicy struct {
	// FirstArticle makes flywheel land refuse a unit (rule T7) until its
	// worker line's first article is audited conforming, and while the
	// line's latest audit is a nonconformance.
	FirstArticle bool `json:"first_article,omitempty"`
}

// LogConfig configures the event log's layout (issue #47).
type LogConfig struct {
	// Shards records that this repository uses per-task shards under
	// .flywheel/events/. It is written by flywheel log --shard; the layout
	// itself is decided by that directory, never by this key, which also
	// fences out binaries too old to read shards (they reject unknown
	// config fields).
	Shards bool `json:"shards,omitempty"`
}

// Cost prices t at the baseline: reasoning is billed at the output price.
func (b Baseline) Cost(t Tokens) float64 {
	return (float64(t.Input)*b.InputPerMTok +
		float64(t.Output+t.Reasoning)*b.OutputPerMTok +
		float64(t.CacheRead)*b.CacheReadPerMTok +
		float64(t.CacheWrite)*b.CacheWritePerMTok) / 1e6
}

// controllerTimings returns the controller interval, lock ttl and intent
// timeout; an absent controller block (or unparseable values, which Validate
// rejects) means the defaults.
func (c Config) controllerTimings() (interval, ttl, intent time.Duration) {
	interval, ttl, intent = defaultControllerInterval, defaultControllerLockTTL, defaultControllerIntentTimeout
	if c.Controller == nil {
		return interval, ttl, intent
	}
	if i, err := time.ParseDuration(c.Controller.Interval); err == nil {
		interval = i
	}
	if t, err := time.ParseDuration(c.Controller.LockTTL); err == nil {
		ttl = t
	}
	if m, err := time.ParseDuration(c.Controller.IntentTimeout); err == nil {
		intent = m
	}
	return interval, ttl, intent
}

// ControllerTimings is the exported form of controllerTimings for the
// command entry points.
func ControllerTimings(cfg Config) (interval, ttl, intent time.Duration) {
	return cfg.controllerTimings()
}

// leaseTimings returns the lease renew interval and ttl; an absent lease
// block (or unparseable values, which Validate rejects) means the defaults.
func (c Config) leaseTimings() (renew, ttl time.Duration) {
	renew, ttl = defaultLeaseRenewInterval, defaultLeaseTTL
	if c.Lease == nil {
		return renew, ttl
	}
	if r, err := time.ParseDuration(c.Lease.RenewInterval); err == nil {
		renew = r
	}
	if t, err := time.ParseDuration(c.Lease.TTL); err == nil {
		ttl = t
	}
	return renew, ttl
}

// DefaultConfig returns the built-in configuration used when no
// .flywheel/config.json exists.
func DefaultConfig() Config {
	return Config{
		Version: 1,
		Workers: []Worker{{
			Name:        "default",
			Adapter:     "opencode",
			Model:       "openrouter/deepseek/deepseek-v4-flash-0731",
			MaxParallel: 4,
		}},
		Feedback: Feedback{
			Upstream: "suzworx/flywheel",
			Submit:   "ask",
		},
	}
}

// LoadConfig reads <dir>/.flywheel/config.json. A missing file returns the
// default configuration and exists=false. Malformed JSON or unknown fields
// is an error naming the file; a successfully parsed configuration is then
// validated.
func LoadConfig(dir string) (Config, bool, error) {
	path := filepath.Join(dir, ".flywheel", configFileName)
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultConfig(), false, nil
		}
		return Config{}, false, fmt.Errorf("read %s: %w", path, err)
	}
	var c Config
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		if name, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
			if name, uerr := strconv.Unquote(name); uerr == nil {
				if parents := configKeyParents(name); len(parents) > 0 {
					for i, p := range parents {
						if p == "" {
							parents[i] = "the top level"
						}
					}
					where := strings.Join(parents, ", ")
					return Config{}, false, unknownKeyError{fmt.Sprintf("parse %s: key %q is not valid here; it belongs in %s", path, name, where), err}
				}
				if hint := nearestConfigKey(name); hint != "" {
					return Config{}, false, unknownKeyError{fmt.Sprintf("parse %s: unknown key %q; did you mean %q?", path, name, hint), err}
				}
			}
		}
		return Config{}, false, fmt.Errorf("parse %s: %w", path, err)
	}
	if c.Ledger != nil {
		if why := ledgerDirProblem(c.Ledger.Dir); why != "" {
			return Config{}, false, fmt.Errorf("%s: ledger.dir %s", path, why)
		}
	}
	if err := c.validateLoad(); err != nil {
		return Config{}, false, err
	}
	return c, true, nil
}

// unknownKeyError is a config parse error for an unknown key that names the
// nearest known key (issue #463); it unwraps to the decoder's error.
type unknownKeyError struct {
	msg string
	err error
}

func (e unknownKeyError) Error() string { return e.msg }
func (e unknownKeyError) Unwrap() error { return e.err }

// nearestConfigKey returns the json key Config accepts anywhere in its tree
// nearest to name (issue #463): an exact match once both are lowercased with
// '_' and '-' removed, else the smallest Levenshtein distance <= 2 on the
// lowercased names, else "". It never returns name itself (issue #873).
func nearestConfigKey(name string) string {
	fold := func(s string) string {
		return strings.NewReplacer("_", "", "-", "").Replace(strings.ToLower(s))
	}
	keys := configKeys(reflect.TypeOf(Config{}), map[reflect.Type]bool{}, map[string]bool{})
	for _, k := range keys {
		if k == name {
			return ""
		}
	}
	for _, k := range keys {
		if fold(k) == fold(name) {
			return k
		}
	}
	best, bestD := "", 3
	for _, k := range keys {
		if d := levenshtein(strings.ToLower(name), strings.ToLower(k)); d < bestD {
			best, bestD = k, d
		}
	}
	return best
}

// configKeys collects, sorted, every json tag name in t's struct tree,
// following pointers, slices and map values.
func configKeys(t reflect.Type, seen map[reflect.Type]bool, keys map[string]bool) []string {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	if t.Kind() == reflect.Struct && !seen[t] {
		seen[t] = true
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() {
				continue
			}
			if tag, _, _ := strings.Cut(f.Tag.Get("json"), ","); tag != "" && tag != "-" {
				keys[tag] = true
			}
			configKeys(f.Type, seen, keys)
		}
	}
	out := make([]string, 0, len(keys))
	for k := range keys {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// configKeyParents returns, de-duplicated and sorted shallowest first then by
// name, the parent path of every struct field in Config's tree whose json tag
// is exactly name (issue #873): "" is the top level, "staffing.lead" a struct
// field, "workers[]" a slice or array element and "<field>.*" a map value.
func configKeyParents(name string) []string {
	parents := map[string]bool{}
	var walk func(t reflect.Type, path string, onPath map[reflect.Type]bool)
	walk = func(t reflect.Type, path string, onPath map[reflect.Type]bool) {
	unwrap:
		for {
			switch t.Kind() {
			case reflect.Pointer:
				t = t.Elem()
			case reflect.Slice, reflect.Array:
				t, path = t.Elem(), path+"[]"
			case reflect.Map:
				t, path = t.Elem(), path+".*"
			default:
				break unwrap
			}
		}
		if t.Kind() != reflect.Struct || onPath[t] {
			return
		}
		onPath[t] = true
		defer delete(onPath, t)
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() {
				continue
			}
			tag, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if tag == "-" {
				continue
			}
			if tag == "" && f.Anonymous {
				walk(f.Type, path, onPath)
				continue
			}
			if tag == "" {
				tag = f.Name
			}
			if tag == name {
				parents[path] = true
			}
			child := tag
			if path != "" {
				child = path + "." + tag
			}
			walk(f.Type, child, onPath)
		}
	}
	walk(reflect.TypeOf(Config{}), "", map[reflect.Type]bool{})
	out := make([]string, 0, len(parents))
	for p := range parents {
		out = append(out, p)
	}
	depth := func(p string) int {
		if p == "" {
			return 0
		}
		return strings.Count(p, ".") + 1
	}
	sort.Slice(out, func(i, j int) bool {
		if di, dj := depth(out[i]), depth(out[j]); di != dj {
			return di < dj
		}
		return out[i] < out[j]
	})
	return out
}

// levenshtein returns the edit distance between a and b, by rune.
func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// Validate checks the configuration and reports every problem found, one per
// line, in a single error: every problem validateLoad reports, then the
// advisory ones a config still loads with (disallowedToolsProblems, issue
// #692), so flywheel config validate exits 1 on them.
func (c Config) Validate() error {
	var problems []string
	if err := c.validateLoad(); err != nil {
		problems = append(problems, err.Error())
	}
	problems = append(problems, c.disallowedToolsProblems()...)
	if len(problems) == 0 {
		return nil
	}
	return errors.New(strings.Join(problems, "\n"))
}

// validateLoad checks the rules a config must meet to load or be written,
// reporting every problem found, one per line, in a single error.
func (c Config) validateLoad() error {
	var problems []string
	if c.Version != 1 {
		problems = append(problems, fmt.Sprintf("version: got %d, want 1", c.Version))
	}
	if len(c.Workers) == 0 {
		problems = append(problems, "at least one worker is required")
	}
	seen := make(map[string]bool)
	for i, w := range c.Workers {
		where := fmt.Sprintf("workers[%d]", i)
		if w.Name == "" {
			problems = append(problems, where+": name must not be empty")
		} else {
			if !workerNameRe.MatchString(w.Name) {
				problems = append(problems, fmt.Sprintf("%s: name %q must match ^[a-z0-9][a-z0-9-]*$", where, w.Name))
			}
			if seen[w.Name] {
				problems = append(problems, fmt.Sprintf("%s: duplicate name %q", where, w.Name))
			}
			seen[w.Name] = true
		}
		if !adapterKnown(w.Adapter, false) {
			problems = append(problems, fmt.Sprintf("%s: adapter %q must be \"opencode\", \"sim\", \"claude\", \"codex\", or \"pi\"", where, w.Adapter))
		}
		if w.Model == "" {
			problems = append(problems, where+": model must not be empty")
		}
		if w.MaxParallel < 0 {
			problems = append(problems, fmt.Sprintf("%s: max_parallel %d must be >= 0", where, w.MaxParallel))
		}
		if w.StallTimeout < 0 {
			problems = append(problems, fmt.Sprintf("%s: stall_timeout %d must be >= 0", where, w.StallTimeout))
		}
		if w.ToolStallTimeout < 0 {
			problems = append(problems, fmt.Sprintf("%s: tool_stall_timeout %d must be >= 0", where, w.ToolStallTimeout))
		}
		if err := w.validateMCP(); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", where, err))
		}
		if err := w.validatePermissionMode(); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", where, err))
		}
		if err := w.validateMaxTurns(); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", where, err))
		}
		if w.UnitCostUSD < 0 {
			problems = append(problems, fmt.Sprintf("%s: worker %q: unit_cost_usd %v must be >= 0", where, w.Name, w.UnitCostUSD))
		}
		for j, f := range w.Fallbacks {
			switch {
			case f.Model == "":
				problems = append(problems, fmt.Sprintf("%s: fallbacks[%d] model must not be empty", where, j))
			case f.Model == w.Model:
				problems = append(problems, fmt.Sprintf("%s: fallback model %q must differ from the worker's model", where, f.Model))
			}
		}
		problems = append(problems, w.modelsAllowedProblems(where)...)
		if r := w.Routing; r != nil {
			if len(r.Candidates) == 0 {
				problems = append(problems, where+": routing.candidates must not be empty")
			}
			seenCand := map[string]bool{}
			for j, m := range r.Candidates {
				switch {
				case m == "":
					problems = append(problems, fmt.Sprintf("%s: routing.candidates[%d] must not be empty", where, j))
				case seenCand[m]:
					problems = append(problems, fmt.Sprintf("%s: routing.candidates[%d] duplicates %q", where, j, m))
				}
				seenCand[m] = true
			}
			known := false
			for _, o := range routingObjectives {
				known = known || r.Objective == o
			}
			if !known {
				problems = append(problems, fmt.Sprintf("%s: routing.objective %q must be %s", where, r.Objective, strings.Join(quoted(routingObjectives), ", ")))
			}
			if r.Explore < 0 || r.Explore > 1 {
				problems = append(problems, fmt.Sprintf("%s: routing.explore %g must be between 0 and 1", where, r.Explore))
			}
			if r.MinAttempts < 0 {
				problems = append(problems, fmt.Sprintf("%s: routing.min_attempts %d must be >= 0", where, r.MinAttempts))
			}
		}
	}
	problems = append(problems, c.toolroomProblems()...)
	for j, e := range c.GateEnvAllow() {
		switch {
		case strings.TrimSpace(e) == "":
			problems = append(problems, fmt.Sprintf("gates.env_allow[%d] must not be empty", j))
		case strings.Contains(e, "="):
			problems = append(problems, fmt.Sprintf("gates.env_allow[%d] %q must not contain '='", j, e))
		case strings.Contains(strings.TrimSuffix(e, "*"), "*"):
			problems = append(problems, fmt.Sprintf("gates.env_allow[%d] %q may only end in a single '*'", j, e))
		}
	}
	if c.Lint != nil {
		seenKind := map[string]bool{}
		for j, k := range c.Lint.Kinds {
			switch {
			case strings.TrimSpace(k) == "":
				problems = append(problems, fmt.Sprintf("lint.kinds[%d] must not be empty", j))
			case seenKind[k]:
				problems = append(problems, fmt.Sprintf("lint.kinds[%d] duplicates %q", j, k))
			}
			seenKind[k] = true
		}
		rgKeys := make([]string, 0, len(c.Lint.RequiredGates))
		for k := range c.Lint.RequiredGates {
			rgKeys = append(rgKeys, k)
		}
		sort.Strings(rgKeys)
		for _, k := range rgKeys {
			for j, p := range c.Lint.RequiredGates[k] {
				if _, err := regexp.Compile(p); err != nil {
					problems = append(problems, fmt.Sprintf("lint.required_gates[%q][%d]: %q is not a valid regular expression: %v", k, j, p, err))
				}
			}
		}
		rlgKeys := make([]string, 0, len(c.Lint.RequiredLiveGates))
		for k := range c.Lint.RequiredLiveGates {
			rlgKeys = append(rlgKeys, k)
		}
		sort.Strings(rlgKeys)
		for _, k := range rlgKeys {
			for j, p := range c.Lint.RequiredLiveGates[k] {
				if _, err := regexp.Compile(p); err != nil {
					problems = append(problems, fmt.Sprintf("lint.required_live_gates[%q][%d]: %q is not a valid regular expression: %v", k, j, p, err))
				}
			}
		}
		roKeys := make([]string, 0, len(c.Lint.RequiredObserves))
		for k := range c.Lint.RequiredObserves {
			roKeys = append(roKeys, k)
		}
		sort.Strings(roKeys)
		for _, k := range roKeys {
			for j, p := range c.Lint.RequiredObserves[k] {
				if _, err := regexp.Compile(p); err != nil {
					problems = append(problems, fmt.Sprintf("lint.required_observes[%q][%d]: %q is not a valid regular expression: %v", k, j, p, err))
				}
			}
		}
		ocKeys := make([]string, 0, len(c.Lint.OwnsCompanions))
		for k := range c.Lint.OwnsCompanions {
			ocKeys = append(ocKeys, k)
		}
		sort.Strings(ocKeys)
		for _, k := range ocKeys {
			for j, p := range c.Lint.OwnsCompanions[k] {
				s := filepath.ToSlash(p)
				if strings.TrimSpace(p) == "" || filepath.IsAbs(p) || strings.HasPrefix(s, "/") || slices.Contains(strings.Split(s, "/"), "..") {
					problems = append(problems, fmt.Sprintf("lint.owns_companions[%q][%d]: %q must be a relative path inside the repository", k, j, p))
				}
			}
		}
		if s := c.Lint.RetroRequiredSince; s != "" {
			if _, err := time.Parse(time.RFC3339, s); err != nil {
				problems = append(problems, fmt.Sprintf("lint.retro_required_since: %q is not an RFC 3339 time (issue #854)", s))
			}
		}
	}
	if c.Integration != nil {
		if b := c.Integration.Branch; strings.TrimSpace(b) == "" || strings.ContainsAny(b, " \t\r\n") || strings.HasPrefix(b, "-") {
			problems = append(problems, fmt.Sprintf("integration.branch %q must be a non-empty branch name with no whitespace, not starting with \"-\"", b))
		}
	}
	if c.Factory != nil {
		if _, err := SkinFor(c.Factory.Skin); err != nil {
			problems = append(problems, err.Error())
		}
	}
	problems = append(problems, c.WorkerPolicy.problems()...)
	problems = append(problems, c.Deliver.problems()...)
	problems = append(problems, c.rolesProblems()...)
	problems = append(problems, c.workshopProblems()...)
	seenLines := make(map[string]bool)
	for i, l := range c.Lines {
		where := fmt.Sprintf("lines[%d]", i)
		if l.Name == "" {
			problems = append(problems, where+": name must not be empty")
		} else {
			if !workerNameRe.MatchString(l.Name) {
				problems = append(problems, fmt.Sprintf("%s: name %q must match ^[a-z0-9][a-z0-9-]*$", where, l.Name))
			}
			if seenLines[l.Name] {
				problems = append(problems, fmt.Sprintf("%s: duplicate name %q", where, l.Name))
			}
			seenLines[l.Name] = true
		}
		if _, ok := c.Worker(l.Worker); !ok {
			problems = append(problems, fmt.Sprintf("line %q: worker %q is not in workers[]", l.Name, l.Worker))
		}
		if l.WIP < 0 {
			problems = append(problems, fmt.Sprintf("line %q: wip must not be negative", l.Name))
		}
	}
	if c.Limits.PerHost < 0 {
		problems = append(problems, fmt.Sprintf("limits.per_host %d must be >= 0", c.Limits.PerHost))
	}
	if c.Limits.MaxTurns < 0 {
		problems = append(problems, fmt.Sprintf("limits.max_turns %d must be >= 0", c.Limits.MaxTurns))
	}
	if c.Limits.UnitCostUSD < 0 {
		problems = append(problems, fmt.Sprintf("limits.unit_cost_usd %v must be >= 0", c.Limits.UnitCostUSD))
	}
	if c.Limits.RatePerMinute < 0 {
		problems = append(problems, fmt.Sprintf("limits.rate_per_minute %d must be >= 0", c.Limits.RatePerMinute))
	}
	if n := c.Limits.RateLimitRetryCount(); n < 0 {
		problems = append(problems, fmt.Sprintf("limits.rate_limit_retries %d must be >= 0", n))
	}
	if n := c.Limits.ProviderErrorRetryCount(); n < 0 {
		problems = append(problems, fmt.Sprintf("limits.provider_error_retries %d must be >= 0", n))
	}
	if d, err := c.Limits.RateLimitMaxWaitDuration(); err != nil {
		problems = append(problems, fmt.Sprintf("limits.rate_limit_max_wait %q: %v", c.Limits.RateLimitMaxWait, err))
	} else if d <= 0 {
		problems = append(problems, fmt.Sprintf("limits.rate_limit_max_wait %q must be > 0", c.Limits.RateLimitMaxWait))
	}
	if p := c.Limits.RateLimitPauseAt; p > 1 {
		problems = append(problems, fmt.Sprintf("limits.rate_limit_pause_at %v must be <= 1", p))
	}
	if d, err := c.Limits.LostAfterDuration(); err != nil {
		problems = append(problems, fmt.Sprintf("limits.lost_after %q: %v", c.Limits.LostAfter, err))
	} else if d <= 0 {
		problems = append(problems, fmt.Sprintf("limits.lost_after %q must be > 0", c.Limits.LostAfter))
	}
	if d, err := c.Limits.QuietWaitDuration(); err != nil {
		problems = append(problems, fmt.Sprintf("limits.quiet_wait %q: %v", c.Limits.QuietWait, err))
	} else if d <= 0 {
		problems = append(problems, fmt.Sprintf("limits.quiet_wait %q must be > 0", c.Limits.QuietWait))
	}
	if d, err := c.Limits.ShellTimeoutDuration(); err != nil {
		problems = append(problems, fmt.Sprintf("limits.shell_timeout %q: %v", c.Limits.ShellTimeout, err))
	} else if d <= 0 {
		problems = append(problems, fmt.Sprintf("limits.shell_timeout %q must be > 0", c.Limits.ShellTimeout))
	}
	if d, err := c.Limits.CheckpointEveryDuration(); err != nil {
		problems = append(problems, fmt.Sprintf("limits.checkpoint_every %q: %v", c.Limits.CheckpointEvery, err))
	} else if d < 0 {
		problems = append(problems, fmt.Sprintf("limits.checkpoint_every %q must be >= 0", c.Limits.CheckpointEvery))
	}
	if c.Limits.Budget != nil && c.Limits.Budget.WaveTokens < 0 {
		problems = append(problems, fmt.Sprintf("limits.budget.wave_tokens %d must be >= 0", c.Limits.Budget.WaveTokens))
	}
	if c.Limits.Breaker != nil {
		if c.Limits.Breaker.Errors < 0 {
			problems = append(problems, fmt.Sprintf("limits.breaker.errors %d must be >= 0", c.Limits.Breaker.Errors))
		}
		if _, err := c.Limits.Breaker.CooldownDuration(); err != nil {
			problems = append(problems, fmt.Sprintf("limits.breaker.cooldown %q: %v", c.Limits.Breaker.Cooldown, err))
		} else {
			dur, _ := c.Limits.Breaker.CooldownDuration()
			if dur <= 0 {
				problems = append(problems, fmt.Sprintf("limits.breaker.cooldown %q must be > 0", c.Limits.Breaker.Cooldown))
			}
		}
	}
	if d, err := c.SetupTimeoutDuration(); err != nil {
		problems = append(problems, fmt.Sprintf("worktree.setup_timeout %q: %v", c.Worktree.SetupTimeout, err))
	} else if d <= 0 {
		problems = append(problems, fmt.Sprintf("worktree.setup_timeout %q must be > 0", c.Worktree.SetupTimeout))
	}
	for _, p := range c.WorktreeCarry() {
		if unsafeRelPath(p) {
			problems = append(problems, fmt.Sprintf("worktree.carry entry %q must be a non-empty repo-relative path (no absolute path, no .. element)", p))
		}
	}
	switch c.Feedback.Submit {
	case "", "ask", "never":
	default:
		problems = append(problems, fmt.Sprintf("feedback.submit %q must be empty, \"ask\", or \"never\"", c.Feedback.Submit))
	}
	if c.Lease != nil {
		renew, rerr := time.ParseDuration(c.Lease.RenewInterval)
		if rerr != nil {
			problems = append(problems, fmt.Sprintf("lease.renew_interval %q is not a valid duration", c.Lease.RenewInterval))
		} else if renew <= 0 {
			problems = append(problems, fmt.Sprintf("lease.renew_interval %s must be positive", c.Lease.RenewInterval))
		}
		ttl, terr := time.ParseDuration(c.Lease.TTL)
		if terr != nil {
			problems = append(problems, fmt.Sprintf("lease.ttl %q is not a valid duration", c.Lease.TTL))
		} else if ttl <= 0 {
			problems = append(problems, fmt.Sprintf("lease.ttl %s must be positive", c.Lease.TTL))
		}
		if rerr == nil && terr == nil && ttl <= renew {
			problems = append(problems, fmt.Sprintf("lease.ttl %s must be greater than renew_interval %s", c.Lease.TTL, c.Lease.RenewInterval))
		}
	}
	if c.Controller != nil {
		// An empty duration means its default, so a block may set only
		// auto_resume or notify.
		cc := *c.Controller
		for _, d := range []struct {
			v   *string
			def time.Duration
		}{{&cc.Interval, defaultControllerInterval}, {&cc.LockTTL, defaultControllerLockTTL}, {&cc.IntentTimeout, defaultControllerIntentTimeout}} {
			if *d.v == "" {
				*d.v = d.def.String()
			}
		}
		interval, ierr := time.ParseDuration(cc.Interval)
		if ierr != nil {
			problems = append(problems, fmt.Sprintf("controller.interval %q is not a valid duration", cc.Interval))
		} else if interval <= 0 {
			problems = append(problems, fmt.Sprintf("controller.interval %s must be positive", cc.Interval))
		}
		lockTTL, terr := time.ParseDuration(cc.LockTTL)
		if terr != nil {
			problems = append(problems, fmt.Sprintf("controller.lock_ttl %q is not a valid duration", cc.LockTTL))
		} else if lockTTL <= 0 {
			problems = append(problems, fmt.Sprintf("controller.lock_ttl %s must be positive", cc.LockTTL))
		}
		intent, merr := time.ParseDuration(cc.IntentTimeout)
		if merr != nil {
			problems = append(problems, fmt.Sprintf("controller.intent_timeout %q is not a valid duration", cc.IntentTimeout))
		} else if intent <= 0 {
			problems = append(problems, fmt.Sprintf("controller.intent_timeout %s must be positive", cc.IntentTimeout))
		}
		if cc.HealthStale != "" {
			if hs, herr := time.ParseDuration(cc.HealthStale); herr != nil {
				problems = append(problems, fmt.Sprintf("controller.health_stale %q is not a valid duration", cc.HealthStale))
			} else if hs <= 0 {
				problems = append(problems, fmt.Sprintf("controller.health_stale %s must be positive", cc.HealthStale))
			}
		}
		if ierr == nil && terr == nil && lockTTL <= interval {
			problems = append(problems, fmt.Sprintf("controller.lock_ttl %s must be greater than interval %s", cc.LockTTL, cc.Interval))
		}
	}
	if c.Baseline != nil {
		if c.Baseline.Model == "" {
			problems = append(problems, "baseline.model must not be empty")
		}
		// A slice, not a map, so the problems come out in a stable order.
		for _, p := range []struct {
			field string
			val   float64
		}{
			{"baseline.input_per_mtok", c.Baseline.InputPerMTok},
			{"baseline.output_per_mtok", c.Baseline.OutputPerMTok},
			{"baseline.cache_read_per_mtok", c.Baseline.CacheReadPerMTok},
			{"baseline.cache_write_per_mtok", c.Baseline.CacheWritePerMTok},
		} {
			if p.val < 0 {
				problems = append(problems, fmt.Sprintf("%s %g must be >= 0", p.field, p.val))
			}
		}
	}
	if c.Staffing != nil {
		for _, role := range c.Staffing.roles() {
			if role.Cfg != nil && role.Cfg.Adapter != "" && !adapterKnown(role.Cfg.Adapter, true) {
				problems = append(problems, fmt.Sprintf("staffing.%s: adapter %q must be %s, or \"cli\"", role.Name, role.Cfg.Adapter, strings.Join(quoted(workerAdapters), ", ")))
			}
			if role.Cfg != nil && role.Cfg.Independence != "" {
				if role.Cfg.Independence != "session" {
					problems = append(problems, fmt.Sprintf("staffing.%s: independence %q must be \"session\" or empty", role.Name, role.Cfg.Independence))
				}
				if role.Name != "auditor" {
					problems = append(problems, fmt.Sprintf("staffing.%s: independence applies only to the auditor", role.Name))
				}
			}
		}
		// An audit is independent only when the auditor is neither the same
		// session nor the same agent and model as the lead or the inspector
		// (#354 review: one session holding both roles is the plainer case).
		if a := c.Staffing.Auditor; a != nil {
			for _, role := range c.Staffing.roles() {
				if role.Name == "auditor" || role.Cfg == nil {
					continue
				}
				if a.Session != "" && role.Cfg.Session == a.Session {
					problems = append(problems, fmt.Sprintf("staffing.auditor: session %q also holds the %s role (an audit is only independent when it is)", a.Session, role.Name))
				}
				// independence "session" relies on flywheel audit's
				// fresh-session check instead (issue #463).
				if a.Independence != "session" && a.Adapter != "" && a.Model != "" && role.Cfg.Adapter == a.Adapter && role.Cfg.Model == a.Model {
					problems = append(problems, fmt.Sprintf("staffing.auditor: must not be the same agent and model as the %s (an audit is only independent when it is; set staffing.auditor.independence to \"session\" to rely on a fresh session instead)", role.Name))
				}
			}
		}
		// A review is independent only when the reviewer does not share a
		// session with the lead or the inspector (issue #389).
		if r := c.Staffing.Reviewer; r != nil && r.Session != "" {
			for _, role := range c.Staffing.roles() {
				if (role.Name == "lead" || role.Name == "inspector") && role.Cfg != nil && role.Cfg.Session == r.Session {
					problems = append(problems, fmt.Sprintf("staffing.reviewer: session %q also holds the %s role (a review is only independent when it is)", r.Session, role.Name))
				}
			}
		}
	}
	if n := c.LeadBuiltMaxChangedLines(); n < 0 {
		problems = append(problems, fmt.Sprintf("lead_built.max_changed_lines: %d must not be negative", n))
	}
	if c.Attest != nil {
		for i, e := range c.Attest.LeadPaths {
			if why := attestLeadPathProblem(e); why != "" {
				problems = append(problems, fmt.Sprintf("attest.lead_paths[%d]: entry %q %s", i, e, why))
			}
		}
	}
	if c.Ledger != nil {
		if why := ledgerDirProblem(c.Ledger.Dir); why != "" {
			problems = append(problems, "ledger.dir: "+why)
		}
	}
	if c.Review != nil {
		if c.Review.PanelMinLines < 0 {
			problems = append(problems, fmt.Sprintf("review.panel_min_lines: %d must not be negative", c.Review.PanelMinLines))
		}
		seenPersona := map[string]bool{}
		for i, m := range c.Review.Panel {
			where := fmt.Sprintf("review.panel[%d]", i)
			switch {
			case !personaKnown(m.Persona):
				problems = append(problems, fmt.Sprintf("%s: persona %q must be one of %s", where, m.Persona, strings.Join(PanelPersonas(), ", ")))
			case seenPersona[m.Persona]:
				problems = append(problems, fmt.Sprintf("%s: duplicate persona %q", where, m.Persona))
			}
			seenPersona[m.Persona] = true
			if m.Worker != "" {
				if _, ok := c.Worker(m.Worker); !ok {
					problems = append(problems, fmt.Sprintf("%s: worker %q is not in workers[]", where, m.Worker))
				}
				if m.Adapter != "" {
					problems = append(problems, fmt.Sprintf("%s: set worker or adapter, not both", where))
				}
			}
			if m.Adapter != "" && (m.Adapter == "sim" || !adapterKnown(m.Adapter, false)) {
				problems = append(problems, fmt.Sprintf("%s: adapter %q must be \"claude\", \"opencode\", \"codex\" or \"pi\" (a review agent)", where, m.Adapter))
			}
		}
		for i, p := range c.Review.AllowedTools {
			if strings.TrimSpace(p) == "" {
				problems = append(problems, fmt.Sprintf("review.allowed_tools[%d]: empty pattern", i))
			}
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return errors.New(strings.Join(problems, "\n"))
}

// Worker returns the worker with the given name.
func (c Config) Worker(name string) (Worker, bool) {
	for _, w := range c.Workers {
		if w.Name == name {
			return w, true
		}
	}
	return Worker{}, false
}

// WorkerToolWarnings returns advisory lines about the tool lists of the
// worker called name, or nil when there is no such worker (issue #956): a
// claude worker whose allowed_tools omits Bash, and that worker's
// disallowedToolsProblems line.
func (c Config) WorkerToolWarnings(name string) []string {
	idx := -1
	for i, w := range c.Workers {
		if w.Name == name {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil
	}
	w := c.Workers[idx]
	var out []string
	if w.Adapter == "claude" && len(w.AllowedTools) > 0 {
		hasBash := false
		for _, t := range w.AllowedTools {
			if t == "Bash" || strings.HasPrefix(t, "Bash(") {
				hasBash = true
				break
			}
		}
		if !hasBash {
			out = append(out, fmt.Sprintf("workers.%s.allowed_tools replaces the default [\"Bash\"] and has no Bash entry, so the worker cannot run its own gates; add Bash", name))
		}
	}
	prefix := fmt.Sprintf("workers[%d].", idx)
	for _, p := range c.disallowedToolsProblems() {
		if strings.HasPrefix(p, prefix) {
			out = append(out, p)
		}
	}
	return out
}

// Line returns the line with the given name.
func (c Config) Line(name string) (Line, bool) {
	for _, l := range c.Lines {
		if l.Name == name {
			return l, true
		}
	}
	return Line{}, false
}

// DefaultWorker returns the first worker, which owns the bare keys in Get.
func (c Config) DefaultWorker() Worker {
	if len(c.Workers) == 0 {
		return Worker{}
	}
	return c.Workers[0]
}

// Get returns a configuration value for scripts and skills. Bare keys apply
// to the default worker; every worker key is also addressable as
// workers.<name>.<key>.
func (c Config) Get(key string) (string, error) {
	if v, ok := c.defaultKey(key); ok {
		return v, nil
	}
	if rest, ok := strings.CutPrefix(key, "workers."); ok {
		if dot := strings.IndexByte(rest, '.'); dot > 0 {
			if w, ok := c.Worker(rest[:dot]); ok {
				if v, ok := workerValue(w, rest[dot+1:]); ok {
					return v, nil
				}
			}
		}
	}
	if rest, ok := strings.CutPrefix(key, "staffing."); ok {
		if name, field, found := strings.Cut(rest, "."); found {
			for _, role := range c.Staffing.roles() {
				if role.Name != name {
					continue
				}
				switch field {
				case "adapter", "model", "session":
					if role.Cfg == nil {
						return "", nil
					}
					switch field {
					case "adapter":
						return role.Cfg.Adapter, nil
					case "model":
						return role.Cfg.Model, nil
					}
					return role.Cfg.Session, nil
				}
			}
		}
	}
	if rest, ok := strings.CutPrefix(key, "lines."); ok {
		if name, field, found := strings.Cut(rest, "."); found {
			if l, ok := c.Line(name); ok {
				switch field {
				case "wip":
					return strconv.Itoa(l.WIP), nil
				}
			}
		}
	}
	switch key {
	case "feedback.upstream":
		return c.Feedback.Upstream, nil
	case "feedback.submit":
		return c.Feedback.Submit, nil
	case "limits.max_turns":
		if c.Limits.MaxTurns <= 0 {
			return strconv.Itoa(defaultMaxTurns), nil
		}
		return strconv.Itoa(c.Limits.MaxTurns), nil
	case "limits.unit_cost_usd":
		return strconv.FormatFloat(c.Limits.UnitCostUSD, 'g', -1, 64), nil
	case "limits.per_host":
		return strconv.Itoa(c.Limits.PerHost), nil
	case "limits.rate_limit_retries":
		return strconv.Itoa(c.Limits.RateLimitRetryCount()), nil
	case "limits.provider_error_retries":
		return strconv.Itoa(c.Limits.ProviderErrorRetryCount()), nil
	case "limits.rate_limit_pause_at":
		if c.Limits.RateLimitPauseAt == 0 {
			return "0.95", nil
		}
		return strconv.FormatFloat(c.Limits.RateLimitPauseAt, 'g', -1, 64), nil
	case "limits.rate_limit_max_wait":
		if c.Limits.RateLimitMaxWait == "" {
			return "5h", nil
		}
		return c.Limits.RateLimitMaxWait, nil
	case "limits.lost_after":
		if c.Limits.LostAfter == "" {
			return "24h", nil
		}
		return c.Limits.LostAfter, nil
	case "limits.quiet_wait":
		if c.Limits.QuietWait == "" {
			return "30m", nil
		}
		return c.Limits.QuietWait, nil
	case "log.shards":
		if c.Log != nil && c.Log.Shards {
			return "true", nil
		}
		return "false", nil
	case "review.panel":
		return strings.Join(c.PanelDimensions(), ","), nil
	case "review.panel_min_lines":
		return strconv.Itoa(c.ReviewPanelMinLines()), nil
	case "review.required":
		return strconv.FormatBool(c.ReviewRequired()), nil
	case "lead_built.max_changed_lines":
		return strconv.Itoa(c.LeadBuiltMaxChangedLines()), nil
	case "skills.require_loaded":
		return strconv.FormatBool(c.SkillsRequireLoaded()), nil
	case "review.group_gates":
		return strings.Join(c.ReviewGroupGates(), groupGatesSep), nil
	case "review.allowed_tools":
		return strings.Join(c.ReviewAllowedTools(), groupGatesSep), nil
	case "worktree.setup":
		return c.SetupCommand(), nil
	case "worktree.setup_timeout":
		if c.Worktree == nil || c.Worktree.SetupTimeout == "" {
			return "10m", nil
		}
		return c.Worktree.SetupTimeout, nil
	case "worktree.strict_links":
		return strconv.FormatBool(c.StrictLinks()), nil
	case "worktree.carry":
		return strings.Join(c.WorktreeCarry(), ","), nil
	case "integration.branch":
		if c.Integration == nil {
			return "", nil
		}
		return c.Integration.Branch, nil
	case "factory.skin":
		return c.FactorySkin(), nil
	}
	return "", fmt.Errorf("unknown key %q; valid keys: %s", key, strings.Join(c.validKeys(), ", "))
}

// defaultKey resolves the bare worker keys against the default worker.
func (c Config) defaultKey(key string) (string, bool) {
	// The tool lists have no bare form; they are workers.<name>.<key> only.
	if len(c.Workers) == 0 || key == "allowed_tools" || key == "disallowed_tools" {
		return "", false
	}
	return workerValue(c.Workers[0], key)
}

// workerValue resolves a worker-scoped key. The tool lists read as
// configured, so an unset list (the defaults) reads as "".
func workerValue(w Worker, key string) (string, bool) {
	switch key {
	case "allowed_tools":
		return strings.Join(w.AllowedTools, groupGatesSep), true
	case "disallowed_tools":
		return strings.Join(w.DisallowedTools, groupGatesSep), true
	case "model":
		return w.Model, true
	case "models_allowed":
		return strings.Join(w.ModelsAllowed, ","), true
	case "variant":
		return w.Variant, true
	case "permission_mode":
		return w.PermissionMode, true
	case "adapter":
		return w.Adapter, true
	case "max_parallel":
		return strconv.Itoa(w.MaxParallel), true
	case "stall_timeout":
		return strconv.Itoa(w.StallTimeout), true
	case "tool_stall_timeout":
		return strconv.Itoa(w.ToolStallTimeout), true
	case "max_turns":
		return strconv.Itoa(w.MaxTurns), true
	case "unit_cost_usd":
		return strconv.FormatFloat(w.UnitCostUSD, 'g', -1, 64), true
	case "fallbacks":
		return joinFallbacks(w.Fallbacks, true), true
	case "fallbacks.all":
		return joinFallbacks(w.Fallbacks, false), true
	}
	return "", false
}

// joinFallbacks lists fallback models, comma-separated, optionally restricted
// to approved ones.
func joinFallbacks(fbs []Fallback, approvedOnly bool) string {
	var models []string
	for _, f := range fbs {
		if approvedOnly && !f.Approved {
			continue
		}
		models = append(models, f.Model)
	}
	return strings.Join(models, ",")
}

// validKeys lists every key Get accepts, including each worker's keys.
func (c Config) validKeys() []string {
	keys := []string{
		"adapter", "fallbacks", "fallbacks.all", "feedback.submit",
		"feedback.upstream", "limits.lost_after", "limits.max_turns", "limits.per_host", "limits.provider_error_retries", "limits.quiet_wait", "limits.rate_limit_max_wait", "limits.rate_limit_pause_at", "limits.rate_limit_retries",
		"limits.unit_cost_usd", "log.shards", "max_parallel", "max_turns", "model", "permission_mode", "review.allowed_tools", "review.group_gates", "review.panel", "review.panel_min_lines", "review.required", "stall_timeout", "tool_stall_timeout",
		"unit_cost_usd", "variant",
		"factory.skin", "integration.branch", "lead_built.max_changed_lines", "skills.require_loaded", "worktree.carry", "worktree.setup", "worktree.setup_timeout", "worktree.strict_links",
		"staffing.lead.adapter", "staffing.lead.model", "staffing.lead.session",
		"staffing.inspector.adapter", "staffing.inspector.model", "staffing.inspector.session",
		"staffing.auditor.adapter", "staffing.auditor.model", "staffing.auditor.session",
		"staffing.reviewer.adapter", "staffing.reviewer.model", "staffing.reviewer.session",
	}
	for _, l := range c.Lines {
		keys = append(keys, "lines."+l.Name+".wip")
	}
	for _, w := range c.Workers {
		for _, k := range append([]string{"fallbacks", "fallbacks.all"}, settableWorkerKeys...) {
			keys = append(keys, "workers."+w.Name+"."+k)
		}
	}
	sort.Strings(keys)
	return keys
}

// Set assigns value to the given configuration key. Bare worker keys apply to
// the default worker; every worker key is also addressable as
// workers.<name>.<key>. The settable keys are settableWorkerKeys (worker;
// an empty permission_mode clears it, max_turns takes a non-negative integer
// and 0 clears it, unit_cost_usd a non-negative number and 0 clears it;
// allowed_tools and disallowed_tools are workers.<name>.<key> only and take
// claude patterns parsed as review.allowed_tools is, an empty value restoring
// the defaults), feedback.upstream, feedback.submit, limits.max_turns and
// limits.unit_cost_usd (the same), limits.per_host, limits.rate_limit_retries,
// limits.provider_error_retries, limits.rate_limit_max_wait,
// limits.rate_limit_pause_at, limits.lost_after, limits.quiet_wait, review.panel
// (a comma-separated persona list), review.panel_min_lines (a non-negative
// integer; 0 turns it off), review.required (true or false) and
// review.group_gates (commands separated by ";;" or newlines) and
// review.allowed_tools (claude patterns, separated the same way; an empty
// entry is refused) and integration.branch (an empty value clears it).
// Integer keys parse with strconv.Atoi. fallbacks is not
// settable here and directs the caller to edit .flywheel/config.json; a
// worker's routing block (issue #474) is edited there too and is no key here.
// Validation is left to WriteConfig.
func (c *Config) Set(key, value string) error {
	if rest, ok := strings.CutPrefix(key, "workers."); ok {
		if dot := strings.IndexByte(rest, '.'); dot > 0 {
			for i := range c.Workers {
				if c.Workers[i].Name == rest[:dot] {
					return setWorkerValue(&c.Workers[i], rest[dot+1:], value)
				}
			}
		}
		return c.settableErr(key)
	}
	if rest, ok := strings.CutPrefix(key, "staffing."); ok {
		if name, field, found := strings.Cut(rest, "."); found {
			// Nothing is created before the key is known to be settable, so a
			// rejected Set leaves no empty role behind (#354 review).
			known := false
			for _, role := range (*StaffingConfig)(nil).roles() {
				if role.Name == name {
					known = true
				}
			}
			if !known || (field != "adapter" && field != "model" && field != "session") {
				return c.settableErr(key)
			}
			if c.Staffing == nil {
				c.Staffing = &StaffingConfig{}
			}
			slot := map[string]**RoleConfig{
				"lead": &c.Staffing.Lead, "inspector": &c.Staffing.Inspector, "auditor": &c.Staffing.Auditor,
				"reviewer": &c.Staffing.Reviewer,
			}[name]
			if *slot == nil {
				*slot = &RoleConfig{}
			}
			switch field {
			case "adapter":
				(*slot).Adapter = value
			case "model":
				(*slot).Model = value
			default:
				(*slot).Session = value
			}
			return nil
		}
	}
	if rest, ok := strings.CutPrefix(key, "lines."); ok {
		if _, field, found := strings.Cut(rest, "."); found && field == "wip" {
			return fmt.Errorf("lines.<name>.wip is not settable; edit .flywheel/config.json")
		}
	}
	switch key {
	case "model", "variant", "permission_mode", "adapter", "max_parallel", "stall_timeout", "tool_stall_timeout", "max_turns", "unit_cost_usd":
		if len(c.Workers) == 0 {
			return c.settableErr(key)
		}
		return setWorkerValue(&c.Workers[0], key, value)
	case "feedback.upstream":
		c.Feedback.Upstream = value
		return nil
	case "feedback.submit":
		c.Feedback.Submit = value
		return nil
	case "limits.max_turns":
		n, err := parseMaxTurns(key, value)
		if err != nil {
			return err
		}
		c.Limits.MaxTurns = n
		return nil
	case "limits.unit_cost_usd":
		f, err := parseUnitCost(key, value)
		if err != nil {
			return err
		}
		c.Limits.UnitCostUSD = f
		return nil
	case "limits.per_host":
		n, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("limits.per_host: value %q must be an integer", value)
		}
		c.Limits.PerHost = n
		return nil
	case "limits.rate_limit_retries":
		n, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("limits.rate_limit_retries: value %q must be an integer", value)
		}
		c.Limits.RateLimitRetries = &n
		return nil
	case "limits.provider_error_retries":
		n, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("limits.provider_error_retries: value %q must be an integer", value)
		}
		c.Limits.ProviderErrorRetries = &n
		return nil
	case "limits.rate_limit_pause_at":
		p, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return fmt.Errorf("limits.rate_limit_pause_at: value %q must be a number", value)
		}
		c.Limits.RateLimitPauseAt = p
		return nil
	case "limits.rate_limit_max_wait":
		c.Limits.RateLimitMaxWait = value
		return nil
	case "limits.lost_after":
		c.Limits.LostAfter = value
		return nil
	case "limits.quiet_wait":
		c.Limits.QuietWait = value
		return nil
	case "fallbacks", "fallbacks.all":
		return fmt.Errorf("%s: not settable; edit .flywheel/config.json", key)
	case "log.shards":
		return fmt.Errorf("log.shards is not settable; run flywheel log --shard (the sharded layout is one-way)")
	case "review.panel":
		// A comma-separated persona list; each member keeps the worker,
		// adapter and model it already had. Validation is WriteConfig's.
		had := map[string]PanelMember{}
		if c.Review != nil {
			for _, m := range c.Review.Panel {
				had[m.Persona] = m
			}
		}
		var panel []PanelMember
		for _, p := range strings.Split(value, ",") {
			if p = strings.TrimSpace(p); p == "" {
				continue
			}
			m, ok := had[p]
			if !ok {
				m = PanelMember{Persona: p}
			}
			panel = append(panel, m)
		}
		if len(panel) == 0 {
			return fmt.Errorf("review.panel: value %q names no persona; known: %s", value, strings.Join(PanelPersonas(), ", "))
		}
		if c.Review == nil {
			c.Review = &ReviewConfig{}
		}
		c.Review.Panel = panel
		return nil
	case "review.panel_min_lines":
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 {
			return fmt.Errorf("review.panel_min_lines: value %q must be a non-negative integer (0 turns it off)", value)
		}
		if c.Review == nil {
			c.Review = &ReviewConfig{}
		}
		c.Review.PanelMinLines = n
		return nil
	case "review.required":
		b, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("review.required: value %q must be true or false", value)
		}
		if c.Review == nil {
			c.Review = &ReviewConfig{}
		}
		c.Review.Required = b
		return nil
	case "skills.require_loaded":
		b, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("skills.require_loaded: value %q must be true or false", value)
		}
		if c.Skills == nil {
			c.Skills = &SkillsConfig{}
		}
		c.Skills.RequireLoaded = &b
		return nil
	case "lead_built.max_changed_lines":
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 {
			return fmt.Errorf("lead_built.max_changed_lines: value %q must be a non-negative integer", value)
		}
		if c.LeadBuilt == nil {
			c.LeadBuilt = &LeadBuiltConfig{}
		}
		c.LeadBuilt.MaxChangedLines = &n
		return nil
	case "review.group_gates":
		// Commands separated by ";;" or newlines; an empty value clears them.
		var gates []string
		for _, line := range strings.Split(value, "\n") {
			for _, g := range strings.Split(line, groupGatesSep) {
				if g = strings.TrimSpace(g); g != "" {
					gates = append(gates, g)
				}
			}
		}
		if c.Review == nil {
			c.Review = &ReviewConfig{}
		}
		c.Review.GroupGates = gates
		return nil
	case "review.allowed_tools":
		// Patterns separated by ";;" or newlines; an empty value clears them,
		// an empty entry among others is refused.
		tools, err := parseToolPatterns(key, value)
		if err != nil {
			return err
		}
		if c.Review == nil {
			c.Review = &ReviewConfig{}
		}
		c.Review.AllowedTools = tools
		return nil
	case "worktree.setup", "worktree.setup_timeout":
		if c.Worktree == nil {
			c.Worktree = &WorktreeConfig{}
		}
		if key == "worktree.setup" {
			c.Worktree.Setup = value
		} else {
			c.Worktree.SetupTimeout = value
		}
		return nil
	case "worktree.strict_links":
		b, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("worktree.strict_links: value %q must be true or false", value)
		}
		if c.Worktree == nil {
			c.Worktree = &WorktreeConfig{}
		}
		c.Worktree.StrictLinks = b
		return nil
	case "worktree.carry":
		var carry []string
		for _, p := range strings.Split(value, ",") {
			if p = strings.TrimSpace(p); p != "" {
				carry = append(carry, p)
			}
		}
		if c.Worktree == nil {
			c.Worktree = &WorktreeConfig{}
		}
		c.Worktree.Carry = carry
		return nil
	case "integration.branch":
		// An empty value clears the key (back to main, else master); a bad
		// name is Validate's to refuse.
		if value = strings.TrimSpace(value); value == "" {
			c.Integration = nil
			return nil
		}
		if c.Integration == nil {
			c.Integration = &IntegrationConfig{}
		}
		c.Integration.Branch = value
		return nil
	case "factory.skin":
		// An empty value clears the key (back to dark); an unknown skin is
		// Validate's to refuse.
		if value = strings.TrimSpace(value); value == "" {
			c.Factory = nil
			return nil
		}
		c.Factory = &FactoryConfig{Skin: value}
		return nil
	}
	return c.settableErr(key)
}

// settableWorkerKeys lists the worker-scoped keys Set accepts as
// workers.<name>.<key>, and bare for the default worker except allowed_tools
// and disallowed_tools, which are only workers.<name>.<key> (issue #956).
var settableWorkerKeys = []string{"adapter", "allowed_tools", "disallowed_tools", "max_parallel", "max_turns", "model", "models_allowed", "permission_mode", "stall_timeout", "tool_stall_timeout", "unit_cost_usd", "variant"}

// parseToolPatterns parses a list of claude tool patterns for key: patterns
// separated by ";;" or newlines, each trimmed. An empty value clears the list
// (nil); an empty entry among others is refused.
func parseToolPatterns(key, value string) ([]string, error) {
	var tools []string
	if value = strings.TrimSpace(value); value != "" {
		for _, line := range strings.Split(value, "\n") {
			for _, p := range strings.Split(line, groupGatesSep) {
				if p = strings.TrimSpace(p); p == "" {
					return nil, fmt.Errorf("%s: value %q has an empty entry; separate patterns with %q or newlines", key, value, groupGatesSep)
				}
				tools = append(tools, p)
			}
		}
	}
	return tools, nil
}

// parseMaxTurns parses a max_turns value: a non-negative integer, 0 clearing
// it (issue #459).
func parseMaxTurns(key, value string) (int, error) {
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s: value %q must be a non-negative integer", key, value)
	}
	return n, nil
}

// setWorkerValue assigns a worker-scoped value, parsing integer keys.
func setWorkerValue(w *Worker, key, value string) error {
	switch key {
	case "max_turns":
		n, err := parseMaxTurns(key, value)
		if err != nil {
			return err
		}
		w.MaxTurns = n
	case "unit_cost_usd":
		f, err := parseUnitCost(key, value)
		if err != nil {
			return err
		}
		w.UnitCostUSD = f
	case "model":
		w.Model = value
	case "models_allowed":
		// A comma-separated list; an empty value clears it (issue #746).
		w.ModelsAllowed = nil
		if strings.TrimSpace(value) != "" {
			for _, m := range strings.Split(value, ",") {
				w.ModelsAllowed = append(w.ModelsAllowed, strings.TrimSpace(m))
			}
		}
	case "variant":
		w.Variant = value
	case "permission_mode":
		w.PermissionMode = value
	case "adapter":
		w.Adapter = value
	case "max_parallel":
		n, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("max_parallel: value %q must be an integer", value)
		}
		w.MaxParallel = n
	case "stall_timeout":
		n, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("stall_timeout: value %q must be an integer", value)
		}
		w.StallTimeout = n
	case "tool_stall_timeout":
		n, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("tool_stall_timeout: value %q must be an integer", value)
		}
		w.ToolStallTimeout = n
	case "allowed_tools", "disallowed_tools":
		// Claude patterns, parsed as review.allowed_tools is; an empty value
		// clears the list back to the defaults (issue #956).
		tools, err := parseToolPatterns(key, value)
		if err != nil {
			return err
		}
		if key == "allowed_tools" {
			w.AllowedTools = tools
		} else {
			w.DisallowedTools = tools
		}
	default:
		return fmt.Errorf("unknown key %q; valid worker keys: %s", key, strings.Join(settableWorkerKeys, ", "))
	}
	return nil
}

// settableErr lists the keys Set accepts for an unrecognized key.
func (c Config) settableErr(key string) error {
	return fmt.Errorf("unknown key %q; settable keys: %s", key, strings.Join(c.settableKeys(), ", "))
}

// settableKeys lists every key Set accepts, including each worker's keys.
func (c Config) settableKeys() []string {
	keys := []string{
		"adapter", "feedback.submit", "feedback.upstream", "limits.lost_after", "limits.max_turns", "limits.per_host",
		"limits.provider_error_retries", "limits.quiet_wait", "limits.rate_limit_max_wait", "limits.rate_limit_pause_at", "limits.rate_limit_retries", "limits.unit_cost_usd",
		"max_parallel", "max_turns", "model", "permission_mode", "review.allowed_tools", "review.group_gates", "review.panel", "review.panel_min_lines", "review.required", "stall_timeout", "tool_stall_timeout",
		"unit_cost_usd", "variant",
		"factory.skin", "integration.branch", "lead_built.max_changed_lines", "skills.require_loaded", "worktree.carry", "worktree.setup", "worktree.setup_timeout", "worktree.strict_links",
		"staffing.lead.adapter", "staffing.lead.model", "staffing.lead.session",
		"staffing.inspector.adapter", "staffing.inspector.model", "staffing.inspector.session",
		"staffing.auditor.adapter", "staffing.auditor.model", "staffing.auditor.session",
		"staffing.reviewer.adapter", "staffing.reviewer.model", "staffing.reviewer.session",
	}
	for _, w := range c.Workers {
		for _, k := range settableWorkerKeys {
			keys = append(keys, "workers."+w.Name+"."+k)
		}
	}
	sort.Strings(keys)
	return keys
}

// WriteConfig validates c and writes it to <dir>/.flywheel/config.json as
// 2-space-indented JSON with a trailing newline. The write goes through a
// temp file and rename so readers never observe partial output; .flywheel/ is
// created if missing.
func WriteConfig(dir string, c Config) error {
	if err := c.validateLoad(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	b = append(b, '\n')
	dotFlywheel := filepath.Join(dir, ".flywheel")
	if err := os.MkdirAll(dotFlywheel, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", dotFlywheel, err)
	}
	path := filepath.Join(dotFlywheel, configFileName)
	tmp, err := os.CreateTemp(dotFlywheel, ".config.json.tmp*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return fmt.Errorf("write %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename %s to %s: %w", tmpName, path, err)
	}
	return nil
}
