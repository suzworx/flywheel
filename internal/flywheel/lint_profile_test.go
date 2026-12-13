package flywheel

import (
	"slices"
	"strings"
	"testing"
)

// gateProfileBrief is a structurally clean brief with the given kind: line and
// one gate: line per gate.
func gateProfileBrief(kind string, gates ...string) string {
	b := "owns: a.go\nneeds: none\nkind: " + kind + "\n"
	for _, g := range gates {
		b += "gate: " + g + "\n"
	}
	return b + "\n# TASK: x\n## Checks\nAt most one write per response\nreport\n"
}

// gateProfileGoModule is a Go module with the one owned file.
func gateProfileGoModule() map[string]string {
	return map[string]string{"go.mod": "module m\n", "a.go": "package m\n"}
}

// hasContaining reports whether some entry of list contains sub.
func hasContaining(list []string, sub string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return strings.Contains(s, sub) })
}

// TestGateProfileTestUnitWholeSuite checks that a kind: test unit running the
// whole suite gets the gate-1 warning and no full-suite warning (gate profile).
func TestGateProfileTestUnitWholeSuite(t *testing.T) {
	t.Parallel()
	res := lintWith(t, gateProfileGoModule(), gateProfileBrief("test", "go test -count=1 ./..."), noGoList)
	if !hasContaining(res.Warnings, "gate 1 runs the whole suite; a kind: test unit gates its own test and lint (gate profile)") {
		t.Errorf("warnings = %q, want the gate-1 whole-suite warning", res.Warnings)
	}
	if hasContaining(res.Warnings, "no gate runs the full suite") {
		t.Errorf("warnings = %q, want no full-suite warning for a test unit", res.Warnings)
	}
}

// TestGateProfileTestUnitTargeted checks that a kind: test unit gating its own
// test raises no full-suite or gate-profile warning at all.
func TestGateProfileTestUnitTargeted(t *testing.T) {
	t.Parallel()
	res := lintWith(t, gateProfileGoModule(), gateProfileBrief("test", "go test -run TestX ./a/"), noGoList)
	for _, w := range res.Warnings {
		if strings.Contains(w, "full suite") || strings.Contains(w, "gate profile") || strings.Contains(w, "whole suite") {
			t.Errorf("warning %q, want none for a targeted test unit", w)
		}
	}
}

// TestGateProfileTestUnitRequired checks that full_suite_required does not make
// a targeted kind: test unit a full-suite problem.
func TestGateProfileTestUnitRequired(t *testing.T) {
	t.Parallel()
	files := gateProfileGoModule()
	files[".flywheel/config.json"] = lintConfigJSON(`{"full_suite_required":true}`)
	res := lintWith(t, files, gateProfileBrief("test", "go test -run TestX ./a/"), noGoList)
	if hasContaining(res.Problems, "no gate runs the full suite") {
		t.Errorf("problems = %q, want no full-suite problem for a test unit", res.Problems)
	}
}

// TestGateProfileFeatureNoGates checks that a kind: feature unit with no gates
// gets the gate-profile warning that a feature unit gates the full suite.
func TestGateProfileFeatureNoGates(t *testing.T) {
	t.Parallel()
	res := lintWith(t, gateProfileGoModule(), gateProfileBrief("feature"), noGoList)
	want := "no gate runs the full suite; a kind: feature unit gates the full suite (gate profile)"
	if !hasContaining(res.Warnings, want) {
		t.Errorf("warnings = %q, want %q", res.Warnings, want)
	}
}

// TestGateProfileFeatureFullSuite checks that a kind: fix unit whose gate runs
// the full suite gets no full-suite warning.
func TestGateProfileFeatureFullSuite(t *testing.T) {
	t.Parallel()
	res := lintWith(t, gateProfileGoModule(), gateProfileBrief("fix", "go test ./..."), noGoList)
	if hasContaining(res.Warnings, "full suite") {
		t.Errorf("warnings = %q, want no full-suite warning", res.Warnings)
	}
}

// TestGateRunsWholeSuite is the whole-suite classification of single gates
// with no full-suite patterns.
func TestGateRunsWholeSuite(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		gate string
		want bool
	}{
		{"bin/rails test", true},
		{"bundle exec rails test", true},
		{"npm test", true},
		{"npm run test -- ", true},
		{"pnpm test", true},
		{"uv run pytest -q", true},
		{"bundle exec rspec", true},
		{"cargo test", true},
		{"cd api && go test ./...", true},
		{"RAILS_ENV=test bin/rails test", true},
		{"bin/rails test test/models/user_test.rb", false},
		{"npm test -- user.spec.ts", false},
		{"pytest tests/test_a.py", false},
		{"rspec spec/a_spec.rb", false},
		{"cargo test parse", false},
		{"go test -run X ./a/", false},
		{"go vet ./...", false},
	} {
		if got := gateRunsWholeSuite(tc.gate, nil); got != tc.want {
			t.Errorf("gateRunsWholeSuite(%q) = %v, want %v", tc.gate, got, tc.want)
		}
	}
}
