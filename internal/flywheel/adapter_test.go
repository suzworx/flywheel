package flywheel

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// fixtureLines returns the newline-delimited lines of a testdata fixture.
// Tests run with the package directory as the working directory.
func fixtureLines(name string, t *testing.T) []string {
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	lines := strings.Split(string(b), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// fixturePath returns the absolute path of a testdata fixture.
func fixturePath(name string, t *testing.T) string {
	p, err := filepath.Abs(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("resolve fixture %s: %v", name, err)
	}
	return p
}

// parseAll decodes every line of a fixture, skipping unknown types.
func parseAll(adap Adapter, lines []string) []Observation {
	var out []Observation
	for _, ln := range lines {
		if obs, ok := adap.Parse([]byte(ln)); ok {
			out = append(out, obs)
		}
	}
	return out
}

func TestAdapterFor(t *testing.T) {
	t.Parallel()
	a, err := AdapterFor("opencode")
	if err != nil || a.Name() != "opencode" {
		t.Errorf("AdapterFor(opencode) = %v, %v", a, err)
	}
	a, err = AdapterFor("sim")
	if err != nil || a.Name() != "sim" {
		t.Errorf("AdapterFor(sim) = %v, %v", a, err)
	}
	if _, err := AdapterFor("bogus"); err == nil {
		t.Error("AdapterFor(bogus) = nil error, want an error")
	}
}

func TestOpenCodeCommandFresh(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("opencode")
	briefPath := filepath.Join(t.TempDir(), "brief.txt")
	bin, args := a.Command(RunRequest{
		Task: "T1", Attempt: "r1", Title: "T1-r1", Model: "m1",
		PromptFile: briefPath,
	})
	if bin != "opencode" {
		t.Errorf("bin = %q, want opencode", bin)
	}
	want := []string{"run", "--pure", "-m", "m1", "--auto", "--format", "json", "--title", "T1-r1", freshMessage, "--file", briefPath}
	if len(args) != len(want) {
		t.Errorf("args = %v, want %v", args, want)
	} else {
		for i := 0; i < len(want); i++ {
			if args[i] != want[i] {
				t.Errorf("args[%d] = %q, want %q", i, args[i], want[i])
			}
		}
	}
}

func TestOpenCodeCommandResume(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("opencode")
	deltaPath := filepath.Join(t.TempDir(), "delta.txt")
	bin, args := a.Command(RunRequest{
		Task: "T1", Attempt: "c1", Title: "T1-c1", Model: "m1", Variant: "v2",
		Session: "ses_emitted_9", PromptFile: deltaPath, Resume: true,
	})
	if bin != "opencode" {
		t.Errorf("bin = %q, want opencode", bin)
	}
	want := []string{"run", "--pure", "-m", "m1", "--variant", "v2", "--auto", "--format", "json", "--title", "T1-c1", "--session", "ses_emitted_9", resumeMessage, "--file", deltaPath}
	if len(args) != len(want) {
		t.Errorf("args = %v, want %v", args, want)
	} else {
		for i := 0; i < len(want); i++ {
			if args[i] != want[i] {
				t.Errorf("args[%d] = %q, want %q", i, args[i], want[i])
			}
		}
	}
}

func TestOpenCodeCommandNeverPassesBriefText(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("opencode")
	brief := "owns: hello.txt (new)\n& echo pwned | more\n"
	dir := t.TempDir()
	cases := []struct {
		name string
		req  RunRequest
	}{
		{"fresh", RunRequest{Task: "T1", Attempt: "r1", Title: "T1-r1", Model: "m1", PromptFile: filepath.Join(dir, "brief.txt")}},
		{"resume", RunRequest{Task: "T1", Attempt: "c1", Title: "T1-c1", Model: "m1", Session: "s1", PromptFile: filepath.Join(dir, "delta.txt"), Resume: true}},
	}
	for _, tc := range cases {
		_, args := a.Command(tc.req)
		for i, arg := range args {
			if strings.Contains(arg, "\n") || strings.Contains(arg, "&") || strings.Contains(arg, "|") {
				t.Errorf("%s: argument %d contains a newline or a shell metacharacter: %q", tc.name, i, arg)
			}
			if strings.Contains(arg, brief) {
				t.Errorf("%s: argument %d contains the brief text", tc.name, i)
			}
		}
		fileIdx := -1
		for i, arg := range args {
			if arg == "--file" {
				fileIdx = i
			}
		}
		if fileIdx < 1 || (args[fileIdx-1] != freshMessage && args[fileIdx-1] != resumeMessage) {
			t.Errorf("%s: --file not immediately preceded by the message constant: args = %v", tc.name, args)
		}
		if fileIdx != len(args)-2 {
			t.Errorf("%s: --file is not the final pair: args = %v", tc.name, args)
		}
		if filepath.IsAbs(args[fileIdx+1]) == false {
			t.Errorf("%s: --file path %q is not absolute", tc.name, args[fileIdx+1])
		}
	}
}

func TestOpenCodeParseCleanFixture(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("opencode")
	obs := parseAll(a, fixtureLines("clean.jsonl", t))
	if len(obs) != 6 {
		t.Fatalf("clean.jsonl parsed to %d observations, want 6", len(obs))
	}
	if obs[0].Kind != "start" || obs[0].Session != "ses_test_clean_001" {
		t.Errorf("obs[0] = %v, want start with the session", obs[0])
	}
	if obs[1].Kind != "text" || !strings.HasPrefix(obs[1].Text, "PLAN ") {
		t.Errorf("obs[1] = %v, want a PLAN text", obs[1])
	}
	if obs[2].Kind != "tool" || obs[2].Tool != "read" || obs[2].Path != "cmd/flywheel/main.go" {
		t.Errorf("obs[2] = %v, want tool read with the file path", obs[2])
	}
	if obs[3].Kind != "step" || obs[3].Reason != "stop" {
		t.Errorf("obs[3] = %v, want step stop", obs[3])
	}
	if obs[3].Tokens == nil || obs[3].Tokens.Input != 120 || obs[3].Tokens.Output != 40 ||
		obs[3].Tokens.Reasoning != 10 || obs[3].Tokens.CacheRead != 800 || obs[3].Tokens.CacheWrite != 5 {
		t.Errorf("obs[3] tokens = %v, want the recorded step tokens", obs[3].Tokens)
	}
	if obs[3].Cost != 0.003 {
		t.Errorf("obs[3] cost = %v, want 0.003", obs[3].Cost)
	}
	if obs[4].Kind != "text" || !strings.Contains(obs[4].Text, "Implemented") {
		t.Errorf("obs[4] = %v, want the final report text", obs[4])
	}
	if obs[5].Kind != "step" || obs[5].Reason != "stop" {
		t.Errorf("obs[5] = %v, want the last step stop", obs[5])
	}
	for _, o := range obs {
		if o.Session != "ses_test_clean_001" {
			t.Errorf("observation session = %q, want ses_test_clean_001", o.Session)
		}
	}
}

func TestOpenCodeParseCappedFixture(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("opencode")
	obs := parseAll(a, fixtureLines("capped.jsonl", t))
	if len(obs) != 5 {
		t.Fatalf("capped.jsonl parsed to %d observations, want 5", len(obs))
	}
	if obs[len(obs)-1].Kind != "step" || obs[len(obs)-1].Reason != "length" {
		t.Errorf("last observation = %v, want step length", obs[len(obs)-1])
	}
	if obs[len(obs)-1].Tokens == nil || obs[len(obs)-1].Tokens.CacheRead != 0 {
		t.Errorf("last tokens = %v, want cache read 0", obs[len(obs)-1].Tokens)
	}
}

func TestOpenCodeParseProviderErrorFixture(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("opencode")
	obs := parseAll(a, fixtureLines("provider-error.jsonl", t))
	if len(obs) != 4 {
		t.Fatalf("provider-error.jsonl parsed to %d observations, want 4", len(obs))
	}
	if obs[2].Kind != "error" || !strings.Contains(obs[2].Error, "HTTP 402") {
		t.Errorf("obs[2] = %v, want the provider error message", obs[2])
	}
}

func TestOpenCodeParseUnknownTypesReturnFalse(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("opencode")
	if _, ok := a.Parse([]byte(`{"type":"bogus","sessionID":"s"}`)); ok {
		t.Error("Parse() accepted an unknown type")
	}
	if _, ok := a.Parse([]byte("not json")); ok {
		t.Error("Parse() accepted a non-JSON line")
	}
}

func TestOpenCodeParseStepWithoutTokens(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("opencode")
	line := []byte(`{"type":"step_finish","sessionID":"s","part":{"type":"step_finish","reason":"stop"}}`)
	obs, ok := a.Parse(line)
	if !ok {
		t.Fatal("Parse() rejected a step_finish without tokens")
	}
	if obs.Kind != "step" || obs.Reason != "stop" {
		t.Errorf("obs = %v, want step stop", obs)
	}
	if obs.Tokens != nil {
		t.Errorf("tokens = %v, want nil when absent", obs.Tokens)
	}
}

// TestOpenCodeParseToolPathFallsBackToPathField checks a grep or glob
// tool_use, which carries its target under part.state.input.path rather than
// filePath, still decodes into Observation.Path (issue #72).
func TestOpenCodeParseToolPathFallsBackToPathField(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("opencode")
	grepLine := []byte(`{"type":"tool_use","sessionID":"s","part":{"type":"tool_use","tool":"grep","state":{"input":{"path":"../outside/lib.go"}}}}`)
	obs, ok := a.Parse(grepLine)
	if !ok || obs.Kind != "tool" || obs.Tool != "grep" || obs.Path != "../outside/lib.go" {
		t.Errorf("grep tool_use = %v, %v, want tool grep with Path from state.input.path", obs, ok)
	}
	globLine := []byte(`{"type":"tool_use","sessionID":"s","part":{"type":"tool_use","tool":"glob","state":{"input":{"path":"/outside/pkg"}}}}`)
	obs, ok = a.Parse(globLine)
	if !ok || obs.Kind != "tool" || obs.Tool != "glob" || obs.Path != "/outside/pkg" {
		t.Errorf("glob tool_use = %v, %v, want tool glob with Path from state.input.path", obs, ok)
	}
	// filePath still wins when both are present.
	both := []byte(`{"type":"tool_use","sessionID":"s","part":{"type":"tool_use","tool":"read","state":{"input":{"filePath":"a.go","path":"b.go"}}}}`)
	obs, ok = a.Parse(both)
	if !ok || obs.Path != "a.go" {
		t.Errorf("tool_use with both fields = %v, %v, want Path a.go (filePath takes priority)", obs, ok)
	}
}

// TestClaudeParseRealFixture parses testdata/claude-real.jsonl, five REAL
// lines captured from `claude -p ... --output-format stream-json --verbose`
// on this machine. The captured session failed to authenticate and did no
// work, so even though the result line's stop_reason is stop_sequence and
// subtype is "success", its top-level is_error: true makes the step Reason
// "error", per claudeReason.
func TestClaudeParseRealFixture(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	lines := fixtureLines("claude-real.jsonl", t)
	if len(lines) != 5 {
		t.Fatalf("claude-real.jsonl has %d lines, want 5", len(lines))
	}
	for i, ln := range lines[:2] {
		if _, ok := a.Parse([]byte(ln)); ok {
			t.Errorf("hook line %d parsed, want skipped (hook_started/hook_response)", i)
		}
	}
	obs, ok := a.Parse([]byte(lines[2]))
	if !ok || obs.Kind != "start" || obs.Session != "e28e5e42-67d3-4524-b574-ced45f82b831" {
		t.Errorf("init line = %v, %v, want start with the session", obs, ok)
	}
	obs, ok = a.Parse([]byte(lines[3]))
	if !ok || obs.Kind != "text" || obs.Text != "Failed to authenticate: OAuth session expired and could not be refreshed" {
		t.Errorf("assistant line = %v, %v, want the captured auth-error text", obs, ok)
	}
	obs, ok = a.Parse([]byte(lines[4]))
	if !ok || obs.Kind != "step" || obs.Reason != "error" || obs.Cost != 0 {
		t.Errorf("result line = %v, %v, want step error cost 0 (is_error:true overrides stop_reason:stop_sequence)", obs, ok)
	}
}

// TestClaudeParseToolUseFixture parses testdata/claude-tool.jsonl, a
// HAND-BUILT fixture (not captured bytes): an Edit tool_use (file_path), a
// Grep tool_use (path, no file_path), and a result with stop_reason
// max_tokens.
func TestClaudeParseToolUseFixture(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	lines := fixtureLines("claude-tool.jsonl", t)
	if len(lines) != 3 {
		t.Fatalf("claude-tool.jsonl has %d lines, want 3", len(lines))
	}
	obs, ok := a.Parse([]byte(lines[0]))
	if !ok || obs.Kind != "tool" || obs.Tool != "edit" || obs.Path != "internal/flywheel/adapter.go" {
		t.Errorf("Edit tool_use = %v, %v, want tool edit with the file path", obs, ok)
	}
	obs, ok = a.Parse([]byte(lines[1]))
	if !ok || obs.Kind != "tool" || obs.Tool != "grep" || obs.Path != "internal/flywheel" {
		t.Errorf("Grep tool_use = %v, %v, want tool grep with the path", obs, ok)
	}
	obs, ok = a.Parse([]byte(lines[2]))
	if !ok || obs.Kind != "step" || obs.Reason != "length" {
		t.Errorf("max_tokens result = %v, %v, want step length", obs, ok)
	}
}

// TestClaudeBackgroundShell: a Bash tool_use with run_in_background true is
// a background call keyed by its tool_use id; every tool_use carries its raw
// input, where a later call names the shell it collects (issue #390).
func TestClaudeBackgroundShell(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	for _, tc := range []struct {
		line       string
		background bool
		toolUseID  string
		command    string
		input      string
	}{
		{`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_1","name":"Bash","input":{"command":"go test ./...","run_in_background":true}}]}}`, true, "toolu_1", "go test ./...", `{"command":"go test ./...","run_in_background":true}`},
		{`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_2","name":"Bash","input":{"command":"go build ./..."}}]}}`, false, "", "go build ./...", `{"command":"go build ./..."}`},
		{`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_3","name":"Bash","input":{"command":"ls","run_in_background":false}}]}}`, false, "", "ls", `{"command":"ls","run_in_background":false}`},
		{`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_4","name":"BashOutput","input":{"bash_id":"bzkt5tsmf"}}]}}`, false, "", "", `{"bash_id":"bzkt5tsmf"}`},
	} {
		obs, ok := a.Parse([]byte(tc.line))
		if !ok || obs.Kind != "tool" {
			t.Fatalf("Parse(%s) = %v, %v, want a tool observation", tc.line, obs, ok)
		}
		if obs.Background != tc.background || obs.ToolUseID != tc.toolUseID || obs.Command != tc.command || obs.Input != tc.input || obs.ShellID != "" {
			t.Errorf("Parse(%s) = background %v tool_use %q shell %q command %q input %q, want %v %q \"\" %q %q", tc.line, obs.Background, obs.ToolUseID, obs.ShellID, obs.Command, obs.Input, tc.background, tc.toolUseID, tc.command, tc.input)
		}
	}
}

// TestClaudeBackgroundResultID: a user line's tool_result reporting a
// background shell or subagent id, as a string or as text blocks, becomes a
// tool_result observation that ends no turn; a result with no id is not
// observed (issue #390).
func TestClaudeBackgroundResultID(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	for _, tc := range []struct {
		line    string
		ok      bool
		toolUse string
		shellID string
	}{
		{`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_012eoA","content":"Command running in background with ID: bzkt5tsmf. Output is being written to: C:\\tasks\\bzkt5tsmf.output"}]}}`, true, "toolu_012eoA", "bzkt5tsmf"},
		{`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_2","content":[{"type":"text","text":"Command running in background with ID: b_7-x"}]}]}}`, true, "toolu_2", "b_7-x"},
		{`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_3","content":[{"type":"text","text":"Async agent launched.\nagentId: a1b2c3"}]}]}}`, true, "toolu_3", "a1b2c3"},
		{`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_4","content":"ok"}]}}`, false, "", ""},
		{`{"type":"user","message":{"content":"hello"}}`, false, "", ""},
	} {
		obs, ok := a.Parse([]byte(tc.line))
		if ok != tc.ok {
			t.Fatalf("Parse(%s) ok = %v, want %v", tc.line, ok, tc.ok)
		}
		if !ok {
			continue
		}
		if obs.Kind != "tool_result" || obs.ToolUseID != tc.toolUse || obs.ShellID != tc.shellID || obs.EndsTurn {
			t.Errorf("Parse(%s) = %+v, want tool_result %q shell %q, no turn end", tc.line, obs, tc.toolUse, tc.shellID)
		}
	}
}

// TestClaudeParseLimitFixture parses testdata/claude-limit.jsonl, one REAL
// line captured from `claude -p ...` on this machine after it hit its
// session limit: stop_reason stop_sequence and subtype "success", but with
// a top-level is_error: true, api_error_status 429 and a session-limit result
// message. That is a rate limit, not a clean stop and not a provider error:
// the step Reason is "rate-limited" with the reset clause (issue #380).
func TestClaudeParseLimitFixture(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	lines := fixtureLines("claude-limit.jsonl", t)
	if len(lines) != 1 {
		t.Fatalf("claude-limit.jsonl has %d lines, want 1", len(lines))
	}
	obs, ok := a.Parse([]byte(lines[0]))
	if !ok || obs.Kind != "step" || obs.Reason != "rate-limited" || obs.Session != "340a5fef-5f5d-4fb6-a42d-0a7d55b65a38" {
		t.Errorf("limit result line = %v, %v, want step rate-limited with the session", obs, ok)
	}
	if obs.ResetText != "10:20am (America/Los_Angeles)" {
		t.Errorf("ResetText = %q, want %q", obs.ResetText, "10:20am (America/Los_Angeles)")
	}
	for _, tc := range []struct{ line, reason string }{
		{`{"type":"result","subtype":"success","is_error":true,"result":"boom"}`, "error"},
		{`{"type":"result","is_error":true,"api_error_status":429,"result":"slow down"}`, "rate-limited"},
		{`{"type":"result","is_error":true,"result":"Claude AI usage limit reached"}`, "rate-limited"},
		{`{"type":"result","is_error":true,"api_error_status":500,"result":"overloaded"}`, "error"},
	} {
		if obs, ok := a.Parse([]byte(tc.line)); !ok || obs.Reason != tc.reason || obs.ResetText != "" {
			t.Errorf("Parse(%s) = %v, %v, want Reason %q and no ResetText", tc.line, obs, ok, tc.reason)
		}
	}
}

// TestClaudeParseResultUsage parses a result line with a top-level usage
// field, checking that the result observation's step carries Tokens from that
// session total (issue #286).
func TestClaudeParseResultUsage(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	line := []byte(`{"type":"result","subtype":"success","is_error":false,"stop_reason":"end_turn","total_cost_usd":1.12,"session_id":"s1","usage":{"input_tokens":673,"cache_creation_input_tokens":95706,"cache_read_input_tokens":7912520,"output_tokens":28634,"output_tokens_details":{"thinking_tokens":5343}}}`)
	obs, ok := a.Parse(line)
	if !ok {
		t.Fatalf("Parse() rejected a valid result line")
	}
	if obs.Kind != "step" {
		t.Errorf("Kind = %q, want step", obs.Kind)
	}
	if obs.Cost != 1.12 {
		t.Errorf("Cost = %v, want 1.12", obs.Cost)
	}
	if obs.Tokens == nil {
		t.Fatalf("Tokens = nil, want non-nil")
	}
	if obs.Tokens.Input != 673 {
		t.Errorf("Tokens.Input = %d, want 673", obs.Tokens.Input)
	}
	if obs.Tokens.Output != 23291 {
		t.Errorf("Tokens.Output = %d, want 23291 (output_tokens 28634 minus thinking_tokens 5343)", obs.Tokens.Output)
	}
	if obs.Tokens.CacheRead != 7912520 {
		t.Errorf("Tokens.CacheRead = %d, want 7912520", obs.Tokens.CacheRead)
	}
	if obs.Tokens.CacheWrite != 95706 {
		t.Errorf("Tokens.CacheWrite = %d, want 95706", obs.Tokens.CacheWrite)
	}
	if obs.Tokens.Reasoning != 5343 {
		t.Errorf("Tokens.Reasoning = %d, want 5343", obs.Tokens.Reasoning)
	}
	if !obs.Aggregate {
		t.Error("Aggregate = false, want true: the result line's usage is the session total, not one call's")
	}
}

// TestClaudeParseResultWithoutUsage parses a result line without a top-level
// usage field, checking that Tokens is nil (issue #286).
func TestClaudeParseResultWithoutUsage(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	line := []byte(`{"type":"result","subtype":"success","is_error":false,"stop_reason":"end_turn","total_cost_usd":1.12,"session_id":"s1"}`)
	obs, ok := a.Parse(line)
	if !ok {
		t.Fatalf("Parse() rejected a valid result line")
	}
	if obs.Kind != "step" {
		t.Errorf("Kind = %q, want step", obs.Kind)
	}
	if obs.Cost != 1.12 {
		t.Errorf("Cost = %v, want 1.12", obs.Cost)
	}
	if obs.Tokens != nil {
		t.Errorf("Tokens = %v, want nil", obs.Tokens)
	}
}

// TestClaudeParsePermissionDenials checks that a result line's
// permission_denials become Denials, and that a line without them yields nil
// (issue #364).
func TestClaudeParsePermissionDenials(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	line := []byte(`{"type":"result","subtype":"success","is_error":false,"stop_reason":"end_turn","session_id":"s1","permission_denials":[{"tool_name":"Edit","tool_use_id":"t1","tool_input":{"file_path":"/w/a.go","old_string":"x"}},{"tool_name":"Bash","tool_input":{"command":"git commit"}}]}`)
	obs, ok := a.Parse(line)
	if !ok {
		t.Fatalf("Parse() rejected a valid result line")
	}
	want := []string{"Edit /w/a.go", "Bash" + bashDenialSep + "git commit"}
	if !reflect.DeepEqual(obs.Denials, want) {
		t.Errorf("Denials = %q, want %q", obs.Denials, want)
	}
	for _, l := range []string{
		`{"type":"result","subtype":"success","is_error":false,"stop_reason":"end_turn","session_id":"s1"}`,
		`{"type":"result","subtype":"success","is_error":false,"permission_denials":"bogus"}`,
	} {
		obs, ok := a.Parse([]byte(l))
		if !ok {
			t.Fatalf("Parse(%s) rejected a valid result line", l)
		}
		if obs.Denials != nil {
			t.Errorf("Parse(%s) Denials = %q, want nil", l, obs.Denials)
		}
	}
}

// TestClaudeDenialsCommand checks a Bash denial carries its command beside
// the tool name so run.go can attribute it, while a Write denial keeps its
// "Write <path>" text and a Bash denial without a command stays "Bash"
// (issue #497).
func TestClaudeDenialsCommand(t *testing.T) {
	t.Parallel()
	line := []byte(`{"type":"result","permission_denials":[` +
		`{"tool_name":"Bash","tool_input":{"command":"cd \"/w\" && git branch -a --contains HEAD","description":"x"}},` +
		`{"tool_name":"Write","tool_input":{"file_path":"/w/b.go","content":"y"}},` +
		`{"tool_name":"Bash","tool_input":{}}]}`)
	var m map[string]json.RawMessage
	if err := json.Unmarshal(line, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	want := []string{"Bash" + bashDenialSep + `cd "/w" && git branch -a --contains HEAD`, "Write /w/b.go", "Bash"}
	if got := claudeDenials(m); !reflect.DeepEqual(got, want) {
		t.Errorf("claudeDenials() = %q, want %q", got, want)
	}
}

// TestClaudeParseStopSequenceWithoutIsError checks that a result line
// carrying stop_reason stop_sequence with no top-level is_error still reads
// as a clean stop.
func TestClaudeParseStopSequenceWithoutIsError(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	line := []byte(`{"type":"result","subtype":"success","stop_reason":"stop_sequence","session_id":"ses_x","total_cost_usd":0.01}`)
	obs, ok := a.Parse(line)
	if !ok || obs.Kind != "step" || obs.Reason != "stop" {
		t.Errorf("result line = %v, %v, want step stop", obs, ok)
	}
}

// TestClaudeTokensOutputExcludesThinking checks that Output never includes
// thinking_tokens, so Output and Reasoning are counted separately as they are
// for every adapter (issue #59).
func TestClaudeTokensOutputExcludesThinking(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	cases := []struct {
		name          string
		line          string
		wantOutput    int
		wantReasoning int
	}{
		{
			name:          "thinking less than output",
			line:          `{"type":"assistant","session_id":"ses_x","message":{"content":[{"type":"text","text":"hello"}],"usage":{"input_tokens":10,"output_tokens":100,"output_tokens_details":{"thinking_tokens":30}}}}`,
			wantOutput:    70,
			wantReasoning: 30,
		},
		{
			name:          "thinking equals output",
			line:          `{"type":"assistant","session_id":"ses_x","message":{"content":[{"type":"text","text":"hello"}],"usage":{"input_tokens":10,"output_tokens":50,"output_tokens_details":{"thinking_tokens":50}}}}`,
			wantOutput:    0,
			wantReasoning: 50,
		},
		{
			name:          "thinking greater than output",
			line:          `{"type":"assistant","session_id":"ses_x","message":{"content":[{"type":"text","text":"hello"}],"usage":{"input_tokens":10,"output_tokens":40,"output_tokens_details":{"thinking_tokens":60}}}}`,
			wantOutput:    0,
			wantReasoning: 60,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			obs, ok := a.Parse([]byte(tc.line))
			if !ok {
				t.Fatalf("Parse() rejected the line")
			}
			if obs.Tokens == nil {
				t.Fatalf("Tokens = nil, want non-nil")
			}
			if obs.Tokens.Output != tc.wantOutput {
				t.Errorf("Output = %d, want %d", obs.Tokens.Output, tc.wantOutput)
			}
			if obs.Tokens.Reasoning != tc.wantReasoning {
				t.Errorf("Reasoning = %d, want %d", obs.Tokens.Reasoning, tc.wantReasoning)
			}
		})
	}
}

func TestClaudeCommandFresh(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	briefPath := filepath.Join(t.TempDir(), "brief.txt")
	bin, args := a.Command(RunRequest{
		Task: "T1", Attempt: "r1", Title: "T1-r1", Model: "m1",
		PromptFile: briefPath,
	})
	if bin != "claude" {
		t.Errorf("bin = %q, want claude", bin)
	}
	for i, arg := range args {
		if arg == "--resume" {
			t.Errorf("args[%d] = --resume, want no --resume on a fresh run: %v", i, args)
		}
	}
	if got := claudeStdin(t, a, RunRequest{PromptFile: briefPath}); !strings.HasPrefix(got, freshMessage+"\n") {
		t.Errorf("stdin = %q, want it to lead with freshMessage", got)
	}
}

// claudeStdin returns the prompt adapter a writes to the child's stdin for r.
func claudeStdin(t *testing.T, a Adapter, r RunRequest) string {
	t.Helper()
	sr := promptStdin(a, r)
	if sr == nil {
		t.Fatalf("%s adapter has no stdin prompt", a.Name())
	}
	b, err := io.ReadAll(sr)
	if err != nil {
		t.Fatalf("read stdin prompt: %v", err)
	}
	return string(b)
}

// TestClaudePromptOnStdin checks the claude prompt never reaches the command
// line, which Windows caps at ~32K characters (issue #427): the args carry no
// prompt text and no newline outside --append-system-prompt, and stdin yields
// the message, a newline, then the prompt file, fresh and resumed alike.
func TestClaudePromptOnStdin(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	promptPath := filepath.Join(t.TempDir(), "brief.txt")
	body := "line one of the brief\nline two & | ^ %PATH%\n"
	if err := os.WriteFile(promptPath, []byte(body), 0o644); err != nil {
		t.Fatalf("write brief: %v", err)
	}
	for _, tc := range []struct {
		req RunRequest
		msg string
	}{
		{RunRequest{Task: "T1", Attempt: "r1", Model: "m1", PromptFile: promptPath}, freshMessage},
		{RunRequest{Task: "T1", Attempt: "r1", Model: "m1", PromptFile: promptPath, NoWorkerRules: true}, freshMessage},
		{RunRequest{Task: "T1", Attempt: "c1", Model: "m1", PromptFile: promptPath, Session: "s1", Resume: true}, resumeMessage},
	} {
		_, args := a.Command(tc.req)
		for i, arg := range args {
			if i > 0 && args[i-1] == "--append-system-prompt" {
				continue
			}
			if strings.Contains(arg, "\n") || strings.Contains(arg, "line one") || strings.Contains(arg, tc.msg) {
				t.Errorf("resume=%v: args[%d] = %q carries prompt text", tc.req.Resume, i, arg)
			}
		}
		if len(args) == 0 || args[0] != "-p" {
			t.Errorf("resume=%v: args = %v, want -p first", tc.req.Resume, args)
		}
		if got, want := claudeStdin(t, a, tc.req), tc.msg+"\n"+body; got != want {
			t.Errorf("resume=%v: stdin = %q, want %q", tc.req.Resume, got, want)
		}
	}
	if got := claudeStdin(t, a, RunRequest{PromptFile: filepath.Join(t.TempDir(), "missing")}); got != freshMessage+"\n" {
		t.Errorf("missing prompt file: stdin = %q, want the message alone", got)
	}
	if o, _ := AdapterFor("opencode"); promptStdin(o, RunRequest{}) != nil {
		t.Errorf("opencode has a stdin prompt, want its --file")
	}
}

func TestClaudeCommandResume(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	deltaPath := filepath.Join(t.TempDir(), "delta.txt")
	_, args := a.Command(RunRequest{
		Task: "T1", Attempt: "c1", Title: "T1-c1", Model: "m1",
		Session: "ses_emitted_9", PromptFile: deltaPath, Resume: true,
	})
	found := false
	for i, arg := range args {
		if arg == "--resume" {
			found = true
			if i+1 >= len(args) || args[i+1] != "ses_emitted_9" {
				t.Errorf("--resume not followed by the session: args = %v", args)
			}
		}
	}
	if !found {
		t.Errorf("args = %v, want --resume ses_emitted_9", args)
	}
	if got := claudeStdin(t, a, RunRequest{PromptFile: deltaPath, Session: "ses_emitted_9", Resume: true}); !strings.HasPrefix(got, resumeMessage+"\n") {
		t.Errorf("stdin = %q, want it to lead with resumeMessage", got)
	}
}

func TestClaudeCommandResumeWithoutSession(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	deltaPath := filepath.Join(t.TempDir(), "delta.txt")
	_, args := a.Command(RunRequest{
		Task: "T1", Attempt: "c1", Title: "T1-c1", Model: "m1",
		PromptFile: deltaPath, Resume: true,
	})
	for i, arg := range args {
		if arg == "--resume" {
			t.Errorf("args[%d] = --resume, want no --resume when Session is empty: %v", i, args)
		}
	}
	if got := claudeStdin(t, a, RunRequest{PromptFile: deltaPath, Resume: true}); !strings.HasPrefix(got, freshMessage+"\n") {
		t.Errorf("stdin = %q, want it to lead with freshMessage when Session is empty", got)
	}
}

// TestClaudeCommandAppendsRules checks a claude dispatch carries the worker
// rules, PLAN check-in included, as --append-system-prompt on fresh and
// resumed runs alike (issue #360).
func TestClaudeCommandAppendsRules(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	promptPath := filepath.Join(t.TempDir(), "brief.txt")
	for _, r := range []RunRequest{
		{Task: "T1", Attempt: "r1", Title: "T1-r1", Model: "m1", PromptFile: promptPath},
		{Task: "T1", Attempt: "c1", Title: "T1-c1", Model: "m1", Session: "ses_1", PromptFile: promptPath, Resume: true},
	} {
		_, args := a.Command(r)
		found := false
		for i, arg := range args {
			if arg == "--append-system-prompt" {
				found = true
				if i+1 >= len(args) || !strings.Contains(args[i+1], "PLAN files-to-read") {
					t.Errorf("resume=%v: --append-system-prompt not followed by the rules: %v", r.Resume, args)
				}
			}
		}
		if !found {
			t.Errorf("resume=%v: args = %v, want --append-system-prompt", r.Resume, args)
		}
	}
}

// TestClaudeAssistantTextWithTool checks an assistant message holding text
// then a tool_use keeps the text on the tool observation, where a model
// writes its plan before its first tool call (issue #360).
func TestClaudeAssistantTextWithTool(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	plan := "PLAN files-to-read: a\nPLAN files-to-change: b\nPLAN order: c\nPLAN checks: d"
	planJSON, _ := json.Marshal(plan)
	line := `{"type":"assistant","session_id":"s","message":{"content":[{"type":"text","text":` + string(planJSON) + `},{"type":"tool_use","name":"Read","input":{"file_path":"a.go"}}]}}`
	obs, ok := a.Parse([]byte(line))
	if !ok || obs.Kind != "tool" || obs.Text != plan {
		t.Errorf("Parse(text+tool_use) = %+v, %v, want Kind tool with Text %q", obs, ok, plan)
	}
	line = `{"type":"assistant","session_id":"s","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"a.go"}}]}}`
	obs, ok = a.Parse([]byte(line))
	if !ok || obs.Kind != "tool" || obs.Text != "" {
		t.Errorf("Parse(tool_use only) = %+v, %v, want Kind tool with empty Text", obs, ok)
	}
}

// TestClaudeCommandSettingSources checks a claude dispatch, fresh or resumed,
// loads only the user's settings, so a checkout's project or local settings
// cannot widen where the worker may write (issue #359).
func TestClaudeCommandSettingSources(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	briefPath := filepath.Join(t.TempDir(), "brief.txt")
	for _, tc := range []struct {
		name string
		req  RunRequest
	}{
		{"fresh", RunRequest{Task: "T1", Attempt: "r1", Title: "T1-r1", Model: "m1", PromptFile: briefPath}},
		{"resume", RunRequest{Task: "T1", Attempt: "c1", Title: "T1-c1", Model: "m1", PromptFile: briefPath, Session: "ses_1", Resume: true}},
	} {
		_, args := a.Command(tc.req)
		if got := flagValues(args, "--setting-sources"); len(got) == 0 || got[0] != "user" {
			t.Errorf("%s: --setting-sources = %v, want user; args = %v", tc.name, got, args)
		}
	}
}

func TestSimAdapter(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("sim")
	if a.Name() != "sim" {
		t.Errorf("sim Name() = %q", a.Name())
	}
	bin, args := a.Command(RunRequest{Model: "fixture.jsonl"})
	if bin != "" || len(args) != 0 {
		t.Errorf("sim Command() = %q, %v, want empty bin and no args", bin, args)
	}
	line := []byte(`{"type":"text","sessionID":"ses_x","part":{"type":"text","text":"PLAN hello"}}`)
	obs, ok := a.Parse(line)
	if !ok || obs.Kind != "text" || !strings.HasPrefix(obs.Text, "PLAN ") {
		t.Errorf("sim Parse() = %v, %v, want the opencode text observation", obs, ok)
	}
}

// TestOpenCodeParseEndsTurn checks EndsTurn is set only on step_finish: that
// is the line that completes a model turn in the opencode stream (issue #187).
func TestOpenCodeParseEndsTurn(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("opencode")
	cases := []struct {
		name     string
		line     string
		wantEnds bool
	}{
		{"step_start", `{"type":"step_start","sessionID":"s","part":{"type":"step_start"}}`, false},
		{"text", `{"type":"text","sessionID":"s","part":{"type":"text","text":"hello"}}`, false},
		{"tool_use", `{"type":"tool_use","sessionID":"s","part":{"type":"tool_use","tool":"read","state":{"input":{"filePath":"a.go"}}}}`, false},
		{"step_finish", `{"type":"step_finish","sessionID":"s","part":{"type":"step_finish","reason":"stop"}}`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			obs, ok := a.Parse([]byte(tc.line))
			if !ok {
				t.Fatalf("Parse() rejected %s", tc.name)
			}
			if obs.EndsTurn != tc.wantEnds {
				t.Errorf("%s: EndsTurn = %v, want %v", tc.name, obs.EndsTurn, tc.wantEnds)
			}
		})
	}
}

// TestClaudeParseEndsTurn checks EndsTurn is set on every assistant line and
// on the terminal result line, and false on the system/init line (issue #187).
func TestClaudeParseEndsTurn(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	cases := []struct {
		name     string
		line     string
		wantKind string
		wantEnds bool
	}{
		{
			name:     "system_init",
			line:     `{"type":"system","subtype":"init","session_id":"ses_x"}`,
			wantKind: "start",
			wantEnds: false,
		},
		{
			name:     "assistant_text",
			line:     `{"type":"assistant","session_id":"ses_x","message":{"content":[{"type":"text","text":"hello"}],"usage":{"input_tokens":10,"output_tokens":5}}}`,
			wantKind: "text",
			wantEnds: true,
		},
		{
			name:     "assistant_tool",
			line:     `{"type":"assistant","session_id":"ses_x","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"a.go"}}],"usage":{"input_tokens":10,"output_tokens":5}}}`,
			wantKind: "tool",
			wantEnds: true,
		},
		{
			name:     "result",
			line:     `{"type":"result","subtype":"success","stop_reason":"stop_sequence","session_id":"ses_x","total_cost_usd":0.01}`,
			wantKind: "step",
			wantEnds: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			obs, ok := a.Parse([]byte(tc.line))
			if !ok {
				t.Fatalf("Parse() rejected %s", tc.name)
			}
			if obs.Kind != tc.wantKind {
				t.Errorf("%s: Kind = %q, want %q", tc.name, obs.Kind, tc.wantKind)
			}
			if obs.EndsTurn != tc.wantEnds {
				t.Errorf("%s: EndsTurn = %v, want %v", tc.name, obs.EndsTurn, tc.wantEnds)
			}
		})
	}
}

// flagValues returns the values following flag in args, stopping at the next
// argument that begins with "--" (the next flag).
func flagValues(args []string, flag string) []string {
	for i := 0; i < len(args); i++ {
		if args[i] != flag {
			continue
		}
		var vals []string
		for j := i + 1; j < len(args) && !strings.HasPrefix(args[j], "--"); j++ {
			vals = append(vals, args[j])
		}
		return vals
	}
	return nil
}

// TestClaudeCommandToolPolicy checks a claude dispatch carries the worker's
// resolved tool policy: the default allowed list ("Bash") via --allowedTools
// and the git-write family via --disallowedTools; a worker with explicit
// lists produces exactly those instead; an empty list appends no flag
// (issue #192).
func TestClaudeCommandToolPolicy(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	briefPath := filepath.Join(t.TempDir(), "brief.txt")
	base := RunRequest{Task: "T1", Attempt: "r1", Title: "T1-r1", Model: "m1", PromptFile: briefPath}

	_, args := a.Command(RunRequest{
		Task: base.Task, Attempt: base.Attempt, Title: base.Title, Model: base.Model, PromptFile: base.PromptFile,
		AllowedTools: (Worker{}).allowedTools(), DisallowedTools: (Worker{}).disallowedTools(),
	})
	if got := flagValues(args, "--allowedTools"); !reflect.DeepEqual(got, []string{"Bash"}) {
		t.Errorf("--allowedTools = %v, want the default [Bash]", got)
	}
	if got := flagValues(args, "--disallowedTools"); !reflect.DeepEqual(got, defaultDisallowedTools) {
		t.Errorf("--disallowedTools = %v, want the default git-write family %v", got, defaultDisallowedTools)
	}

	_, args = a.Command(RunRequest{
		Task: base.Task, Attempt: base.Attempt, Title: base.Title, Model: base.Model, PromptFile: base.PromptFile,
		AllowedTools:    []string{"Bash(go:*)", "Edit"},
		DisallowedTools: []string{"Bash(git commit:*)"},
	})
	if got := flagValues(args, "--allowedTools"); !reflect.DeepEqual(got, []string{"Bash(go:*)", "Edit"}) {
		t.Errorf("--allowedTools = %v, want the explicit list, not the default", got)
	}
	if got := flagValues(args, "--disallowedTools"); !reflect.DeepEqual(got, []string{"Bash(git commit:*)"}) {
		t.Errorf("--disallowedTools = %v, want the explicit list, not the default", got)
	}

	_, args = a.Command(base)
	if got := flagValues(args, "--allowedTools"); got != nil {
		t.Errorf("empty allowed list appended %v, want no --allowedTools", got)
	}
	if got := flagValues(args, "--disallowedTools"); got != nil {
		t.Errorf("empty disallowed list appended %v, want no --disallowedTools", got)
	}
}

// TestClaudeStrictMCP checks every claude dispatch passes --strict-mcp-config
// with an explicit empty --mcp-config by default, and a worker's MCP JSON when
// its config sets one (issue #425), fresh and resumed alike.
func TestClaudeStrictMCP(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	briefPath := filepath.Join(t.TempDir(), "brief.txt")
	hasFlag := func(args []string, flag string) bool {
		for _, s := range args {
			if s == flag {
				return true
			}
		}
		return false
	}
	for _, resume := range []bool{false, true} {
		base := RunRequest{Task: "T1", Attempt: "r1", Model: "m1", PromptFile: briefPath, Resume: resume, Session: "ses_1",
			AllowedTools: (Worker{}).allowedTools(), DisallowedTools: (Worker{}).disallowedTools()}
		_, args := a.Command(base)
		if !hasFlag(args, "--strict-mcp-config") {
			t.Errorf("resume=%v: args lack --strict-mcp-config: %v", resume, args)
		}
		if got := flagValues(args, "--mcp-config"); !reflect.DeepEqual(got, []string{`{"mcpServers":{}}`}) {
			t.Errorf("resume=%v: default --mcp-config = %v, want the empty set", resume, got)
		}
		if got := flagValues(args, "--disallowedTools"); !reflect.DeepEqual(got, defaultDisallowedTools) {
			t.Errorf("resume=%v: --disallowedTools = %v, the MCP flags must not join the list", resume, got)
		}

		w := Worker{MCP: json.RawMessage(`{"mcpServers": {"fs": {"command": "mcp-fs"}}}`)}
		base.MCPConfig = w.mcpConfig()
		_, args = a.Command(base)
		if !hasFlag(args, "--strict-mcp-config") {
			t.Errorf("resume=%v: opted-in args lack --strict-mcp-config: %v", resume, args)
		}
		if got := flagValues(args, "--mcp-config"); !reflect.DeepEqual(got, []string{`{"mcpServers":{"fs":{"command":"mcp-fs"}}}`}) {
			t.Errorf("resume=%v: opted-in --mcp-config = %v, want the worker's JSON", resume, got)
		}
	}

	// The review agent sets no MCPConfig: it inherits the empty set.
	_, args := a.Command(RunRequest{Task: "T1", Attempt: "r1", Model: "m1", PromptFile: briefPath, NoWorkerRules: true})
	if !hasFlag(args, "--strict-mcp-config") || !reflect.DeepEqual(flagValues(args, "--mcp-config"), []string{emptyMCPConfig}) {
		t.Errorf("non-worker dispatch args = %v, want --strict-mcp-config and the empty --mcp-config", args)
	}
}

// TestOpenCodeCommandUnchangedByToolPolicy checks the opencode adapter's argv
// ignores the tool lists entirely: the same RunRequest that gives a claude
// dispatch its --allowedTools/--disallowedTools leaves the opencode dispatch
// exactly as it was (issue #192).
func TestOpenCodeCommandUnchangedByToolPolicy(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("opencode")
	briefPath := filepath.Join(t.TempDir(), "brief.txt")
	bin, args := a.Command(RunRequest{
		Task: "T1", Attempt: "r1", Title: "T1-r1", Model: "m1", PromptFile: briefPath,
		AllowedTools: (Worker{}).allowedTools(), DisallowedTools: (Worker{}).disallowedTools(),
	})
	if bin != "opencode" {
		t.Errorf("bin = %q, want opencode", bin)
	}
	want := []string{"run", "--pure", "-m", "m1", "--auto", "--format", "json", "--title", "T1-r1", freshMessage, "--file", briefPath}
	if !reflect.DeepEqual(args, want) {
		t.Errorf("opencode args changed by the tool policy:\n got %v\nwant %v", args, want)
	}
}

// TestClaudeCommandIncrement checks that a dispatch with Increment > 0
// leads the prompt with freshMessage plus the increment instruction (issue #83).
func TestClaudeCommandIncrement(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	briefPath := filepath.Join(t.TempDir(), "brief.txt")
	if err := os.WriteFile(briefPath, []byte("do the thing"), 0o644); err != nil {
		t.Fatalf("write brief: %v", err)
	}
	req := RunRequest{Task: "T1", Attempt: "r1", Model: "claude-sonnet-5", PromptFile: briefPath, Increment: 2}
	if bin, _ := a.Command(req); bin != "claude" {
		t.Errorf("bin = %q, want claude", bin)
	}
	want := freshMessage + " Do increment 2 only, then report and STOP.\ndo the thing"
	if got := claudeStdin(t, a, req); got != want {
		t.Errorf("stdin = %q, want %q", got, want)
	}
}

// TestOpencodeCommandIncrement checks that a dispatch with Increment > 0
// leads the prompt with freshMessage plus the increment instruction (issue #83).
func TestOpencodeCommandIncrement(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("opencode")
	briefPath := filepath.Join(t.TempDir(), "brief.txt")
	bin, args := a.Command(RunRequest{
		Task: "T1", Attempt: "r1", Title: "T1-r1", Model: "m1", PromptFile: briefPath, Increment: 3,
	})
	if bin != "opencode" {
		t.Errorf("bin = %q, want opencode", bin)
	}
	want := freshMessage + " Do increment 3 only, then report and STOP."
	found := false
	for _, arg := range args {
		if arg == want {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("args = %v, want to contain %q", args, want)
	}
}

// TestFreshPromptNoIncrement checks that freshPrompt with no increment returns freshMessage.
func TestFreshPromptNoIncrement(t *testing.T) {
	t.Parallel()
	result := freshPrompt(RunRequest{})
	if result != freshMessage {
		t.Errorf("freshPrompt(empty request) = %q, want %q", result, freshMessage)
	}
}

// TestParseCommands: a shell tool call yields its command on every adapter
// (issue #365); a non-shell tool yields none.
func TestParseCommands(t *testing.T) {
	t.Parallel()
	cases := []struct {
		adapter, line, want string
	}{
		{"claude", `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"go build ./..."}}]}}`, "go build ./..."},
		{"claude", `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"a.go"}}]}}`, ""},
		{"opencode", `{"type":"tool_use","sessionID":"s","part":{"type":"tool_use","tool":"bash","state":{"input":{"command":"go vet ./..."}}}}`, "go vet ./..."},
		{"opencode", `{"type":"tool_use","sessionID":"s","part":{"type":"tool_use","tool":"read","state":{"input":{"filePath":"a.go"}}}}`, ""},
		{"codex", `{"type":"item.completed","item":{"id":"i","type":"command_execution","command":"bash -lc 'go test ./...'","exit_code":0,"status":"completed"}}`, "bash -lc 'go test ./...'"},
	}
	for _, c := range cases {
		a, err := AdapterFor(c.adapter)
		if err != nil {
			t.Fatal(err)
		}
		obs, ok := a.Parse([]byte(c.line))
		if !ok || obs.Kind != "tool" || obs.Command != c.want {
			t.Errorf("%s Parse(%s) = %+v, %v; want tool with Command %q", c.adapter, c.line, obs, ok, c.want)
		}
	}
}

// TestClaudeRateLimitEvent parses testdata/claude-ratelimit-event.jsonl:
// every rate_limit_event line is a "rate_limit" observation carrying the
// utilization, the exact reset, the status and the window; a malformed line
// is false (issue #417).
func TestClaudeRateLimitEvent(t *testing.T) {
	t.Parallel()
	lines := fixtureLines("claude-ratelimit-event.jsonl", t)
	want := []struct {
		util   float64
		reset  int64
		status string
		window string
	}{
		{0.91, 1790304000, "allowed_warning", "five_hour"},
		{0.96, 1790304000, "allowed_warning", "five_hour"},
		{0.12, 1790322000, "allowed", "seven_day"},
	}
	if len(lines) != len(want) {
		t.Fatalf("fixture has %d lines, want %d", len(lines), len(want))
	}
	a := claudeAdapter{}
	for i, line := range lines {
		obs, ok := a.Parse([]byte(line))
		w := want[i]
		if !ok || obs.Kind != "rate_limit" || obs.Utilization != w.util || !obs.ResetsAt.Equal(time.Unix(w.reset, 0)) ||
			obs.LimitStatus != w.status || obs.LimitWindow != w.window {
			t.Errorf("line %d: Parse = %+v, %v; want rate_limit %+v", i+1, obs, ok, w)
		}
		if obs.Session == "" {
			t.Errorf("line %d: session not read", i+1)
		}
	}
	for _, bad := range []string{
		`{"type":"rate_limit_event"}`,
		`{"type":"rate_limit_event","rate_limit_info":"oops"}`,
		`{"type":"rate_limit_event","rate_limit_info":{"resetsAt":1790304000}}`,
		`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":-1}}`,
		`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","utilization":1.5}}`,
		`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","utilization":"high"}}`,
		`{"type":"rate_limit_event",`,
	} {
		if obs, ok := a.Parse([]byte(bad)); ok {
			t.Errorf("Parse(%s) = %+v, true; want false", bad, obs)
		}
	}
}

// TestClaudeToolNameMultiEdit checks MultiEdit and NotebookEdit tool_use
// lines are edit observations with their target paths, so wrote sees them
// (issue #463).
func TestClaudeToolNameMultiEdit(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	for _, tc := range []struct{ line, path string }{
		{`{"type":"assistant","session_id":"s","message":{"content":[{"type":"tool_use","name":"MultiEdit","input":{"file_path":"internal/a.go","edits":[{"old_string":"x","new_string":"y"}]}}]}}`, "internal/a.go"},
		{`{"type":"assistant","session_id":"s","message":{"content":[{"type":"tool_use","name":"NotebookEdit","input":{"notebook_path":"nb/b.ipynb","new_source":"print(1)"}}]}}`, "nb/b.ipynb"},
	} {
		obs, ok := a.Parse([]byte(tc.line))
		if !ok || obs.Kind != "tool" || obs.Tool != "edit" || obs.Path != tc.path {
			t.Errorf("Parse(%s) = %+v, %v, want tool edit with path %q", tc.line, obs, ok, tc.path)
		}
	}
}

// TestPermissionModeCommand checks the claude dispatch's --permission-mode
// comes from the request, acceptEdits when empty, and that --disallowedTools
// is still passed under bypassPermissions (issue #526).
func TestPermissionModeCommand(t *testing.T) {
	t.Parallel()
	req := RunRequest{Task: "T1", Model: "m", DisallowedTools: (Worker{}).disallowedTools()}
	_, args := claudeAdapter{}.Command(req)
	if got := flagValues(args, "--permission-mode"); !reflect.DeepEqual(got, []string{"acceptEdits"}) {
		t.Errorf("empty mode: --permission-mode = %v, want [acceptEdits]", got)
	}
	req.PermissionMode = "bypassPermissions"
	_, args = claudeAdapter{}.Command(req)
	if got := flagValues(args, "--permission-mode"); !reflect.DeepEqual(got, []string{"bypassPermissions"}) {
		t.Errorf("bypass: --permission-mode = %v, want [bypassPermissions]", got)
	}
	if got := flagValues(args, "--disallowedTools"); !reflect.DeepEqual(got, defaultDisallowedTools) {
		t.Errorf("bypass: --disallowedTools = %v, want the git-write family %v", got, defaultDisallowedTools)
	}
}

// TestClaudeMaxTurns checks the claude dispatch's --max-turns comes from the
// request, 200 when it is 0, with exactly one --max-turns (issue #459).
func TestClaudeMaxTurns(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		turns int
		want  string
	}{{0, "200"}, {450, "450"}} {
		_, args := claudeAdapter{}.Command(RunRequest{Task: "T1", Model: "m", MaxTurns: tc.turns})
		n, at := 0, -1
		for i, a := range args {
			if a == "--max-turns" {
				n, at = n+1, i
			}
		}
		if n != 1 {
			t.Errorf("MaxTurns %d: %d --max-turns flags in %v, want exactly 1", tc.turns, n, args)
			continue
		}
		if at+1 >= len(args) || args[at+1] != tc.want {
			t.Errorf("MaxTurns %d: args %v, want --max-turns %s adjacent", tc.turns, args, tc.want)
		}
	}
}

// TestClaudeMaxBudget checks the claude dispatch passes --max-budget-usd with
// the request's remaining unit budget, four decimals, only when it is > 0
// (issue #459).
func TestClaudeMaxBudget(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		budget float64
		want   string
	}{{0, ""}, {-1, ""}, {1.5, "1.5000"}, {0.12345, "0.1235"}} {
		_, args := claudeAdapter{}.Command(RunRequest{Task: "T1", Model: "m", MaxBudgetUSD: tc.budget})
		n, at := 0, -1
		for i, a := range args {
			if a == "--max-budget-usd" {
				n, at = n+1, i
			}
		}
		if tc.want == "" {
			if n != 0 {
				t.Errorf("MaxBudgetUSD %v: args %v carry --max-budget-usd, want none", tc.budget, args)
			}
			continue
		}
		if n != 1 || at+1 >= len(args) || args[at+1] != tc.want {
			t.Errorf("MaxBudgetUSD %v: args %v, want exactly one --max-budget-usd %s", tc.budget, args, tc.want)
		}
	}
}

// TestClaudeCommandEffort checks a claude dispatch passes the worker's variant
// as --effort, and passes no --effort when the variant is empty.
func TestClaudeCommandEffort(t *testing.T) {
	t.Parallel()
	_, args := claudeAdapter{}.Command(RunRequest{Task: "T1", Model: "m", Variant: "medium"})
	at := slices.Index(args, "--effort")
	if at < 0 || at+1 >= len(args) || args[at+1] != "medium" {
		t.Errorf("Variant medium: args %v, want --effort medium adjacent", args)
	}
	_, args = claudeAdapter{}.Command(RunRequest{Task: "T1", Model: "m"})
	if slices.Contains(args, "--effort") {
		t.Errorf("no Variant: args %v carry --effort, want none", args)
	}
}

// TestClaudeBudgetResultCapped checks claude's max-budget result line (the
// shape claude 2.1.281 prints) parses to a step with reason capped, never
// error or rate-limited, keeping its session cost (issue #459).
func TestClaudeBudgetResultCapped(t *testing.T) {
	t.Parallel()
	if got := claudeReason("", "error_max_budget_usd", true); got != "capped" {
		t.Errorf("claudeReason(budget subtype, is_error) = %q, want capped", got)
	}
	if got := claudeReason("", "error_during_execution", true); got != "error" {
		t.Errorf("claudeReason(other error subtype) = %q, want error", got)
	}
	line := `{"type":"result","subtype":"error_max_budget_usd","is_error":true,"total_cost_usd":0.5123,"errors":["Reached maximum budget ($0.5)"]}`
	obs, ok := claudeAdapter{}.Parse([]byte(line))
	if !ok || obs.Kind != "step" || obs.Reason != "capped" {
		t.Fatalf("Parse(budget result) = %+v, %v; want a step with reason capped", obs, ok)
	}
	if obs.Cost != 0.5123 {
		t.Errorf("Parse(budget result).Cost = %v, want 0.5123", obs.Cost)
	}
}

// TestClaudeLiveDenialFixture parses testdata/claude-denied-live.jsonl, a
// HAND-BUILT fixture: only the user tool_result line reporting "requested
// permissions to use WebSearch" is a live denial, naming WebSearch and the
// denied call; no other line carries one (issue #526).
func TestClaudeLiveDenialFixture(t *testing.T) {
	t.Parallel()
	a, _ := AdapterFor("claude")
	lines := fixtureLines("claude-denied-live.jsonl", t)
	if len(lines) != 5 {
		t.Fatalf("claude-denied-live.jsonl has %d lines, want 5", len(lines))
	}
	for i, l := range lines {
		var m map[string]json.RawMessage
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("line %d: %v", i, err)
		}
		id, tool, ok := claudeLiveDenial(m)
		obs, _ := a.Parse([]byte(l))
		if i == 2 {
			if !ok || tool != "WebSearch" || id != "toolu_ws1" {
				t.Errorf("denial line: claudeLiveDenial = %q, %q, %v, want toolu_ws1, WebSearch, true", id, tool, ok)
			}
			if obs.Kind != "tool_result" || obs.Denied != "WebSearch" {
				t.Errorf("denial line: Parse = %+v, want tool_result Denied WebSearch", obs)
			}
			continue
		}
		if ok || obs.Denied != "" {
			t.Errorf("line %d: live denial %q/%q, want none", i, tool, obs.Denied)
		}
	}
}
