package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/suzworx/flywheel/internal/flywheel"
)

// gapsRepo is a temp Go repository with a go.mod and a test file, and no ledger.
func gapsRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "x_test.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestToolroomGapsText: a Go repository with no skills lacks a build skill, and
// the text report ends with the totals.
func TestToolroomGapsText(t *testing.T) {
	t.Parallel()
	dir := gapsRepo(t)
	code, out, errs := runToolroomCmd("gaps", "--dir", dir)
	if code != 0 {
		t.Fatalf("gaps exit %d; stderr %s", code, errs)
	}
	for _, want := range []string{"build missing a go skill", "0 present"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout %q missing %q", out, want)
		}
	}
}

// TestToolroomGapsJSON: --json prints the gaps as an array that parses.
func TestToolroomGapsJSON(t *testing.T) {
	t.Parallel()
	dir := gapsRepo(t)
	code, out, errs := runToolroomCmd("gaps", "--json", "--dir", dir)
	if code != 0 {
		t.Fatalf("gaps --json exit %d; stderr %s", code, errs)
	}
	var gaps []flywheel.Gap
	if err := json.Unmarshal([]byte(out), &gaps); err != nil {
		t.Fatalf("gaps --json output %q does not parse: %v", out, err)
	}
	found := false
	for _, g := range gaps {
		found = found || (g.Workshop == "build" && g.Status == "missing")
	}
	if !found {
		t.Errorf("json gaps %+v have no missing build gap", gaps)
	}
}

// TestToolroomDiscover: discover prints its header and a gh search line for the
// missing test gap, and fetches nothing.
func TestToolroomDiscover(t *testing.T) {
	t.Parallel()
	dir := gapsRepo(t)
	code, out, errs := runToolroomCmd("discover", "--dir", dir)
	if code != 0 {
		t.Fatalf("discover exit %d; stderr %s", code, errs)
	}
	for _, want := range []string{"# discover prints search commands", `gh search repos "go test claude skill" --limit 10`} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout %q missing %q", out, want)
		}
	}
}

// TestToolroomGapsUsage: a positional argument exits 2 for gaps and discover.
func TestToolroomGapsUsage(t *testing.T) {
	t.Parallel()
	dir := gapsRepo(t)
	for _, sub := range []string{"gaps", "discover"} {
		if code, _, errs := runToolroomCmd(sub, "extra", "--dir", dir); code != 2 {
			t.Errorf("%s with a positional argument exit %d, want 2; stderr %q", sub, code, errs)
		}
	}
}
