package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/suzworx/flywheel/internal/browser"
	"github.com/suzworx/flywheel/internal/flywheel"
)

// TestTourUsageErrors: no positional, two positionals, a bad viewport, a --cfg
// that is not a JSON object and no --task are all usage (exit 2).
func TestTourUsageErrors(t *testing.T) {
	t.Parallel()
	dir := browserLedger(t, true)
	cases := []struct {
		name string
		args []string
		msg  string
	}{
		{"no positional", []string{"--task", "B1", "--dir", dir}, "usage: flywheel tour"},
		{"two positionals", []string{"a.html", "b.html", "--task", "B1", "--dir", dir}, "usage: flywheel tour"},
		{"bad viewport", []string{"a.html", "--task", "B1", "--dir", dir, "--viewport", "0x844"}, "--viewport"},
		{"cfg not an object", []string{"a.html", "--task", "B1", "--dir", dir, "--cfg", "[1]"}, "--cfg"},
		{"no task", []string{"a.html", "--task=", "--dir", dir}, "name the unit with --task"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var out, errb bytes.Buffer
			if rc := tourMain(c.args, &out, &errb); rc != 2 || !strings.Contains(errb.String(), c.msg) {
				t.Errorf("tourMain(%v) = %d, stderr %q; want 2 with %q", c.args, rc, errb.String(), c.msg)
			}
		})
	}
}

// TestTourRefusal: a brief without `tools: browser` is refused (exit 6) before
// the script is read or a browser launched.
func TestTourRefusal(t *testing.T) {
	t.Parallel()
	dir := browserLedger(t, false)
	var out, errb bytes.Buffer
	args := []string{"a.html", "--task", "B1", "--dir", dir}
	if rc := tourMain(args, &out, &errb); rc != 6 || !strings.Contains(errb.String(), "no `tools: browser` line") {
		t.Errorf("tourMain(%v) = %d, stderr %q; want 6 naming the missing grant", args, rc, errb.String())
	}
}

// tourFixture writes a tiny prototype page and a tour script whose
// window.__tour resolves to the counts object literal given.
func tourFixture(t *testing.T, counts string) (page, script string) {
	t.Helper()
	dir := t.TempDir()
	page = filepath.Join(dir, "proto.html")
	script = filepath.Join(dir, "tour.js")
	js := `window.__tour = (async () => { window.__tourReport = {counts: ` + counts + `, screens: {home: document.title}}; return ` + counts + `; })();`
	if err := os.WriteFile(page, []byte("<!doctype html><title>Proto</title><h1>Hello</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte(js), 0o644); err != nil {
		t.Fatal(err)
	}
	return page, script
}

// tourLive skips unless a browser is installed and this host may drive one.
func tourLive(t *testing.T) {
	t.Helper()
	if _, err := browser.Find(); err != nil {
		t.Skipf("no browser: %v", err)
	}
	if runtime.GOOS == "linux" && os.Getenv("FLYWHEEL_BROWSER_LIVE") != "1" {
		t.Skip("linux: set FLYWHEEL_BROWSER_LIVE=1 to drive a browser here")
	}
}

// TestTourLive runs a one-screen tour in a real browser: exit 0, the counts
// line, the report written with screens.home, and one tour event recorded.
func TestTourLive(t *testing.T) {
	t.Parallel()
	tourLive(t)
	dir := browserLedger(t, true)
	page, script := tourFixture(t, `{screens: 1, errors: 0}`)
	out := filepath.Join(t.TempDir(), "report.json")
	var stdout, stderr bytes.Buffer
	rc := tourMain([]string{page, "--task", "B1", "--dir", dir, "--script", script, "--out", out}, &stdout, &stderr)
	if rc != 0 || !strings.HasPrefix(stdout.String(), "screens 1 · errors 0\n") {
		t.Fatalf("tour: exit %d, stdout %q, stderr %q", rc, stdout.String(), stderr.String())
	}
	t.Logf("tour printed: %s", strings.TrimSpace(stdout.String()))
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var rep struct {
		Screens map[string]string `json:"screens"`
	}
	if err := json.Unmarshal(raw, &rep); err != nil || rep.Screens["home"] != "Proto" {
		t.Errorf("report = %s, %v; want screens.home \"Proto\"", raw, err)
	}
	evs, err := flywheel.ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range evs {
		if e.Kind == "browser" && e.Task == "B1" && strings.HasPrefix(e.Note, "tour ") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("ledger has %d tour events, want 1", n)
	}
}

// TestTourGaugeFailure: a tour whose gauge other than screens is above zero
// exits 5 and still prints its counts.
func TestTourGaugeFailure(t *testing.T) {
	t.Parallel()
	tourLive(t)
	dir := browserLedger(t, true)
	page, script := tourFixture(t, `{screens: 1, contrast: 3}`)
	var stdout, stderr bytes.Buffer
	rc := tourMain([]string{page, "--task", "B1", "--dir", dir, "--script", script}, &stdout, &stderr)
	if rc != 5 || !strings.HasPrefix(stdout.String(), "screens 1 · contrast 3\n") {
		t.Errorf("tour with contrast 3: exit %d, stdout %q, stderr %q; want 5 and the counts", rc, stdout.String(), stderr.String())
	}
}
