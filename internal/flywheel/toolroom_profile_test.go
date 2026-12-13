package flywheel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// writeTree writes each {repo-relative path, contents} pair under root,
// creating the directories it needs.
func writeTree(t *testing.T, root string, files [][2]string) {
	t.Helper()
	for _, f := range files {
		p := filepath.Join(root, filepath.FromSlash(f[0]))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(f[1]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// monorepo holds one marker of each kind, spread over the root and several
// first-level directories.
var monorepo = [][2]string{
	{"app_rails/Gemfile", "source \"https://rubygems.org\"\n"},
	{"app_rails/config/application.rb", "require \"rails\"\n"},
	{"app_rails/test/test_helper.rb", "\n"},
	{"app_rails/app/views/index.html.erb", "<h1>hi</h1>\n"},
	{"app_rails/Dockerfile", "FROM ruby\n"},
	{"agent/pyproject.toml", "[project]\ndependencies = [\"fastapi\", \"pytest\"]\n"},
	{"e2e/playwright.config.ts", "export default {}\n"},
	{"railway/web.json", "{}\n"},
	{".github/workflows/ci.yml", "name: ci\n"},
	{".claude/skills/x/SKILL.md", "---\n"},
	{".claude/agents/hw-builder.md", "# hw\n"},
	{"AGENTS.md", "# agents\n"},
}

// TestDetectProfileMonorepo asserts every marker of the monorepo fixture with
// its Dir and Evidence, and that each list comes back sorted.
func TestDetectProfileMonorepo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, monorepo)
	p, err := DetectProfile(root)
	if err != nil {
		t.Fatalf("DetectProfile: %v", err)
	}
	want := Profile{
		Stacks: []Detected{
			{"fastapi", "agent", "agent/pyproject.toml"},
			{"python", "agent", "agent/pyproject.toml"},
			{"rails", "app_rails", "app_rails/config/application.rb"},
		},
		Tests: []Detected{
			{"pytest", "agent", "agent/pyproject.toml"},
			{"minitest", "app_rails", "app_rails/test"},
			{"playwright", "e2e", "e2e/playwright.config.ts"},
		},
		UI: []Detected{{"rails-views", "app_rails", "app_rails/app/views"}},
		Deploy: []Detected{
			{"railway", "", "railway"},
			{"docker", "app_rails", "app_rails/Dockerfile"},
		},
		Runners: []Detected{},
		CI:      []string{"ci.yml"},
		Skills:  []string{"claude:x"},
		Agents:  []string{"hw-builder"},
		Docs:    []string{"AGENTS.md"},
	}
	if !reflect.DeepEqual(p, want) {
		t.Errorf("DetectProfile(monorepo) =\n%+v\nwant\n%+v", p, want)
	}
}

// TestDetectProfileGoModOnly: a go.mod alone is a go stack and a go-test runner
// at the root, and every other list is empty.
func TestDetectProfileGoModOnly(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, [][2]string{{"go.mod", "module example.com/x\n"}})
	p, err := DetectProfile(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Stacks, []Detected{{"go", "", "go.mod"}}) || !reflect.DeepEqual(p.Tests, []Detected{{"go-test", "", "go.mod"}}) {
		t.Errorf("stacks %+v, tests %+v; want go and go-test at the root", p.Stacks, p.Tests)
	}
	if n := len(p.UI) + len(p.Deploy) + len(p.CI) + len(p.Skills) + len(p.Agents) + len(p.Docs); n != 0 {
		t.Errorf("other lists hold %d entries, want none: %+v", n, p)
	}
}

// TestDetectProfileSkipsDirs: node_modules, vendor and dot-directories are never
// scanned, so the markers under them are absent; a missing root is an error.
func TestDetectProfileSkipsDirs(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, [][2]string{
		{"node_modules/x/package.json", `{"dependencies":{"react":"1"}}`},
		{"vendor/y/go.mod", "module y\n"},
		{".hidden/Dockerfile", "FROM x\n"},
	})
	p, err := DetectProfile(root)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(p.Stacks) + len(p.Deploy) + len(p.UI); n != 0 {
		t.Errorf("markers under skipped directories: %+v", p)
	}
	if _, err := DetectProfile(filepath.Join(root, "missing")); err == nil {
		t.Error("DetectProfile(missing root) = nil error, want one")
	}
}

// TestWriteProfileRoundTrip: WriteProfile writes indented JSON to
// .flywheel/toolroom/profile.json and that JSON unmarshals back to the profile.
func TestWriteProfileRoundTrip(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, monorepo)
	p, err := DetectProfile(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteProfile(root, p); err != nil {
		t.Fatalf("WriteProfile: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(root, ".flywheel", "toolroom", "profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got Profile
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("unmarshal profile.json: %v", err)
	}
	if !reflect.DeepEqual(got, p) {
		t.Errorf("round trip =\n%+v\nwant\n%+v", got, p)
	}
}

// TestDetectProfileFileWhereDirExpected: a regular file named config beside a
// Gemfile cannot hold config/application.rb, and a file named .github cannot
// hold workflows; both lookups are absent (ENOTDIR), not a failed profile, so
// the root reads as ruby with no CI.
func TestDetectProfileFileWhereDirExpected(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, [][2]string{
		{"Gemfile", "source \"https://rubygems.org\"\n"},
		{"config", "not a directory\n"},
		{".github", "not a directory\n"},
	})
	p, err := DetectProfile(root)
	if err != nil {
		t.Fatalf("DetectProfile: %v", err)
	}
	if !reflect.DeepEqual(p.Stacks, []Detected{{"ruby", "", "Gemfile"}}) || len(p.CI) != 0 {
		t.Errorf("stacks %+v, ci %v; want ruby alone and no CI", p.Stacks, p.CI)
	}
}

// TestDetectProfileUnparsablePackageJSON: a package.json with a UTF-8 BOM still
// parses, and a broken one falls back to a text check for each "name": key;
// neither fails the profile.
func TestDetectProfileUnparsablePackageJSON(t *testing.T) {
	t.Parallel()
	bomRoot := t.TempDir()
	writeTree(t, bomRoot, [][2]string{{"package.json", "\xef\xbb\xbf" + `{"dependencies":{"react":"18.3.1"}}`}})
	p, err := DetectProfile(bomRoot)
	if err != nil {
		t.Fatalf("BOM package.json: %v", err)
	}
	if !reflect.DeepEqual(p.Stacks, []Detected{{"node", "", "package.json"}, {"react", "", "package.json"}}) {
		t.Errorf("BOM package.json stacks = %+v, want node and react", p.Stacks)
	}
	brokenRoot := t.TempDir()
	writeTree(t, brokenRoot, [][2]string{{"package.json", `{"devDependencies": {"vitest": "2.0.0"`}})
	p, err = DetectProfile(brokenRoot)
	if err != nil {
		t.Fatalf("broken package.json: %v", err)
	}
	if !reflect.DeepEqual(p.Tests, []Detected{{"vitest", "", "package.json"}}) {
		t.Errorf("broken package.json tests = %+v, want vitest", p.Tests)
	}
}

// TestDetectProfileRunners: each case writes its markers and wants exactly the
// runners found, with the Dir and the first marker as evidence.
func TestDetectProfileRunners(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		files [][2]string
		want  []Detected
	}{
		{"task and uv at the root", [][2]string{{"Taskfile.yml", "version: '3'\n"}, {"uv.lock", "version = 1\n"}},
			[]Detected{{"task", "", "Taskfile.yml"}, {"uv", "", "uv.lock"}}},
		{"just and poetry in api", [][2]string{{"api/justfile", "check:\n"}, {"api/poetry.lock", "# lock\n"}},
			[]Detected{{"just", "api", "api/justfile"}, {"poetry", "api", "api/poetry.lock"}}},
		{"poetry from pyproject", [][2]string{{"pyproject.toml", "[tool.poetry]\nname = \"x\"\n"}},
			[]Detected{{"poetry", "", "pyproject.toml"}}},
		{"pnpm", [][2]string{{"pnpm-lock.yaml", "lockfileVersion: 9\n"}}, []Detected{{"pnpm", "", "pnpm-lock.yaml"}}},
		{"empty repo", nil, []Detected{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, tc.files)
			p, err := DetectProfile(root)
			if err != nil {
				t.Fatalf("DetectProfile: %v", err)
			}
			if !reflect.DeepEqual(p.Runners, tc.want) {
				t.Errorf("runners = %+v, want %+v", p.Runners, tc.want)
			}
		})
	}
}

// TestDetectProfileEmptyRunnersJSON: an empty repo encodes runners as [], not null.
func TestDetectProfileEmptyRunnersJSON(t *testing.T) {
	t.Parallel()
	p, err := DetectProfile(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if r, ok := m["runners"].([]any); !ok || len(r) != 0 {
		t.Errorf("runners in JSON = %v, want []", m["runners"])
	}
}
