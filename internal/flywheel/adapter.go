package flywheel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// RunRequest is everything the adapter needs to build a dispatch command.
type RunRequest struct {
	Task       string
	Attempt    string
	PromptFile string // absolute path to the brief (fresh) or delta (resume)
	Model      string
	Variant    string
	Session    string
	Title      string
	Resume     bool
	Increment  int // > 0: a fresh run that does only this increment of the brief (issue #83)
	// AllowedTools and DisallowedTools are the worker's resolved claude tool
	// patterns (worker.allowedTools()/worker.disallowedTools(), populated by
	// Run). The claude adapter passes them as --allowedTools/--disallowedTools;
	// an empty list appends no flag (issue #192).
	AllowedTools    []string
	DisallowedTools []string
	// PermissionMode is the worker's claude --permission-mode
	// (worker.permissionMode(), populated by Run); empty means acceptEdits
	// (issue #526).
	PermissionMode string
	// MaxTurns is the worker's claude --max-turns (cfg.maxTurns(worker),
	// populated by Run); <= 0 means 200, so the review agent keeps 200
	// (issue #459).
	MaxTurns int
	// MaxBudgetUSD is what the unit may still spend on this attempt
	// (cfg.unitCostCap(worker) minus the unit's recorded spend, populated by
	// Run); > 0 passes claude --max-budget-usd, <= 0 passes nothing (issue #459).
	MaxBudgetUSD float64
	// NoWorkerRules marks a non-worker dispatch such as the review agent
	// (issue #389): claude gets no --append-system-prompt workerRules.
	NoWorkerRules bool
	// MCPConfig is the worker's MCP servers as a compact --mcp-config JSON
	// string (worker.mcpConfig(), populated by Run); empty means none
	// (issue #425).
	MCPConfig string
	// Skills is the brief's skills: list (issue #695); a fresh prompt tells
	// the worker to load them before any other work.
	Skills []string
	// Agent is the brief's agent: name and AgentJSON its definition as the
	// claude --agents value (issue #755, populated by Run); the claude adapter
	// passes --agents AgentJSON --agent Agent when Agent is set.
	Agent     string
	AgentJSON string
	// Workdir is the worker's absolute tree when it differs from the flywheel
	// root Root (a --worktree or --workdir unit, or a correction continuing in
	// the recorded workdir; issue #805); both are empty otherwise. The lead
	// message names the tree (withWorkdir).
	Workdir string
	Root    string
}

// emptyMCPConfig is the explicit empty MCP server set a claude dispatch
// passes when the worker config lists none (issue #425).
const emptyMCPConfig = `{"mcpServers":{}}`

// The message placed on the command line before --file. Brief text itself is
// never an argument: on Windows the opencode binary is an npm shim that passes
// arguments through cmd.exe, which truncates multi-line arguments at the first
// newline and would interpret metacharacters like & and |.
const (
	freshMessage  = "Follow the attached brief exactly."
	resumeMessage = "Apply the attached correction to the same task."
)

// freshPrompt is the message a fresh dispatch leads with: freshMessage, plus
// the increment instruction when r.Increment > 0 (issue #83), then the skills
// to load when r.Skills is non-empty (issue #695).
func freshPrompt(r RunRequest) string {
	p := freshMessage
	if r.Increment > 0 {
		p = fmt.Sprintf("%s Do increment %d only, then report and STOP.", p, r.Increment)
	}
	if len(r.Skills) > 0 {
		p = fmt.Sprintf("%s Load these skills before any other work: %s.", p, strings.Join(r.Skills, ", "))
	}
	return p
}

// withWorkdir appends to the lead message msg the sentence naming the
// worker's tree when r.Workdir is set (issue #805): every path in the brief or
// correction is relative to it, and the flywheel root r.Root (named only when
// set) is not it. An empty r.Workdir returns msg unchanged.
func withWorkdir(msg string, r RunRequest) string {
	if r.Workdir == "" {
		return msg
	}
	msg += " Your working directory is " + r.Workdir + ": every path in the brief or correction is relative to it"
	if r.Root == "" {
		return msg + "."
	}
	return msg + "; " + r.Root + " is the flywheel root, not your tree, so never read or edit files there."
}

// withWorkdirArg is withWorkdir for an adapter that passes the message as a
// command-line argument: on Windows its npm .cmd shim runs it through cmd.exe,
// so a Workdir or Root that is not cmdSafe leaves the sentence out.
func withWorkdirArg(msg string, r RunRequest) string {
	if runtime.GOOS == "windows" && (!cmdSafe(r.Workdir) || !cmdSafe(r.Root)) {
		return msg
	}
	return withWorkdir(msg, r)
}

// cmdSafe reports whether s holds none of cmd.exe's metacharacters
// (& | < > ^ % ! ") and no newline.
func cmdSafe(s string) bool {
	return !strings.ContainsAny(s, "&|<>^%!\"\r\n")
}

// Observation is one decoded event from a run stream.
type Observation struct {
	Kind    string // "start", "text", "tool", "step", "error"
	Session string
	Text    string
	Tool    string
	Path    string
	Paths   []string // every path a multi-file tool touched (codex file_change); Path is the first of them. Empty for single-path observations.
	Reason  string   // step finish reason
	Error   string
	Tokens  *Tokens
	// Aggregate marks Tokens as a session total (the claude result line),
	// not one model call's usage: it counts toward totals but never toward
	// the per-call reasoning peak (issue #286).
	Aggregate bool
	Cost      float64
	EndsTurn  bool // true when this line completes one model turn; run.go counts turns with it
	// Denials are the tool names the harness denied, from the claude result
	// line's permission_denials, each with " <file_path>" when one was given
	// (issue #364); a Bash denial carries bashDenialSep + its command (#497).
	Denials []string
	// Denied is the tool the harness denied while the run is live: a
	// "tool_result" observation whose result reports the denial (claude's
	// "requested permissions to use <tool>"); ToolUseID is the denied call
	// (issue #526).
	Denied string
	// Command is the shell command of a shell tool call (issue #365).
	Command string
	// Skill is the skill a claude Skill tool call loaded, its input.skill
	// (e.g. "tdd" or "plugin:name"); other adapters leave it unset (#695).
	Skill string
	// ResetText is a rate-limit message's reset clause, the text after
	// "resets " (e.g. "10:20am (America/Los_Angeles)"); set only when Reason
	// is "rate-limited" (issue #380).
	ResetText string
	// Background marks a shell call started with run_in_background; ToolUseID
	// is its tool_use id, a provisional key until its tool_result names the
	// shell. On a "tool_result" observation ToolUseID is the call it answers
	// and ShellID the background shell (or subagent) id its text reported
	// (issue #390).
	Background bool
	ToolUseID  string
	ShellID    string
	// Input is the raw JSON text of a tool_use block's input; run.go matches
	// a background shell id against it to see the shell collected (issue #390).
	Input string
	// Utilization, ResetsAt, LimitStatus and LimitWindow are a "rate_limit"
	// observation's fields, from claude's rate_limit_event: the share of the
	// window used, its exact reset, the status ("allowed",
	// "allowed_warning", ...) and the window (rateLimitType, e.g.
	// "five_hour") (issue #417).
	Utilization float64
	ResetsAt    time.Time
	LimitStatus string
	LimitWindow string
}

// Adapter turns a run request into a dispatch command and a stream of JSONL
// lines into observations.
type Adapter interface {
	Name() string
	Command(r RunRequest) (bin string, args []string)
	Parse(line []byte) (Observation, bool)
}

// StdinPrompter is an optional Adapter whose prompt goes to the child's
// stdin instead of the command line (issue #427): Windows caps a command
// line at ~32K characters, so a large brief or review prompt passed as an
// argument fails before the process starts. Stdin returns the whole prompt
// in memory, so the runner has no file to close; it sets cmd.Stdin to it.
type StdinPrompter interface {
	Stdin(r RunRequest) io.Reader
}

// promptStdin returns adap's stdin prompt for r, or nil when adap passes its
// prompt some other way.
func promptStdin(adap Adapter, r RunRequest) io.Reader {
	if sp, ok := adap.(StdinPrompter); ok {
		return sp.Stdin(r)
	}
	return nil
}

// obsPaths returns every path an observation touched: Paths when set, else
// Path alone, else nothing.
func obsPaths(o Observation) []string {
	if len(o.Paths) > 0 {
		return o.Paths
	}
	if o.Path != "" {
		return []string{o.Path}
	}
	return nil
}

// AdapterFor returns the adapter named name: opencode, the offline sim
// adapter, claude (issue #49), codex or pi (issue #275).
func AdapterFor(name string) (Adapter, error) {
	switch name {
	case "opencode":
		return opencodeAdapter{version: opencodeInstalledVersion}, nil
	case "sim":
		return simAdapter{}, nil
	case "claude":
		return claudeAdapter{}, nil
	case "codex":
		return codexAdapter{}, nil
	case "pi":
		return piAdapter{}, nil
	}
	return nil, fmt.Errorf("unknown adapter %q; want \"opencode\", \"sim\", \"claude\", \"codex\", or \"pi\"", name)
}

// opencodeAdapter parses OpenCode's --format json JSONL run stream.
type opencodeAdapter struct {
	// version returns the installed OpenCode version such as "2.5.1", or ""
	// when unknown; nil means unknown. Command picks the 2.x argv from it.
	version func() string
}

func (a opencodeAdapter) Name() string {
	return "opencode"
}

// Command builds the dispatch arguments. The brief is attached with --file,
// never passed on the command line; --file is the final pair and must come
// after the message (it is an array option that swallows trailing
// positionals). A resume adds --session before the message.
//
// When a.version reports OpenCode 2.x or later, the argv is the 2.x one:
// OpenCode 2 removed --pure and --variant, so the variant moves into the model
// as "provider/model#variant", and --archived keeps scripted sessions out of
// session lists. An unknown version (nil func or "") keeps the 1.x argv.
func (a opencodeAdapter) Command(r RunRequest) (string, []string) {
	msg := freshPrompt(r)
	if r.Resume {
		msg = resumeMessage
	}
	msg = withWorkdirArg(msg, r)
	var args []string
	if a.version != nil && opencodeMajor(a.version()) >= 2 {
		model := r.Model
		if r.Variant != "" {
			model += "#" + r.Variant
		}
		args = []string{"run", "-m", model, "--auto", "--format", "json", "--archived", "--title", r.Title}
	} else {
		args = []string{"run", "--pure", "-m", r.Model}
		if r.Variant != "" {
			args = append(args, "--variant", r.Variant)
		}
		args = append(args, "--auto", "--format", "json", "--title", r.Title)
	}
	if r.Session != "" {
		args = append(args, "--session", r.Session)
	}
	args = append(args, msg, "--file", r.PromptFile)
	return "opencode", args
}

// opencodeVersionOnce guards the single `opencode --version` run per process.
var (
	opencodeVersionOnce sync.Once
	opencodeVersion     string
)

// opencodeInstalledVersion returns the installed OpenCode version, such as
// "2.5.1", from `opencode --version` (output like "opencode v2.5.1"). The
// command runs once per process with a 5 second timeout; any error, or no
// version-looking token, gives "".
func opencodeInstalledVersion() string {
	opencodeVersionOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "opencode", "--version").Output()
		if err != nil {
			return
		}
		for _, tok := range strings.Fields(string(out)) {
			tok = strings.TrimPrefix(tok, "v")
			if tok != "" && tok[0] >= '0' && tok[0] <= '9' {
				opencodeVersion = tok
				return
			}
		}
	})
	return opencodeVersion
}

// opencodeMajor returns the integer before the first "." of an OpenCode
// version such as "2.5.1"; 0 when v is empty or does not start with a number.
func opencodeMajor(v string) int {
	major, _, _ := strings.Cut(v, ".")
	n, err := strconv.Atoi(major)
	if err != nil {
		return 0
	}
	return n
}

// Parse decodes one JSONL line. step_start becomes "start" (carrying the
// session from the top-level sessionID), text "text", tool_use "tool",
// step_finish "step" and error "error"; unknown types and undecodable lines
// return false.
func (a opencodeAdapter) Parse(line []byte) (Observation, bool) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(line, &m); err != nil {
		return Observation{}, false
	}
	typRaw, ok := m["type"]
	if !ok {
		return Observation{}, false
	}
	var typ string
	if err := json.Unmarshal(typRaw, &typ); err != nil {
		return Observation{}, false
	}
	var obs Observation
	switch typ {
	case "step_start":
		obs.Kind = "start"
	case "text":
		obs.Kind = "text"
		obs.Text, _ = partString(m, "text")
	case "tool_use":
		obs.Kind = "tool"
		obs.Tool, _ = partString(m, "tool")
		if p, has := partStateInputString(m, "filePath"); has {
			obs.Path = p
		} else {
			// grep and glob carry their target under "path" instead of
			// "filePath" (issue #72).
			obs.Path, _ = partStateInputString(m, "path")
		}
		if obs.Tool == "bash" {
			obs.Command, _ = partStateInputString(m, "command")
		}
	case "step_finish":
		obs.Kind = "step"
		obs.Reason, _ = partString(m, "reason")
		obs.Tokens, _ = partTokens(m)
		obs.Cost, _ = partFloat(m, "cost")
		obs.EndsTurn = true
	case "error":
		obs.Kind = "error"
		obs.Error, _ = errorMessage(m)
	default:
		return Observation{}, false
	}
	if sessRaw, has := m["sessionID"]; has {
		_ = json.Unmarshal(sessRaw, &obs.Session)
	}
	return obs, true
}

// partValue returns the value of key inside the top-level "part" object.
func partValue(m map[string]json.RawMessage, key string) (json.RawMessage, bool) {
	partRaw, ok := m["part"]
	if !ok {
		return []byte{}, false
	}
	var part map[string]json.RawMessage
	if err := json.Unmarshal(partRaw, &part); err != nil {
		return []byte{}, false
	}
	v, present := part[key]
	return v, present
}

// partString returns the string value of key inside "part".
func partString(m map[string]json.RawMessage, key string) (string, bool) {
	raw, ok := partValue(m, key)
	if !ok {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	return s, true
}

// partFloat returns the float value of key inside "part".
func partFloat(m map[string]json.RawMessage, key string) (float64, bool) {
	raw, ok := partValue(m, key)
	if !ok {
		return 0, false
	}
	var v float64
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, false
	}
	return v, true
}

// partTokens decodes part.tokens into a Tokens pointer, or nil when absent.
func partTokens(m map[string]json.RawMessage) (*Tokens, bool) {
	raw, ok := partValue(m, "tokens")
	if !ok {
		return nil, false
	}
	var tm map[string]json.RawMessage
	if err := json.Unmarshal(raw, &tm); err != nil {
		return nil, false
	}
	p := new(Tokens)
	*p = Tokens{
		Input:      tokenInt(tm, "input"),
		Output:     tokenInt(tm, "output"),
		Reasoning:  tokenInt(tm, "reasoning"),
		CacheRead:  tokenIntNested(tm, "cache", "read"),
		CacheWrite: tokenIntNested(tm, "cache", "write"),
	}
	return p, true
}

// tokenInt reads an integer key, defaulting to 0.
func tokenInt(m map[string]json.RawMessage, key string) int {
	raw, ok := m[key]
	if !ok {
		return 0
	}
	var v int
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0
	}
	return v
}

// tokenIntNested reads an integer nested under outer.inner, e.g. cache.read.
func tokenIntNested(m map[string]json.RawMessage, outer, inner string) int {
	raw, ok := m[outer]
	if !ok {
		return 0
	}
	var om map[string]json.RawMessage
	if err := json.Unmarshal(raw, &om); err != nil {
		return 0
	}
	iv, ok := om[inner]
	if !ok {
		return 0
	}
	var v int
	if err := json.Unmarshal(iv, &v); err != nil {
		return 0
	}
	return v
}

// partStateInputString returns key inside part.state.input, e.g. filePath.
func partStateInputString(m map[string]json.RawMessage, key string) (string, bool) {
	stateRaw, ok := partValue(m, "state")
	if !ok {
		return "", false
	}
	var st map[string]json.RawMessage
	if err := json.Unmarshal(stateRaw, &st); err != nil {
		return "", false
	}
	inRaw, ok := st["input"]
	if !ok {
		return "", false
	}
	var inM map[string]json.RawMessage
	if err := json.Unmarshal(inRaw, &inM); err != nil {
		return "", false
	}
	raw, ok := inM[key]
	if !ok {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	return s, true
}

// errorMessage returns error.data.message when present, else the raw error
// JSON.
func errorMessage(m map[string]json.RawMessage) (string, bool) {
	errRaw, ok := m["error"]
	if !ok {
		return "", false
	}
	var em map[string]json.RawMessage
	if err := json.Unmarshal(errRaw, &em); err != nil {
		return "", false
	}
	if dataRaw, ok := em["data"]; ok {
		var data map[string]json.RawMessage
		if err := json.Unmarshal(dataRaw, &data); err == nil {
			if msg, ok := data["message"]; ok {
				var s string
				if err := json.Unmarshal(msg, &s); err == nil {
					return s, true
				}
			}
		}
	}
	return string(errRaw), true
}

// claudeAdapter runs Claude Code directly (issue #49): its own
// --output-format stream-json JSONL stream, not OpenCode's.
type claudeAdapter struct{}

func (a claudeAdapter) Name() string {
	return "claude"
}

// Command builds the dispatch arguments. The prompt is never an argument
// (issue #427): -p selects print mode with no prompt text, and the documented
// CLI behaviour of `claude -p` with no prompt argument is to read the prompt
// from stdin, which Stdin supplies. --permission-mode is r.PermissionMode
// (the worker's permission_mode), acceptEdits when empty (issue #526);
// --disallowedTools is passed under every mode, bypassPermissions included,
// because Claude Code enforces deny rules even when bypassing permissions.
// --max-turns is r.MaxTurns (the worker's max_turns, else limits.max_turns),
// 200 when it is <= 0 (issue #459); --max-budget-usd is r.MaxBudgetUSD, what
// the unit may still spend under its cost cap, passed only when > 0.
// acceptEdits grants
// file edits without a prompt and nothing else — notably NOT Bash, so a
// worker running under it alone
// could not run its own gates (issue #192). The dispatch therefore also
// passes the worker's resolved tool policy: --allowedTools (r.AllowedTools,
// by default "Bash") so the worker can run its gate lines, and
// --disallowedTools (r.DisallowedTools, by default the git-write family) so
// the worker permission policy ("workers never commit, stash, reset,
// checkout or push") is enforced by the permission layer. An empty list
// appends no flag. A brief naming skills (r.Skills, issue #695) adds Skill to
// the allowed patterns when they lack it, on fresh and resumed runs alike, so
// the worker can load them (issue #832). --setting-sources user loads only the user's settings:
// the worker's permissions come from the flags above, and a checkout's
// project or local settings (for example permissions.additionalDirectories
// naming the repository root) must not widen where the worker may write
// (issue #359). A resume (r.Resume with a non-empty r.Session) adds
// --resume <session>, mirroring opencodeAdapter.Command. The worker rules
// (workerRules, PLAN check-in included) reach OpenCode through the policy's
// "instructions" file; claude gets them as --append-system-prompt, on fresh
// and resumed runs alike (issue #360), unless r.NoWorkerRules marks a
// non-worker dispatch such as the review agent (issue #389). The value is multi-line, which is safe
// as a command-line argument because claude is a native binary, not an npm
// shim run through cmd.exe. Every dispatch passes --strict-mcp-config with
// --mcp-config r.MCPConfig, or an explicit empty set ({"mcpServers":{}})
// when it is empty, so a worker loads no MCP server — not the user's mail,
// calendar, drive or plugin servers that --setting-sources user would still
// load — unless its worker config lists them (issue #425). The review agent
// sets no MCPConfig and so inherits the empty set. A brief's agent: (r.Agent,
// issue #755) adds --agents r.AgentJSON --agent r.Agent before --resume, on
// fresh and resumed runs alike: --setting-sources user hides a project's
// .claude/agents/, so the definition is passed inline.
func (a claudeAdapter) Command(r RunRequest) (string, []string) {
	resuming := r.Resume && r.Session != ""
	mode := r.PermissionMode
	if mode == "" {
		mode = defaultPermissionMode
	}
	turns := r.MaxTurns
	if turns <= 0 {
		turns = defaultMaxTurns
	}
	args := []string{
		"-p",
		"--output-format", "stream-json",
		"--verbose",
		"--max-turns", strconv.Itoa(turns),
		"--model", r.Model,
		"--permission-mode", mode,
		"--setting-sources", "user",
	}
	if r.MaxBudgetUSD > 0 {
		args = append(args, "--max-budget-usd", strconv.FormatFloat(r.MaxBudgetUSD, 'f', 4, 64))
	}
	if !r.NoWorkerRules {
		args = append(args, "--append-system-prompt", workerRules)
	}
	allowed := r.AllowedTools
	if len(r.Skills) > 0 && !slices.Contains(allowed, "Skill") {
		allowed = append(slices.Clone(allowed), "Skill")
	}
	if len(allowed) > 0 {
		args = append(args, "--allowedTools")
		args = append(args, allowed...)
	}
	if len(r.DisallowedTools) > 0 {
		args = append(args, "--disallowedTools")
		args = append(args, r.DisallowedTools...)
	}
	mcp := r.MCPConfig
	if mcp == "" {
		mcp = emptyMCPConfig
	}
	args = append(args, "--strict-mcp-config", "--mcp-config", mcp)
	if r.Agent != "" {
		args = append(args, "--agents", r.AgentJSON, "--agent", r.Agent)
	}
	if r.Variant != "" {
		args = append(args, "--effort", r.Variant)
	}
	if resuming {
		args = append(args, "--resume", r.Session)
	}
	return "claude", args
}

// Stdin returns the prompt claude reads on stdin: the lead message
// (freshPrompt, or resumeMessage on a resume with a session), a newline, then
// the prompt file. A read failure yields an empty prompt rather than a panic,
// surfacing downstream as a failed run like any other unreadable brief.
func (a claudeAdapter) Stdin(r RunRequest) io.Reader {
	prompt, _ := os.ReadFile(r.PromptFile)
	msg := freshPrompt(r)
	if r.Resume && r.Session != "" {
		msg = resumeMessage
	}
	msg = withWorkdir(msg, r)
	return io.MultiReader(strings.NewReader(msg+"\n"), bytes.NewReader(prompt))
}

// Parse decodes one line of `claude -p ... --output-format stream-json
// --verbose`. system/init becomes "start" (session from session_id);
// assistant becomes "tool" from the first tool_use content block (Text the
// text blocks before it), else "text" from the first text block
// (message.usage supplies Tokens either
// way); a "result" line, or any line carrying a top-level is_error, becomes
// "step" (Reason from stop_reason/subtype/is_error — see claudeReason; Cost
// from total_cost_usd; Tokens from the top-level usage, the session total).
// Anything else — hook events, user echoes — returns false, and unparseable
// JSON never panics.
func (a claudeAdapter) Parse(line []byte) (Observation, bool) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(line, &m); err != nil {
		return Observation{}, false
	}
	typ := rawString(m, "type")
	var obs Observation
	switch {
	case typ == "system" && rawString(m, "subtype") == "init":
		obs.Kind = "start"
	case typ == "assistant":
		var ok bool
		if obs, ok = claudeAssistantObs(m); !ok {
			return Observation{}, false
		}
		obs.EndsTurn = true
	case typ == "result" || hasKey(m, "is_error"):
		obs.Kind = "step"
		obs.EndsTurn = true
		var isError bool
		if raw, ok := m["is_error"]; ok {
			_ = json.Unmarshal(raw, &isError)
		}
		obs.Reason = claudeReason(rawString(m, "stop_reason"), rawString(m, "subtype"), isError)
		if status, _ := rawFloat(m, "api_error_status"); obs.Reason != "capped" && (isError || status == 429) {
			if reset, ok := claudeRateLimit(status, rawString(m, "result")); ok {
				obs.Reason = "rate-limited"
				obs.ResetText = reset
			}
		}
		obs.Cost, _ = rawFloat(m, "total_cost_usd")
		// The result line's top-level usage is the session total (issue
		// #286); claudeTokens reads m["usage"], the same shape as a message's.
		obs.Tokens = claudeTokens(m)
		obs.Aggregate = true
		obs.Denials = claudeDenials(m)
	case typ == "user":
		if id, tool, ok := claudeLiveDenial(m); ok {
			return Observation{Kind: "tool_result", ToolUseID: id, Denied: tool}, true
		}
		return claudeToolResultObs(m)
	case typ == "rate_limit_event":
		var ok bool
		if obs, ok = claudeRateLimitObs(m); !ok {
			return Observation{}, false
		}
	default:
		return Observation{}, false
	}
	if s, ok := rawStringOK(m, "session_id"); ok {
		obs.Session = s
	}
	return obs, true
}

// claudeBackgroundID matches the id a background Bash call or subagent
// reports in its tool_result text (issue #390).
var claudeBackgroundID = regexp.MustCompile(`(?:running in background with ID|agentId):\s*([A-Za-z0-9_-]+)`)

// claudeToolResultObs decodes a user line's tool_result blocks: the first
// whose text reports a background shell or subagent id becomes a
// "tool_result" observation, ToolUseID the call it answers and ShellID that
// id. It never ends a turn. Any other user line returns false (issue #390).
func claudeToolResultObs(m map[string]json.RawMessage) (Observation, bool) {
	var msg struct {
		Content []struct {
			Type      string          `json:"type"`
			ToolUseID string          `json:"tool_use_id"`
			Content   json.RawMessage `json:"content"`
		} `json:"content"`
	}
	if err := json.Unmarshal(m["message"], &msg); err != nil {
		return Observation{}, false
	}
	for _, block := range msg.Content {
		if block.Type != "tool_result" || block.ToolUseID == "" {
			continue
		}
		if sm := claudeBackgroundID.FindStringSubmatch(toolResultText(block.Content)); sm != nil {
			return Observation{Kind: "tool_result", ToolUseID: block.ToolUseID, ShellID: sm[1]}, true
		}
	}
	return Observation{}, false
}

// toolResultText is a tool_result block's content as text: content is a
// string or an array of {"type":"text","text":...}, joined with "\n".
func toolResultText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	_ = json.Unmarshal(raw, &parts)
	var texts []string
	for _, p := range parts {
		if p.Type == "text" {
			texts = append(texts, p.Text)
		}
	}
	return strings.Join(texts, "\n")
}

// claudeDeniedTool matches Claude Code's live denial wording, "Claude
// requested permissions to use WebSearch, but you haven't granted it yet.",
// capturing the tool name (issue #526).
var claudeDeniedTool = regexp.MustCompile(`requested permissions to use ([A-Za-z0-9_.:-]*[A-Za-z0-9_])`)

// claudeLiveDenial decodes a user line whose message.content carries a
// tool_result with is_error true and text containing "requested permissions
// to use": the harness denied that tool call while the run is live. It
// returns the tool_use id and the tool name parsed from the sentence
// ("unknown" when the sentence names none), or ok false for any other line.
// The adapter is stateless, so the name comes from the text, not from the
// earlier tool_use with that id (issue #526).
func claudeLiveDenial(m map[string]json.RawMessage) (id, tool string, ok bool) {
	var msg struct {
		Content []struct {
			Type      string          `json:"type"`
			ToolUseID string          `json:"tool_use_id"`
			IsError   bool            `json:"is_error"`
			Content   json.RawMessage `json:"content"`
		} `json:"content"`
	}
	if err := json.Unmarshal(m["message"], &msg); err != nil {
		return "", "", false
	}
	for _, block := range msg.Content {
		if block.Type != "tool_result" || !block.IsError {
			continue
		}
		text := toolResultText(block.Content)
		if !strings.Contains(text, "requested permissions to use") {
			continue
		}
		tool = "unknown"
		if sm := claudeDeniedTool.FindStringSubmatch(text); sm != nil {
			tool = sm[1]
		}
		return block.ToolUseID, tool, true
	}
	return "", "", false
}

// bashDenialSep separates "Bash" from its command in a Denials entry, so
// run.go can attribute the denial to a deny pattern (issue #497).
const bashDenialSep = "\x00"

// claudeDenials decodes a result line's permission_denials: one entry per
// denial, the tool name plus " <file_path>" when tool_input carries one, or
// for Bash "Bash" + bashDenialSep + tool_input.command when it carries one.
// A missing or malformed array is nil (issue #364).
func claudeDenials(m map[string]json.RawMessage) []string {
	raw, ok := m["permission_denials"]
	if !ok {
		return nil
	}
	var items []struct {
		ToolName  string                     `json:"tool_name"`
		ToolInput map[string]json.RawMessage `json:"tool_input"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil
	}
	var out []string
	for _, it := range items {
		if it.ToolName == "" {
			continue
		}
		d := it.ToolName
		if p := rawString(it.ToolInput, "file_path"); p != "" {
			d += " " + p
		} else if c := rawString(it.ToolInput, "command"); c != "" && d == "Bash" {
			d += bashDenialSep + c
		}
		out = append(out, d)
	}
	return out
}

// claudeAssistantObs decodes one assistant line's message.content: the first
// tool_use block when present, its Text the text blocks before it joined
// with "\n" (a model writes its plan there, before its first tool call —
// issue #360), else the first text block; both carry Tokens from
// message.usage. False means content had neither.
func claudeAssistantObs(m map[string]json.RawMessage) (Observation, bool) {
	msgRaw, ok := m["message"]
	if !ok {
		return Observation{}, false
	}
	var msg map[string]json.RawMessage
	if err := json.Unmarshal(msgRaw, &msg); err != nil {
		return Observation{}, false
	}
	var content []map[string]json.RawMessage
	if raw, ok := msg["content"]; ok {
		_ = json.Unmarshal(raw, &content)
	}
	tok := claudeTokens(msg)
	var texts []string
	for _, block := range content {
		switch rawString(block, "type") {
		case "tool_use":
			obs := Observation{
				Kind:   "tool",
				Tool:   claudeToolName(rawString(block, "name")),
				Path:   claudeToolPath(block),
				Text:   strings.Join(texts, "\n"),
				Tokens: tok,
				Input:  string(block["input"]),
			}
			if rawString(block, "name") == "Skill" {
				obs.Skill = strings.TrimSpace(claudeToolInput(block, "skill"))
			}
			if rawString(block, "name") == "Bash" {
				obs.Command = claudeToolInput(block, "command")
				if claudeToolInputBool(block, "run_in_background") {
					obs.Background = true
					obs.ToolUseID = rawString(block, "id")
				}
			}
			return obs, true
		case "text":
			texts = append(texts, rawString(block, "text"))
		}
	}
	if len(texts) > 0 {
		return Observation{Kind: "text", Text: texts[0], Tokens: tok}, true
	}
	return Observation{}, false
}

// simAdapter replays a recorded OpenCode run; the model string is the fixture
// path and Command returns an empty bin so the runner never executes a
// process.
type simAdapter struct{}

func (a simAdapter) Name() string {
	return "sim"
}

func (a simAdapter) Command(r RunRequest) (string, []string) {
	return "", []string{}
}

// Parse uses the opencode parser: a fixture is a recorded OpenCode run.
func (a simAdapter) Parse(line []byte) (Observation, bool) {
	oc := opencodeAdapter{}
	if obs, ok := oc.Parse(line); ok {
		return obs, true
	}
	// A claude line replays through the claude parser, so a fixture can carry
	// permission_denials (issue #364) and a live denial's user tool_result
	// (issue #526).
	var m map[string]json.RawMessage
	if json.Unmarshal(line, &m) == nil {
		switch rawString(m, "type") {
		case "result", "user", "system", "assistant":
			return claudeAdapter{}.Parse(line)
		}
	}
	return Observation{}, false
}

// codexAdapter runs OpenAI Codex via `codex exec --json` (issue #275): parses
// its JSONL event stream into Observations matching the claude and opencode
// adapters' event shapes.
type codexAdapter struct{}

func (a codexAdapter) Name() string {
	return "codex"
}

// Command builds the dispatch arguments for `codex exec --json`. The prompt
// MUST be one line: on Windows, codex is an npm .cmd shim and cmd.exe cuts
// multi-line arguments at the first newline, so the brief is never inlined.
// Instead, the prompt names the brief file and codex reads it.
func (a codexAdapter) Command(r RunRequest) (string, []string) {
	msg := freshPrompt(r)
	resuming := r.Resume && r.Session != ""
	if resuming {
		msg = resumeMessage
	}
	prompt := withWorkdirArg(msg, r)
	if r.PromptFile != "" {
		prompt += " The brief is the file " + r.PromptFile + "; read all of it before doing anything else."
	}
	args := []string{"exec", "--json", "--model", r.Model, "--sandbox", "workspace-write"}
	if r.Variant != "" {
		args = append(args, "-c", "model_reasoning_effort="+r.Variant)
	}
	if resuming {
		args = append(args, "resume", r.Session)
	}
	args = append(args, prompt)
	return "codex", args
}

// Parse decodes one line of `codex exec --json` JSONL output. Each line is
// an object with a "type" field; the mapping to Observations follows the
// Codex protocol (issue #275).
func (a codexAdapter) Parse(line []byte) (Observation, bool) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(line, &m); err != nil {
		return Observation{}, false
	}
	typ := rawString(m, "type")
	var obs Observation
	switch typ {
	case "thread.started":
		obs.Kind = "start"
		obs.Session, _ = rawStringOK(m, "thread_id")
		return obs, true
	case "turn.started":
		return Observation{}, false
	case "item.started", "item.updated":
		return Observation{}, false
	case "item.completed":
		itemRaw, ok := m["item"]
		if !ok {
			return Observation{}, false
		}
		var item map[string]json.RawMessage
		if err := json.Unmarshal(itemRaw, &item); err != nil {
			return Observation{}, false
		}
		itemType := rawString(item, "type")
		switch itemType {
		case "agent_message":
			obs.Kind = "text"
			obs.Text, _ = rawStringOK(item, "text")
			obs.EndsTurn = true
			return obs, true
		case "command_execution":
			obs.Kind = "tool"
			obs.Tool = "bash"
			obs.Command, _ = rawStringOK(item, "command")
			obs.EndsTurn = true
			return obs, true
		case "file_change":
			obs.Kind = "tool"
			obs.EndsTurn = true
			changesRaw, ok := item["changes"]
			if !ok {
				return Observation{}, false
			}
			var changes []map[string]json.RawMessage
			if err := json.Unmarshal(changesRaw, &changes); err != nil {
				return Observation{}, false
			}
			if len(changes) == 0 {
				return Observation{}, false
			}
			firstKind := rawString(changes[0], "kind")
			switch firstKind {
			case "add":
				obs.Tool = "write"
			case "delete":
				obs.Tool = "delete"
			default:
				obs.Tool = "edit"
			}
			obs.Path, _ = rawStringOK(changes[0], "path")
			for _, ch := range changes {
				if p, ok := rawStringOK(ch, "path"); ok && p != "" {
					obs.Paths = append(obs.Paths, p)
				}
			}
			return obs, true
		case "mcp_tool_call":
			obs.Kind = "tool"
			obs.Tool = "mcp_tool_call"
			obs.EndsTurn = true
			return obs, true
		case "web_search":
			obs.Kind = "tool"
			obs.Tool = "web_search"
			obs.EndsTurn = true
			return obs, true
		default:
			return Observation{}, false
		}
	case "turn.completed":
		obs.Kind = "step"
		obs.Reason = "stop"
		obs.Aggregate = true
		obs.EndsTurn = false
		usageRaw, ok := m["usage"]
		if ok {
			var usage map[string]json.RawMessage
			if err := json.Unmarshal(usageRaw, &usage); err == nil {
				input := rawInt(usage, "input_tokens")
				cached := rawInt(usage, "cached_input_tokens")
				output := rawInt(usage, "output_tokens")
				reasoning := rawInt(usage, "reasoning_output_tokens")
				t := &Tokens{
					Input:     input - cached,
					CacheRead: cached,
					Output:    output - reasoning,
					Reasoning: reasoning,
				}
				if t.Input < 0 {
					t.Input = 0
				}
				if t.Output < 0 {
					t.Output = 0
				}
				obs.Tokens = t
			}
		}
		return obs, true
	case "turn.failed":
		obs.Kind = "step"
		obs.Reason = "error"
		obs.EndsTurn = false
		errRaw, ok := m["error"]
		if ok {
			var errObj map[string]json.RawMessage
			if err := json.Unmarshal(errRaw, &errObj); err == nil {
				obs.Error, _ = rawStringOK(errObj, "message")
			}
		}
		return obs, true
	case "error":
		obs.Kind = "error"
		obs.Error, _ = rawStringOK(m, "message")
		return obs, true
	default:
		return Observation{}, false
	}
}

// claudeToolNames maps a Claude tool_use name to the lowercase Tool an
// Observation carries; any other name is lowercased unchanged.
var claudeToolNames = map[string]string{
	"Read": "read", "Write": "write", "Edit": "edit", "Grep": "grep", "Glob": "glob",
	// MultiEdit and NotebookEdit write files too, so wrote sees them (issue #463).
	"MultiEdit": "edit", "NotebookEdit": "edit",
}

func claudeToolName(name string) string {
	if n, ok := claudeToolNames[name]; ok {
		return n
	}
	return strings.ToLower(name)
}

// claudeToolPath returns a tool_use block's target: input.file_path, else
// input.notebook_path (NotebookEdit, issue #463), else input.path, else "".
func claudeToolPath(block map[string]json.RawMessage) string {
	if p := claudeToolInput(block, "file_path"); p != "" {
		return p
	}
	if p := claudeToolInput(block, "notebook_path"); p != "" {
		return p
	}
	return claudeToolInput(block, "path")
}

// claudeToolInput returns the string input.<key> of a tool_use block, or "".
func claudeToolInput(block map[string]json.RawMessage, key string) string {
	inputRaw, ok := block["input"]
	if !ok {
		return ""
	}
	var input map[string]json.RawMessage
	if err := json.Unmarshal(inputRaw, &input); err != nil {
		return ""
	}
	return rawString(input, key)
}

// claudeToolInputBool reports whether input.<key> of a tool_use block is the
// JSON boolean true.
func claudeToolInputBool(block map[string]json.RawMessage, key string) bool {
	inputRaw, ok := block["input"]
	if !ok {
		return false
	}
	var input map[string]json.RawMessage
	if err := json.Unmarshal(inputRaw, &input); err != nil {
		return false
	}
	var b bool
	return json.Unmarshal(input[key], &b) == nil && b
}

// claudeTokens decodes message.usage into a Tokens pointer, or nil when
// usage is absent. Claude's output_tokens includes thinking; Output is
// stored without it, so Tokens means the same for every adapter: Output is
// the non-reasoning output, and Reasoning is counted separately.
func claudeTokens(msg map[string]json.RawMessage) *Tokens {
	usageRaw, ok := msg["usage"]
	if !ok {
		return nil
	}
	var usage map[string]json.RawMessage
	if err := json.Unmarshal(usageRaw, &usage); err != nil {
		return nil
	}
	t := &Tokens{
		Input:      rawInt(usage, "input_tokens"),
		Output:     rawInt(usage, "output_tokens"),
		CacheRead:  rawInt(usage, "cache_read_input_tokens"),
		CacheWrite: rawInt(usage, "cache_creation_input_tokens"),
	}
	if detailsRaw, ok := usage["output_tokens_details"]; ok {
		var details map[string]json.RawMessage
		if json.Unmarshal(detailsRaw, &details) == nil {
			t.Reasoning = rawInt(details, "thinking_tokens")
		}
	}
	t.Output -= t.Reasoning
	if t.Output < 0 {
		t.Output = 0
	}
	return t
}

// claudeReason maps a result line's stop_reason/subtype/is_error to a step
// Reason. A top-level is_error of true is never a clean stop, whatever
// stop_reason or subtype say: testdata/claude-limit.jsonl is a real captured
// line pairing stop_sequence and subtype "success" with is_error:true and a
// session-limit message — that run did no work, so is_error wins. Otherwise:
// end_turn, stop_sequence, or subtype "success" is "stop"; max_tokens is
// "length"; anything else is "error". The one exception is checked first:
// subtype "error_max_budget_usd" (claude ended the run at --max-budget-usd,
// with is_error true) is "capped", the unit cost cap, never an error
// (issue #459).
func claudeReason(stopReason, subtype string, isError bool) string {
	if subtype == "error_max_budget_usd" {
		return "capped"
	}
	if isError {
		return "error"
	}
	switch {
	case stopReason == "end_turn" || stopReason == "stop_sequence" || subtype == "success":
		return "stop"
	case stopReason == "max_tokens":
		return "length"
	default:
		return "error"
	}
}

// claudeRateLimit reports whether a result line is a rate limit: an
// api_error_status of 429, or a result message naming a rate, usage or
// session limit. reset is the text after "resets " when the message has one
// (issue #380).
func claudeRateLimit(status float64, result string) (reset string, ok bool) {
	lower := strings.ToLower(result)
	if status != 429 && !strings.Contains(lower, "rate limit") &&
		!strings.Contains(lower, "usage limit") && !strings.Contains(lower, "session limit") {
		return "", false
	}
	for _, key := range []string{"resets ", "Resets "} {
		if i := strings.Index(result, key); i >= 0 {
			reset = strings.TrimSpace(result[i+len(key):])
			break
		}
	}
	return reset, true
}

// claudeRateLimitObs decodes a rate_limit_event line's rate_limit_info into a
// "rate_limit" observation (issue #417). A line without a status, with a
// non-positive resetsAt or a utilization outside [0, 1] is false.
func claudeRateLimitObs(m map[string]json.RawMessage) (Observation, bool) {
	var info struct {
		Status        string   `json:"status"`
		ResetsAt      *int64   `json:"resetsAt"`
		RateLimitType string   `json:"rateLimitType"`
		Utilization   *float64 `json:"utilization"`
	}
	raw, ok := m["rate_limit_info"]
	if !ok || json.Unmarshal(raw, &info) != nil || info.Status == "" {
		return Observation{}, false
	}
	obs := Observation{Kind: "rate_limit", LimitStatus: info.Status, LimitWindow: info.RateLimitType}
	if info.ResetsAt != nil {
		if *info.ResetsAt <= 0 {
			return Observation{}, false
		}
		obs.ResetsAt = time.Unix(*info.ResetsAt, 0).UTC()
	}
	if info.Utilization != nil {
		if *info.Utilization < 0 || *info.Utilization > 1 {
			return Observation{}, false
		}
		obs.Utilization = *info.Utilization
	}
	return obs, true
}

// rawString returns the string value of key in m, or "" when absent or not
// a string.
func rawString(m map[string]json.RawMessage, key string) string {
	raw, ok := m[key]
	if !ok {
		return ""
	}
	var s string
	_ = json.Unmarshal(raw, &s)
	return s
}

// rawStringOK is rawString but also reports whether key was present and a
// string.
func rawStringOK(m map[string]json.RawMessage, key string) (string, bool) {
	raw, ok := m[key]
	if !ok {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	return s, true
}

// rawFloat returns the float64 value of key in m.
func rawFloat(m map[string]json.RawMessage, key string) (float64, bool) {
	raw, ok := m[key]
	if !ok {
		return 0, false
	}
	var v float64
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, false
	}
	return v, true
}

// rawInt returns the int value of key in m, or 0 when absent or not a
// number.
func rawInt(m map[string]json.RawMessage, key string) int {
	raw, ok := m[key]
	if !ok {
		return 0
	}
	var v int
	_ = json.Unmarshal(raw, &v)
	return v
}

// hasKey reports whether m carries key at all, regardless of its value.
func hasKey(m map[string]json.RawMessage, key string) bool {
	_, ok := m[key]
	return ok
}
