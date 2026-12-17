package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

func TestSplitArgs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want []string
	}{
		{"status", []string{"status"}},
		{"  log --task a   --kind planned ", []string{"log", "--task", "a", "--kind", "planned"}},
		{`inspect a --note "two words"`, []string{"inspect", "a", "--note", "two words"}},
		{`x 'it''s' y`, []string{"x", "its", "y"}},
		{`a\ b c`, []string{"a b", "c"}},
		{`--note ""`, []string{"--note", ""}},
		{"", nil},
	}
	for _, c := range cases {
		got, err := SplitArgs(c.in)
		if err != nil {
			t.Fatalf("SplitArgs(%q): %v", c.in, err)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("SplitArgs(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	for _, bad := range []string{`"open`, `x\`} {
		if _, err := SplitArgs(bad); err == nil {
			t.Errorf("SplitArgs(%q): want an error", bad)
		}
	}
}

// ledgerDir is a temp directory with an empty .flywheel ledger.
func ledgerDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".flywheel", "runs"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// fakeFlywheel builds a tiny program standing in for flywheel (and claude). When a file
// named canned/<first argument> sits next to it, it prints that file; otherwise it prints
// its arguments and working directory, and exits with N when its first argument is
// "exit=N". The canned outputs are written before the build, so each test has its own.
func fakeFlywheel(t *testing.T, canned map[string]string) string {
	t.Helper()
	built := buildFake(t)
	dir := t.TempDir()
	write := func(p string, b []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// A hard link, not a copy: a copy keeps a write handle open while a parallel
	// test forks, and on Linux the child inherits it until its exec, so running
	// the copy fails with "text file busy" (ETXTBSY). The fallback copy is
	// written under another name and renamed, so the path that runs never had
	// a write handle.
	bin := filepath.Join(dir, filepath.Base(built))
	if err := os.Link(built, bin); err != nil {
		exe, err := os.ReadFile(built)
		if err != nil {
			t.Fatal(err)
		}
		write(bin+".tmp", exe)
		if err := os.Rename(bin+".tmp", bin); err != nil {
			t.Fatal(err)
		}
	}
	for name, out := range canned {
		write(filepath.Join(dir, "canned", name), []byte(out))
	}
	return bin
}

// The fake is compiled once per test binary (one go build, not one per parallel test:
// the host runs out of memory otherwise) and copied next to each test's canned outputs.
var (
	fakeOnce sync.Once
	fakeBin  string
	fakeErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if fakeBin != "" {
		os.RemoveAll(filepath.Dir(fakeBin))
	}
	os.Exit(code)
}

func buildFake(t *testing.T) string {
	t.Helper()
	fakeOnce.Do(func() { fakeBin, fakeErr = compileFake() })
	if fakeErr != nil {
		t.Fatal(fakeErr)
	}
	return fakeBin
}

func compileFake() (string, error) {
	src, err := os.MkdirTemp("", "fake-flywheel-")
	if err != nil {
		return "", err
	}
	prog := `package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func main() {
	if len(os.Args) > 1 {
		exe, _ := os.Executable()
		if b, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "canned", os.Args[1])); err == nil {
			os.Stdout.Write(b)
			return
		}
	}
	wd, _ := os.Getwd()
	fmt.Printf("args=%q wd=%s\n", os.Args[1:], wd)
	if len(os.Args) > 1 && strings.HasPrefix(os.Args[1], "exit=") {
		n, _ := strconv.Atoi(strings.TrimPrefix(os.Args[1], "exit="))
		os.Exit(n)
	}
}
`
	if err := os.WriteFile(filepath.Join(src, "main.go"), []byte(prog), 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(src, "go.mod"), []byte("module fake\n\ngo 1.27\n"), 0o644); err != nil {
		return "", err
	}
	bin := filepath.Join(src, "fake")
	if os.PathSeparator == '\\' {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = src
	if out, err := cmd.CombinedOutput(); err != nil {
		return bin, fmt.Errorf("build fake flywheel: %w\n%s", err, out)
	}
	return bin, nil
}

func TestRunRunsFlywheelInTheLedgerDir(t *testing.T) {
	t.Parallel()
	dir := ledgerDir(t)
	a := NewApp(dir, fakeFlywheel(t, nil), time.Now)

	r, err := a.Run(`flywheel inspect demo --note "looks good"`)
	if err != nil {
		t.Fatal(err)
	}
	if r.Code != 0 || !strings.Contains(r.Output, `args=["inspect" "demo" "--note" "looks good"]`) {
		t.Errorf("result %+v", r)
	}
	if !strings.Contains(r.Output, "wd="+dir) {
		t.Errorf("output %q: want it run in %s", r.Output, dir)
	}
	if r.Argv[0] != "flywheel" || r.Argv[1] != "inspect" {
		t.Errorf("argv %q", r.Argv)
	}

	r, err = a.Run("exit=6")
	if err != nil {
		t.Fatal(err)
	}
	if r.Code != 6 {
		t.Errorf("code %d, want 6", r.Code)
	}

	for _, refused := range []string{"", "flywheel", "shell", `status "open`} {
		if _, err := a.Run(refused); err == nil {
			t.Errorf("Run(%q): want an error", refused)
		}
	}
	if a.Stop() {
		t.Error("Stop with nothing running reported a command")
	}
}

const cannedState = `{
  "version": 2,
  "tasks": [
    {"id": "old-land", "status": "landed", "attempt": "r1", "model": "m-haiku", "verdict": "pass", "owns": ["a.go"], "updated_at": "2026-12-10T09:00:00Z"},
    {"id": "today-land", "status": "landed", "attempt": "r1", "model": "m-haiku", "verdict": "pass", "owns": ["b.go"], "updated_at": "2026-12-16T08:00:00Z"},
    {"id": "done-a", "status": "finished", "attempt": "r1", "model": "m-opus", "owns": [], "updated_at": "2026-12-16T09:00:00Z"},
    {"id": "done-b", "status": "passed", "attempt": "r2", "model": "m-haiku", "verdict": "pass", "updated_at": "2026-12-16T09:30:00Z"},
    {"id": "stuck", "status": "blocked", "attempt": "r1", "updated_at": "2026-12-15T09:00:00Z"},
    {"id": "busy", "status": "running", "attempt": "r1", "model": "m-haiku", "updated_at": "2026-12-16T09:45:00Z"},
    {"id": "fresh", "status": "planned", "updated_at": "2026-12-16T09:50:00Z"},
    {"id": "redo", "status": "needs-correction", "attempt": "r1", "updated_at": "2026-12-16T07:00:00Z"},
    {"id": "gone", "status": "withdrawn", "updated_at": "2026-12-16T06:00:00Z"}
  ]
}
`

const cannedConfig = `{"version":1,"workers":[{"name":"default","model":"m-opus"},{"name":"haiku","model":"m-haiku"},{"name":"haiku2","model":"m-haiku"}]}`

const cannedCost = `{"tasks":[{"id":"done-a","cost":0.25},{"id":"today-land","cost":0.5}]}`

func TestUnitsGroupsNewestFirst(t *testing.T) {
	t.Parallel()
	bin := fakeFlywheel(t, map[string]string{"state": cannedState, "config": cannedConfig, "cost": cannedCost})
	now := func() time.Time { return time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC) }
	a := NewApp(ledgerDir(t), bin, now)
	units, err := a.Units()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, u := range units {
		got = append(got, u.Group+":"+u.ID)
	}
	want := []string{
		"needs-you:done-b", "needs-you:done-a", "needs-you:stuck",
		"in-flight:fresh", "in-flight:busy",
		"in-review:redo",
		"landed-today:today-land",
		"earlier:gone", "earlier:old-land",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("units\n got %q\nwant %q", got, want)
	}
	byID := map[string]Unit{}
	for _, u := range units {
		byID[u.ID] = u
	}
	if u := byID["done-a"]; u.Worker != "default" || u.Cost != 0.25 || u.Owns == nil {
		t.Errorf("done-a %+v: want worker default, cost 0.25, owns non-nil", u)
	}
	if u := byID["today-land"]; u.Worker != "haiku" || u.Cost != 0.5 || u.Verdict != "pass" || u.UpdatedAt != "2026-12-16T08:00:00Z" {
		t.Errorf("today-land %+v", u)
	}
	names, err := a.Workers()
	if err != nil || !reflect.DeepEqual(names, []string{"default", "haiku", "haiku2"}) {
		t.Errorf("Workers = %q, %v", names, err)
	}
	if _, err := a.Unit("../x"); err == nil {
		t.Error("Unit(../x): want a refusal")
	}
}

func TestTurnsReadsCompleteLinesFromOffset(t *testing.T) {
	t.Parallel()
	dir := ledgerDir(t)
	a := NewApp(dir, "flywheel", time.Now)
	run := filepath.Join(dir, ".flywheel", "runs", "demo.r1.jsonl")

	page, err := a.Turns("demo", "r1", 0)
	if err != nil || len(page.Turns) != 0 || page.Offset != 0 || page.Turns == nil {
		t.Fatalf("missing file: %+v, %v", page, err)
	}

	first := `{"type":"assistant","timestamp":"2026-12-16T10:00:00Z","message":{"content":[{"type":"thinking","thinking":""},{"type":"thinking","thinking":"weigh it"},{"type":"text","text":"PLAN read a.go"},{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"go build ./..."}},{"type":"tool_use","id":"t2","name":"Read","input":{"file_path":"a.go"}}]}}` + "\n" +
		`{"type":"user","timestamp":"2026-12-16T10:00:01.5Z","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"build ok"}]}}` + "\n" +
		`{"type":"user","message":{"content":"a plain prompt"}}` + "\n" +
		`{"type":"step_start","part":{}}` + "\n" +
		`{"type":"text","timestamp":1789301013996,"part":{"text":"opencode says hi"}}` + "\n" +
		`{"type":"tool_use","timestamp":1789301346110,"part":{"tool":"read","callID":"c1","state":{"status":"error","input":{"filePath":"b.go"},"error":"File not found","time":{"start":1789301346092,"end":1789301346104}}}}` + "\n"
	partial := `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t2","is_error":true,"content":[{"type":"text","text":"no such file"},{"type":"image"}]}]}}`
	if err := os.WriteFile(run, []byte(first+partial), 0o644); err != nil {
		t.Fatal(err)
	}
	page, err = a.Turns("demo", "r1", 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []Turn{
		{Kind: "thinking", Text: "weigh it"},
		{Kind: "text", Text: "PLAN read a.go"},
		{Kind: "tool", Tool: "Bash", ID: "t1", Detail: "go build ./...", Input: "{\n  \"command\": \"go build ./...\"\n}", Output: "build ok", StartedAt: "2026-12-16T10:00:00Z", Millis: 1500},
		{Kind: "tool", Tool: "Read", ID: "t2", Detail: "a.go", Input: "{\n  \"file_path\": \"a.go\"\n}", StartedAt: "2026-12-16T10:00:00Z"},
		{Kind: "text", Text: "opencode says hi"},
		{Kind: "tool", Tool: "read", ID: "c1", Detail: "b.go", Input: "{\n  \"filePath\": \"b.go\"\n}", Output: "File not found", IsError: true,
			StartedAt: time.UnixMilli(1789301346092).UTC().Format(time.RFC3339Nano), Millis: 12},
	}
	if !reflect.DeepEqual(page.Turns, want) || page.Offset != int64(len(first)) {
		t.Fatalf("first page\n got %+v (offset %d)\nwant %+v at %d", page.Turns, page.Offset, want, len(first))
	}

	rest := partial + "\n" +
		`{"type":"step_finish","part":{"reason":"stop","cost":0.5}}` + "\n" +
		`{"type":"result","subtype":"success","result":"all done","stop_reason":"end_turn","num_turns":3,"total_cost_usd":0.25}` + "\n"
	if err := os.WriteFile(run, []byte(first+rest), 0o644); err != nil {
		t.Fatal(err)
	}
	page, err = a.Turns("demo", "r1", page.Offset)
	if err != nil {
		t.Fatal(err)
	}
	want = []Turn{
		{Kind: "result", ID: "t2", Output: "no such file\n[image]", IsError: true},
		{Kind: "finish", Text: "stop", Detail: "$0.5000"},
		{Kind: "finish", Text: "all done", Detail: "end_turn, 3 turns, $0.2500"},
	}
	if !reflect.DeepEqual(page.Turns, want) || page.Offset != int64(len(first+rest)) {
		t.Fatalf("second page\n got %+v (offset %d)\nwant %+v", page.Turns, page.Offset, want)
	}

	for _, bad := range [][2]string{{"../x", "r1"}, {"demo", "../../etc"}, {"a/b", "r1"}, {"demo", `r1\..\x`}, {"", "r1"}, {"..", "r1"}} {
		if _, err := a.Turns(bad[0], bad[1], 0); err == nil {
			t.Errorf("Turns(%q, %q): want a refusal", bad[0], bad[1])
		}
	}
}

func TestParseLeadReply(t *testing.T) {
	t.Parallel()
	in := "Two units will do it.\n\n```brief\nid: fix-land-warn\ntitle: Warn when land cleanup fails\nowns: cmd/flywheel/land_cmd.go\nneeds: none\ngate: go build ./...\ngate: go vet ./...\n\nMake land warn.\n```\n\nAnd a second:\n\n```brief\nid: docs-land\nowns: README.md\nneeds: fix-land-warn\ngate: go build ./...\n\n# Document the warning\nSay it.\n```\n\n```brief\nno id here\n```\n"
	r := ParseLeadReply(in)
	if len(r.Briefs) != 2 {
		t.Fatalf("briefs %+v, want two", r.Briefs)
	}
	b := r.Briefs[0]
	if b.ID != "fix-land-warn" || b.Title != "Warn when land cleanup fails" {
		t.Errorf("first brief %+v", b)
	}
	if b.Body != "title: Warn when land cleanup fails\nowns: cmd/flywheel/land_cmd.go\nneeds: none\ngate: go build ./...\ngate: go vet ./...\n\nMake land warn.\n" {
		t.Errorf("first body %q", b.Body)
	}
	if r.Briefs[1].ID != "docs-land" || r.Briefs[1].Title != "Document the warning" {
		t.Errorf("second brief %+v", r.Briefs[1])
	}
	if strings.Contains(r.Text, "owns:") || !strings.Contains(r.Text, "Two units will do it.") || !strings.Contains(r.Text, "no id here") {
		t.Errorf("text %q", r.Text)
	}
}

func TestAskParsesTheLeadReply(t *testing.T) {
	t.Parallel()
	reply := `{"type":"result","is_error":false,"result":"Sure.\n\n` + "```brief\\nid: one\\nowns: a.go\\nneeds: none\\ngate: go build ./...\\n\\nDo it.\\n```" + `"}`
	a := NewApp(ledgerDir(t), "flywheel", time.Now)
	a.claude = fakeFlywheel(t, map[string]string{"-p": reply})
	r, err := a.Ask("add a thing")
	if err != nil {
		t.Fatal(err)
	}
	if r.Text != "Sure." || len(r.Briefs) != 1 || r.Briefs[0].ID != "one" {
		t.Errorf("reply %+v", r)
	}
}

func TestApproveWritesTheBriefAndLogsThePlan(t *testing.T) {
	t.Parallel()
	dir := ledgerDir(t)
	a := NewApp(dir, fakeFlywheel(t, nil), time.Now)
	for _, bad := range []string{"", "Bad", "../x", "a/b", "a b", "-x", "a--b", strings.Repeat("a", 65)} {
		if _, err := a.Approve(bad, "owns: a.go\n"); err == nil {
			t.Errorf("Approve(%q): want a refusal", bad)
		}
	}
	if _, err := a.Approve("ok-id", "  "); err == nil {
		t.Error("Approve with an empty body: want a refusal")
	}
	r, err := a.Approve("ok-id", "owns: a.go\nneeds: none\ngate: go build ./...\n\nDo it.")
	if err != nil {
		t.Fatal(err)
	}
	want := `args=["log" "--task" "ok-id" "--kind" "planned" "--brief" ".flywheel/briefs/ok-id.txt" "--session" "desktop"]`
	if !strings.Contains(r.Output, want) {
		t.Errorf("output %q, want %s", r.Output, want)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".flywheel", "briefs", "ok-id.txt"))
	if err != nil || string(b) != "owns: a.go\nneeds: none\ngate: go build ./...\n\nDo it.\n" {
		t.Errorf("brief %q, %v", b, err)
	}
	if _, err := a.Approve("ok-id", "owns: b.go\n"); err == nil {
		t.Error("Approve over an existing brief: want a refusal")
	}
}

func TestActRunsTheFlywheelCommands(t *testing.T) {
	t.Parallel()
	a := NewApp(ledgerDir(t), fakeFlywheel(t, nil), time.Now)
	cases := []struct {
		action, arg, want string
	}{
		{"validate", "", `args=["validate" "demo"]`},
		{"accept", "", `args=["inspect" "demo" "--verdict" "pass" "--session" "desktop"]`},
		{"sendBack", "fix the test", `args=["inspect" "demo" "--verdict" "rework" "--note" "fix the test" "--session" "desktop"]`},
		{"land", "", `args=["land" "demo" "--merge"]`},
		{"land", "the signal is triaged", `args=["land" "demo" "--merge" "--allow-untriaged" "the signal is triaged"]`},
		{"triage", `{"signal":"permission-denied","severity":"P1","title":"git push denied","observed":"the worker ran git push","ask":"deny git push in the policy","scope":"flywheel","evidence":""}`, `args=["feedback" "add" "--task" "demo" "--severity" "P1" "--title" "git push denied" "--observed" "the worker ran git push" "--evidence" ".flywheel/events.jsonl" "--ask" "deny git push in the policy" "--signals" "permission-denied" "--scope" "flywheel"]`},
		{"triage", `{"signal":"no-plan","title":"skipped plan","observed":"no plan step","ask":"always plan first"}`, `args=["feedback" "add" "--task" "demo" "--severity" "P2" "--title" "skipped plan" "--observed" "no plan step" "--evidence" ".flywheel/events.jsonl" "--ask" "always plan first" "--signals" "no-plan" "--scope" "project"]`},
		{"diff", "", `args=["explain" "demo" "--diff"]`},
		{"evidence", ".flywheel/evidence/demo/r1/gate-1.log", `args=["explain" "demo" "--evidence" ".flywheel/evidence/demo/r1/gate-1.log"]`},
	}
	for _, c := range cases {
		r, err := a.Act(c.action, "demo", c.arg)
		if err != nil || !strings.Contains(r.Output, c.want) {
			t.Errorf("Act(%s) = %+v, %v; want %s", c.action, r, err, c.want)
		}
	}
	r, err := a.Act("dispatch", "demo", "haiku")
	a.async.Wait()
	if err != nil || r.Output != "started" || strings.Join(r.Argv, " ") != "flywheel run demo --worktree --worker haiku --session desktop" {
		t.Errorf("dispatch = %+v, %v", r, err)
	}
	for _, bad := range [][3]string{{"nope", "demo", ""}, {"accept", "../x", ""}, {"sendBack", "demo", " "}, {"dispatch", "demo", "a b"},
		{"triage", "demo", "not json"},
		{"triage", "demo", `{"signal":"x","severity":"P9","title":"t","observed":"o","ask":"a"}`},
		{"triage", "demo", `{"signal":"x","title":"","observed":"o","ask":"a"}`},
		{"triage", "demo", `{"signal":"","title":"t","observed":"o","ask":"a"}`},
		{"triage", "demo", `{"signal":"x","title":"t","observed":"","ask":"a"}`},
		{"triage", "demo", `{"signal":"x","title":"t","observed":"o","ask":""}`},
		{"triage", "demo", `{"signal":"x","title":"t","observed":"o","ask":"a","scope":"nasa"}`}} {
		if _, err := a.Act(bad[0], bad[1], bad[2]); err == nil {
			t.Errorf("Act(%q, %q, %q): want a refusal", bad[0], bad[1], bad[2])
		}
	}
}

func TestFindFlywheelPrefersExplicit(t *testing.T) {
	t.Parallel()
	got, err := FindFlywheel("/opt/fw")
	if err != nil || got != "/opt/fw" {
		t.Errorf("FindFlywheel = %q, %v", got, err)
	}
}

func TestToolIOIsCapped(t *testing.T) {
	t.Parallel()
	big := strings.Repeat("é", ioCap) // two bytes a rune: the cap falls inside the string
	line := `{"type":"tool_use","part":{"tool":"bash","callID":"c9","state":{"status":"completed","input":{"command":"x"},"output":"` + big + `"}}}`
	b := newPageBuilder()
	b.add([]byte(line))
	if len(b.turns) != 1 {
		t.Fatalf("turns %d, want 1", len(b.turns))
	}
	tr := b.turns[0]
	if !tr.Truncated || len(tr.Output) > ioCap || !strings.HasPrefix(big, tr.Output) || !utf8.ValidString(tr.Output) {
		t.Errorf("output of %d bytes, truncated %v: want at most %d valid bytes", len(tr.Output), tr.Truncated, ioCap)
	}
}

func TestSendBackThenDispatchResumesWithTheNote(t *testing.T) {
	t.Parallel()
	dir := ledgerDir(t)
	state := `{"tasks":[{"id":"demo","status":"needs-correction","verdict":"rework","session":"ses_1"},{"id":"fresh","status":"needs-correction","verdict":"rework"}]}`
	a := NewApp(dir, fakeFlywheel(t, map[string]string{"state": state}), time.Now)
	if _, err := a.Act("sendBack", "demo", "rename the flag"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".flywheel", "briefs", "demo.delta.txt"))
	if err != nil || !strings.Contains(string(b), "rename the flag") || !strings.Contains(string(b), ".flywheel/briefs/demo.txt") {
		t.Fatalf("delta = %q, %v", b, err)
	}
	r, err := a.Act("dispatch", "demo", "")
	a.async.Wait()
	if err != nil || strings.Join(r.Argv, " ") != "flywheel run demo --resume --delta .flywheel/briefs/demo.delta.txt --session desktop" {
		t.Errorf("dispatch with a session = %+v, %v", r, err)
	}
	if _, err := a.Act("sendBack", "fresh", "start again"); err != nil {
		t.Fatal(err)
	}
	r, err = a.Act("dispatch", "fresh", "deepseek")
	a.async.Wait()
	if err != nil || strings.Join(r.Argv, " ") != "flywheel run fresh --delta .flywheel/briefs/fresh.delta.txt --worktree --worker deepseek --session desktop" {
		t.Errorf("dispatch without a session = %+v, %v", r, err)
	}
}
