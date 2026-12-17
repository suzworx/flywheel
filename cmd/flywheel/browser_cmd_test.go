package main

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/suzworx/flywheel/internal/browser"
	"github.com/suzworx/flywheel/internal/flywheel"
)

func TestRefusedBrowserStepExits6(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		err     error
		code    int
		wantMsg string
	}{
		{"refused", fmt.Errorf("type into e1: %w, it is a password field", browser.ErrRefused), 6, "type into e1: refused"},
		{"plain", errors.New("type into e1: no such node"), 1, "no such node"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			do := func(browser.Step) (string, error) { return "", c.err }
			steps := []browser.Step{{Verb: "type", Args: []string{"e1", "secret"}}}
			var stdout, stderr bytes.Buffer
			code := runSteps(do, dir, &browserOptions{task: "B1", session: "S1"}, steps, false, &stdout, &stderr)
			if code != c.code {
				t.Errorf("runSteps = %d, want %d (stderr %q)", code, c.code, stderr.String())
			}
			if !strings.Contains(stderr.String(), c.wantMsg) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), c.wantMsg)
			}
			evs, err := flywheel.ReadEvents(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(evs) != 1 || evs[0].RC == nil || *evs[0].RC != c.code {
				t.Fatalf("events = %+v, want one browser event with rc %d", evs, c.code)
			}
		})
	}
}

func TestRefusedLentStepWrapsErrRefused(t *testing.T) {
	t.Parallel()
	msg := "refused: a password or payment field; flywheel never types into one"
	if err := lentError(msg); !errors.Is(err, browser.ErrRefused) || err.Error() != msg {
		t.Errorf("lentError(%q) = %q, want the same text wrapping ErrRefused", msg, err)
	}
	if err := lentError("no lent tab"); errors.Is(err, browser.ErrRefused) || err.Error() != "no lent tab" {
		t.Errorf("lentError(no lent tab) = %v, want a plain error", err)
	}
}

// browserLedger returns a ledger dir in which unit B1 is planned on a brief
// that grants tools: browser when granted is true.
func browserLedger(t *testing.T, granted bool) string {
	t.Helper()
	dir := t.TempDir()
	brief := "owns: none\nneeds: none\n"
	if granted {
		brief += "tools: browser\n"
	}
	brief += "gate: exit 0\n\n# TASK\n"
	if err := os.WriteFile(filepath.Join(dir, "brief.txt"), []byte(brief), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := flywheel.AppendEvent(dir, flywheel.Event{Task: "B1", Kind: "planned", Brief: "brief.txt"}); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestBrowserUsageErrors(t *testing.T) {
	t.Parallel()
	dir := browserLedger(t, true)
	cases := []struct {
		name string
		args []string
		rc   int
		msg  string
	}{
		{"no args", nil, 2, "usage: flywheel browser"},
		{"unknown verb", []string{"fly", "--task", "B1", "--dir", dir}, 2, "unknown step"},
		{"click without a ref", []string{"click", "--task", "B1", "--dir", dir}, 2, "click needs <ref>"},
		{"no task", []string{"snapshot", "--task=", "--dir", dir}, 2, "name the unit with --task"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var out, errb bytes.Buffer
			if rc := browserMain(c.args, &out, &errb); rc != c.rc || !strings.Contains(errb.String(), c.msg) {
				t.Errorf("browserMain(%v) = %d, stderr %q; want %d with %q", c.args, rc, errb.String(), c.rc, c.msg)
			}
		})
	}
}

func TestBrowserRefusals(t *testing.T) {
	t.Parallel()
	ungranted := browserLedger(t, false)
	granted := browserLedger(t, true)
	cases := []struct {
		name string
		args []string
		rc   int
		msg  string
	}{
		{"brief without the grant", []string{"snapshot", "--task", "B1", "--dir", ungranted}, 6, "no `tools: browser` line"},
		{"no page yet", []string{"eval", "1", "--task", "B1", "--dir", granted}, 1, "no page is open: run flywheel browser open <url> first"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var out, errb bytes.Buffer
			if rc := browserMain(c.args, &out, &errb); rc != c.rc || !strings.Contains(errb.String(), c.msg) {
				t.Errorf("browserMain(%v) = %d, stderr %q; want %d with %q", c.args, rc, errb.String(), c.rc, c.msg)
			}
		})
	}
}

func TestBrowserScriptBadLine(t *testing.T) {
	t.Parallel()
	dir := browserLedger(t, true)
	script := filepath.Join(t.TempDir(), "script.txt")
	if err := os.WriteFile(script, []byte("snapshot\n# a comment\nclick\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	rc := browserMain([]string{"run", script, "--task", "B1", "--dir", dir}, &out, &errb)
	if rc != 2 || !strings.Contains(errb.String(), "line 3") {
		t.Errorf("run with a bad line 3 = %d, stderr %q; want 2 naming line 3", rc, errb.String())
	}
	if out.Len() != 0 {
		t.Errorf("run printed %q before any step; a script is parsed before anything runs", out.String())
	}
}

// TestBrowserLive drives a real browser: open a page written to a temp file,
// then evaluate its title, with each command recorded in the ledger.
func TestBrowserLive(t *testing.T) {
	t.Parallel()
	if _, err := browser.Find(); err != nil {
		t.Skipf("no browser: %v", err)
	}
	if runtime.GOOS == "linux" && os.Getenv("FLYWHEEL_BROWSER_LIVE") != "1" {
		t.Skip("linux: set FLYWHEEL_BROWSER_LIVE=1 to drive a browser here (the internal/browser live test covers it)")
	}
	dir := browserLedger(t, true)
	page := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(page, []byte("<!doctype html><title>Demo</title><h1>Hello</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(page)}
	if runtime.GOOS == "windows" {
		u.Path = "/" + u.Path
	}
	var out, errb bytes.Buffer
	if rc := browserMain([]string{"open", u.String(), "--task", "B1", "--dir", dir}, &out, &errb); rc != 0 {
		t.Fatalf("open: exit %d, stderr %q", rc, errb.String())
	}
	t.Logf("open printed: %s", strings.TrimSpace(out.String()))
	out.Reset()
	if rc := browserMain([]string{"eval", "document.title", "--task", "B1", "--dir", dir}, &out, &errb); rc != 0 {
		t.Fatalf("eval: exit %d, stderr %q", rc, errb.String())
	}
	if got := strings.TrimSpace(out.String()); got != `"Demo"` {
		t.Errorf("eval document.title printed %q, want \"Demo\"", got)
	}
	evs, err := flywheel.ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range evs {
		if e.Kind == "browser" && e.Task == "B1" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("ledger has %d browser events, want 2", n)
	}
}

// TestBrowserLentRefusesOpenAndEval checks that a lent tab, the user's own page,
// refuses open and eval before anything else, with exit 2.
func TestBrowserLentRefusesOpenAndEval(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"--lent", "eval", "x", "--task", "t"},
		{"--lent", "open", "https://example.com/", "--task", "t"},
	} {
		var out, errb bytes.Buffer
		if rc := browserMain(args, &out, &errb); rc != 2 || !strings.Contains(errb.String(), "open and eval are not available on a lent tab") {
			t.Errorf("browserMain(%v) = %d, stderr %q; want 2 refusing the lent tab", args, rc, errb.String())
		}
	}
}
