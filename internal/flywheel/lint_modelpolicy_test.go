package flywheel

import (
	"strings"
	"testing"
)

// modelPolicyConfig is a config whose first worker "big" runs an expensive
// model (the default worker) and whose second "cheap" runs a cheap one; roles
// is the body of the roles object, "" for none.
func modelPolicyConfig(roles string) string {
	cfg := `{"version":1,"workers":[{"name":"big","adapter":"opencode","model":"claude-opus-5-5"},{"name":"cheap","adapter":"opencode","model":"claude-haiku-5-5"}]`
	if roles != "" {
		cfg += `,"roles":{` + roles + `}`
	}
	return cfg + `}`
}

// TestModelPolicyLint checks flywheel lint refuses a build or test unit that
// runs on an expensive model unless the brief has an exception:, and that the
// policy is opt-in (issue: model-policy-lint).
func TestModelPolicyLint(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		cfg    string
		header string // brief header lines after the gate line
		want   int    // model policy problems expected
	}{
		{
			name:   "roles.build on an opus worker",
			cfg:    modelPolicyConfig(`"build":"big"`),
			header: "kind: feature",
			want:   1,
		},
		{
			name:   "exception allows the expensive worker",
			cfg:    modelPolicyConfig(`"build":"big"`),
			header: "kind: feature\nexception: spike needs opus",
			want:   0,
		},
		{
			name:   "roles.build on a cheap worker",
			cfg:    modelPolicyConfig(`"build":"cheap"`),
			header: "kind: feature",
			want:   0,
		},
		{
			name:   "no roles is opt-in",
			cfg:    modelPolicyConfig(""),
			header: "kind: feature",
			want:   0,
		},
		{
			name:   "worker: names the opus worker over a cheap role",
			cfg:    modelPolicyConfig(`"build":"cheap"`),
			header: "kind: feature\nworker: big",
			want:   1,
		},
		{
			name:   "test unit on roles.test cheap ignores roles.build opus",
			cfg:    modelPolicyConfig(`"build":"big","test":"cheap"`),
			header: "kind: test",
			want:   0,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			brief := "owns: src/a.go (new)\nneeds: none\ngate: true\n" + tc.header + "\n\n# TASK: x\n## Checks\nAt most one write per response\nreport\n"
			res := lintWith(t, map[string]string{".flywheel/config.json": tc.cfg}, brief, noGoList)
			got := 0
			for _, p := range res.Problems {
				if strings.Contains(p, "model policy") {
					got++
				}
			}
			if got != tc.want {
				t.Fatalf("model policy problems = %d, want %d; problems = %q", got, tc.want, res.Problems)
			}
		})
	}
}
