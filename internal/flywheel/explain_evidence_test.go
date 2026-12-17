package flywheel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestExplainEvidence checks --evidence prints a recorded gate log, caps a
// large one with a note, and refuses a path with .., a path outside
// .flywheel/evidence/, one no event of the task recorded, and an unknown task.
func TestExplainEvidence(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTestFile(t, dir, ".flywheel/evidence/T1/r1/gate-1.log", "ok gate one\n")
	writeTestFile(t, dir, ".flywheel/evidence/T1/r1/gate-2.log", strings.Repeat("x", evidenceCap+10))
	writeTestFile(t, dir, ".flywheel/evidence/T2/r1/gate-1.log", "other unit\n")
	writeTestFile(t, dir, ".flywheel/secret.txt", "secret\n")
	events := []Event{
		{TS: "2026-12-17T10:00:00Z", Task: "T1", Kind: "planned"},
		{TS: "2026-12-17T10:01:00Z", Task: "T1", Kind: "validated", Gate: "1", Path: ".flywheel/evidence/T1/r1/gate-1.log"},
		{TS: "2026-12-17T10:02:00Z", Task: "T1", Kind: "validated", Gate: "2", Path: filepath.Join(dir, ".flywheel", "evidence", "T1", "r1", "gate-2.log")},
		{TS: "2026-12-17T10:03:00Z", Task: "T1", Kind: "note", Path: ".flywheel/secret.txt"},
		{TS: "2026-12-17T10:04:00Z", Task: "T2", Kind: "validated", Gate: "1", Path: ".flywheel/evidence/T2/r1/gate-1.log"},
	}
	got, err := ExplainEvidence(dir, events, "T1", ".flywheel/evidence/T1/r1/gate-1.log")
	if err != nil || got != "ok gate one\n" {
		t.Errorf("good path: %q, %v; want the log", got, err)
	}
	got, err = ExplainEvidence(dir, events, "T1", filepath.Join(".flywheel", "evidence", "T1", "r1", "gate-2.log"))
	if err != nil || !strings.HasSuffix(got, "evidence truncated at 1 MiB of 1048586 bytes]\n") || len(got) > evidenceCap+100 {
		t.Errorf("large log: len %d, %v; want 1 MiB and a truncation note", len(got), err)
	}
	for _, c := range []struct{ p, want string }{
		{".flywheel/evidence/../secret.txt", ".. is refused"},
		{".flywheel/secret.txt", "not inside .flywheel/evidence/"},
		{filepath.Join(dir, ".flywheel", "secret.txt"), "not inside .flywheel/evidence/"},
		{".flywheel/evidence/T2/r1/gate-1.log", "no event of task T1 recorded it"},
	} {
		if _, err := ExplainEvidence(dir, events, "T1", c.p); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want %q", c.p, err, c.want)
		}
	}
	if _, err := ExplainEvidence(dir, events, "NOPE", ".flywheel/evidence/T1/r1/gate-1.log"); err == nil || !strings.Contains(err.Error(), "no events for task") {
		t.Errorf("unknown task: error %v, want no events for task", err)
	}
}

// TestExplainEvidenceSymlinkEscape checks a recorded evidence path that is a
// symlink out of .flywheel/evidence/ is refused.
func TestExplainEvidenceSymlinkEscape(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTestFile(t, dir, ".flywheel/secret.txt", "secret\n")
	if err := os.MkdirAll(filepath.Join(dir, ".flywheel", "evidence", "T1"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, ".flywheel", "evidence", "T1", "gate-1.log")
	if err := os.Symlink(filepath.Join(dir, ".flywheel", "secret.txt"), link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	events := []Event{
		{TS: "2026-12-17T10:00:00Z", Task: "T1", Kind: "planned"},
		{TS: "2026-12-17T10:01:00Z", Task: "T1", Kind: "validated", Gate: "1", Path: ".flywheel/evidence/T1/gate-1.log"},
	}
	if _, err := ExplainEvidence(dir, events, "T1", ".flywheel/evidence/T1/gate-1.log"); err == nil || !strings.Contains(err.Error(), "resolves outside") {
		t.Errorf("symlink escape: error %v, want resolves outside", err)
	}
}
