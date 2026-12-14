package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/suzworx/flywheel/internal/flywheel"
)

// clockLedger is a dir whose ledger holds goal G with one build unit U1 that
// ran three minutes, against a one-minute build budget.
func clockLedger(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	events := []flywheel.Event{
		{TS: "2026-12-13T10:00:00Z", Kind: "planned", Task: "U1", GoalID: "G", Header: &flywheel.BriefHeader{Workshop: "build"}},
		{TS: "2026-12-13T10:03:00Z", Kind: "note", Task: "U1", Note: "built"},
	}
	if err := flywheel.AppendEvents(dir, events); err != nil {
		t.Fatalf("AppendEvents: %v", err)
	}
	body := `{"version":1,"workers":[{"name":"sim","adapter":"sim","model":"sim"}],"workshops":[{"name":"build","budget":"1m"}]}`
	if err := os.WriteFile(filepath.Join(dir, ".flywheel", "config.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// runClockCmd runs clockMain and returns its stdout, stderr and exit code.
func runClockCmd(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := clockMain(args, &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}

// clockSignalCount is the number of workshop-over signals in the ledger.
func clockSignalCount(t *testing.T, dir string) int {
	t.Helper()
	events, err := flywheel.ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents: %v", err)
	}
	n := 0
	for _, e := range events {
		if e.Kind == "signal" && e.Signal == "workshop-over" {
			n++
		}
	}
	return n
}

// TestClockUsage checks a missing goal, two goals and a bad flag exit 2, and
// an unknown goal exits 1.
func TestClockUsage(t *testing.T) {
	t.Parallel()
	dir := clockLedger(t)
	if _, stderr, code := runClockCmd(t, "--dir", dir); code != 2 || !strings.Contains(stderr, "usage: "+clockUsageLine) {
		t.Errorf("no goal: exit %d, stderr %q; want exit 2 with the usage line", code, stderr)
	}
	if _, _, code := runClockCmd(t, "G", "H", "--dir", dir); code != 2 {
		t.Errorf("two goals: exit %d; want 2", code)
	}
	if _, _, code := runClockCmd(t, "G", "--bogus", "--dir", dir); code != 2 {
		t.Errorf("bad flag: exit %d; want 2", code)
	}
	if _, stderr, code := runClockCmd(t, "nope", "--dir", dir); code != 1 || !strings.Contains(stderr, "flywheel clock: ") {
		t.Errorf("unknown goal: exit %d, stderr %q; want exit 1", code, stderr)
	}
}

// TestClockText checks the text report names the over workshop and the
// signal line, and that the ledger gains one workshop-over signal.
func TestClockText(t *testing.T) {
	t.Parallel()
	dir := clockLedger(t)
	stdout, stderr, code := runClockCmd(t, "G", "--dir", dir)
	if code != 0 {
		t.Fatalf("clock: exit %d, stderr %q; want 0", code, stderr)
	}
	for _, want := range []string{"build", "3:00", "1:00", "OVER", "signal workshop-over on U1"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("text output missing %q:\n%s", want, stdout)
		}
	}
	if n := clockSignalCount(t, dir); n != 1 {
		t.Errorf("signals in ledger = %d; want 1", n)
	}
}

// TestClockSignalOnce checks a second run appends no second signal, and that
// --no-signal appends none.
func TestClockSignalOnce(t *testing.T) {
	t.Parallel()
	dir := clockLedger(t)
	if _, _, code := runClockCmd(t, "G", "--dir", dir); code != 0 {
		t.Fatalf("first run: exit %d; want 0", code)
	}
	stdout, _, code := runClockCmd(t, "G", "--dir", dir)
	if code != 0 || strings.Contains(stdout, "signal ") {
		t.Errorf("second run: exit %d, stdout %q; want exit 0 and no signal line", code, stdout)
	}
	if n := clockSignalCount(t, dir); n != 1 {
		t.Errorf("signals after a second run = %d; want 1", n)
	}

	quiet := clockLedger(t)
	if _, _, code := runClockCmd(t, "G", "--no-signal", "--dir", quiet); code != 0 {
		t.Fatalf("--no-signal: exit %d; want 0", code)
	}
	if n := clockSignalCount(t, quiet); n != 0 {
		t.Errorf("signals with --no-signal = %d; want 0", n)
	}
}

// TestClockJSON checks --json parses, reports the build workshop as over and
// lists the signal it appended.
func TestClockJSON(t *testing.T) {
	t.Parallel()
	dir := clockLedger(t)
	stdout, stderr, code := runClockCmd(t, "--json", "G", "--dir", dir)
	if code != 0 {
		t.Fatalf("clock --json: exit %d, stderr %q; want 0", code, stderr)
	}
	var out clockOutput
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("clock --json does not parse: %v\n%s", err, stdout)
	}
	if len(out.Clock.Workshops) != 1 || !out.Clock.Workshops[0].Over {
		t.Errorf("clock.workshops = %+v; want one over workshop", out.Clock.Workshops)
	}
	if len(out.Signals) != 1 || out.Signals[0].Signal != "workshop-over" {
		t.Errorf("signals = %+v; want one workshop-over", out.Signals)
	}
}
