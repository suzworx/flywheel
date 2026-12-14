package flywheel

import (
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// gapsGoReact is a Go and React repository with go test, a web UI and no
// skills, agents, CI or deploy target.
func gapsGoReact() Profile {
	return Profile{
		Stacks: []Detected{{Name: "go", Evidence: "go.mod"}, {Name: "react", Evidence: "package.json"}},
		Tests:  []Detected{{Name: "go-test", Evidence: "go.mod"}},
		UI:     []Detected{{Name: "web-ui", Evidence: "package.json"}},
		CI:     []string{}, Skills: []string{}, Agents: []string{}, Docs: []string{},
	}
}

// gapNamed returns the gap for workshop and need, and whether there is one.
func gapNamed(gaps []Gap, workshop, need string) (Gap, bool) {
	for _, g := range gaps {
		if g.Workshop == workshop && g.Need == need {
			return g, true
		}
	}
	return Gap{}, false
}

// TestGapsMissingWithoutTools: a Go and React project with no skills, CI or
// deploy lacks the planning, design, test, build, review, UI capture and CI tools.
func TestGapsMissingWithoutTools(t *testing.T) {
	t.Parallel()
	gaps := Gaps(gapsGoReact(), nil)
	for _, want := range []struct{ workshop, need string }{
		{"planning", "a planning agent or skill"},
		{"design", "a design-system skill"},
		{"test", "a test skill for go-test"},
		{"build", "a go skill"},
		{"qc", "a review agent or skill"},
		{"qc", "a UI capture tool"},
		{"delivery", "a CI workflow"},
	} {
		g, ok := gapNamed(gaps, want.workshop, want.need)
		if !ok || g.Status != "missing" || g.Have != "" {
			t.Errorf("gap %s %q = %+v, found %v; want missing", want.workshop, want.need, g, ok)
		}
	}
	if g, ok := gapNamed(gaps, "operate", "an observability skill"); ok {
		t.Errorf("gap %+v with no deploy target; want none", g)
	}
}

// TestGapsPresentByName: a name that contains a rule's words covers the gap and
// is reported as Have.
func TestGapsPresentByName(t *testing.T) {
	t.Parallel()
	gaps := Gaps(gapsGoReact(), []string{"go-dev", "review-panel", "plan"})
	for _, want := range []struct{ workshop, need, have string }{
		{"planning", "a planning agent or skill", "plan"},
		{"build", "a go skill", "go-dev"},
		{"qc", "a review agent or skill", "review-panel"},
	} {
		g, ok := gapNamed(gaps, want.workshop, want.need)
		if !ok || g.Status != "present" || g.Have != want.have {
			t.Errorf("gap %s %q = %+v, found %v; want present with have %q", want.workshop, want.need, g, ok, want.have)
		}
	}
}

// TestGapsCIPresent: a CI workflow makes the delivery CI gap present, with the
// first workflow as Have.
func TestGapsCIPresent(t *testing.T) {
	t.Parallel()
	p := gapsGoReact()
	p.CI = []string{"github-actions"}
	g, ok := gapNamed(Gaps(p, nil), "delivery", "a CI workflow")
	if !ok || g.Status != "present" || g.Have != "github-actions" {
		t.Errorf("CI gap = %+v, found %v; want present with have github-actions", g, ok)
	}
}

// TestToolNamesMergesInstalls: skills and agents lose their prefix, install dests
// contribute their base name, and the list is lowercased, sorted and unique.
func TestToolNamesMergesInstalls(t *testing.T) {
	t.Parallel()
	p := Profile{Skills: []string{"claude:review-panel", "opencode:plan"}, Agents: []string{"Review-Panel"}}
	items := []ToolItem{{Installs: []ToolInstalled{{Dest: ".flywheel/toolroom/skills/pdf"}}}}
	got := ToolNames(p, items)
	want := []string{"pdf", "plan", "review-panel"}
	if !slices.Equal(got, want) {
		t.Errorf("ToolNames = %q, want %q", got, want)
	}
}

// TestDiscoverQueriesForMissingGaps: each missing gap gets a gh line and a search
// URL in order; a present gap gets none.
func TestDiscoverQueriesForMissingGaps(t *testing.T) {
	t.Parallel()
	p := gapsGoReact()
	gaps := Gaps(p, []string{"review-panel"})
	missing := 0
	for _, g := range gaps {
		if g.Status == "missing" {
			missing++
		}
	}
	lines := DiscoverQueries(gaps, p)
	if len(lines) != 2*missing {
		t.Fatalf("DiscoverQueries gave %d lines, want two per missing gap (%d gaps): %q", len(lines), missing, lines)
	}
	for _, line := range lines {
		if strings.Contains(line, "review") {
			t.Errorf("line %q is for the present review gap", line)
		}
	}
	gh := `gh search repos "go test claude skill" --limit 10`
	if !slices.Contains(lines, gh) {
		t.Errorf("lines %q missing %q", lines, gh)
	}
	search := "https://github.com/search?q=" + url.QueryEscape("go test claude skill") + "&type=repositories"
	if !slices.Contains(lines, search) {
		t.Errorf("lines %q missing %q", lines, search)
	}
}

// TestLoadProfileReadsWrittenProfile: a profile written by WriteProfile is read
// back, and a directory with no profile file is detected.
func TestLoadProfileReadsWrittenProfile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p := gapsGoReact()
	p.CI = []string{"ci.yml"}
	if err := WriteProfile(dir, p); err != nil {
		t.Fatal(err)
	}
	got, err := LoadProfile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.CI, p.CI) || len(got.Stacks) != 2 || got.Stacks[1].Name != "react" {
		t.Errorf("LoadProfile = %+v, want the written profile", got)
	}
}

// TestLoadProfileDetectsWithoutFile: with no profile.json, LoadProfile detects
// the profile of the directory.
func TestLoadProfileDetectsWithoutFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := LoadProfile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Stacks) != 1 || got.Stacks[0].Name != "go" {
		t.Errorf("LoadProfile = %+v, want the detected go stack", got)
	}
}
