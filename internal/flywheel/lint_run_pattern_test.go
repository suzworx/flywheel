package flywheel

import "testing"

// TestGateStatefulIgnoresTestNameFilters checks that a test-name filter
// (go test -run/-skip, -test.run, and the = forms) is not read as an
// end-to-end or integration check just because the pattern contains
// "Integration" or "E2E" (epic #960), while a real e2e target in the same
// gate still counts.
func TestGateStatefulIgnoresTestNameFilters(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		gate string
		want bool
	}{
		{"go test -count=1 -run 'Integration|TaskWorktree' ./internal/flywheel", false},
		{"go test -run 'TaskWorktree|Integration' ./internal/flywheel", false},
		{"go test -run=TestIntegrationBranch ./internal/flywheel", false},
		{`go test -run "E2E" ./internal/flywheel`, false},
		{"go test -skip Integration ./...", false},
		{"go test -test.run=Integration ./x", false},
		{"go test -run 'TaskWorktree Integration' ./internal/flywheel", false},
		{`go test -run="E2E" ./internal/flywheel`, false},
		{"go test -run Integration ./e2e/...", true},
		{"npm run test:e2e", true},
		{"go test ./integration/...", true},
	} {
		if got := gateStateful(tc.gate); got != tc.want {
			t.Errorf("gateStateful(%q) = %v, want %v", tc.gate, got, tc.want)
		}
	}
}
