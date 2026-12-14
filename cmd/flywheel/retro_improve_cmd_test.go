package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/suzworx/flywheel/internal/flywheel"
)

// improveRun runs one `flywheel retro` form against dir and returns its exit
// code and its output.
func improveRun(t *testing.T, dir string, args ...string) (int, string) {
	t.Helper()
	var out, errb bytes.Buffer
	rc := retroMain(append(args, "--dir", dir), &out, &errb)
	return rc, out.String() + errb.String()
}

// seedLanded lands task T1 in a fresh ledger, so an improvement can cite it.
func seedLanded(t *testing.T, dir string) {
	t.Helper()
	if err := flywheel.AppendEvent(dir, flywheel.Event{Task: "T1", Kind: "landed"}); err != nil {
		t.Fatal(err)
	}
}

// TestRetroImproveCmd checks `flywheel retro improve`: a missing --metric exits
// 2, a task not landed exits 6, a landed task records I-1 and a second
// improvement without a task records I-2; the retro form still works with its
// positional after the flags.
func TestRetroImproveCmd(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	seedLanded(t, dir)
	base := []string{"improve", "--session", "lead", "--cause", "overran", "--change", "split the brief", "--expected", "100"}
	if rc, out := improveRun(t, dir, base...); rc != 2 || !strings.Contains(out, "--metric is required") {
		t.Fatalf("no metric: rc=%d out=%s, want 2", rc, out)
	}
	if rc, out := improveRun(t, dir, append(base, "--metric", "minutes", "--task", "T9")...); rc != 6 || !strings.Contains(out, "retro-not-landed") {
		t.Fatalf("task not landed: rc=%d out=%s, want 6", rc, out)
	}
	if rc, out := improveRun(t, dir, append(base, "--metric", "minutes", "--task", "T1")...); rc != 0 || !strings.Contains(out, "improvement I-1 recorded") {
		t.Fatalf("landed task: rc=%d out=%s, want 0 printing I-1", rc, out)
	}
	if rc, out := improveRun(t, dir, append(base, "--metric", "minutes")...); rc != 0 || !strings.Contains(out, "improvement I-2 recorded") {
		t.Fatalf("no task: rc=%d out=%s, want 0 printing I-2", rc, out)
	}
	if rc, out := improveRun(t, dir, "--session", "lead", "--none", "--note", "n", "T1"); rc != 0 || !strings.Contains(out, "no changes") {
		t.Fatalf("retro form: rc=%d out=%s, want 0", rc, out)
	}
}

// TestRetroOutcomeCmd checks `flywheel retro outcome`: no <I-n>, or both
// --kept and --dropped, exits 2; an unknown id exits 6; closing I-1 as kept
// records it (0) and closing it again is refused (6).
func TestRetroOutcomeCmd(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	seedLanded(t, dir)
	if rc, out := improveRun(t, dir, "improve", "--task", "T1", "--session", "lead", "--cause", "overran", "--change", "split the brief", "--metric", "minutes", "--expected", "100"); rc != 0 {
		t.Fatalf("improve: rc=%d out=%s", rc, out)
	}
	if rc, out := improveRun(t, dir, "outcome", "--session", "lead", "--kept", "--measured", "95"); rc != 2 {
		t.Fatalf("no positional: rc=%d out=%s, want 2", rc, out)
	}
	if rc, out := improveRun(t, dir, "outcome", "I-1", "--session", "lead", "--kept", "--dropped", "--measured", "95"); rc != 2 {
		t.Fatalf("both verdicts: rc=%d out=%s, want 2", rc, out)
	}
	if rc, out := improveRun(t, dir, "outcome", "I-9", "--session", "lead", "--kept", "--measured", "95"); rc != 6 {
		t.Fatalf("unknown id: rc=%d out=%s, want 6", rc, out)
	}
	if rc, out := improveRun(t, dir, "outcome", "I-1", "--session", "lead", "--kept", "--measured", "95"); rc != 0 || !strings.Contains(out, "kept") {
		t.Fatalf("kept: rc=%d out=%s, want 0 printing kept", rc, out)
	}
	if rc, out := improveRun(t, dir, "outcome", "I-1", "--session", "lead", "--kept", "--measured", "95"); rc != 6 {
		t.Fatalf("closed twice: rc=%d out=%s, want 6", rc, out)
	}
}

// TestRetroImprovementsCmd checks `flywheel retro improvements`: --status open
// lists only I-2; --json decodes to the two folded views with I-1 kept and
// measured 95; a bogus status exits 2; an empty ledger prints `no improvements`
// and, with --json, `[]`.
func TestRetroImprovementsCmd(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	seedLanded(t, dir)
	for _, args := range [][]string{
		{"improve", "--task", "T1", "--session", "lead", "--cause", "overran", "--change", "split", "--metric", "minutes", "--expected", "100"},
		{"improve", "--session", "lead", "--cause", "drift", "--change", "pin", "--metric", "retries", "--expected", "0"},
		{"outcome", "I-1", "--session", "lead", "--kept", "--measured", "95"},
	} {
		if rc, out := improveRun(t, dir, args...); rc != 0 {
			t.Fatalf("%v: rc=%d out=%s", args, rc, out)
		}
	}
	if rc, out := improveRun(t, dir, "improvements", "--status", "open"); rc != 0 || !strings.Contains(out, "I-2") || strings.Contains(out, "I-1") {
		t.Fatalf("--status open: rc=%d out=%s, want only I-2", rc, out)
	}
	rc, out := improveRun(t, dir, "improvements", "--json")
	var views []flywheel.ImprovementView
	if err := json.Unmarshal([]byte(out), &views); rc != 0 || err != nil {
		t.Fatalf("--json: rc=%d err=%v out=%s", rc, err, out)
	}
	if len(views) != 2 || views[0].ID != "I-1" || views[0].Status != "kept" || views[0].Measured != "95" {
		t.Fatalf("--json views = %+v, want I-1 kept measured 95 among two", views)
	}
	if rc, out := improveRun(t, dir, "improvements", "--status", "bogus"); rc != 2 {
		t.Fatalf("bogus status: rc=%d out=%s, want 2", rc, out)
	}
	empty := t.TempDir()
	if rc, out := improveRun(t, empty, "improvements"); rc != 0 || !strings.Contains(out, "no improvements") {
		t.Fatalf("empty: rc=%d out=%s, want no improvements", rc, out)
	}
	if rc, out := improveRun(t, empty, "improvements", "--json"); rc != 0 || strings.TrimSpace(out) != "[]" {
		t.Fatalf("empty --json: rc=%d out=%q, want []", rc, out)
	}
}
