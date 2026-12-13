package flywheel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeWorkshopConfig writes a .flywheel/config.json in dir holding the default
// config with the given workshops section.
func writeWorkshopConfig(t *testing.T, dir string, workshops []Workshop) {
	t.Helper()
	cfg := DefaultConfig()
	cfg.Workshops = workshops
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal config: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".flywheel"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".flywheel", configFileName), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWorkshopProblems(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		workshops []Workshop
		prefix    string // the workshops[i]: prefix of the one problem, "" for none
		contains  string // a fragment the one problem must contain
	}{
		{name: "valid two workshops", workshops: []Workshop{
			{Name: "build", Budget: "2m", Exit: []string{"go test ./..."}, Drafts: "worker", Decides: "lead", WIP: 2},
			{Name: "qc"},
		}},
		{name: "empty name", workshops: []Workshop{{Name: ""}}, prefix: "workshops[0]: ", contains: "name must not be empty"},
		{name: "bad name", workshops: []Workshop{{Name: "Build!"}}, prefix: "workshops[0]: ", contains: "must match"},
		{name: "duplicate name", workshops: []Workshop{{Name: "build"}, {Name: "build"}}, prefix: "workshops[1]: ", contains: "duplicate name"},
		{name: "unparseable budget", workshops: []Workshop{{Name: "build", Budget: "soon"}}, prefix: "workshops[0]: ", contains: "budget \"soon\""},
		{name: "zero budget", workshops: []Workshop{{Name: "build", Budget: "0s"}}, prefix: "workshops[0]: ", contains: "must be > 0"},
		{name: "negative budget", workshops: []Workshop{{Name: "build", Budget: "-1m"}}, prefix: "workshops[0]: ", contains: "must be > 0"},
		{name: "negative wip", workshops: []Workshop{{Name: "build", WIP: -1}}, prefix: "workshops[0]: ", contains: "wip -1 must be >= 0"},
		{name: "empty exit entry", workshops: []Workshop{{Name: "build", Exit: []string{"  "}}}, prefix: "workshops[0]: ", contains: "exit[0] must not be empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			problems := Config{Workshops: tt.workshops}.workshopProblems()
			if tt.prefix == "" {
				if len(problems) != 0 {
					t.Fatalf("workshopProblems() = %v, want none", problems)
				}
				return
			}
			if len(problems) != 1 {
				t.Fatalf("workshopProblems() = %v, want exactly one problem", problems)
			}
			if !strings.HasPrefix(problems[0], tt.prefix) || !strings.Contains(problems[0], tt.contains) {
				t.Errorf("problem = %q, want prefix %q and containing %q", problems[0], tt.prefix, tt.contains)
			}
		})
	}
}

func TestWorkshopBudgetDuration(t *testing.T) {
	t.Parallel()
	tests := []struct {
		budget string
		want   time.Duration
	}{
		{"2m", 2 * time.Minute},
		{"90s", 90 * time.Second},
		{"", 0},
		{"soon", 0},
		{"-1m", 0},
	}
	for _, tt := range tests {
		if got := (Workshop{Budget: tt.budget}).BudgetDuration(); got != tt.want {
			t.Errorf("BudgetDuration(%q) = %v, want %v", tt.budget, got, tt.want)
		}
	}
}

func TestLoadConfigWorkshops(t *testing.T) {
	t.Parallel()
	t.Run("valid section loads", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeWorkshopConfig(t, dir, []Workshop{{Name: "build", Budget: "2m"}, {Name: "qc", WIP: 1}})
		cfg, exists, err := LoadConfig(dir)
		if err != nil {
			t.Fatalf("LoadConfig() error = %v", err)
		}
		if !exists {
			t.Fatal("LoadConfig() exists = false, want true")
		}
		if got := strings.Join(cfg.WorkshopNames(), ","); got != "build,qc" {
			t.Errorf("WorkshopNames() = %q, want build,qc", got)
		}
		if w, ok := cfg.WorkshopNamed("build"); !ok || w.BudgetDuration() != 2*time.Minute {
			t.Errorf("WorkshopNamed(build) = %+v, %v; want budget 2m", w, ok)
		}
	})
	t.Run("bad budget fails to load", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeWorkshopConfig(t, dir, []Workshop{{Name: "build", Budget: "soon"}})
		_, _, err := LoadConfig(dir)
		if err == nil || !strings.Contains(err.Error(), "workshops[0]") {
			t.Fatalf("LoadConfig() error = %v, want one naming workshops[0]", err)
		}
	})
}

func TestParseBriefHeaderWorkshop(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{"value is lowercased", "owns: none\nworkshop: Build\n\n# TASK t\n", "build"},
		{"no line", "owns: none\n\n# TASK t\n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h, err := ParseBriefHeaderBytes([]byte(tt.content))
			if err != nil {
				t.Fatalf("ParseBriefHeaderBytes() error = %v", err)
			}
			if h.Workshop != tt.want {
				t.Errorf("Workshop = %q, want %q", h.Workshop, tt.want)
			}
		})
	}
}

func TestWorkshopHeaderProblems(t *testing.T) {
	t.Parallel()
	names := []string{"build", "qc"}
	tests := []struct {
		name      string
		workshop  string
		empty     bool
		names     []string
		wantCount int
		contains  string
	}{
		{name: "unknown with names configured", workshop: "design", names: names, wantCount: 1, contains: `workshop "design" is not one of: build, qc`},
		{name: "unknown with no names configured", workshop: "design", wantCount: 0},
		{name: "empty line", empty: true, names: names, wantCount: 1, contains: "workshop: line is empty; use one of: build, qc"},
		{name: "known name", workshop: "qc", names: names, wantCount: 0},
		{name: "empty line with no names configured", empty: true, wantCount: 1, contains: "workshop: line is empty; name the workshop"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			problems := workshopHeaderProblems(tt.workshop, tt.empty, tt.names)
			if len(problems) != tt.wantCount {
				t.Fatalf("workshopHeaderProblems() = %v, want %d problem(s)", problems, tt.wantCount)
			}
			if tt.wantCount == 1 && !strings.Contains(problems[0], tt.contains) {
				t.Errorf("problem = %q, want it to contain %q", problems[0], tt.contains)
			}
		})
	}
}

func TestLintBriefWorkshop(t *testing.T) {
	t.Parallel()
	brief := func(workshop string) string {
		return "owns: none\nneeds: none\nworkshop: " + workshop + "\ngate: true\n\n" +
			"# TASK workshop check\n\n## Checks\n- gate: true exits 0\n"
	}
	t.Run("unknown workshop is a problem", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeWorkshopConfig(t, dir, []Workshop{{Name: "build"}, {Name: "qc"}})
		res := lintCheck(t, dir, nil, brief("design"))
		if !containsProblem(res.Problems, `workshop "design"`) {
			t.Errorf("Problems = %v, want one naming workshop \"design\"", res.Problems)
		}
	})
	t.Run("known workshop is not a problem", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeWorkshopConfig(t, dir, []Workshop{{Name: "build"}, {Name: "qc"}})
		res := lintCheck(t, dir, nil, brief("qc"))
		if containsProblem(res.Problems, "workshop") {
			t.Errorf("Problems = %v, want no workshop problem", res.Problems)
		}
	})
}

// containsProblem reports whether any problem contains the fragment.
func containsProblem(problems []string, fragment string) bool {
	for _, p := range problems {
		if strings.Contains(p, fragment) {
			return true
		}
	}
	return false
}
