package flywheel

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// DefaultWorkshops are the seven workshops of the 15-minute takt (epic #960).
// Their budgets add up to 15 minutes; none has an exit check, the project
// adds its own.
func DefaultWorkshops() []Workshop {
	return []Workshop{
		{Name: "intake", Budget: "1m", Drafts: "steward", Decides: "lead"},
		{Name: "planning", Budget: "1m", Drafts: "planner", Decides: "lead"},
		{Name: "design", Budget: "2m", Drafts: "designer", Decides: "lead; owner for user-visible design"},
		{Name: "test", Budget: "2m", Drafts: "tester", Decides: "lead"},
		{Name: "build", Budget: "5m", Drafts: "builder", Decides: "inspector"},
		{Name: "qc", Budget: "2m", Drafts: "inspector", Decides: "lead"},
		{Name: "delivery", Budget: "2m", Drafts: "foreman", Decides: "lead"},
	}
}

// FactoryStep is one item InitFactory handled. Result is "set" (a value was
// stored), "kept" (a value or file the user had stays) or "written" (a
// derived file was written).
type FactoryStep struct {
	Name   string
	Result string
	Detail string
}

// FactorySetup is what InitFactory did, one step per item, and the commands
// that ship a first item.
type FactorySetup struct {
	Steps []FactoryStep
	Next  []string
}

// InitFactory sets up the factory of a repository whose config init has
// already written: default workshops, integration.branch from the branch
// checked out in dir, build and test roles on the default worker, a deliver
// skeleton, the Tool room profile and brief templates under
// .flywheel/templates/. Nothing the user set is overwritten unless force is
// set. The profile is derived, so it is always rewritten.
func InitFactory(dir string, force bool) (FactorySetup, error) {
	var setup FactorySetup
	cfgPath := filepath.Join(dir, ".flywheel", configFileName)
	cfg, exists, err := LoadConfig(dir)
	if err != nil {
		return setup, fmt.Errorf("init --factory: load %s: %w", cfgPath, err)
	}
	if !exists {
		return setup, fmt.Errorf("init --factory: %s is missing; run flywheel init first", cfgPath)
	}
	root := repoTop(dir)

	if len(cfg.Workshops) == 0 || force {
		cfg.Workshops = DefaultWorkshops()
		setup.add("workshops", "set", strings.Join(cfg.WorkshopNames(), ", "))
	} else {
		setup.add("workshops", "kept", strings.Join(cfg.WorkshopNames(), ", "))
	}

	branch := checkedOutBranch(dir)
	switch {
	case cfg.Integration != nil && cfg.Integration.Branch != "" && !force:
		setup.add("integration.branch", "kept", cfg.Integration.Branch)
	case branch != "":
		cfg.Integration = &IntegrationConfig{Branch: branch}
		setup.add("integration.branch", "set", branch)
	}

	w := cfg.DefaultWorker()
	_, hasBuild := cfg.Roles["build"]
	switch {
	case hasBuild && !force:
		setup.add("roles", "kept", "build "+cfg.Roles["build"])
	case cfg.ExpensiveModel(w.Model):
		setup.add("roles", "kept", fmt.Sprintf("default worker %s runs an expensive model; map roles.build to a cheap worker", w.Name))
	default:
		if cfg.Roles == nil {
			cfg.Roles = make(map[string]string)
		}
		cfg.Roles["build"], cfg.Roles["test"] = w.Name, w.Name
		setup.add("roles", "set", fmt.Sprintf("build and test on %s", w.Name))
	}

	if cfg.Deliver == nil || force {
		wf := ciWorkflow(root)
		cfg.Deliver = &DeliverConfig{CIWorkflow: wf}
		detail := "set deliver.ci_workflow, deliver.deploy and deliver.verify"
		if wf != "" {
			detail = "ci workflow " + wf
		}
		setup.add("deliver", "set", detail)
	} else {
		setup.add("deliver", "kept", "")
	}

	if err := WriteConfig(dir, cfg); err != nil {
		return setup, fmt.Errorf("init --factory: write %s: %w", cfgPath, err)
	}

	p, err := DetectProfile(root)
	if err != nil {
		return setup, fmt.Errorf("init --factory: detect the Tool room profile in %s: %w", root, err)
	}
	if err := WriteProfile(root, p); err != nil {
		return setup, fmt.Errorf("init --factory: %w", err)
	}
	setup.add("profile", "written", ".flywheel/toolroom/profile.json")

	tdir := filepath.Join(dir, ".flywheel", "templates")
	if err := os.MkdirAll(tdir, 0o755); err != nil {
		return setup, fmt.Errorf("init --factory: create %s: %w", tdir, err)
	}
	var notes []string
	wrote := false
	for _, t := range []struct{ name, body string }{{"test.txt", factoryTemplate("test")}, {"build.txt", factoryTemplate("build")}} {
		if _, err := os.Stat(filepath.Join(tdir, t.name)); err == nil && !force {
			notes = append(notes, t.name+" kept")
			continue
		}
		if err := atomicWrite(tdir, t.name, "template-*.tmp", []byte(t.body)); err != nil {
			return setup, fmt.Errorf("init --factory: %w", err)
		}
		notes = append(notes, t.name+" written")
		wrote = true
	}
	templates := "kept"
	if wrote {
		templates = "written"
	}
	setup.add("templates", templates, strings.Join(notes, ", "))

	setup.Next = []string{
		`flywheel goal add "<title>" --id <id>`,
		"flywheel log --task <id> --kind transferred --to intake",
		"cp .flywheel/templates/build.txt .flywheel/briefs/<task>.txt, fill it in and flywheel lint it (a test unit starts from test.txt)",
		"flywheel log --task <task> --kind planned --brief .flywheel/briefs/<task>.txt --goal <id>",
		"flywheel run <task>",
		"flywheel validate <task>",
		"flywheel inspect <task> --verdict pass --session <lead>",
		"flywheel deliver <id>",
	}
	return setup, nil
}

// add records one step.
func (s *FactorySetup) add(name, result, detail string) {
	s.Steps = append(s.Steps, FactoryStep{Name: name, Result: result, Detail: detail})
}

// repoTop is the top level of dir's repository, dir itself when it has none.
func repoTop(dir string) string {
	if root, err := RepoRoot(dir); err == nil {
		return root
	}
	return dir
}

// checkedOutBranch is the branch checked out in dir, "" when git cannot say
// or HEAD is detached.
func checkedOutBranch(dir string) string {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil {
		return ""
	}
	if b := strings.TrimSpace(string(out)); b != "HEAD" {
		return b
	}
	return ""
}

// ciWorkflow is the only *.yml or *.yaml file of root's .github/workflows, ""
// when there is none or more than one.
func ciWorkflow(root string) string {
	entries, err := os.ReadDir(filepath.Join(root, ".github", "workflows"))
	if err != nil {
		return ""
	}
	var found []string
	for _, e := range entries {
		if e.Type().IsRegular() && (strings.HasSuffix(e.Name(), ".yml") || strings.HasSuffix(e.Name(), ".yaml")) {
			found = append(found, e.Name())
		}
	}
	if len(found) != 1 {
		return ""
	}
	return found[0]
}

// factoryTemplate is the brief skeleton of a test unit or a build unit, with
// the placeholders its author fills in.
func factoryTemplate(kind string) string {
	var b strings.Builder
	if kind == "test" {
		b.WriteString("owns: <paths>\nneeds: none\nkind: test\nworkshop: test\ngate: <the unit's own test>\n")
	} else {
		b.WriteString("owns: <paths>\nneeds: <test unit>\nkind: feature\nworkshop: build\ngate: <the unit's own test>\ngate: <the full suite>\ngate: git diff --check \"$FLYWHEEL_BASE\"\n")
	}
	b.WriteString("\n# TASK <id>: <one line>\n\n## Why\nWhy this unit exists, from the goal; one or two lines.\n\n## Do\n")
	if kind == "test" {
		b.WriteString("Write the acceptance tests from the spec, red on the current tree for the stated reason, no production code.\n")
	} else {
		b.WriteString("Make the test unit's tests green without editing them.\n")
	}
	b.WriteString("\n## Checks\nRun every gate above as written and report its real exit code.\n\n## Report\nThe files changed, the commands run and their exit codes.\n")
	return b.String()
}
