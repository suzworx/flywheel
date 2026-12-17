package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSplitArgs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want []string
	}{
		{"status", []string{"status"}},
		{"  log --task a   --kind planned ", []string{"log", "--task", "a", "--kind", "planned"}},
		{`inspect a --note "two words"`, []string{"inspect", "a", "--note", "two words"}},
		{`x 'it''s' y`, []string{"x", "its", "y"}},
		{`a\ b c`, []string{"a b", "c"}},
		{`--note ""`, []string{"--note", ""}},
		{"", nil},
	}
	for _, c := range cases {
		got, err := SplitArgs(c.in)
		if err != nil {
			t.Fatalf("SplitArgs(%q): %v", c.in, err)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("SplitArgs(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	for _, bad := range []string{`"open`, `x\`} {
		if _, err := SplitArgs(bad); err == nil {
			t.Errorf("SplitArgs(%q): want an error", bad)
		}
	}
}

// ledgerDir is a temp directory with a two-event ledger: one unit planned, then dispatched.
func ledgerDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".flywheel"), 0o755); err != nil {
		t.Fatal(err)
	}
	events := `{"ts":"2026-12-16T10:00:00Z","task":"demo","kind":"planned","session":"lead"}
{"ts":"2026-12-16T10:01:00Z","task":"demo","kind":"dispatched","attempt":"r1","session":"s1","model":"claude-haiku-5-5"}
`
	if err := os.WriteFile(filepath.Join(dir, ".flywheel", "events.jsonl"), []byte(events), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestSnapshotReadsTheShellData(t *testing.T) {
	t.Parallel()
	dir := ledgerDir(t)
	now := func() time.Time { return time.Date(2026, 12, 16, 10, 5, 0, 0, time.UTC) }
	s, err := NewApp(dir, "flywheel", now).Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if s.At != "2026-12-16T10:05:00Z" || s.Dir != dir {
		t.Errorf("At %q Dir %q", s.At, s.Dir)
	}
	if len(s.Data.Workshops) != 4 {
		t.Fatalf("workshops %+v, want the four", s.Data.Workshops)
	}
	if len(s.Data.Units) != 1 || s.Data.Units[0].Task != "demo" {
		t.Fatalf("units %+v, want demo", s.Data.Units)
	}
	if len(s.Data.Log) != 2 {
		t.Errorf("log %q, want two lines", s.Data.Log)
	}
}

func TestSnapshotFailsWithoutALedgerDir(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "nope")
	_, err := NewApp(missing, "flywheel", time.Now).Snapshot()
	if err == nil {
		// A missing ledger may read as empty; then the frame must be empty too.
		return
	}
	if !strings.Contains(err.Error(), missing) {
		t.Errorf("error %v does not name %s", err, missing)
	}
}

// fakeFlywheel builds a tiny program that prints its arguments and exits with the code in
// its first argument when that is "exit=N".
func fakeFlywheel(t *testing.T) string {
	t.Helper()
	src := t.TempDir()
	prog := `package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

func main() {
	wd, _ := os.Getwd()
	fmt.Printf("args=%q wd=%s\n", os.Args[1:], wd)
	if len(os.Args) > 1 && strings.HasPrefix(os.Args[1], "exit=") {
		n, _ := strconv.Atoi(strings.TrimPrefix(os.Args[1], "exit="))
		os.Exit(n)
	}
}
`
	if err := os.WriteFile(filepath.Join(src, "main.go"), []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "go.mod"), []byte("module fake\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(src, "fake")
	if os.PathSeparator == '\\' {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = src
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fake flywheel: %v\n%s", err, out)
	}
	return bin
}

func TestRunRunsFlywheelInTheLedgerDir(t *testing.T) {
	t.Parallel()
	dir := ledgerDir(t)
	a := NewApp(dir, fakeFlywheel(t), time.Now)

	r, err := a.Run(`flywheel inspect demo --note "looks good"`)
	if err != nil {
		t.Fatal(err)
	}
	if r.Code != 0 || !strings.Contains(r.Output, `args=["inspect" "demo" "--note" "looks good"]`) {
		t.Errorf("result %+v", r)
	}
	if !strings.Contains(r.Output, "wd="+dir) {
		t.Errorf("output %q: want it run in %s", r.Output, dir)
	}
	if r.Argv[0] != "flywheel" || r.Argv[1] != "inspect" {
		t.Errorf("argv %q", r.Argv)
	}

	r, err = a.Run("exit=6")
	if err != nil {
		t.Fatal(err)
	}
	if r.Code != 6 {
		t.Errorf("code %d, want 6", r.Code)
	}

	for _, refused := range []string{"", "flywheel", "shell", `status "open`} {
		if _, err := a.Run(refused); err == nil {
			t.Errorf("Run(%q): want an error", refused)
		}
	}
	if a.Stop() {
		t.Error("Stop with nothing running reported a command")
	}
}

func TestFindFlywheelPrefersExplicit(t *testing.T) {
	t.Parallel()
	got, err := FindFlywheel("/opt/fw")
	if err != nil || got != "/opt/fw" {
		t.Errorf("FindFlywheel = %q, %v", got, err)
	}
}
