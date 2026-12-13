package flywheel

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
)

// Detected is one stack, test runner, UI or deploy target found at the repo
// root (Dir "") or in one first-level directory (Dir is its name). Evidence is
// the repo-relative marker path, with forward slashes.
type Detected struct {
	Name     string `json:"name"`
	Dir      string `json:"dir"`
	Evidence string `json:"evidence"`
}

// Profile is what a repository is built from, read from file markers alone:
// the Tool room reads it for gaps, scaffold and discover.
type Profile struct {
	Stacks  []Detected `json:"stacks"`
	Tests   []Detected `json:"tests"`
	UI      []Detected `json:"ui"`
	Deploy  []Detected `json:"deploy"`
	Runners []Detected `json:"runners"`
	CI      []string   `json:"ci"`
	Skills  []string   `json:"skills"`
	Agents  []string   `json:"agents"`
	Docs    []string   `json:"docs"`
}

// webFrameworks are the package.json dependencies that make a web UI.
var webFrameworks = []string{"react", "next", "vite"}

// DetectProfile reads the markers in root and in each first-level directory,
// skipping dot-directories, node_modules and vendor. Every slice comes back
// sorted (Detected by Dir then Name) without duplicates; empty slices are
// non-nil so the JSON shows [].
func DetectProfile(root string) (Profile, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return Profile{}, fmt.Errorf("read %s: %w", root, err)
	}
	dirs := []string{""}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() && !strings.HasPrefix(name, ".") && name != "node_modules" && name != "vendor" {
			dirs = append(dirs, name)
		}
	}
	p := Profile{Stacks: []Detected{}, Tests: []Detected{}, UI: []Detected{}, Deploy: []Detected{}, Runners: []Detected{},
		CI: []string{}, Skills: []string{}, Agents: []string{}, Docs: []string{}}
	for _, dir := range dirs {
		s := &scan{root: root, dir: dir}
		s.detectScope(&p)
		if s.err != nil {
			return Profile{}, s.err
		}
	}
	s := &scan{root: root}
	s.detectRepoFiles(&p)
	if s.err != nil {
		return Profile{}, s.err
	}
	sortProfile(&p)
	return p, nil
}

// scan answers marker questions about one directory of the repository. The
// first I/O error is kept in err and every later question answers as if its
// marker were absent, so each check reads as one line and DetectProfile
// reports the error once.
type scan struct {
	root string
	dir  string // repo-relative, "" for the root
	err  error
}

// repoPath is rel as a repo-relative path with forward slashes.
func (s *scan) repoPath(rel string) string { return path.Join(s.dir, rel) }

// abs is rel as a path on disk.
func (s *scan) abs(rel string) string {
	return filepath.Join(s.root, filepath.FromSlash(s.repoPath(rel)))
}

// absent reports whether err says a marker is not there: a missing path, or a
// path whose parent is a file (ENOTDIR), as when a file named config sits where
// config/application.rb is looked for.
func absent(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// exists reports whether rel is a file or a directory in this scope.
func (s *scan) exists(rel string) bool {
	if s.err != nil {
		return false
	}
	_, err := os.Stat(s.abs(rel))
	if err == nil {
		return true
	}
	if !absent(err) {
		s.err = fmt.Errorf("stat %s: %w", s.repoPath(rel), err)
	}
	return false
}

// text is rel's contents, "" when rel is absent.
func (s *scan) text(rel string) string {
	if s.err != nil {
		return ""
	}
	b, err := os.ReadFile(s.abs(rel))
	if err != nil {
		if !absent(err) {
			s.err = fmt.Errorf("read %s: %w", s.repoPath(rel), err)
		}
		return ""
	}
	return string(b)
}

// entries lists the directory rel, nil when it is absent.
func (s *scan) entries(rel string) []os.DirEntry {
	if s.err != nil {
		return nil
	}
	es, err := os.ReadDir(s.abs(rel))
	if err != nil && !absent(err) {
		s.err = fmt.Errorf("read %s: %w", s.repoPath(rel), err)
	}
	return es
}

// existing returns the rels that exist in this scope, in the order given.
func (s *scan) existing(rels ...string) []string {
	var out []string
	for _, rel := range rels {
		if s.exists(rel) {
			out = append(out, rel)
		}
	}
	return out
}

// add records a detection at this scope, once per name.
func (s *scan) add(list *[]Detected, name, rel string) {
	if slices.ContainsFunc(*list, func(d Detected) bool { return d.Name == name && d.Dir == s.dir }) {
		return
	}
	*list = append(*list, Detected{Name: name, Dir: s.dir, Evidence: s.repoPath(rel)})
}

// mentionedIn returns the first of rels whose text contains word.
func (s *scan) mentionedIn(word string, rels []string) (string, bool) {
	for _, rel := range rels {
		if strings.Contains(s.text(rel), word) {
			return rel, true
		}
	}
	return "", false
}

// dependsOn returns the names among want that package.json declares in
// dependencies or devDependencies. A package.json that does not parse (a BOM
// is stripped first) falls back to a text check for each `"name":` key, so a
// broken file never fails the profile. Callers check that package.json exists.
func (s *scan) dependsOn(want ...string) []string {
	raw := strings.TrimPrefix(s.text("package.json"), "\xef\xbb\xbf")
	if s.err != nil {
		return nil
	}
	var pkg struct {
		Dependencies    map[string]any `json:"dependencies"`
		DevDependencies map[string]any `json:"devDependencies"`
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &pkg); err == nil {
		for _, name := range want {
			_, dep := pkg.Dependencies[name]
			_, dev := pkg.DevDependencies[name]
			if dep || dev {
				out = append(out, name)
			}
		}
		return out
	}
	for _, name := range want {
		if regexp.MustCompile(`"` + regexp.QuoteMeta(name) + `"\s*:`).MatchString(raw) {
			out = append(out, name)
		}
	}
	return out
}

// detectScope reports the stack, test, UI, deploy and runner markers of one scope.
func (s *scan) detectScope(p *Profile) {
	var deps []string
	if s.exists("package.json") {
		deps = s.dependsOn(append([]string{"vitest", "jest"}, webFrameworks...)...)
	}
	s.detectStacks(p, deps)
	s.detectTests(p, deps)
	s.detectUI(p, deps)
	s.detectDeploy(p)
	s.detectRunners(p)
}

// isRails reports whether the scope is a Rails app: a Gemfile beside config/application.rb.
func (s *scan) isRails() bool {
	return s.exists("Gemfile") && s.exists("config/application.rb")
}

// webDeps reports whether deps names a web UI framework.
func webDeps(deps []string) bool {
	return slices.ContainsFunc(deps, func(d string) bool { return slices.Contains(webFrameworks, d) })
}

// detectStacks adds go, rails or ruby, python with fastapi or django, node
// with react, next or vite, and rust.
func (s *scan) detectStacks(p *Profile, deps []string) {
	if s.exists("go.mod") {
		s.add(&p.Stacks, "go", "go.mod")
	}
	if s.isRails() {
		s.add(&p.Stacks, "rails", "config/application.rb")
	} else if s.exists("Gemfile") {
		s.add(&p.Stacks, "ruby", "Gemfile")
	}
	if py := s.existing("pyproject.toml", "requirements.txt"); len(py) > 0 {
		s.add(&p.Stacks, "python", py[0])
		for _, fw := range []string{"fastapi", "django"} {
			if rel, ok := s.mentionedIn(fw, py); ok {
				s.add(&p.Stacks, fw, rel)
			}
		}
	}
	if s.exists("package.json") {
		s.add(&p.Stacks, "node", "package.json")
		for _, fw := range webFrameworks {
			if slices.Contains(deps, fw) {
				s.add(&p.Stacks, fw, "package.json")
			}
		}
	}
	if s.exists("Cargo.toml") {
		s.add(&p.Stacks, "rust", "Cargo.toml")
	}
}

// detectTests adds the test runners: go-test, minitest (a Rails app with
// test/), rspec (spec/), pytest, playwright and the package.json runners.
func (s *scan) detectTests(p *Profile, deps []string) {
	if s.exists("go.mod") {
		s.add(&p.Tests, "go-test", "go.mod")
	}
	if s.isRails() && s.exists("test") {
		s.add(&p.Tests, "minitest", "test")
	}
	if s.exists("spec") {
		s.add(&p.Tests, "rspec", "spec")
	}
	if rel, ok := s.mentionedIn("pytest", s.existing("pyproject.toml", "requirements.txt")); ok {
		s.add(&p.Tests, "pytest", rel)
	}
	if pw := s.existing("playwright.config.ts", "playwright.config.js"); len(pw) > 0 {
		s.add(&p.Tests, "playwright", pw[0])
	}
	for _, runner := range []string{"vitest", "jest"} {
		if s.exists("package.json") && slices.Contains(deps, runner) {
			s.add(&p.Tests, runner, "package.json")
		}
	}
}

// detectUI adds rails-views (app/views) and web-ui (a web framework in package.json).
func (s *scan) detectUI(p *Profile, deps []string) {
	if s.exists("app/views") {
		s.add(&p.UI, "rails-views", "app/views")
	}
	if webDeps(deps) {
		s.add(&p.UI, "web-ui", "package.json")
	}
}

// detectDeploy adds the deploy targets. railway.json and a railway/ directory
// are one railway target, named by the first marker found.
func (s *scan) detectDeploy(p *Profile) {
	for _, m := range []struct{ name, rel string }{
		{"docker", "Dockerfile"},
		{"railway", "railway.json"},
		{"railway", "railway"},
		{"vercel", "vercel.json"},
		{"fly", "fly.toml"},
		{"procfile", "Procfile"},
	} {
		if s.exists(m.rel) {
			s.add(&p.Deploy, m.name, m.rel)
		}
	}
}

// detectRunners adds the task runners and package managers: task, just, make,
// uv, poetry, pnpm, yarn and npm, each named by the first marker found.
func (s *scan) detectRunners(p *Profile) {
	for _, m := range []struct {
		name string
		rels []string
	}{
		{"task", []string{"Taskfile.yml", "Taskfile.yaml", "taskfile.yml", "taskfile.yaml"}},
		{"just", []string{"justfile", "Justfile", ".justfile"}},
		{"make", []string{"Makefile"}},
		{"uv", []string{"uv.lock"}},
		{"pnpm", []string{"pnpm-lock.yaml"}},
		{"yarn", []string{"yarn.lock"}},
		{"npm", []string{"package-lock.json"}},
	} {
		if rels := s.existing(m.rels...); len(rels) > 0 {
			s.add(&p.Runners, m.name, rels[0])
		}
	}
	if rels := s.existing("poetry.lock"); len(rels) > 0 {
		s.add(&p.Runners, "poetry", rels[0])
	} else if rel, ok := s.mentionedIn("[tool.poetry]", s.existing("pyproject.toml")); ok {
		s.add(&p.Runners, "poetry", rel)
	}
}

// detectRepoFiles reads the root-only lists: CI workflows, skills and agents
// under the agent tools' directories, and the root docs.
func (s *scan) detectRepoFiles(p *Profile) {
	for _, e := range s.entries(".github/workflows") {
		if n := e.Name(); !e.IsDir() && (strings.HasSuffix(n, ".yml") || strings.HasSuffix(n, ".yaml")) {
			p.CI = append(p.CI, n)
		}
	}
	for _, src := range []struct{ prefix, rel string }{{"claude", ".claude/skills"}, {"opencode", ".opencode/skills"}} {
		for _, e := range s.entries(src.rel) {
			if e.IsDir() {
				p.Skills = append(p.Skills, src.prefix+":"+e.Name())
			}
		}
	}
	for _, e := range s.entries(".claude/agents") {
		if n := e.Name(); !e.IsDir() && strings.HasSuffix(n, ".md") {
			p.Agents = append(p.Agents, strings.TrimSuffix(n, ".md"))
		}
	}
	p.Docs = append(p.Docs, s.existing("AGENTS.md", "CLAUDE.md", "README.md")...)
}

// sortProfile orders each list: Detected by Dir then Name, the rest by value.
func sortProfile(p *Profile) {
	byDirName := func(a, b Detected) int {
		return cmp.Or(strings.Compare(a.Dir, b.Dir), strings.Compare(a.Name, b.Name))
	}
	for _, list := range []*[]Detected{&p.Stacks, &p.Tests, &p.UI, &p.Deploy, &p.Runners} {
		slices.SortFunc(*list, byDirName)
	}
	for _, list := range []*[]string{&p.CI, &p.Skills, &p.Agents, &p.Docs} {
		slices.Sort(*list)
		*list = slices.Compact(*list)
	}
}

// WriteProfile writes p as indented JSON to root/.flywheel/toolroom/profile.json,
// atomically, creating the directory.
func WriteProfile(root string, p Profile) error {
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return fmt.Errorf("encode profile: %w", err)
	}
	dir := filepath.Join(root, ".flywheel", "toolroom")
	if err := atomicWrite(dir, "profile.json", "profile-*.tmp", append(b, '\n')); err != nil {
		return fmt.Errorf("write %s: %w", filepath.Join(dir, "profile.json"), err)
	}
	return nil
}
