package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/suzworx/flywheel/internal/flywheel"
)

// runExplainHelperEnv carries runExplain's arguments to the re-executed test
// binary, separated by \x1f, so a test can observe its output and exit.
const runExplainHelperEnv = "FLYWHEEL_TEST_RUNEXPLAIN_ARGS"

// runExplainProcess runs runExplain(args) in a child copy of the test binary
// and returns its stdout, stderr and exit code.
func runExplainProcess(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestExplainDiffCmd$")
	cmd.Env = append(os.Environ(), runExplainHelperEnv+"="+strings.Join(args, "\x1f"))
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var e *exec.ExitError
	if errors.As(err, &e) {
		return stdout.String(), stderr.String(), e.ExitCode()
	}
	if err != nil {
		t.Fatalf("run child: %v", err)
	}
	return stdout.String(), stderr.String(), 0
}

// gitIn runs git in dir with a test identity and no CRLF translation.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := append([]string{"-c", "core.autocrlf=false", "-c", "gc.auto=0", "-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)
	out, err := exec.Command("git", append([]string{"-C", dir}, full...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// TestExplainDiffCmd checks explain --diff prints a landed unit's patch and
// exits 0, exits 1 naming "no change to show" for a unit without one, and
// refuses --json with --diff (and --evidence with --diff) as a usage error;
// --evidence refuses a path that leaves .flywheel/evidence/.
func TestExplainDiffCmd(t *testing.T) {
	t.Parallel()
	if v, ok := os.LookupEnv(runExplainHelperEnv); ok {
		runExplain(strings.Split(v, "\x1f"))
		os.Exit(0)
	}
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "a.txt")
	gitIn(t, dir, "commit", "-q", "-m", "init")
	head := gitIn(t, dir, "rev-parse", "HEAD")
	if err := flywheel.AppendEvents(dir, []flywheel.Event{
		{Task: "T1", Kind: "planned", Brief: "b.txt"},
		{Task: "T1", Kind: "landed", Commit: head},
		{Task: "T2", Kind: "planned", Brief: "b.txt"},
	}); err != nil {
		t.Fatalf("append events: %v", err)
	}
	out, stderr, code := runExplainProcess(t, "T1", "--diff", "--dir", dir)
	if code != 0 || !strings.Contains(out, "+one") {
		t.Errorf("explain T1 --diff: exit %d, stdout %q, stderr %q; want exit 0 and the patch", code, out, stderr)
	}
	_, stderr, code = runExplainProcess(t, "T2", "--diff", "--dir", dir)
	if code != 1 || !strings.Contains(stderr, "no change to show") {
		t.Errorf("explain T2 --diff: exit %d, stderr %q; want exit 1 naming no change to show", code, stderr)
	}
	_, _, code = runExplainProcess(t, "T1", "--json", "--diff", "--dir", dir)
	if code != 2 {
		t.Errorf("explain --json --diff: exit %d, want 2", code)
	}
	_, _, code = runExplainProcess(t, "T1", "--evidence", ".flywheel/evidence/x.log", "--diff", "--dir", dir)
	if code != 2 {
		t.Errorf("explain --evidence --diff: exit %d, want 2", code)
	}
	_, stderr, code = runExplainProcess(t, "T1", "--evidence", "../events.jsonl", "--dir", dir)
	if code != 1 || !strings.Contains(stderr, "refused") {
		t.Errorf("explain --evidence ../events.jsonl: exit %d, stderr %q; want exit 1 refusing it", code, stderr)
	}
}
