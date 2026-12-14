package flywheel

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestReadingsSharedOutcome holds inspect and verify to one T3 readings
// predicate: for the same events, readingsForPass (inspect), readingsOutcomeFor
// and classifyReadings (verify) must agree on ok, the relaxed tree and the
// outcome.
func TestReadingsSharedOutcome(t *testing.T) {
	t.Parallel()
	// missing names no object in the test repository.
	const missing = "0123456789abcdef0123456789abcdef01234567"
	hash := func(t *testing.T, dir string) string {
		t.Helper()
		tree, err := treeHash(dir)
		if err != nil {
			t.Fatalf("treeHash() error = %v", err)
		}
		return tree
	}
	validate := func(t *testing.T, dir string) {
		t.Helper()
		if _, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir}); err != nil {
			t.Fatalf("ValidateTask() error = %v", err)
		}
	}
	// ownsReading records an owns_checked on tree, later than every event so far.
	ownsReading := func(t *testing.T, dir, tree string, outside, markers []string) {
		t.Helper()
		ts := time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano)
		if err := AppendEvent(dir, Event{TS: ts, Task: "T1", Kind: "owns_checked", Tree: tree, Outside: outside, Markers: markers}); err != nil {
			t.Fatalf("append owns_checked: %v", err)
		}
	}
	cases := []struct {
		name string
		// setup records the case's events and returns the tree the pass is on
		// and the tree the issue #218 relaxation must name ("" for none).
		setup       func(t *testing.T, dir string) (tree, relaxed string)
		wantOutcome readingsOutcome
	}{
		{
			name: "complete reading",
			setup: func(t *testing.T, dir string) (string, string) {
				validate(t, dir)
				return hash(t, dir), ""
			},
			wantOutcome: readingsOK,
		},
		{
			name: "no reading",
			setup: func(t *testing.T, dir string) (string, string) {
				return hash(t, dir), ""
			},
			wantOutcome: readingsViolation,
		},
		{
			name: "later owns reading with markers",
			setup: func(t *testing.T, dir string) (string, string) {
				validate(t, dir)
				tree := hash(t, dir)
				ownsReading(t, dir, tree, nil, []string{"a.go"})
				return tree, ""
			},
			wantOutcome: readingsViolation,
		},
		{
			name: "later owns reading with paths outside owns",
			setup: func(t *testing.T, dir string) (string, string) {
				validate(t, dir)
				tree := hash(t, dir)
				ownsReading(t, dir, tree, []string{"c.go"}, nil)
				return tree, ""
			},
			wantOutcome: readingsViolation,
		},
		{
			name: "relaxation qualifies",
			setup: func(t *testing.T, dir string) (string, string) {
				validate(t, dir)
				measured := hash(t, dir)
				if err := os.WriteFile(filepath.Join(dir, "b.go"), []byte("package x\n"), 0o644); err != nil {
					t.Fatalf("write b.go: %v", err)
				}
				return hash(t, dir), measured
			},
			wantOutcome: readingsOK,
		},
		{
			name: "tree not in repository",
			setup: func(t *testing.T, dir string) (string, string) {
				return missing, ""
			},
			wantOutcome: readingsInconclusive,
		},
		{
			name: "empty tree",
			setup: func(t *testing.T, dir string) (string, string) {
				validate(t, dir)
				return "", ""
			},
			wantOutcome: readingsViolation,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir, err := initTask(t, []string{"exit 0"})
			if err != nil {
				t.Fatalf("initTask() error = %v", err)
			}
			logFinished(t, dir, "T1", "w1")
			tree, relaxed := tc.setup(t, dir)
			events, err := ReadEvents(dir)
			if err != nil {
				t.Fatalf("ReadEvents() error = %v", err)
			}
			header, _, err := AttemptBrief(dir, events, "T1")
			if err != nil {
				t.Fatalf("AttemptBrief() error = %v", err)
			}
			after := latestFinished(events, "T1")

			gotTree, ok, err := readingsForPass(dir, events, header, "T1", tree, after)
			if err != nil {
				t.Fatalf("readingsForPass() error = %v", err)
			}
			outcome, err := readingsOutcomeFor(dir, events, header, "T1", tree, after)
			if err != nil {
				t.Fatalf("readingsOutcomeFor() error = %v", err)
			}
			classified, classifiedTree, err := classifyReadings(dir, events, header, "T1", tree, after)
			if err != nil {
				t.Fatalf("classifyReadings() error = %v", err)
			}
			if ok != (outcome == readingsOK) {
				t.Errorf("readingsForPass ok = %v, readingsOutcomeFor = %d: inspect and verify disagree", ok, outcome)
			}
			if outcome != classified || gotTree != classifiedTree {
				t.Errorf("readingsOutcomeFor = %d and classifyReadings = %d (tree %q): the wrappers disagree", outcome, classified, classifiedTree)
			}
			if outcome != tc.wantOutcome {
				t.Errorf("outcome = %d, want %d", outcome, tc.wantOutcome)
			}
			if gotTree != relaxed {
				t.Errorf("relaxed tree = %q, want %q", gotTree, relaxed)
			}
		})
	}
}
