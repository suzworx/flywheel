package flywheel

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// initFactoryRepo is a temp git repository on branch main, with one commit
// holding .github/workflows/ci.yml, where init has written the config. The
// default worker runs a cheap model, so the build and test roles are set.
func initFactoryRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitRun := func(args ...string) {
		t.Helper()
		full := append([]string{"-C", dir, "-c", "core.autocrlf=false"}, args...)
		if out, err := exec.Command("git", full...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	gitRun("init", "-q", "-b", "main")
	wf := filepath.Join(dir, ".github", "workflows", "ci.yml")
	if err := os.MkdirAll(filepath.Dir(wf), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wf, []byte("name: ci\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun("add", ".")
	gitRun("-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-q", "-m", "init")
	if _, _, err := InitSeeded(dir, false, "haiku-5-5", "", false); err != nil {
		t.Fatalf("InitSeeded: %v", err)
	}
	return dir
}

// factoryResults maps each step name of setup to its result.
func factoryResults(setup FactorySetup) map[string]string {
	got := make(map[string]string, len(setup.Steps))
	for _, s := range setup.Steps {
		got[s.Name] = s.Result
	}
	return got
}

// readFactoryFiles returns the contents of each dir-relative path.
func readFactoryFiles(t *testing.T, dir string, rels ...string) map[string]string {
	t.Helper()
	files := make(map[string]string, len(rels))
	for _, rel := range rels {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		files[rel] = string(b)
	}
	return files
}

// TestInitFactory checks a first InitFactory sets every item of the factory,
// writes the profile and both templates, and names the next commands.
func TestInitFactory(t *testing.T) {
	t.Parallel()
	dir := initFactoryRepo(t)
	setup, err := InitFactory(dir, false)
	if err != nil {
		t.Fatalf("InitFactory: %v", err)
	}
	want := map[string]string{"workshops": "set", "budgets": "kept", "integration.branch": "set", "roles": "set", "deliver": "set", "templates": "written", "scaffold": "written", "profile": "written", "baseline": "written"}
	got := factoryResults(setup)
	for name, result := range want {
		if got[name] != result {
			t.Errorf("step %s = %q, want %q (steps %+v)", name, got[name], result, setup.Steps)
		}
	}
	if len(setup.Next) == 0 {
		t.Error("InitFactory returned no next steps")
	}

	cfg, exists, err := LoadConfig(dir)
	if err != nil || !exists {
		t.Fatalf("LoadConfig = %v (exists %v)", err, exists)
	}
	wantNames := []string{"intake", "planning", "design", "test", "build", "qc", "delivery"}
	if names := cfg.WorkshopNames(); !slices.Equal(names, wantNames) {
		t.Errorf("workshops = %v, want %v", names, wantNames)
	}
	if cfg.Integration == nil || cfg.Integration.Branch != "main" {
		t.Errorf("integration.branch = %+v, want main", cfg.Integration)
	}
	worker := cfg.DefaultWorker().Name
	if cfg.Roles["build"] != worker || cfg.Roles["test"] != worker {
		t.Errorf("roles = %v, want build and test on %s", cfg.Roles, worker)
	}
	if cfg.Deliver == nil || cfg.Deliver.CIWorkflow != "ci.yml" {
		t.Errorf("deliver = %+v, want ci_workflow ci.yml", cfg.Deliver)
	}

	files := readFactoryFiles(t, dir, ".flywheel/toolroom/profile.json", ".flywheel/templates/test.txt", ".flywheel/templates/build.txt")
	if !strings.Contains(files[".flywheel/templates/test.txt"], "kind: test") {
		t.Errorf("test.txt lacks kind: test:\n%s", files[".flywheel/templates/test.txt"])
	}
	if !strings.Contains(files[".flywheel/templates/build.txt"], "workshop: build") {
		t.Errorf("build.txt lacks workshop: build:\n%s", files[".flywheel/templates/build.txt"])
	}
}

// TestInitFactoryWorkshopBudgets checks the default workshops fill the
// 15-minute takt, each with its drafter and decider and no exit check.
func TestInitFactoryWorkshopBudgets(t *testing.T) {
	t.Parallel()
	ws := DefaultWorkshops()
	if len(ws) != 7 {
		t.Fatalf("DefaultWorkshops has %d workshops, want 7", len(ws))
	}
	var total time.Duration
	for _, w := range ws {
		total += w.BudgetDuration()
		if w.Drafts == "" || w.Decides == "" {
			t.Errorf("workshop %s lacks a drafter or decider: %+v", w.Name, w)
		}
		if len(w.Exit) != 0 {
			t.Errorf("workshop %s has exit checks %v; the project adds its own", w.Name, w.Exit)
		}
	}
	if total != 15*time.Minute {
		t.Errorf("budgets sum to %s, want 15m", total)
	}
}

// TestInitFactoryIdempotent checks a second run keeps every config item and
// leaves the config and the templates byte-identical (the profile is derived
// and rewritten to the same bytes).
func TestInitFactoryIdempotent(t *testing.T) {
	t.Parallel()
	dir := initFactoryRepo(t)
	if _, err := InitFactory(dir, false); err != nil {
		t.Fatalf("first InitFactory: %v", err)
	}
	rels := []string{".flywheel/config.json", ".flywheel/toolroom/profile.json", ".flywheel/templates/test.txt", ".flywheel/templates/build.txt"}
	before := readFactoryFiles(t, dir, rels...)

	setup, err := InitFactory(dir, false)
	if err != nil {
		t.Fatalf("second InitFactory: %v", err)
	}
	want := map[string]string{"workshops": "kept", "integration.branch": "kept", "roles": "kept", "deliver": "kept", "profile": "written", "templates": "kept"}
	got := factoryResults(setup)
	for name, result := range want {
		if got[name] != result {
			t.Errorf("second run step %s = %q, want %q", name, got[name], result)
		}
	}
	after := readFactoryFiles(t, dir, rels...)
	for _, rel := range rels {
		if before[rel] != after[rel] {
			t.Errorf("%s changed on the second run:\nbefore:\n%s\nafter:\n%s", rel, before[rel], after[rel])
		}
	}
}

// TestInitFactoryKeepsUserTemplate checks a user-edited template survives a
// run without force and is replaced with force.
func TestInitFactoryKeepsUserTemplate(t *testing.T) {
	t.Parallel()
	dir := initFactoryRepo(t)
	if _, err := InitFactory(dir, false); err != nil {
		t.Fatalf("InitFactory: %v", err)
	}
	const rel = ".flywheel/templates/test.txt"
	custom := "my own test brief\n"
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(rel)), []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}

	setup, err := InitFactory(dir, false)
	if err != nil {
		t.Fatalf("InitFactory: %v", err)
	}
	if got := factoryResults(setup)["templates"]; got != "kept" {
		t.Errorf("templates without force = %q, want kept", got)
	}
	if got := readFactoryFiles(t, dir, rel)[rel]; got != custom {
		t.Errorf("user template changed without force:\n%s", got)
	}

	setup, err = InitFactory(dir, true)
	if err != nil {
		t.Fatalf("InitFactory force: %v", err)
	}
	if got := factoryResults(setup)["templates"]; got != "written" {
		t.Errorf("templates with force = %q, want written", got)
	}
	if got := readFactoryFiles(t, dir, rel)[rel]; !strings.Contains(got, "kind: test") {
		t.Errorf("template not replaced with force:\n%s", got)
	}
}

// TestInitFactoryKeepsWorkshops checks an existing workshops section is kept
// without force and replaced with the defaults with force.
func TestInitFactoryKeepsWorkshops(t *testing.T) {
	t.Parallel()
	dir := initFactoryRepo(t)
	cfg, _, err := LoadConfig(dir)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	cfg.Workshops = []Workshop{{Name: "only", Budget: "3m"}}
	if err := WriteConfig(dir, cfg); err != nil {
		t.Fatalf("WriteConfig: %v", err)
	}

	setup, err := InitFactory(dir, false)
	if err != nil {
		t.Fatalf("InitFactory: %v", err)
	}
	if got := factoryResults(setup)["workshops"]; got != "kept" {
		t.Errorf("workshops without force = %q, want kept", got)
	}
	if cfg, _, _ = LoadConfig(dir); !slices.Equal(cfg.WorkshopNames(), []string{"only"}) {
		t.Errorf("workshops without force = %v, want [only]", cfg.WorkshopNames())
	}

	setup, err = InitFactory(dir, true)
	if err != nil {
		t.Fatalf("InitFactory force: %v", err)
	}
	if got := factoryResults(setup)["workshops"]; got != "set" {
		t.Errorf("workshops with force = %q, want set", got)
	}
	if cfg, _, _ = LoadConfig(dir); len(cfg.Workshops) != 7 {
		t.Errorf("workshops with force = %v, want the 7 defaults", cfg.WorkshopNames())
	}
}

// TestInitFactoryExpensiveDefaultWorker checks roles are not set on an
// expensive default worker, and the step says how to fix it.
func TestInitFactoryExpensiveDefaultWorker(t *testing.T) {
	t.Parallel()
	dir := initFactoryRepo(t)
	cfg, _, err := LoadConfig(dir)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	cfg.Workers[0].Model = "claude-opus-5-5"
	if err := WriteConfig(dir, cfg); err != nil {
		t.Fatalf("WriteConfig: %v", err)
	}

	setup, err := InitFactory(dir, false)
	if err != nil {
		t.Fatalf("InitFactory: %v", err)
	}
	var detail string
	for _, s := range setup.Steps {
		if s.Name == "roles" {
			detail = s.Result + ": " + s.Detail
		}
	}
	if !strings.HasPrefix(detail, "kept: default worker ") || !strings.Contains(detail, "runs an expensive model; map roles.build to a cheap worker") {
		t.Errorf("roles step = %q, want the expensive-model refusal", detail)
	}
	if cfg, _, _ = LoadConfig(dir); cfg.Roles["build"] != "" || cfg.Roles["test"] != "" {
		t.Errorf("roles set on an expensive worker: %v", cfg.Roles)
	}
}

// TestInitFactoryNeedsConfig checks InitFactory refuses a directory without
// a config, since init writes it first.
func TestInitFactoryNeedsConfig(t *testing.T) {
	t.Parallel()
	_, err := InitFactory(t.TempDir(), false)
	if err == nil || !strings.Contains(err.Error(), "config.json") {
		t.Fatalf("InitFactory without a config = %v, want an error naming config.json", err)
	}
}

// TestInitFactoryScaffolds checks a first run writes an agent per default
// workshop, the project-context skill and the retro baseline, and that a
// second run keeps them all, an edited agent included even with force.
func TestInitFactoryScaffolds(t *testing.T) {
	t.Parallel()
	dir := initFactoryRepo(t)
	if _, err := InitFactory(dir, false); err != nil {
		t.Fatalf("InitFactory: %v", err)
	}
	var rels []string
	for _, w := range DefaultWorkshops() {
		rels = append(rels, ".claude/agents/"+w.Name+"-agent.md")
	}
	rels = append(rels, ".claude/skills/project-context/SKILL.md", ".flywheel/retro/baseline.json")
	readFactoryFiles(t, dir, rels...)

	const edited = ".claude/agents/build-agent.md"
	custom := "my own build agent\n"
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(edited)), []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	setup, err := InitFactory(dir, true)
	if err != nil {
		t.Fatalf("second InitFactory: %v", err)
	}
	for _, s := range setup.Steps {
		if s.Name == "scaffold" && (s.Result != "kept" || s.Detail != "0 written, 8 kept") {
			t.Errorf("scaffold on the second run = %q %q, want kept 0 written, 8 kept", s.Result, s.Detail)
		}
	}
	if got := readFactoryFiles(t, dir, edited)[edited]; got != custom {
		t.Errorf("edited agent overwritten with force:\n%s", got)
	}
	readFactoryFiles(t, dir, rels...)
}

// TestInitFactoryMeasuresBudgets checks delivery notes in the ledger before
// the first run move the delivery budget to the measured median, rounded up
// to the whole minute, and land in the baseline.
func TestInitFactoryMeasuresBudgets(t *testing.T) {
	t.Parallel()
	dir := initFactoryRepo(t)
	for _, e := range []Event{
		{TS: "2026-12-01T11:00:00Z", Kind: "note", GoalID: "g1", Note: "delivery: pr ok"},
		{TS: "2026-12-01T11:02:30Z", Kind: "note", GoalID: "g1", Note: "delivery: met"},
		{TS: "2026-12-01T12:00:00Z", Kind: "note", GoalID: "g2", Note: "delivery: pr ok"},
		{TS: "2026-12-01T12:02:30Z", Kind: "note", GoalID: "g2", Note: "delivery: met"},
	} {
		if err := AppendEvent(dir, e); err != nil {
			t.Fatalf("AppendEvent: %v", err)
		}
	}

	setup, err := InitFactory(dir, false)
	if err != nil {
		t.Fatalf("InitFactory: %v", err)
	}
	const want = "delivery 2m -> 3m, the median of 2 deliveries"
	var budgets *FactoryStep
	for i := range setup.Steps {
		if setup.Steps[i].Name == "budgets" {
			budgets = &setup.Steps[i]
		}
	}
	if budgets == nil || budgets.Result != "set" || budgets.Detail != want {
		t.Errorf("budgets step = %+v, want set %q", budgets, want)
	}
	cfg, _, err := LoadConfig(dir)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	for _, w := range cfg.Workshops {
		if w.Name == "delivery" && w.Budget != "3m" {
			t.Errorf("delivery budget = %q, want 3m", w.Budget)
		}
		if w.Name == "build" && w.Budget != "5m" {
			t.Errorf("build budget = %q, want the default 5m", w.Budget)
		}
	}
	baseline := readFactoryFiles(t, dir, ".flywheel/retro/baseline.json")[".flywheel/retro/baseline.json"]
	if !strings.Contains(baseline, `"deliveries": 2`) || !strings.Contains(baseline, `"delivery_p50": 150`) {
		t.Errorf("baseline lacks the two deliveries of 150s:\n%s", baseline)
	}
}
