package flywheel

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// ScaffoldKinds are the kinds `flywheel toolroom scaffold` writes.
var ScaffoldKinds = []string{"skill", "agent", "brief"}

// scaffoldGates maps a test runner DetectProfile names to the brief gate that
// runs it; a runner not listed here gets a TODO gate.
var scaffoldGates = map[string]string{
	"go-test": "go test ./...",
	"vitest":  "npm test",
	"jest":    "npm test",
	"pytest":  "pytest",
}

// ScaffoldPath returns the slash path, relative to the repository, that
// Scaffold writes for a skeleton of kind named name.
func ScaffoldPath(kind, name string) (string, error) {
	switch kind {
	case "skill":
		if err := checkScaffoldName(name); err != nil {
			return "", err
		}
		return path.Join(".claude", "skills", name, "SKILL.md"), nil
	case "agent":
		if err := checkScaffoldName(name); err != nil {
			return "", err
		}
		return path.Join(".claude", "agents", name+".md"), nil
	case "brief":
		if err := checkScaffoldName(name); err != nil {
			return "", err
		}
		return path.Join(".flywheel", "briefs", "templates", name+".txt"), nil
	}
	return "", fmt.Errorf("scaffold kind %q: want one of %s", kind, strings.Join(ScaffoldKinds, ", "))
}

// checkScaffoldName accepts the names a worker or a skill can carry.
func checkScaffoldName(name string) error {
	if !workerNameRe.MatchString(name) {
		return fmt.Errorf("scaffold name %q: want lowercase letters, digits and dashes", name)
	}
	return nil
}

// ScaffoldText renders the skeleton of kind named name for workshop (""
// means build), with the ## Project section drawn from p. The text is built
// from constants only, so the same profile always gives the same text.
func ScaffoldText(kind, name, workshop string, p Profile) string {
	if workshop == "" {
		workshop = "build"
	}
	var b strings.Builder
	switch kind {
	case "skill":
		fmt.Fprintf(&b, "---\nname: %s\ndescription: TODO one line: when to load this skill (%s workshop).\n---\n\n", name, workshop)
		fmt.Fprintf(&b, "# %s\n\n", name)
		writeScaffoldProject(&b, p)
		b.WriteString("\n## Rules\n\n- TODO\n\n## Checks\n\n- TODO\n")
	case "agent":
		fmt.Fprintf(&b, "---\nname: %s\ndescription: TODO when to use this agent (%s workshop).\ntools: Read, Grep, Glob, Bash\n---\n\n", name, workshop)
		fmt.Fprintf(&b, "# %s\n\n", name)
		writeScaffoldProject(&b, p)
		b.WriteString("\n## Do\n\n- TODO\n\n## Report\n\n- TODO\n")
	case "brief":
		fmt.Fprintf(&b, "owns: TODO\nneeds: none\nkind: feature\nworkshop: %s\n", workshop)
		for _, gate := range scaffoldGateLines(p) {
			fmt.Fprintf(&b, "gate: %s\n", gate)
		}
		b.WriteString("gate: git diff --check \"$FLYWHEEL_BASE\"\n\n")
		fmt.Fprintf(&b, "# TASK %s: TODO\n\n## Why\n\nTODO\n\n## Do\n\nTODO\n\n## Checks\n\nTODO\n\n## Report\n\nTODO\n", name)
	}
	return b.String()
}

// writeScaffoldProject writes the ## Project section: one line per stack, test
// and runner, or "- none detected" when p has none of them.
func writeScaffoldProject(b *strings.Builder, p Profile) {
	b.WriteString("## Project\n\n")
	if len(p.Stacks)+len(p.Tests)+len(p.Runners) == 0 {
		b.WriteString("- none detected\n")
		return
	}
	for _, s := range p.Stacks {
		dir := s.Dir
		if dir == "" {
			dir = "."
		}
		fmt.Fprintf(b, "- stack: %s (%s)\n", s.Name, dir)
	}
	for _, t := range p.Tests {
		fmt.Fprintf(b, "- tests: %s\n", t.Name)
	}
	for _, r := range p.Runners {
		fmt.Fprintf(b, "- runner: %s\n", r.Name)
	}
}

// scaffoldGateLines returns one gate per distinct test runner in p, each from
// scaffoldGates, and TODO for a runner the map does not know or for no runner.
func scaffoldGateLines(p Profile) []string {
	var gates []string
	for _, t := range p.Tests {
		gate, ok := scaffoldGates[t.Name]
		if !ok {
			gate = "TODO"
		}
		if !slices.Contains(gates, gate) {
			gates = append(gates, gate)
		}
	}
	if len(gates) == 0 {
		gates = []string{"TODO"}
	}
	return gates
}

// Scaffold writes a skeleton of kind named name into dir, drafted from the
// profile DetectProfile reads there, and returns its slash path. It never
// overwrites: an existing file is a RuleRefusal with rule scaffold-exists.
func Scaffold(dir, kind, name, workshop string) (string, error) {
	rel, err := ScaffoldPath(kind, name)
	if err != nil {
		return "", err
	}
	p, err := DetectProfile(dir)
	if err != nil {
		return "", fmt.Errorf("scaffold %s: %w", rel, err)
	}
	target := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", fmt.Errorf("scaffold %s: %w", rel, err)
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return "", &RuleRefusal{Rule: "scaffold-exists", Fix: rel + " exists; scaffold never overwrites, edit it or pick another name"}
	}
	if err != nil {
		return "", fmt.Errorf("scaffold %s: %w", rel, err)
	}
	if _, err := f.WriteString(ScaffoldText(kind, name, workshop, p)); err != nil {
		f.Close()
		return "", fmt.Errorf("scaffold %s: %w", rel, err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("scaffold %s: %w", rel, err)
	}
	return rel, nil
}
