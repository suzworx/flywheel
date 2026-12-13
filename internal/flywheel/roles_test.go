package flywheel

import (
	"slices"
	"testing"
)

// rolesTestConfig is a valid config with a cheap worker, an expensive one and
// a product line worker.
func rolesTestConfig(roles map[string]string, expensive []string) Config {
	return Config{
		Version: 1,
		Workers: []Worker{
			{Name: "cheap", Adapter: "opencode", Model: "claude-haiku-5-5"},
			{Name: "big", Adapter: "claude", Model: "claude-opus-5-5"},
			{Name: "fast", Adapter: "opencode", Model: "gpt-fast"},
		},
		Roles:           roles,
		ExpensiveModels: expensive,
	}
}

func TestRolesProblems(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		cfg  Config
		want []string
	}{
		{
			name: "unknown worker",
			cfg:  rolesTestConfig(map[string]string{"build": "ghost"}, nil),
			want: []string{`roles.build: worker "ghost" is not in workers[]`},
		},
		{
			name: "bad role name",
			cfg:  rolesTestConfig(map[string]string{"Build": "cheap"}, nil),
			want: []string{`roles: role "Build" must match ^[a-z0-9][a-z0-9-]*$`},
		},
		{
			name: "empty worker name",
			cfg:  rolesTestConfig(map[string]string{"build": ""}, nil),
			want: []string{"roles.build: worker must not be empty"},
		},
		{
			name: "blank expensive entry",
			cfg:  rolesTestConfig(nil, []string{"opus", "  "}),
			want: []string{"expensive_models[1]: must not be empty"},
		},
		{
			name: "valid map",
			cfg:  rolesTestConfig(map[string]string{"build": "cheap", "test": "cheap", "review": "big"}, nil),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := tc.cfg.rolesProblems()
			if !slices.Equal(got, tc.want) {
				t.Fatalf("rolesProblems() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRolesValidConfig(t *testing.T) {
	t.Parallel()
	valid := rolesTestConfig(map[string]string{"build": "cheap", "review": "big"}, []string{"opus"})
	if err := valid.Validate(); err != nil {
		t.Fatalf("Validate() of a valid roles config = %v, want nil", err)
	}
	broken := rolesTestConfig(map[string]string{"build": "ghost"}, nil)
	err := broken.Validate()
	if err == nil {
		t.Fatal("Validate() of a roles config naming a missing worker = nil, want an error")
	}
	if want := `roles.build: worker "ghost" is not in workers[]`; !contains(err.Error(), want) {
		t.Fatalf("Validate() = %q, want it to contain %q", err, want)
	}
}

func TestRoleWorker(t *testing.T) {
	t.Parallel()
	c := rolesTestConfig(map[string]string{"build": "cheap", "review": "ghost"}, nil)
	if w, ok := c.RoleWorker("build"); !ok || w.Name != "cheap" {
		t.Fatalf("RoleWorker(build) = %q, %v; want cheap, true", w.Name, ok)
	}
	if _, ok := c.RoleWorker("plan"); ok {
		t.Fatal("RoleWorker(plan) with no plan role = true, want false")
	}
	if _, ok := c.RoleWorker("review"); ok {
		t.Fatal("RoleWorker(review) naming a missing worker = true, want false")
	}
}

func TestExpensiveModel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		expensive []string
		model     string
		want      bool
	}{
		{name: "opus is expensive by default", model: "claude-opus-5-5", want: true},
		{name: "fable is expensive by default", model: "fable-1", want: true},
		{name: "haiku is cheap by default", model: "claude-haiku-5-5", want: false},
		{name: "match is case-insensitive", model: "Claude-OPUS-5-5", want: true},
		{name: "custom list replaces the defaults", expensive: []string{"sonnet"}, model: "claude-opus-5-5", want: false},
		{name: "custom list marks its own match", expensive: []string{"sonnet"}, model: "claude-sonnet-5-5", want: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := Config{ExpensiveModels: tc.expensive}
			if got := c.ExpensiveModel(tc.model); got != tc.want {
				t.Fatalf("ExpensiveModel(%q) = %v, want %v", tc.model, got, tc.want)
			}
		})
	}
}

// TestUnitWorkerBriefWorker checks the brief's worker: line decides the unit's
// worker ahead of its product line, and a worker: naming no configured worker
// is an error.
func TestUnitWorkerBriefWorker(t *testing.T) {
	t.Parallel()
	lined := rolesTestConfig(map[string]string{"build": "big"}, nil)
	lined.Lines = []Line{{Name: "web", Worker: "fast"}}
	w, source, err := lined.UnitWorker(BriefHeader{Line: "web", Worker: "cheap"})
	if err != nil || w.Name != "cheap" || source != "worker: cheap" {
		t.Fatalf("UnitWorker() = %q, %q, %v; want cheap, worker: cheap, nil", w.Name, source, err)
	}
	_, _, err = lined.UnitWorker(BriefHeader{Worker: "ghost"})
	if want := `brief names worker "ghost", which is not in workers[]`; err == nil || err.Error() != want {
		t.Fatalf("UnitWorker() error = %v, want %q", err, want)
	}
}

func TestUnitWorker(t *testing.T) {
	t.Parallel()
	lined := rolesTestConfig(map[string]string{"build": "big", "test": "cheap"}, nil)
	lined.Lines = []Line{{Name: "web", Worker: "fast"}}
	missing := rolesTestConfig(nil, nil)
	missing.Lines = []Line{{Name: "web", Worker: "ghost"}}
	tests := []struct {
		name       string
		cfg        Config
		h          BriefHeader
		wantWorker string
		wantSource string
		wantErr    string
	}{
		{
			name:       "line wins over roles",
			cfg:        lined,
			h:          BriefHeader{Line: "web", Kind: "build"},
			wantWorker: "fast",
			wantSource: "line web",
		},
		{
			name:       "roles.test for a test unit",
			cfg:        lined,
			h:          BriefHeader{Kind: "test"},
			wantWorker: "cheap",
			wantSource: "roles.test",
		},
		{
			name:       "test falls back to build",
			cfg:        rolesTestConfig(map[string]string{"build": "big"}, nil),
			h:          BriefHeader{Kind: "test"},
			wantWorker: "big",
			wantSource: "roles.build",
		},
		{
			name:       "default worker without roles",
			cfg:        rolesTestConfig(nil, nil),
			h:          BriefHeader{Kind: "build"},
			wantWorker: "cheap",
			wantSource: "default worker",
		},
		{
			name:    "line naming a missing worker",
			cfg:     missing,
			h:       BriefHeader{Line: "web"},
			wantErr: `line "web" references worker "ghost", which is not in workers[]`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w, source, err := tc.cfg.UnitWorker(tc.h)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("UnitWorker() error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("UnitWorker() error = %v", err)
			}
			if w.Name != tc.wantWorker || source != tc.wantSource {
				t.Fatalf("UnitWorker() = %q, %q; want %q, %q", w.Name, source, tc.wantWorker, tc.wantSource)
			}
		})
	}
}
