package flywheel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestInspectRefusesRelaxedPassAfterOutsideReading reproduces an inconsistent
// T3: a clean reading on tree T, a change outside owns, then a validate on the
// new tree whose owns reading finds that path outside owns. The issue #218
// relaxation used to accept the pass from T anyway, although the current
// tree's own latest owns reading is not clean; inspect must refuse it with the
// outside-owns T3 refusal, as it does when no other tree qualifies.
func TestInspectRefusesRelaxedPassAfterOutsideReading(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	logFinished(t, dir, "T1", "w1")
	if _, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir}); err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatalf("write b.go: %v", err)
	}
	// The second validate measures the new tree: gates pass, owns finds b.go.
	_, _ = ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	err = InspectTask(dir, "T1", InspectOptions{Dir: dir, Verdict: "pass", Session: "i1"})
	if err == nil {
		t.Fatal("InspectTask() accepted a pass whose current tree's latest owns reading found b.go outside owns")
	}
	if got := refusalRule(t, err); got != "T3" {
		t.Errorf("rule = %q, want T3", got)
	}
	if !strings.Contains(err.Error(), "found paths outside owns: b.go") {
		t.Errorf("refusal = %v, want the outside-owns T3 refusal naming b.go", err)
	}
}

// TestVerifyT3RefusesPassAfterOutsideReading is the audit side of the same
// rule: a clean reading on tree T, then an owns reading on the current tree
// that found b.go outside owns, then an inspected pass on the current tree.
// The issue #218 relaxation must not excuse that pass, so verify reports T3
// failing.
func TestVerifyT3RefusesPassAfterOutsideReading(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	logFinished(t, dir, "T1", "w1")
	if _, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir}); err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatalf("write b.go: %v", err)
	}
	current, err := treeHash(dir)
	if err != nil {
		t.Fatalf("treeHash() error = %v", err)
	}
	// Recorded directly, as an inspect that skipped T3 would have: the pass
	// relies on the first tree although the current tree's reading found b.go.
	// Before the second validate, the same pass is the issue #218 relaxation
	// and verify accepts it.
	pass := Event{TS: time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano), Task: "T1", Kind: "inspected", Verdict: "pass", Session: "i1", Persona: "inspector", Tree: current}
	_, _ = ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err := AppendEvent(dir, pass); err != nil {
		t.Fatalf("append inspected: %v", err)
	}
	if fails := verifyAll(t, dir, "T1"); !fails["T3"] {
		t.Error("verify accepted a pass recorded after the current tree's owns reading found b.go outside owns (T3)")
	}
}

// TestInspectRefusesPassAfterSameTreeOutsideReading checks the latest owns
// reading of the current tree wins: a clean validate, then a later owns reading
// on the same tree that found c.go outside owns. The clean reading earlier on
// that tree no longer satisfies T3, so inspect refuses with the outside-owns
// refusal.
func TestInspectRefusesPassAfterSameTreeOutsideReading(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	logFinished(t, dir, "T1", "w1")
	if _, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir}); err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	tree, err := treeHash(dir)
	if err != nil {
		t.Fatalf("treeHash() error = %v", err)
	}
	later := time.Now().Add(time.Second).UTC().Format(time.RFC3339Nano)
	if err := AppendEvent(dir, Event{TS: later, Task: "T1", Kind: "owns_checked", Tree: tree, Outside: []string{"c.go"}}); err != nil {
		t.Fatalf("append owns_checked: %v", err)
	}
	err = InspectTask(dir, "T1", InspectOptions{Dir: dir, Verdict: "pass", Session: "i1"})
	if err == nil {
		t.Fatal("InspectTask() accepted a pass whose tree's latest owns reading found c.go outside owns")
	}
	if got := refusalRule(t, err); got != "T3" {
		t.Errorf("rule = %q, want T3", got)
	}
	if !strings.Contains(err.Error(), "found paths outside owns: c.go") {
		t.Errorf("refusal = %v, want the outside-owns T3 refusal naming c.go", err)
	}
}
