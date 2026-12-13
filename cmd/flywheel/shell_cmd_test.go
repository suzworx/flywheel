package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/suzworx/flywheel/internal/flywheel"
)

// shellHelperEnv carries runShell's arguments to the re-executed test binary, separated by \x1f.
const shellHelperEnv = "FLYWHEEL_TEST_RUNSHELL_ARGS"

// TestShellCmdRun is the child the tests below re-run: with shellHelperEnv set it is runShell
// with those arguments (runShell exits, so it cannot run in the test process); otherwise it
// does nothing.
func TestShellCmdRun(t *testing.T) {
	t.Parallel()
	v, ok := os.LookupEnv(shellHelperEnv)
	if !ok {
		return
	}
	runShell(strings.Split(v, "\x1f"))
	os.Exit(0)
}

// shellChild runs TestShellCmdRun as flywheel shell with args in a child process and returns
// its stdout, its stderr and its exit code. The child's stdout is a pipe, not a terminal.
func shellChild(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestShellCmdRun$")
	cmd.Env = append(os.Environ(), shellHelperEnv+"="+strings.Join(args, "\x1f"))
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

// TestShellCmdFramesBadKeys checks that a --keys token no key names is a usage error.
func TestShellCmdFramesBadKeys(t *testing.T) {
	t.Parallel()
	_, errOut, code := shellChild(t, "--frames", "--keys", "<bad")
	if code != 2 || !strings.Contains(errOut, "<bad") {
		t.Errorf("shell --frames --keys <bad: exit %d, stderr %q; want 2 naming the token", code, errOut)
	}
}

// TestShellCmdUnexpectedArgument checks that a stray argument is a usage error.
func TestShellCmdUnexpectedArgument(t *testing.T) {
	t.Parallel()
	_, errOut, code := shellChild(t, "stray")
	if code != 2 || !strings.Contains(errOut, `"stray"`) {
		t.Errorf("shell stray: exit %d, stderr %q; want 2 naming the argument", code, errOut)
	}
}

// TestShellCmdPlainWhenNotTerminal checks that with stdout a pipe, shell prints the plain
// report once and exits 0.
func TestShellCmdPlainWhenNotTerminal(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, err := flywheel.Init(dir, false); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := flywheel.AppendEvent(dir, flywheel.Event{TS: "2026-09-27T12:00:00Z", Task: "P1", Kind: "planned"}); err != nil {
		t.Fatalf("AppendEvent: %v", err)
	}
	out, errOut, code := shellChild(t, "--dir", dir, "--now", "2026-09-27T12:05:00Z")
	if code != 0 || !strings.Contains(out, "Workshops:") || !strings.Contains(out, "P1") {
		t.Errorf("shell with a piped stdout: exit %d, stdout %q, stderr %q; want 0 and the plain report", code, out, errOut)
	}
}

// TestShellCmdFramesJSON checks that --frames prints one frame for the first screen and one
// after each key token, as JSON.
func TestShellCmdFramesJSON(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, err := flywheel.Init(dir, false); err != nil {
		t.Fatalf("Init: %v", err)
	}
	out, errOut, code := shellChild(t, "--dir", dir, "--frames", "--keys", "2 :", "--now", "2026-09-27T12:05:00Z")
	var frames []flywheel.Frame
	if code != 0 {
		t.Fatalf("shell --frames: exit %d, stderr %q", code, errOut)
	}
	if err := json.Unmarshal([]byte(out), &frames); err != nil {
		t.Fatalf("stdout is not JSON frames: %v\n%s", err, out)
	}
	if len(frames) != 3 || frames[1].Key != "2" || frames[2].Key != ":" {
		t.Errorf("frames = %d, keys %q; want 3 frames for \"2 :\"", len(frames), frameKeys(frames))
	}
}

// frameKeys lists the keys of frames, for a failure message.
func frameKeys(frames []flywheel.Frame) []string {
	var keys []string
	for _, f := range frames {
		keys = append(keys, f.Key)
	}
	return keys
}
