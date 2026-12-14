package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/suzworx/flywheel/internal/flywheel"
)

// lintWorkdirRepo makes a flywheel repo with one commit and a ledger in a temp
// dir, and a detached second worktree of it in another temp dir. marker-src
// exists only in that worktree, so a gate testing for it passes there and
// fails in the repo.
func lintWorkdirRepo(t *testing.T) (dir, wt string) {
	t.Helper()
	dir = t.TempDir()
	gitInitRepo(t, dir)
	gitTest(t, dir, "commit", "-q", "--allow-empty", "-m", "init")
	if _, err := flywheel.Init(dir, false); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	wt = filepath.Join(t.TempDir(), "wt")
	gitTest(t, dir, "worktree", "add", "-q", "--detach", wt)
	if err := os.WriteFile(filepath.Join(wt, "marker-src"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, wt
}

// gitTest runs git in dir with the test identity and no autocrlf, as the
// other temp-repo tests do.
func gitTest(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-c", "core.autocrlf=false", "-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// TestLintProbeWorkdir checks lint --probe --workdir runs the gates in the
// unit's tree, where marker-src exists, and records the probe in --dir's ledger
// with rc 0.
func TestLintProbeWorkdir(t *testing.T) {
	t.Parallel()
	dir, wt := lintWorkdirRepo(t)
	brief := lintProbeBrief(t, dir, "probe.md", "test -f marker-src")
	out, code := runLintProcess(t, brief, "--probe", "--task", "T1", "--workdir", wt, "--dir", dir)
	if code != 0 || !strings.Contains(out, "gate 1: pass") {
		t.Fatalf("lint --probe --workdir: exit %d, stderr %q; want exit 0 and gate 1 passing", code, out)
	}
	evs, err := flywheel.ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 1 || evs[0].Kind != "gate_probed" || evs[0].Task != "T1" || evs[0].RC == nil || *evs[0].RC != 0 {
		t.Errorf("ledger = %+v, want one passing gate_probed event for T1", evs)
	}
}

// TestLintProbeWithoutWorkdirFailsInDir checks the same gate, probed without
// --workdir, runs in --dir where marker-src does not exist, so it fails.
func TestLintProbeWithoutWorkdirFailsInDir(t *testing.T) {
	t.Parallel()
	dir, _ := lintWorkdirRepo(t)
	brief := lintProbeBrief(t, dir, "probe.md", "test -f marker-src")
	out, code := runLintProcess(t, brief, "--probe", "--dir", dir)
	if code != 0 || !strings.Contains(out, "gate 1: fail (exit 1)") {
		t.Errorf("lint --probe without --workdir: exit %d, stderr %q; want exit 0 and gate 1 failing", code, out)
	}
}

// TestLintWorkdirUsage checks --workdir without --probe, and a --workdir that
// is not a working tree of --dir's repository, are usage errors (exit 2).
func TestLintWorkdirUsage(t *testing.T) {
	t.Parallel()
	dir, wt := lintWorkdirRepo(t)
	brief := lintProbeBrief(t, dir, "probe.md", "test -f marker-src")
	cases := []struct {
		args []string
		want string
	}{
		{[]string{brief, "--workdir", wt, "--dir", dir}, "--workdir needs --probe"},
		{[]string{brief, "--probe", "--workdir", t.TempDir(), "--dir", dir}, "is not a git working tree of the repository"},
	}
	for _, tc := range cases {
		out, code := runLintProcess(t, tc.args...)
		if code != 2 || !strings.Contains(out, tc.want) {
			t.Errorf("lint %q: exit %d, stderr %q; want exit 2 and %q", tc.args, code, out, tc.want)
		}
	}
}

// TestLintSiblingDirRecordsInMainLedger checks lint --probe --dir on a sibling
// worktree of the main checkout holding fw/T1 (git worktree add -b fw/T1
// ../fw-T1): the gates run in the sibling, where marker-src exists, and the
// gate_probed event goes to the main ledger, not to the sibling's own copy.
func TestLintSiblingDirRecordsInMainLedger(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	gitInitRepo(t, dir)
	gitTest(t, dir, "commit", "-q", "--allow-empty", "-m", "init")
	if _, err := flywheel.Init(dir, false); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	gitTest(t, dir, "add", "-A")
	gitTest(t, dir, "commit", "-q", "-m", "ledger")
	if err := flywheel.AppendEvent(dir, flywheel.Event{Task: "T1", Kind: "planned", Brief: "probe.md"}); err != nil {
		t.Fatalf("AppendEvent() error = %v", err)
	}
	sib := filepath.Join(t.TempDir(), "fw-T1")
	gitTest(t, dir, "worktree", "add", "-q", "-b", "fw/T1", sib, "HEAD")
	if err := os.WriteFile(filepath.Join(sib, "marker-src"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	brief := lintProbeBrief(t, dir, "probe.md", "test -f marker-src")
	out, code := runLintProcess(t, brief, "--probe", "--task", "T1", "--dir", sib)
	if code != 0 || !strings.Contains(out, "gate 1: pass") {
		t.Fatalf("lint --probe --dir sibling: exit %d, stderr %q; want exit 0 and gate 1 passing", code, out)
	}
	evs, err := flywheel.ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	probes := 0
	for _, e := range evs {
		if e.Kind == "gate_probed" && e.Task == "T1" && e.RC != nil && *e.RC == 0 {
			probes++
		}
	}
	if probes != 1 {
		t.Errorf("main ledger = %+v, want one passing gate_probed event for T1", evs)
	}
	sibEvs, err := flywheel.ReadEvents(sib)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range sibEvs {
		if e.Kind == "gate_probed" {
			t.Errorf("sibling ledger = %+v, want no gate_probed event", sibEvs)
			break
		}
	}
}
