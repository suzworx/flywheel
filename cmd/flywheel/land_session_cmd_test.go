package main

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// runLandSessionHelperEnv carries runLand's arguments to the re-executed test
// binary, separated by \x1f, so a test can observe its exit status.
const runLandSessionHelperEnv = "FLYWHEEL_TEST_RUNLANDSESSION_ARGS"

// runLandSessionProcess runs runLand(args) in a child copy of the test binary
// and returns its stderr and exit code.
func runLandSessionProcess(t *testing.T, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestLandSessionCmd$")
	cmd.Env = append(os.Environ(), runLandSessionHelperEnv+"="+strings.Join(args, "\x1f"))
	var stderr strings.Builder
	cmd.Stderr = &stderr
	err := cmd.Run()
	var e *exec.ExitError
	if errors.As(err, &e) {
		return stderr.String(), e.ExitCode()
	}
	if err != nil {
		t.Fatalf("run child: %v", err)
	}
	return stderr.String(), 0
}

// TestLandSessionCmd checks land accepts --session with --commit (a lead
// session recording the landing) and still refuses --exception without it.
func TestLandSessionCmd(t *testing.T) {
	t.Parallel()
	if v, ok := os.LookupEnv(runLandSessionHelperEnv); ok {
		runLand(strings.Split(v, "\x1f"))
		os.Exit(0)
	}
	dir := t.TempDir()
	stderr, _ := runLandSessionProcess(t, "T1", "--commit", "abc1234", "--session", "lead-1", "--dir", dir)
	if strings.Contains(stderr, "--session requires --exception") {
		t.Errorf("land --commit --session: stderr %q still refuses --session without --exception", stderr)
	}
	stderr, code := runLandSessionProcess(t, "T1", "--commit", "abc1234", "--exception", "E", "--dir", dir)
	if code != 2 || !strings.Contains(stderr, "--exception requires --session") {
		t.Errorf("land --exception without --session: exit %d, stderr %q; want exit 2 naming %q", code, stderr, "--exception requires --session")
	}
}
