package flywheel

import (
	"fmt"
	"strings"
	"testing"
)

// TestRebaseHint checks that rebaseHint names the rebase only when it explains a
// T3 refusal: the latest rebased event is at or after the latest validated event,
// and that validation ran on another tree.
func TestRebaseHint(t *testing.T) {
	t.Parallel()
	const (
		base  = "0123456789abcdef0123456789abcdef01234567"
		treeA = "aaaa111"
		treeB = "bbbb222"
	)
	// recordedWorkdir drops a dispatched worktree that no longer exists, so the
	// workdir must be a real directory.
	wd := t.TempDir()
	planned := Event{TS: "2026-12-13T09:00:00Z", Task: "T1", Kind: "planned"}
	dispatched := Event{TS: "2026-12-13T09:01:00Z", Task: "T1", Kind: "dispatched", Attempt: "a1", Workdir: wd}
	validatedA := Event{TS: "2026-12-13T09:10:00Z", Task: "T1", Kind: "validated", Attempt: "a1", Gate: "1", Tree: treeA}
	rebasedLate := Event{TS: "2026-12-13T09:20:00Z", Task: "T1", Kind: "rebased", Base: base, Note: "was old, onto main"}
	rebasedEarly := Event{TS: "2026-12-13T09:05:00Z", Task: "T1", Kind: "rebased", Base: base, Note: "was old, onto main"}

	tests := []struct {
		name   string
		events []Event
		tree   string
		want   string
	}{
		{
			name:   "rebase after validation on another tree",
			events: []Event{planned, dispatched, validatedA, rebasedLate},
			tree:   treeB,
			want: fmt.Sprintf("the tree changed since the last validation only by a rebase onto 0123456 (rebased at 2026-12-13T09:20:00Z): "+
				"the readings are on the old tree; re-validate: flywheel validate T1 --workdir %s; then inspect again. ", wd),
		},
		{
			name:   "no rebased event",
			events: []Event{planned, dispatched, validatedA},
			tree:   treeB,
			want:   "",
		},
		{
			name:   "rebase before the latest validation",
			events: []Event{planned, dispatched, rebasedEarly, validatedA},
			tree:   treeB,
			want:   "",
		},
		{
			name:   "validated on the tree itself",
			events: []Event{planned, dispatched, validatedA, rebasedLate},
			tree:   treeA,
			want:   "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := rebaseHint(tc.events, "T1", tc.tree)
			if tc.want == "" {
				if got != "" {
					t.Errorf("rebaseHint() = %q, want empty", got)
				}
				return
			}
			if got != tc.want {
				t.Errorf("rebaseHint() = %q, want %q", got, tc.want)
			}
			for _, part := range []string{"rebase onto", "0123456", "flywheel validate T1 --workdir " + wd} {
				if !strings.Contains(got, part) {
					t.Errorf("rebaseHint() = %q, missing %q", got, part)
				}
			}
		})
	}
}
