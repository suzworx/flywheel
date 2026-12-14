package flywheel

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// git runs a git command in wd with a test identity and CRLF handling off, so
// trees hash the same on every OS. The commit helpers build the args here.
func git(t *testing.T, wd string, args []string) string {
	t.Helper()
	cmd := exec.Command("git")
	cmd.Dir = wd
	full := []string{"git", "-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "core.autocrlf=false"}
	for _, a := range args {
		full = append(full, a)
	}
	cmd.Args = full
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// gitInitFlags are the -c settings every test repository is created with:
// no CRLF translation, and no automatic gc or maintenance, so git never
// leaves a background process writing in a temp directory (issue #352).
func gitInitFlags() []string {
	return []string{"-c", "core.autocrlf=false", "-c", "gc.auto=0", "-c", "maintenance.auto=false"}
}

// initGitRepoAt creates a throwaway git repository at dir and RECORDS the
// no-maintenance settings in it: -c applies to the init command alone, so
// without this a later commit could still start the background work that
// races t.TempDir's cleanup (issue #352, #356 review).
func initGitRepoAt(t *testing.T, dir string) {
	t.Helper()
	cmd := exec.Command("git", append(gitInitFlags(), "init", "-q", dir)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init %s: %v: %s", dir, err, out)
	}
	for _, kv := range [][2]string{{"core.autocrlf", "false"}, {"gc.auto", "0"}, {"maintenance.auto", "false"}} {
		cmd := exec.Command("git", "-C", dir, "config", kv[0], kv[1])
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git config %s in %s: %v: %s", kv[0], dir, err, out)
		}
	}
}

// initRepo makes a throwaway git repo in dir with one committed file a.go.
func initRepo(t *testing.T, dir string) {
	t.Helper()
	initGitRepoAt(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatalf("write a.go: %v", err)
	}
	git(t, dir, []string{"add", "a.go"})
	git(t, dir, []string{"commit", "-m", "init"})
}

// initTask makes a flywheel dir with a git repo, a committed a.go owned by the
// task, and a planned event pointing at a brief with the given gates.
func initTask(t *testing.T, gates []string) (string, error) {
	dir := t.TempDir()
	if _, err := Init(dir, false); err != nil {
		return "", fmt.Errorf("Init() error = %w", err)
	}
	initRepo(t, dir)
	// Flywheel's own bookkeeping must never enter the unit's tree: ignore it
	// so both treeHash and git write-tree exclude it.
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".flywheel/\nflywheel.md\n"), 0o644); err != nil {
		return "", fmt.Errorf("write .gitignore: %w", err)
	}
	brief := "owns: a.go\nneeds: none\n"
	for _, g := range gates {
		brief = brief + "gate: " + g + "\n"
	}
	brief = brief + "\n# TASK: gauges\n"
	if err := os.WriteFile(filepath.Join(dir, "brief.txt"), []byte(brief), 0o644); err != nil {
		return "", fmt.Errorf("write brief: %w", err)
	}
	if err := AppendEvent(dir, Event{TS: "2026-09-12T00:00:00Z", Task: "T1", Kind: "planned", Brief: "brief.txt"}); err != nil {
		return "", fmt.Errorf("AppendEvent() error = %w", err)
	}
	git(t, dir, []string{"add", "-A"})
	git(t, dir, []string{"commit", "-m", "brief"})
	return dir, nil
}

// initTaskLive is initTask plus live-gate: lines in the brief header
// (issue #152).
func initTaskLive(t *testing.T, gates, liveGates []string) (string, error) {
	dir := t.TempDir()
	if _, err := Init(dir, false); err != nil {
		return "", fmt.Errorf("Init() error = %w", err)
	}
	initRepo(t, dir)
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".flywheel/\nflywheel.md\n"), 0o644); err != nil {
		return "", fmt.Errorf("write .gitignore: %w", err)
	}
	brief := "owns: a.go\nneeds: none\n"
	for _, g := range gates {
		brief = brief + "gate: " + g + "\n"
	}
	for _, g := range liveGates {
		brief = brief + "live-gate: " + g + "\n"
	}
	brief = brief + "\n# TASK: live\n"
	if err := os.WriteFile(filepath.Join(dir, "brief.txt"), []byte(brief), 0o644); err != nil {
		return "", fmt.Errorf("write brief: %w", err)
	}
	if err := AppendEvent(dir, Event{TS: "2026-09-16T00:00:00Z", Task: "T1", Kind: "planned", Brief: "brief.txt"}); err != nil {
		return "", fmt.Errorf("AppendEvent() error = %w", err)
	}
	git(t, dir, []string{"add", "-A"})
	git(t, dir, []string{"commit", "-m", "brief"})
	return dir, nil
}

// TestUnitBase is issue #470: the unit's base is the first dispatch after the
// latest plan, a correction's own base is ignored, a later rebase wins, and a
// re-plan starts over.
func TestUnitBase(t *testing.T) {
	t.Parallel()
	planned := Event{Task: "T1", Kind: "planned", Brief: "b.txt"}
	d := func(attempt, base string) Event {
		return Event{Task: "T1", Kind: "dispatched", Attempt: attempt, Base: base}
	}
	cases := []struct {
		name   string
		events []Event
		want   string
	}{
		{"empty", nil, ""},
		{"no dispatch", []Event{planned}, ""},
		{"first dispatch", []Event{planned, d("r1", "aaa")}, "aaa"},
		{"correction ignored", []Event{planned, d("r1", "aaa"), d("r2", "bbb")}, "aaa"},
		{"other task ignored", []Event{planned, {Task: "T2", Kind: "dispatched", Attempt: "r1", Base: "zzz"}, d("r1", "aaa")}, "aaa"},
		{"rebased wins", []Event{planned, d("r1", "aaa"), {Task: "T1", Kind: "rebased", Base: "ccc"}, d("r2", "bbb")}, "ccc"},
		{"latest rebase", []Event{planned, d("r1", "aaa"), {Task: "T1", Kind: "rebased", Base: "ccc"}, {Task: "T1", Kind: "rebased", Base: "ddd"}}, "ddd"},
		{"replan resets", []Event{planned, d("r1", "aaa"), {Task: "T1", Kind: "rebased", Base: "ccc"}, planned, d("r2", "eee")}, "eee"},
		{"replan without dispatch", []Event{planned, d("r1", "aaa"), planned}, ""},
	}
	for _, c := range cases {
		if got := UnitBase(c.events, "T1"); got != c.want {
			t.Errorf("%s: UnitBase() = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestRunGateBaseEnv checks runGateBase exports FLYWHEEL_BASE to the gate
// (issue #470), overriding any value inherited from the caller.
func TestRunGateBaseEnv(t *testing.T) {
	t.Parallel()
	rc, _, out, err := runGateBase(t.TempDir(), `test "$FLYWHEEL_BASE" = abc1234`, "abc1234")
	if err != nil {
		t.Fatalf("runGateBase() error = %v", err)
	}
	if rc != 0 {
		t.Errorf("rc = %d, want 0 (FLYWHEEL_BASE exported); output %s", rc, out)
	}
}

// TestValidateGateSeesFlywheelBase is issue #470 end to end: a gate under
// validate sees the dispatched event's base as FLYWHEEL_BASE, and a
// correction's later base does not replace it.
func TestValidateGateSeesFlywheelBase(t *testing.T) {
	t.Parallel()
	const base = "0123456789abcdef0123456789abcdef01234567"
	dir, err := initTask(t, []string{`test "$FLYWHEEL_BASE" = ` + base})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	for _, ev := range []Event{
		{Task: "T1", Kind: "dispatched", Attempt: "r1", Base: base},
		{Task: "T1", Kind: "dispatched", Attempt: "r2", Base: "fedcba9876543210fedcba9876543210fedcba98"},
	} {
		if err := AppendEvent(dir, ev); err != nil {
			t.Fatalf("AppendEvent() error = %v", err)
		}
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if len(res.Gates) != 1 || res.Gates[0].RC != 0 {
		t.Errorf("gates = %+v, want one gate with rc 0: FLYWHEEL_BASE is the first dispatch's base", res.Gates)
	}
}

// TestValidateLiveGateNotRunWithoutFlag checks that with Live false a
// declared live gate does not run and records no event, while LiveDeclared
// still reports the count and a mocked pass stays a legitimate OK() on its
// own (issue #152).
func TestValidateLiveGateNotRunWithoutFlag(t *testing.T) {
	t.Parallel()
	dir, err := initTaskLive(t, []string{"exit 0"}, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTaskLive() error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.LiveDeclared != 1 {
		t.Errorf("LiveDeclared = %d, want 1", res.LiveDeclared)
	}
	if res.LiveRun {
		t.Error("LiveRun = true, want false")
	}
	for _, g := range res.Gates {
		if g.Live {
			t.Errorf("gates = %v, want no live entries when Live is false", res.Gates)
		}
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	for _, e := range evs {
		if e.Kind == "validated" && e.Gate == "live1" {
			t.Error("a live1 validated event was recorded despite Live being false")
		}
	}
	if !res.OK() {
		t.Error("OK() = false, want true: the ordinary gate passes and a mocked pass stays legitimate on its own")
	}
}

// TestValidateLiveGateRunsAndRecords checks that with Live true the declared
// live gate runs through the same path as an ordinary gate: a validated
// event with Gate "live1" and its own evidence log (issue #152).
func TestValidateLiveGateRunsAndRecords(t *testing.T) {
	t.Parallel()
	dir, err := initTaskLive(t, []string{"exit 0"}, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTaskLive() error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir, Live: true})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.LiveRun {
		t.Error("LiveRun = false, want true")
	}
	var live *GateOut
	for i := range res.Gates {
		if res.Gates[i].Live {
			live = &res.Gates[i]
		}
	}
	if live == nil {
		t.Fatal("no live gate in res.Gates")
	}
	if live.Gate != "live1" || live.RC != 0 {
		t.Errorf("live gate = %+v, want Gate live1 RC 0", live)
	}
	log := filepath.Join(dir, ".flywheel", "evidence", "T1", "r1", "gate-live-1.log")
	if _, err := os.Stat(log); err != nil {
		t.Errorf("live gate evidence log missing: %v", err)
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	found := false
	for _, e := range evs {
		if e.Kind == "validated" && e.Gate == "live1" {
			found = true
			if e.RC == nil || *e.RC != 0 {
				t.Errorf("live1 event rc = %v, want 0", e.RC)
			}
		}
	}
	if !found {
		t.Error("no validated event recorded for live1")
	}
	if !res.OK() {
		t.Error("OK() = false, want true")
	}
}

// TestValidateLiveGateFailureFailsGatesOK checks a failing live gate sets
// GatesOK false exactly as an ordinary gate does (issue #152).
func TestValidateLiveGateFailureFailsGatesOK(t *testing.T) {
	t.Parallel()
	dir, err := initTaskLive(t, []string{"exit 0"}, []string{"exit 1"})
	if err != nil {
		t.Fatalf("initTaskLive() error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir, Live: true})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.GatesOK || res.OK() {
		t.Error("GatesOK = true, want false: the live gate failed")
	}
}

func TestValidatePassingGates(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0", "exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.Tree == "" {
		t.Error("empty tree hash")
	}
	if len(res.Gates) != 2 {
		t.Fatalf("gates = %v, want 2", len(res.Gates))
	}
	if res.Gates[0].RC != 0 || res.Gates[0].HostBlocked {
		t.Errorf("gate 1 rc = %d, want 0 and not host-blocked", res.Gates[0].RC)
	}
	if res.Gates[1].RC != 0 {
		t.Errorf("gate 2 rc = %d, want 0", res.Gates[1].RC)
	}
	if !res.GatesOK || !res.OwnsOK || !res.OK() {
		t.Errorf("gatesOK/ownsOK = %v/%v, want true/true", res.GatesOK, res.OwnsOK)
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	validated := 0
	for _, e := range evs {
		if e.Kind == "validated" {
			validated++
			if e.Gate == "" || e.Tree == "" || e.Command == "" {
				t.Error("validated event missing gate/tree/command")
			}
			if e.Persona != "supervisor" {
				t.Errorf("validated persona = %q, want supervisor", e.Persona)
			}
			if !strings.HasPrefix(e.Path, ".flywheel/evidence/T1/") {
				t.Errorf("validated path = %q", e.Path)
			}
		}
	}
	if validated != 2 {
		t.Errorf("validated events = %d, want 2", validated)
	}
}

// TestValidateRecordsHeadCommit checks a validation in a repo with a commit
// records that commit on every validated event and on owns_checked, and the
// recorded value equals the workdir's HEAD (issue #196).
func TestValidateRecordsHeadCommit(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0", "exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	head := git(t, dir, []string{"rev-parse", "HEAD"})
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OK() {
		t.Fatalf("OK() = false, want true: %+v", res)
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	validated := 0
	ownsChecked := false
	for _, e := range evs {
		switch e.Kind {
		case "validated":
			validated++
			if e.Commit != head {
				t.Errorf("validated event commit = %q, want %q (workdir HEAD)", e.Commit, head)
			}
		case "owns_checked":
			ownsChecked = true
			if e.Commit != head {
				t.Errorf("owns_checked commit = %q, want %q (workdir HEAD)", e.Commit, head)
			}
		}
	}
	if validated != 2 {
		t.Errorf("validated events = %d, want 2", validated)
	}
	if !ownsChecked {
		t.Error("no owns_checked event recorded")
	}
}

// shimGitOnlyRevParseFails puts a git shim first on PATH that passes every
// subcommand through to the real git except `git rev-parse`, which exits 1:
// the one call the commit-recording path adds can fail while the tree-hashing
// and owns-check git calls keep working, so a validation whose HEAD cannot be
// resolved still succeeds (issue #196). The real git binary is returned.
func shimGitOnlyRevParseFails(t *testing.T) string {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("LookPath(git) error = %v", err)
	}
	shim := t.TempDir()
	name := "git"
	var script string
	if runtime.GOOS == "windows" {
		name = "git.cmd"
		script = "@echo off\r\nif \"%1\"==\"rev-parse\" exit /b 1\r\n\"" + real + "\" %*\r\n"
	} else {
		script = "#!/bin/sh\nif [ \"$1\" = rev-parse ]; then exit 1; fi\nexec \"" + real + "\" \"$@\"\n"
	}
	if err := os.WriteFile(filepath.Join(shim, name), []byte(script), 0o755); err != nil {
		t.Fatalf("write shim git: %v", err)
	}
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
	return real
}

// TestValidateHeadCommitUnresolvable checks a workdir where the HEAD commit
// cannot be resolved records an empty commit and the validation still
// succeeds: OK() is unaffected, because the commit is additional evidence,
// never a precondition (issue #196).
func TestValidateHeadCommitUnresolvable(t *testing.T) {
	// not parallel: shimGitOnlyRevParseFails sets PATH
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	shimGitOnlyRevParseFails(t)
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OK() {
		t.Fatalf("OK() = false, want true: an unresolvable HEAD must not fail the validation; %+v", res)
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	validated := 0
	ownsChecked := false
	for _, e := range evs {
		switch e.Kind {
		case "validated":
			validated++
			if e.Commit != "" {
				t.Errorf("validated event commit = %q, want empty when HEAD cannot be resolved", e.Commit)
			}
		case "owns_checked":
			ownsChecked = true
			if e.Commit != "" {
				t.Errorf("owns_checked commit = %q, want empty when HEAD cannot be resolved", e.Commit)
			}
		}
	}
	if validated != 1 {
		t.Errorf("validated events = %d, want 1", validated)
	}
	if !ownsChecked {
		t.Error("no owns_checked event recorded")
	}
}

// commitGate is a gate command that moves HEAD: an empty commit on the
// branch, with the test identity, so a pass whose first gate commits records
// its later readings at a different HEAD (issue #240).
const commitGate = "git -c user.name=test -c user.email=test@example.com commit --allow-empty -m gate-commit"

// TestValidateCommitPerReadingTracksMovingHead is the regression guard for
// issue #240: a pass whose first gate commits on the branch records gate 1's
// validated event at the pre-commit HEAD and gate 2's at the new one. HEAD is
// resolved immediately before each reading, never hoisted to the pass start.
func TestValidateCommitPerReadingTracksMovingHead(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{commitGate, "exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	head0 := git(t, dir, []string{"rev-parse", "HEAD"})
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OK() {
		t.Fatalf("OK() = false, want true: %+v", res)
	}
	head1 := git(t, dir, []string{"rev-parse", "HEAD"})
	if head0 == head1 {
		t.Fatalf("the gate did not move HEAD: %s == %s", head0, head1)
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	byGate := map[string]string{}
	ownsCommit := ""
	for _, e := range evs {
		switch e.Kind {
		case "validated":
			byGate[e.Gate] = e.Commit
		case "owns_checked":
			ownsCommit = e.Commit
		}
	}
	if byGate["1"] != head0 {
		t.Errorf("gate 1 validated commit = %q, want %q (pre-commit HEAD)", byGate["1"], head0)
	}
	if byGate["2"] != head1 {
		t.Errorf("gate 2 validated commit = %q, want %q (the new HEAD)", byGate["2"], head1)
	}
	if byGate["1"] == byGate["2"] {
		t.Error("gate 1 and gate 2 carry the same commit; each reading must resolve HEAD independently")
	}
	if ownsCommit != head1 {
		t.Errorf("owns_checked commit = %q, want %q (HEAD at the owns check)", ownsCommit, head1)
	}
}

// TestValidateOwnsCheckedCommitTracksCurrentHead checks the owns_checked
// reading carries the HEAD current at the owns check — after every gate ran —
// never the pass's starting HEAD: the last gate commits, so the owns check
// resolves a different commit than gate 1 did (issue #240).
func TestValidateOwnsCheckedCommitTracksCurrentHead(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0", commitGate})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	head0 := git(t, dir, []string{"rev-parse", "HEAD"})
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OK() {
		t.Fatalf("OK() = false, want true: %+v", res)
	}
	head1 := git(t, dir, []string{"rev-parse", "HEAD"})
	if head0 == head1 {
		t.Fatalf("the gate did not move HEAD: %s == %s", head0, head1)
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	gate1Commit := ""
	ownsCommit := ""
	for _, e := range evs {
		switch e.Kind {
		case "validated":
			if e.Gate == "1" {
				gate1Commit = e.Commit
			}
		case "owns_checked":
			ownsCommit = e.Commit
		}
	}
	if gate1Commit != head0 {
		t.Errorf("gate 1 validated commit = %q, want %q (the pass's starting HEAD)", gate1Commit, head0)
	}
	if ownsCommit != head1 {
		t.Errorf("owns_checked commit = %q, want %q (HEAD current at the owns check, not the pass's starting HEAD)", ownsCommit, head1)
	}
}

// TestValidateCommitEmptyInNonRepoWorkdir checks the empty-string fallback on
// every reading: a workdir whose HEAD cannot be resolved — a non-repo, or git
// failing — records commit "" on each validated event and on owns_checked and
// the pass does not error (issue #240, #196). A literal non-repo workdir
// cannot reach the commit recording at all — treeHash fails first and the
// whole pass errors — so the per-reading fallback is exercised the way the
// existing unresolvable-HEAD test does, with a shim git whose rev-parse
// fails, and headCommit's contract on a literal non-repo directory is pinned
// directly.
func TestValidateCommitEmptyInNonRepoWorkdir(t *testing.T) {
	// not parallel: shimGitOnlyRevParseFails sets PATH
	if got := headCommit(t.TempDir()); got != "" {
		t.Errorf("headCommit(non-repo dir) = %q, want empty", got)
	}
	dir, err := initTask(t, []string{"exit 0", "exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	shimGitOnlyRevParseFails(t)
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OK() {
		t.Fatalf("OK() = false, want true: an unresolvable HEAD must not fail the pass; %+v", res)
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	validated := 0
	ownsChecked := false
	for _, e := range evs {
		switch e.Kind {
		case "validated":
			validated++
			if e.Commit != "" {
				t.Errorf("validated event commit = %q, want empty when HEAD cannot be resolved", e.Commit)
			}
		case "owns_checked":
			ownsChecked = true
			if e.Commit != "" {
				t.Errorf("owns_checked commit = %q, want empty when HEAD cannot be resolved", e.Commit)
			}
		}
	}
	if validated != 2 {
		t.Errorf("validated events = %d, want 2", validated)
	}
	if !ownsChecked {
		t.Error("no owns_checked event recorded")
	}
}

func TestValidateFailingGate(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0", "exit 1"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.Gates[0].RC != 0 || res.Gates[1].RC != 1 {
		t.Errorf("gates rc = %d/%d, want 0/1", res.Gates[0].RC, res.Gates[1].RC)
	}
	if res.GatesOK || res.OK() {
		t.Errorf("GatesOK = %v, want false", res.GatesOK)
	}
	if !res.OwnsOK {
		t.Error("ownsOK should be true: nothing outside owns")
	}
}

// shaOf returns the hex SHA-256 of the file at path.
func shaOf(path string, t *testing.T) string {
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// claimBaselineOf returns path -> fileSHA(dir, path) for each claimed path:
// the content binding claim-edit records on a lead_edit event, so the owns
// check can verify the claim against the current content (issue #258).
func claimBaselineOf(t *testing.T, dir string, paths ...string) map[string]string {
	t.Helper()
	base := map[string]string{}
	for _, p := range paths {
		base[p] = fileSHA(dir, p)
	}
	return base
}

// dispatchedWithBaseline appends a dispatched event carrying a baseline of
// every currently dirty path, the way run.go records one at dispatch.
func dispatchedWithBaseline(t *testing.T, dir string) {
	t.Helper()
	paths, err := changedPaths(dir)
	if err != nil {
		t.Fatalf("changedPaths() error = %v", err)
	}
	base := map[string]string{}
	for _, p := range paths {
		base[p] = shaOf(filepath.Join(dir, filepath.FromSlash(p)), t)
	}
	if err := AppendEvent(dir, Event{TS: "2026-09-12T01:00:00Z", Task: "T1", Kind: "dispatched", Attempt: "r1", Baseline: base}); err != nil {
		t.Fatalf("AppendEvent() dispatched error = %v", err)
	}
}

// TestValidateBaselineDirtyBeforeDispatch checks a file already dirty when
// dispatched is not reported outside owns and is recorded in baselined.
func TestValidateBaselineDirtyBeforeDispatch(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("lead's edit\n"), 0o644); err != nil {
		t.Fatalf("write b.txt: %v", err)
	}
	dispatchedWithBaseline(t, dir)
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OwnsOK || !res.OK() {
		t.Errorf("OwnsOK = %v, want true (an unchanged baselined file is not outside)", res.OwnsOK)
	}
	if len(res.Outside) != 0 {
		t.Errorf("outside = %v, want nothing", res.Outside)
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	for _, e := range evs {
		if e.Kind == "owns_checked" {
			if len(e.Baselined) != 1 || e.Baselined[0] != "b.txt" {
				t.Errorf("owns_checked baselined = %v, want [b.txt]", e.Baselined)
			}
			if len(e.Outside) != 0 {
				t.Errorf("owns_checked outside = %v, want nothing", e.Outside)
			}
		}
	}
}

// TestValidateBaselineChangedAfterDispatch checks a baselined file the unit
// modified after dispatch is judged normally: reported outside.
func TestValidateBaselineChangedAfterDispatch(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("lead's edit\n"), 0o644); err != nil {
		t.Fatalf("write b.txt: %v", err)
	}
	dispatchedWithBaseline(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("unit's edit\n"), 0o644); err != nil {
		t.Fatalf("rewrite b.txt: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.OwnsOK || res.OK() {
		t.Errorf("OwnsOK = %v, want false (the unit touched the file after dispatch)", res.OwnsOK)
	}
	if len(res.Outside) != 1 || res.Outside[0] != "b.txt" {
		t.Errorf("outside = %v, want [b.txt]", res.Outside)
	}
}

// TestValidateCleanBaselineChangesNothing checks a baseline over a clean tree
// changes nothing: no outside paths and nothing recorded in baselined.
func TestValidateCleanBaselineChangesNothing(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	dispatchedWithBaseline(t, dir)
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OwnsOK || !res.OK() {
		t.Errorf("OwnsOK = %v, want true (a clean baseline changes nothing)", res.OwnsOK)
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	for _, e := range evs {
		if e.Kind == "owns_checked" && (len(e.Baselined) != 0 || len(e.Outside) != 0) {
			t.Errorf("owns_checked baselined/outside = %v/%v, want nothing", e.Baselined, e.Outside)
		}
	}
}

// TestValidateBaselineIgnoresCorrectionBaseline checks only the FIRST
// dispatched event's baseline excuses files: a correction attempt is
// dispatched after the first attempt's edits, so its baseline must never
// widen the excuse set.
func TestValidateBaselineIgnoresCorrectionBaseline(t *testing.T) {
	t.Parallel()
	t.Run("empty first baseline stays empty", func(t *testing.T) {
		dir, err := initTask(t, []string{"exit 0"})
		if err != nil {
			t.Fatalf("initTask() error = %v", err)
		}
		dispatchedWithBaseline(t, dir)
		if err := os.WriteFile(filepath.Join(dir, "outside.go"), []byte("stray\n"), 0o644); err != nil {
			t.Fatalf("write outside.go: %v", err)
		}
		if err := AppendEvent(dir, Event{TS: "2026-09-12T02:00:00Z", Task: "T1", Kind: "dispatched", Attempt: "c1", Baseline: map[string]string{"outside.go": shaOf(filepath.Join(dir, "outside.go"), t)}}); err != nil {
			t.Fatalf("AppendEvent() correction dispatched error = %v", err)
		}
		res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
		if err != nil {
			t.Fatalf("ValidateTask() error = %v", err)
		}
		if res.OwnsOK || res.OK() {
			t.Errorf("OwnsOK = %v, want false (a correction baseline must not excuse the first attempt's stray file)", res.OwnsOK)
		}
		if len(res.Outside) != 1 || res.Outside[0] != "outside.go" {
			t.Errorf("outside = %v, want [outside.go]", res.Outside)
		}
	})
	t.Run("later baseline never widens", func(t *testing.T) {
		dir, err := initTask(t, []string{"exit 0"})
		if err != nil {
			t.Fatalf("initTask() error = %v", err)
		}
		h1 := shaOf(filepath.Join(dir, "a.go"), t)
		if err := AppendEvent(dir, Event{TS: "2026-09-12T01:00:00Z", Task: "T1", Kind: "dispatched", Attempt: "r1", Baseline: map[string]string{"a.go": h1}}); err != nil {
			t.Fatalf("AppendEvent() dispatched error = %v", err)
		}
		if err := os.WriteFile(filepath.Join(dir, "b.go"), []byte("package b\n"), 0o644); err != nil {
			t.Fatalf("write b.go: %v", err)
		}
		h2 := shaOf(filepath.Join(dir, "b.go"), t)
		if err := AppendEvent(dir, Event{TS: "2026-09-12T02:00:00Z", Task: "T1", Kind: "dispatched", Attempt: "c1", Baseline: map[string]string{"a.go": h1, "b.go": h2}}); err != nil {
			t.Fatalf("AppendEvent() correction dispatched error = %v", err)
		}
		res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
		if err != nil {
			t.Fatalf("ValidateTask() error = %v", err)
		}
		if res.OwnsOK || res.OK() {
			t.Errorf("OwnsOK = %v, want false (b.go is outside despite the correction baseline)", res.OwnsOK)
		}
		if len(res.Outside) != 1 || res.Outside[0] != "b.go" {
			t.Errorf("outside = %v, want [b.go]", res.Outside)
		}
	})
}

// dispatchedWithWorktree appends a dispatched event whose Worktrees field
// snapshots wtDir's current changed paths and shas, the way run.go records
// one at dispatch when the repo has another worktree (issue #87).
func dispatchedWithWorktree(t *testing.T, dir, wtDir string) {
	t.Helper()
	paths, err := changedPaths(wtDir)
	if err != nil {
		t.Fatalf("changedPaths() error = %v", err)
	}
	files := map[string]string{}
	for _, p := range paths {
		files[p] = fileSHA(wtDir, p)
	}
	if err := AppendEvent(dir, Event{
		TS: "2026-09-12T01:00:00Z", Task: "T1", Kind: "dispatched", Attempt: "r1",
		Worktrees: map[string]map[string]string{wtDir: files},
	}); err != nil {
		t.Fatalf("AppendEvent() dispatched error = %v", err)
	}
}

// siblingInFlightTask sets up a sibling worktree wt with its own .flywheel/
// and an in-flight (dispatched) task otherTask whose brief owns ownsPath,
// committed clean so nothing is dirty at dispatch time. A caller then drives
// the worktree's changed paths and validates the main tree (issue #200).
func siblingInFlightTask(t *testing.T, otherTask, ownsPath string) string {
	t.Helper()
	wt := t.TempDir()
	if _, err := Init(wt, false); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	initRepo(t, wt)
	if err := os.WriteFile(filepath.Join(wt, ".gitignore"), []byte(".flywheel/\nflywheel.md\n"), 0o644); err != nil {
		t.Fatalf("write .gitignore: %v", err)
	}
	brief := "owns: " + ownsPath + "\nneeds: none\ngate: exit 0\n\n# TASK: " + otherTask + "\n"
	rel := otherTask + "-brief.txt"
	if err := os.WriteFile(filepath.Join(wt, rel), []byte(brief), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
	if err := AppendEvent(wt, Event{TS: "2026-09-12T00:30:00Z", Task: otherTask, Kind: "planned", Brief: rel}); err != nil {
		t.Fatalf("AppendEvent() planned %s error = %v", otherTask, err)
	}
	if err := AppendEvent(wt, Event{TS: "2026-09-12T01:00:00Z", Task: otherTask, Kind: "dispatched", Attempt: "r1"}); err != nil {
		t.Fatalf("AppendEvent() dispatched %s error = %v", otherTask, err)
	}
	git(t, wt, []string{"add", "-A"})
	git(t, wt, []string{"commit", "-m", otherTask + " brief"})
	return wt
}

// TestValidateOtherWorktreeChangeIsOutside checks a new file appearing in
// another worktree recorded at dispatch lands in Outside, formatted as
// "<worktree path>: <path>", and fails OK() (issue #87).
func TestValidateOtherWorktreeChangeIsOutside(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	wt := t.TempDir()
	initRepo(t, wt)
	dispatchedWithWorktree(t, dir, wt)
	if err := os.WriteFile(filepath.Join(wt, "note.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatalf("write note.txt: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.OwnsOK || res.OK() {
		t.Errorf("OwnsOK = %v, want false (a new file appeared in the other worktree)", res.OwnsOK)
	}
	want := wt + ": note.txt"
	found := false
	for _, o := range res.Outside {
		if o == want {
			found = true
		}
	}
	if !found {
		t.Errorf("outside = %v, want it to contain %q", res.Outside, want)
	}
}

// TestValidateUnchangedOtherWorktreePasses checks a worktree recorded at
// dispatch with no drift since is not reported outside.
func TestValidateUnchangedOtherWorktreePasses(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	wt := t.TempDir()
	initRepo(t, wt)
	dispatchedWithWorktree(t, dir, wt)
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OwnsOK || !res.OK() {
		t.Errorf("OwnsOK = %v, want true (the other worktree is unchanged since dispatch)", res.OwnsOK)
	}
}

// TestValidateOtherWorktreeFlywheelMDIsExcused checks that when the other
// worktree's only change is its own flywheel.md board, OwnsOK is true and
// Outside is empty (issue #186): flywheel.md there is the factory view's own
// bookkeeping, not that worktree's unit's work.
func TestValidateOtherWorktreeFlywheelMDIsExcused(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	wt := t.TempDir()
	initRepo(t, wt)
	dispatchedWithWorktree(t, dir, wt)
	if err := os.WriteFile(filepath.Join(wt, "flywheel.md"), []byte("board\n"), 0o644); err != nil {
		t.Fatalf("write flywheel.md: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OwnsOK || !res.OK() {
		t.Errorf("OwnsOK = %v, want true (flywheel.md in the other worktree is never that unit's work)", res.OwnsOK)
	}
	if len(res.Outside) != 0 {
		t.Errorf("outside = %v, want none", res.Outside)
	}
}

// TestValidateOtherWorktreeFlywheelMDAndRealFileOnlyRealFails checks that
// when the other worktree changes both its flywheel.md board and a real
// source file, only the real file appears in Outside (issue #186).
func TestValidateOtherWorktreeFlywheelMDAndRealFileOnlyRealFails(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	wt := t.TempDir()
	initRepo(t, wt)
	dispatchedWithWorktree(t, dir, wt)
	if err := os.WriteFile(filepath.Join(wt, "flywheel.md"), []byte("board\n"), 0o644); err != nil {
		t.Fatalf("write flywheel.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wt, "note.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatalf("write note.txt: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.OwnsOK || res.OK() {
		t.Errorf("OwnsOK = %v, want false (note.txt is a real outside change)", res.OwnsOK)
	}
	want := wt + ": note.txt"
	if len(res.Outside) != 1 || res.Outside[0] != want {
		t.Errorf("outside = %v, want [%s]", res.Outside, want)
	}
}

// TestValidateOtherWorktreeDotFlywheelIsExcused checks that a path under the
// other worktree's .flywheel/ is skipped the same way flywheel.md is (issue
// #186).
func TestValidateOtherWorktreeDotFlywheelIsExcused(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	wt := t.TempDir()
	initRepo(t, wt)
	dispatchedWithWorktree(t, dir, wt)
	if err := os.MkdirAll(filepath.Join(wt, ".flywheel", "evidence"), 0o755); err != nil {
		t.Fatalf("mkdir .flywheel/evidence: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wt, ".flywheel", "evidence", "log.txt"), []byte("log\n"), 0o644); err != nil {
		t.Fatalf("write .flywheel/evidence/log.txt: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OwnsOK || !res.OK() {
		t.Errorf("OwnsOK = %v, want true (.flywheel/ in the other worktree is never that unit's work)", res.OwnsOK)
	}
	if len(res.Outside) != 0 {
		t.Errorf("outside = %v, want none", res.Outside)
	}
}

// TestValidateOtherWorktreeInFlightTaskAttributed checks a changed path in a
// sibling worktree whose own in-flight task's brief owns it lands in
// Attributed as "<worktree>: <path> -> <task>" and is not outside: the path
// is the sibling's own record of what it is building (issue #200).
func TestValidateOtherWorktreeInFlightTaskAttributed(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	wt := siblingInFlightTask(t, "B", "theirs.go")
	dispatchedWithWorktree(t, dir, wt)
	if err := os.WriteFile(filepath.Join(wt, "theirs.go"), []byte("package b\n"), 0o644); err != nil {
		t.Fatalf("write theirs.go: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OwnsOK || !res.OK() {
		t.Errorf("OwnsOK = %v, want true (theirs.go belongs to B, in flight in its own worktree)", res.OwnsOK)
	}
	if len(res.Outside) != 0 {
		t.Errorf("outside = %v, want nothing", res.Outside)
	}
	want := wt + ": theirs.go -> B"
	if len(res.Attributed) != 1 || res.Attributed[0] != want {
		t.Errorf("attributed = %v, want [%s]", res.Attributed, want)
	}
}

// TestValidateOtherWorktreePassedTaskAttributed checks a changed path in a
// sibling worktree whose own task has passed (inspected but not yet landed)
// still lands in Attributed as "<worktree>: <path> -> <task>" and is not
// outside: a passed unit owns its worktree's edits made after inspection
// (issue #278).
func TestValidateOtherWorktreePassedTaskAttributed(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	wt := siblingInFlightTask(t, "B", "theirs.go")
	if err := AppendEvent(wt, Event{TS: "2026-09-12T01:10:00Z", Task: "B", Kind: "finished", Attempt: "r1"}); err != nil {
		t.Fatalf("AppendEvent() finished B error = %v", err)
	}
	if err := AppendEvent(wt, Event{TS: "2026-09-12T01:20:00Z", Task: "B", Kind: "inspected", Verdict: "pass", Session: "lead-1", Persona: "inspector"}); err != nil {
		t.Fatalf("AppendEvent() inspected B error = %v", err)
	}
	dispatchedWithWorktree(t, dir, wt)
	if err := os.WriteFile(filepath.Join(wt, "theirs.go"), []byte("package b\n"), 0o644); err != nil {
		t.Fatalf("write theirs.go: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OwnsOK || !res.OK() {
		t.Errorf("OwnsOK = %v, want true (theirs.go belongs to B, passed in its own worktree)", res.OwnsOK)
	}
	if len(res.Outside) != 0 {
		t.Errorf("outside = %v, want nothing", res.Outside)
	}
	want := wt + ": theirs.go -> B"
	if len(res.Attributed) != 1 || res.Attributed[0] != want {
		t.Errorf("attributed = %v, want [%s]", res.Attributed, want)
	}
}

// TestValidateOtherWorktreePlannedOnlyTaskNotAttributed checks a sibling task
// that was planned but never dispatched attributes nothing: it never ran, so a
// change to a path its brief declares stays outside (issue #278 review).
func TestValidateOtherWorktreePlannedOnlyTaskNotAttributed(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	wt := t.TempDir()
	if _, err := Init(wt, false); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	initRepo(t, wt)
	if err := os.WriteFile(filepath.Join(wt, ".gitignore"), []byte(".flywheel/\nflywheel.md\n"), 0o644); err != nil {
		t.Fatalf("write .gitignore: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wt, "B-brief.txt"), []byte("owns: theirs.go\nneeds: none\ngate: exit 0\n\n# TASK: B\n"), 0o644); err != nil {
		t.Fatalf("write brief: %v", err)
	}
	if err := AppendEvent(wt, Event{TS: "2026-09-12T00:30:00Z", Task: "B", Kind: "planned", Brief: "B-brief.txt"}); err != nil {
		t.Fatalf("AppendEvent() planned B error = %v", err)
	}
	git(t, wt, []string{"add", "-A"})
	git(t, wt, []string{"commit", "-m", "B brief"})
	dispatchedWithWorktree(t, dir, wt)
	if err := os.WriteFile(filepath.Join(wt, "theirs.go"), []byte("package b\n"), 0o644); err != nil {
		t.Fatalf("write theirs.go: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.OwnsOK || res.OK() {
		t.Errorf("OwnsOK = %v, want false (B was only planned, never dispatched)", res.OwnsOK)
	}
	want := wt + ": theirs.go"
	if len(res.Outside) != 1 || res.Outside[0] != want {
		t.Errorf("outside = %v, want [%s]", res.Outside, want)
	}
	if len(res.Attributed) != 0 {
		t.Errorf("attributed = %v, want nothing", res.Attributed)
	}
}

// TestValidateTaskWorktreeSibling checks a sibling that is another unit's
// `run --worktree` worktree, <repo>/.flywheel/worktrees/<B>, is attributed to
// B from the MAIN ledger while B is dispatched and unlanded there, even though
// the worktree holds no ledger of its own (issue #386). Once B lands its path
// is outside again unless its content matches B's landed tree (issue #937;
// these landed events carry no tree), and a sibling outside .flywheel/worktrees/
// on a branch other than fw/<task> keeps the worktree's own-ledger rule, while
// one on fw/B is B's task worktree wherever it sits.
func TestValidateTaskWorktreeSibling(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name         string
		landed       bool
		taskWorktree bool
		branch       string
		wantOwnsOK   bool
	}{
		{"in flight", false, true, "fw/B", true},
		{"landed", true, true, "fw/B", false},
		{"not a task worktree", false, false, "feature/B", false},
		{"sibling on fw/B", false, false, "fw/B", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, err := initTask(t, []string{"exit 0"})
			if err != nil {
				t.Fatalf("initTask() error = %v", err)
			}
			otherTaskPlanned(t, dir, "B", "b.go")
			if err := AppendEvent(dir, Event{TS: "2026-09-12T00:40:00Z", Task: "B", Kind: "dispatched", Attempt: "r1"}); err != nil {
				t.Fatalf("AppendEvent() dispatched B error = %v", err)
			}
			if tc.landed {
				if err := AppendEvent(dir, Event{TS: "2026-09-12T00:50:00Z", Task: "B", Kind: "landed"}); err != nil {
					t.Fatalf("AppendEvent() landed B error = %v", err)
				}
			}
			wt := filepath.Join(dir, ".flywheel", "worktrees", "B")
			if !tc.taskWorktree {
				wt = filepath.Join(t.TempDir(), "B")
			}
			git(t, dir, []string{"worktree", "add", "-b", tc.branch, wt, "HEAD"})
			dispatchedWithWorktree(t, dir, wt)
			if err := os.WriteFile(filepath.Join(wt, "b.go"), []byte("package b\n"), 0o644); err != nil {
				t.Fatalf("write b.go: %v", err)
			}
			res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
			if err != nil {
				t.Fatalf("ValidateTask() error = %v", err)
			}
			if res.OwnsOK != tc.wantOwnsOK {
				t.Errorf("OwnsOK = %v, want %v (outside %v, attributed %v)", res.OwnsOK, tc.wantOwnsOK, res.Outside, res.Attributed)
			}
			if tc.wantOwnsOK {
				want := wt + ": b.go -> B"
				if len(res.Attributed) != 1 || res.Attributed[0] != want {
					t.Errorf("attributed = %v, want [%s]", res.Attributed, want)
				}
				return
			}
			want := wt + ": b.go"
			if len(res.Outside) != 1 || res.Outside[0] != want {
				t.Errorf("outside = %v, want [%s]", res.Outside, want)
			}
			if len(res.Attributed) != 0 {
				t.Errorf("attributed = %v, want nothing", res.Attributed)
			}
		})
	}
}

// TestValidateOtherWorktreeNeedsCorrectionTaskAttributed checks a changed
// path in a sibling worktree whose own task needs correction (reviewed,
// not yet landed) still lands in Attributed as "<worktree>: <path> ->
// <task>" and is not outside: a needs-correction unit owns its worktree's
// edits made after review (issue #278).
func TestValidateOtherWorktreeNeedsCorrectionTaskAttributed(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	wt := siblingInFlightTask(t, "B", "theirs.go")
	if err := AppendEvent(wt, Event{TS: "2026-09-12T01:10:00Z", Task: "B", Kind: "finished", Attempt: "r1"}); err != nil {
		t.Fatalf("AppendEvent() finished B error = %v", err)
	}
	if err := AppendEvent(wt, Event{TS: "2026-09-12T01:20:00Z", Task: "B", Kind: "reviewed", Verdict: "correct", Session: "lead-1"}); err != nil {
		t.Fatalf("AppendEvent() reviewed B error = %v", err)
	}
	dispatchedWithWorktree(t, dir, wt)
	if err := os.WriteFile(filepath.Join(wt, "theirs.go"), []byte("package b\n"), 0o644); err != nil {
		t.Fatalf("write theirs.go: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OwnsOK || !res.OK() {
		t.Errorf("OwnsOK = %v, want true (theirs.go belongs to B, needs correction in its own worktree)", res.OwnsOK)
	}
	if len(res.Outside) != 0 {
		t.Errorf("outside = %v, want nothing", res.Outside)
	}
	want := wt + ": theirs.go -> B"
	if len(res.Attributed) != 1 || res.Attributed[0] != want {
		t.Errorf("attributed = %v, want [%s]", res.Attributed, want)
	}
}

// TestValidateOtherWorktreeNoInFlightOwnerStillOutside checks a sibling
// worktree changing a path that NO in-flight task there owns is still
// Outside and fails: attribution must never swallow a real violation.
func TestValidateOtherWorktreeNoInFlightOwnerStillOutside(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	wt := siblingInFlightTask(t, "B", "theirs.go")
	dispatchedWithWorktree(t, dir, wt)
	if err := os.WriteFile(filepath.Join(wt, "nobody.go"), []byte("package n\n"), 0o644); err != nil {
		t.Fatalf("write nobody.go: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.OwnsOK || res.OK() {
		t.Errorf("OwnsOK = %v, want false (nobody.go is owned by no in-flight task there)", res.OwnsOK)
	}
	want := wt + ": nobody.go"
	if len(res.Outside) != 1 || res.Outside[0] != want {
		t.Errorf("outside = %v, want [%s]", res.Outside, want)
	}
	if len(res.Attributed) != 0 {
		t.Errorf("attributed = %v, want nothing", res.Attributed)
	}
}

// TestValidateOtherWorktreeUnreadableLogStillOutside checks a sibling whose
// event log is missing or unreadable never attributes and never errors: an
// unreadable sibling log must not block a validation (issue #200).
func TestValidateOtherWorktreeUnreadableLogStillOutside(t *testing.T) {
	t.Parallel()
	t.Run("no .flywheel", func(t *testing.T) {
		dir, err := initTask(t, []string{"exit 0"})
		if err != nil {
			t.Fatalf("initTask() error = %v", err)
		}
		wt := t.TempDir()
		initRepo(t, wt)
		dispatchedWithWorktree(t, dir, wt)
		if err := os.WriteFile(filepath.Join(wt, "note.txt"), []byte("new\n"), 0o644); err != nil {
			t.Fatalf("write note.txt: %v", err)
		}
		res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
		if err != nil {
			t.Fatalf("ValidateTask() error = %v", err)
		}
		if res.OwnsOK {
			t.Error("OwnsOK = true, want false (no event log, no owner)")
		}
		want := wt + ": note.txt"
		if len(res.Outside) != 1 || res.Outside[0] != want {
			t.Errorf("outside = %v, want [%s]", res.Outside, want)
		}
	})
	t.Run("events.jsonl is a directory", func(t *testing.T) {
		dir, err := initTask(t, []string{"exit 0"})
		if err != nil {
			t.Fatalf("initTask() error = %v", err)
		}
		wt := t.TempDir()
		if _, err := Init(wt, false); err != nil {
			t.Fatalf("Init() error = %v", err)
		}
		initRepo(t, wt)
		if err := os.Remove(filepath.Join(wt, ".flywheel", "events.jsonl")); err != nil {
			t.Fatalf("remove events.jsonl: %v", err)
		}
		if err := os.Mkdir(filepath.Join(wt, ".flywheel", "events.jsonl"), 0o755); err != nil {
			t.Fatalf("mkdir events.jsonl: %v", err)
		}
		if err := os.WriteFile(filepath.Join(wt, ".gitignore"), []byte(".flywheel/\nflywheel.md\n"), 0o644); err != nil {
			t.Fatalf("write .gitignore: %v", err)
		}
		git(t, wt, []string{"add", "-A"})
		git(t, wt, []string{"commit", "-m", "setup"})
		dispatchedWithWorktree(t, dir, wt)
		if err := os.WriteFile(filepath.Join(wt, "note.txt"), []byte("new\n"), 0o644); err != nil {
			t.Fatalf("write note.txt: %v", err)
		}
		res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
		if err != nil {
			t.Fatalf("ValidateTask() error = %v", err)
		}
		if res.OwnsOK {
			t.Error("OwnsOK = true, want false (events.jsonl is unreadable, no owner)")
		}
		want := wt + ": note.txt"
		if len(res.Outside) != 1 || res.Outside[0] != want {
			t.Errorf("outside = %v, want [%s]", res.Outside, want)
		}
	})
}

// TestValidateOtherWorktreeLandedTaskNotAttributed checks a sibling task that
// has landed (no longer in flight) does not attribute its brief's paths: the
// path stays outside and fails, exactly like the same task landing in the
// main tree (issue #200).
func TestValidateOtherWorktreeLandedTaskNotAttributed(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	wt := siblingInFlightTask(t, "B", "theirs.go")
	if err := AppendEvent(wt, Event{TS: "2026-09-12T01:30:00Z", Task: "B", Kind: "landed"}); err != nil {
		t.Fatalf("AppendEvent() landed B error = %v", err)
	}
	dispatchedWithWorktree(t, dir, wt)
	if err := os.WriteFile(filepath.Join(wt, "theirs.go"), []byte("package b\n"), 0o644); err != nil {
		t.Fatalf("write theirs.go: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.OwnsOK || res.OK() {
		t.Errorf("OwnsOK = %v, want false (B has landed, no longer in flight)", res.OwnsOK)
	}
	want := wt + ": theirs.go"
	if len(res.Outside) != 1 || res.Outside[0] != want {
		t.Errorf("outside = %v, want [%s]", res.Outside, want)
	}
	if len(res.Attributed) != 0 {
		t.Errorf("attributed = %v, want nothing", res.Attributed)
	}
}

func TestValidateOutOfOwns(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("stray\n"), 0o644); err != nil {
		t.Fatalf("write b.txt: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.OwnsOK || res.OK() {
		t.Errorf("OwnsOK = %v, want false", res.OwnsOK)
	}
	if len(res.Outside) != 1 || res.Outside[0] != "b.txt" {
		t.Errorf("outside = %v, want [b.txt]", res.Outside)
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	for _, e := range evs {
		if e.Kind == "owns_checked" {
			if len(e.Outside) != 1 || e.Outside[0] != "b.txt" {
				t.Errorf("owns_checked outside = %v, want [b.txt]", e.Outside)
			}
			if e.Tree == "" {
				t.Error("owns_checked missing tree")
			}
		}
	}
}

func TestValidateNoGates(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	if _, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir}); err == nil {
		t.Error("ValidateTask() accepted a brief with no gate: lines")
	} else if !strings.Contains(err.Error(), "gate:") {
		t.Errorf("error = %v, want it to name the gate fix", err)
	}
}

func TestValidateTreeHashMatchesWriteTree(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	idxBefore, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
	if err != nil {
		t.Fatalf("read .git/index: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	want := git(t, dir, []string{"write-tree"})
	if res.Tree != want {
		t.Errorf("tree = %q, want %q (git write-tree)", res.Tree, want)
	}
	idxAfter, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
	if err != nil {
		t.Fatalf("read .git/index: %v", err)
	}
	if len(idxBefore) != len(idxAfter) {
		t.Error("real .git/index changed during validation")
	}
	for i := range idxBefore {
		if idxBefore[i] != idxAfter[i] {
			t.Error("real .git/index changed during validation")
			break
		}
	}
}

func TestValidateEvidenceLogWritten(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	if _, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir}); err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	log := filepath.Join(dir, ".flywheel", "evidence", "T1", "r1", "gate-1.log")
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("read %s: %v", log, err)
	}
	_ = b
}

// TestValidateGateExitThree checks that a failing gate's nonzero exit code is
// recorded on the ExitError pointer target: a gate `exit 3` must record rc=3
// and still let ValidateTask return without error.
func TestValidateGateExitThree(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 3"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if len(res.Gates) != 1 {
		t.Fatalf("gates = %v, want 1", len(res.Gates))
	}
	if res.Gates[0].RC != 3 {
		t.Errorf("gate rc = %d, want 3", res.Gates[0].RC)
	}
	if res.GatesOK {
		t.Error("GatesOK = true, want false for a failing gate")
	}
}

// TestValidateWorkdirEmptyOutOfOwns checks that with Workdir empty the gates
// and owns check run in the task's tree (Dir): an out-of-owns file committed
// under the repo must be reported.
func TestValidateWorkdirEmptyOutOfOwns(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("stray\n"), 0o644); err != nil {
		t.Fatalf("write b.txt: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if len(res.Outside) != 1 || res.Outside[0] != "b.txt" {
		t.Errorf("outside = %v, want [b.txt]", res.Outside)
	}
}

// TestTreeHashMatchesWriteTreeIndex checks the throwaway temp index: treeHash
// must equal git write-tree and must not touch the real .git/index.
func TestTreeHashMatchesWriteTreeIndex(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	idxBefore, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
	if err != nil {
		t.Fatalf("read .git/index: %v", err)
	}
	tree, err := treeHash(dir)
	if err != nil {
		t.Fatalf("treeHash() error = %v", err)
	}
	want := git(t, dir, []string{"write-tree"})
	if tree != want {
		t.Errorf("tree = %q, want %q (git write-tree)", tree, want)
	}
	idxAfter, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
	if err != nil {
		t.Fatalf("read .git/index: %v", err)
	}
	if len(idxBefore) != len(idxAfter) {
		t.Error("real .git/index changed during treeHash")
	}
	for i := range idxBefore {
		if idxBefore[i] != idxAfter[i] {
			t.Error("real .git/index changed during treeHash")
			break
		}
	}
}

// gitAuto runs git with the repo's own config (no -c autocrlf override), so a
// repo-level core.autocrlf=true exercises git's CRLF warnings on stderr.
func gitAuto(t *testing.T, wd string, args []string) string {
	t.Helper()
	cmd := exec.Command("git")
	cmd.Dir = wd
	full := append([]string{"git"}, args...)
	cmd.Args = full
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// TestValidateAutocrlfWarningNotOutside checks that git's "LF will be replaced
// by CRLF" warning, printed to stderr when core.autocrlf=true touches an LF
// file inside owns, is never parsed as an outside path.
func TestValidateAutocrlfWarningNotOutside(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, err := Init(dir, false); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	gitAuto(t, dir, []string{"init", "-q"})
	gitAuto(t, dir, []string{"config", "core.autocrlf", "true"})
	gitAuto(t, dir, []string{"config", "user.name", "test"})
	gitAuto(t, dir, []string{"config", "user.email", "test@example.com"})
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatalf("write a.go: %v", err)
	}
	gitAuto(t, dir, []string{"add", "a.go"})
	gitAuto(t, dir, []string{"commit", "-q", "-m", "init"})
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".flywheel/\nflywheel.md\n"), 0o644); err != nil {
		t.Fatalf("write .gitignore: %v", err)
	}
	brief := "owns: a.go\nneeds: none\ngate: exit 0\n\n# TASK: gauges\n"
	if err := os.WriteFile(filepath.Join(dir, "brief.txt"), []byte(brief), 0o644); err != nil {
		t.Fatalf("write brief: %v", err)
	}
	if err := AppendEvent(dir, Event{TS: "2026-09-12T00:00:00Z", Task: "T1", Kind: "planned", Brief: "brief.txt"}); err != nil {
		t.Fatalf("AppendEvent() error = %v", err)
	}
	gitAuto(t, dir, []string{"add", "-A"})
	gitAuto(t, dir, []string{"commit", "-q", "-m", "brief"})
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package x\n// change\n"), 0o644); err != nil {
		t.Fatalf("rewrite a.go: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if len(res.Outside) != 0 {
		t.Errorf("outside = %v, want nothing (stderr CRLF warning must not be a path)", res.Outside)
	}
}

// TestValidateCorrectionDeltaOwnsAndGates checks that validate measures a
// correction's own delta: b.go, owned only by the delta, stays inside owns,
// and the delta's gate: line runs instead of the brief's.
func TestValidateCorrectionDeltaOwnsAndGates(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 1"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	dispatchedWithBaseline(t, dir)
	if err := os.MkdirAll(filepath.Join(dir, ".flywheel", "briefs"), 0o755); err != nil {
		t.Fatalf("mkdir briefs: %v", err)
	}
	delta := "owns: b.go\ngate: exit 0\n\n# DELTA\n"
	deltaRel := filepath.Join(".flywheel", "briefs", "delta.txt")
	if err := os.WriteFile(filepath.Join(dir, deltaRel), []byte(delta), 0o644); err != nil {
		t.Fatalf("write delta: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.go"), []byte("package b\n"), 0o644); err != nil {
		t.Fatalf("write b.go: %v", err)
	}
	if err := AppendEvent(dir, Event{TS: "2026-09-12T02:00:00Z", Task: "T1", Kind: "dispatched", Attempt: "c1", Brief: filepath.ToSlash(deltaRel)}); err != nil {
		t.Fatalf("AppendEvent() correction dispatched error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if len(res.Gates) != 1 || res.Gates[0].Command != "exit 0" {
		t.Errorf("gates = %v, want the delta's own exit 0, not the brief's exit 1", res.Gates)
	}
	if !res.OwnsOK {
		t.Errorf("OwnsOK = false, want true (delta.txt owns b.go); outside = %v", res.Outside)
	}
}

// wantHostBlockNote builds the persistent-host-block note ValidateTask must
// record and print for the given parsed file (issue #101).
func wantHostBlockNote(file string) string {
	return "persistent host block: " + file +
		"; compile then run (go test -c -o <dir>/x.test.exe <pkg> && <dir>/x.test.exe) or run the gate in CI"
}

// TestValidatePersistentHostBlockRecordsNote checks a gate whose output
// carries the host-block message on both runs (a rerun can never help)
// records the persistent note, naming the file parsed from "fork/exec
// <path>:", on both the GateOut and the validated event, which keeps its
// Reason host-blocked.
func TestValidatePersistentHostBlockRecordsNote(t *testing.T) {
	t.Parallel()
	gate := "printf 'fork/exec /tmp/go-build/b1/flywheel.test.exe: An Application Control policy has blocked this file\\n'; exit 1"
	dir, err := initTask(t, []string{gate})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.Gates[0].HostBlocked {
		t.Fatalf("HostBlocked = false, want true (both runs blocked)")
	}
	want := wantHostBlockNote("/tmp/go-build/b1/flywheel.test.exe")
	if res.Gates[0].Note != want {
		t.Errorf("note = %q, want %q", res.Gates[0].Note, want)
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	found := false
	for _, e := range evs {
		if e.Kind == "validated" {
			found = true
			if e.Reason != "host-blocked" {
				t.Errorf("reason = %q, want host-blocked", e.Reason)
			}
			if e.Note != want {
				t.Errorf("event note = %q, want %q", e.Note, want)
			}
		}
	}
	if !found {
		t.Error("no validated event recorded")
	}
}

// TestValidatePersistentHostBlockFileEmptyWhenUnparsed checks output that
// carries the host-block message without a "fork/exec <path>:" prefix parses
// to an empty file, not an error.
func TestValidatePersistentHostBlockFileEmptyWhenUnparsed(t *testing.T) {
	t.Parallel()
	gate := "printf 'An Application Control policy has blocked this file\\n'; exit 1"
	dir, err := initTask(t, []string{gate})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.Gates[0].HostBlocked {
		t.Fatalf("HostBlocked = false, want true (both runs blocked)")
	}
	want := wantHostBlockNote("")
	if res.Gates[0].Note != want {
		t.Errorf("note = %q, want %q (no fork/exec prefix to parse)", res.Gates[0].Note, want)
	}
}

// TestValidateHostBlockedRerunPassRecordsPass checks a gate blocked on its
// first run but passing on the rerun keeps today's recording: no note, no
// Reason host-blocked, and the passing rc.
func TestValidateHostBlockedRerunPassRecordsPass(t *testing.T) {
	t.Parallel()
	marker := filepath.ToSlash(filepath.Join(t.TempDir(), "ran"))
	gate := fmt.Sprintf(`if [ -f "%s" ]; then exit 0; else touch "%s"; printf 'fork/exec /x: An Application Control policy has blocked this file\n'; exit 1; fi`, marker, marker)
	dir, err := initTask(t, []string{gate})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.Gates[0].HostBlocked {
		t.Errorf("HostBlocked = true, want false (the rerun passed)")
	}
	if res.Gates[0].RC != 0 {
		t.Errorf("rc = %d, want 0 (the rerun passed)", res.Gates[0].RC)
	}
	if res.Gates[0].Note != "" {
		t.Errorf("note = %q, want empty (a block followed by a pass keeps today's recording)", res.Gates[0].Note)
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	for _, e := range evs {
		if e.Kind == "validated" && e.Reason == "host-blocked" {
			t.Error("validated event carries Reason host-blocked, want none (block then pass is today's recording)")
		}
	}
}

// TestValidateInconclusiveGate checks a gate that fails naming only a changed
// path outside owns is recorded inconclusive, with the "blocked by <paths>"
// note, on both the GateOut and the validated event, and still fails GatesOK
// (issue #162).
func TestValidateInconclusiveGate(t *testing.T) {
	t.Parallel()
	gate := `printf 'FAIL b.txt:3: broken\n'; exit 1`
	dir, err := initTask(t, []string{gate})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("stray\n"), 0o644); err != nil {
		t.Fatalf("write b.txt: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.Gates[0].Inconclusive {
		t.Fatalf("Inconclusive = false, want true (only an outside changed path is named)")
	}
	want := "blocked by b.txt"
	if res.Gates[0].Note != want {
		t.Errorf("note = %q, want %q", res.Gates[0].Note, want)
	}
	if res.GatesOK || res.OK() {
		t.Error("GatesOK = true, want false: an inconclusive reading is not a pass")
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	found := false
	for _, e := range evs {
		if e.Kind == "validated" {
			found = true
			if e.Reason != "inconclusive" {
				t.Errorf("reason = %q, want inconclusive", e.Reason)
			}
			if e.Note != want {
				t.Errorf("event note = %q, want %q", e.Note, want)
			}
		}
	}
	if !found {
		t.Error("no validated event recorded")
	}
}

// TestInconclusiveNoteNamesOwner checks an inconclusive note names the
// in-flight unit owning each blocking path it can attribute (issue #365):
// directly through inconclusiveNote, and end to end through ValidateTask
// with a second dispatched task whose brief owns the blocking path.
func TestInconclusiveNoteNamesOwner(t *testing.T) {
	t.Parallel()
	owner := func(p string) string {
		if p == "a.ts" {
			return "T3"
		}
		return ""
	}
	if got, want := inconclusiveNote([]string{"a.ts", "b.ts"}, owner), "blocked by a.ts (owned by T3), b.ts"; got != want {
		t.Errorf("inconclusiveNote(owner) = %q, want %q", got, want)
	}
	if got, want := inconclusiveNote([]string{"a.ts", "b.ts"}, nil), "blocked by a.ts, b.ts"; got != want {
		t.Errorf("inconclusiveNote(nil) = %q, want %q", got, want)
	}

	dir, err := initTask(t, []string{`printf 'FAIL b.txt:3: broken\n'; exit 1`})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	otherTaskPlanned(t, dir, "B", "b.txt")
	if err := AppendEvent(dir, Event{TS: "2026-09-12T01:00:00Z", Task: "B", Kind: "dispatched", Attempt: "r1"}); err != nil {
		t.Fatalf("AppendEvent() dispatched B error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("stray\n"), 0o644); err != nil {
		t.Fatalf("write b.txt: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.Gates[0].Inconclusive {
		t.Fatalf("Inconclusive = false, want true (only B's changed path is named)")
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	found := false
	for _, e := range evs {
		if e.Kind == "validated" && e.Task == "T1" {
			found = true
			if !strings.Contains(e.Note, "b.txt (owned by B)") {
				t.Errorf("event note = %q, want it to contain %q", e.Note, "b.txt (owned by B)")
			}
		}
	}
	if !found {
		t.Error("no validated event recorded")
	}
}

// TestValidateInconclusiveGateOwnsPathIsOrdinary checks that naming a path
// inside owns keeps the failure ordinary, even when an outside changed path
// is also named.
func TestValidateInconclusiveGateOwnsPathIsOrdinary(t *testing.T) {
	t.Parallel()
	gate := `printf 'FAIL a.go:1: broken, also b.txt changed\n'; exit 1`
	dir, err := initTask(t, []string{gate})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("stray\n"), 0o644); err != nil {
		t.Fatalf("write b.txt: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.Gates[0].Inconclusive {
		t.Errorf("Inconclusive = true, want false: the output also names a.go, inside owns")
	}
	if res.Gates[0].Note != "" {
		t.Errorf("note = %q, want empty for an ordinary failure", res.Gates[0].Note)
	}
}

// TestValidateOutsidePathUnchangedIsOrdinary checks that naming a real,
// existing path outside owns that is NOT changed against HEAD is an ordinary
// failure, not inconclusive.
func TestValidateOutsidePathUnchangedIsOrdinary(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{`printf 'see other.txt\n'; exit 1`})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "other.txt"), []byte("settled\n"), 0o644); err != nil {
		t.Fatalf("write other.txt: %v", err)
	}
	git(t, dir, []string{"add", "other.txt"})
	git(t, dir, []string{"commit", "-m", "settle other.txt"})
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.Gates[0].Inconclusive {
		t.Errorf("Inconclusive = true, want false: other.txt is named but not changed against HEAD")
	}
	if res.Gates[0].Note != "" {
		t.Errorf("note = %q, want empty", res.Gates[0].Note)
	}
}

// TestValidateHostBlockedGateNotInconclusive checks a host-blocked gate keeps
// its own handling and is never also marked inconclusive.
func TestValidateHostBlockedGateNotInconclusive(t *testing.T) {
	t.Parallel()
	gate := "printf 'fork/exec /tmp/go-build/b1/flywheel.test.exe: An Application Control policy has blocked this file\\n'; exit 1"
	dir, err := initTask(t, []string{gate})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.Gates[0].HostBlocked {
		t.Fatalf("HostBlocked = false, want true (both runs blocked)")
	}
	if res.Gates[0].Inconclusive {
		t.Error("Inconclusive = true, want false: a host block keeps its own handling")
	}
}

// TestValidatePassingGateNotInconclusive checks a passing gate is untouched
// by the inconclusive scan.
func TestValidatePassingGateNotInconclusive(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.Gates[0].Inconclusive || res.Gates[0].Note != "" {
		t.Errorf("Inconclusive/Note = %v/%q, want false/empty for a passing gate", res.Gates[0].Inconclusive, res.Gates[0].Note)
	}
}

// otherTaskPlanned commits a brief for otherTask owning ownsPath and records
// its planned event, so AttemptBrief can resolve it the way attributeOutside
// needs (issue #117).
func otherTaskPlanned(t *testing.T, dir, otherTask, ownsPath string) {
	t.Helper()
	brief := "owns: " + ownsPath + "\nneeds: none\ngate: exit 0\n\n# TASK: " + otherTask + "\n"
	rel := otherTask + "-brief.txt"
	if err := os.WriteFile(filepath.Join(dir, rel), []byte(brief), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
	if err := AppendEvent(dir, Event{TS: "2026-09-12T00:30:00Z", Task: otherTask, Kind: "planned", Brief: rel}); err != nil {
		t.Fatalf("AppendEvent() planned %s error = %v", otherTask, err)
	}
	git(t, dir, []string{"add", "-A"})
	git(t, dir, []string{"commit", "-m", otherTask + " brief"})
}

// TestValidateAttributedToInFlightOwner checks a changed path outside T1's
// owns, owned by another task's brief while that task is dispatched (in
// flight), is attributed rather than outside, and the owns check passes.
func TestValidateAttributedToInFlightOwner(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	otherTaskPlanned(t, dir, "B", "theirs.go")
	if err := AppendEvent(dir, Event{TS: "2026-09-12T01:00:00Z", Task: "B", Kind: "dispatched", Attempt: "r1"}); err != nil {
		t.Fatalf("AppendEvent() dispatched B error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "theirs.go"), []byte("package b\n"), 0o644); err != nil {
		t.Fatalf("write theirs.go: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OwnsOK || !res.OK() {
		t.Errorf("OwnsOK = %v, want true (theirs.go belongs to B, in flight)", res.OwnsOK)
	}
	if len(res.Outside) != 0 {
		t.Errorf("outside = %v, want nothing", res.Outside)
	}
	if len(res.Attributed) != 1 || res.Attributed[0] != "theirs.go -> B" {
		t.Errorf("attributed = %v, want [theirs.go -> B]", res.Attributed)
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	found := false
	for _, e := range evs {
		if e.Kind == "owns_checked" {
			found = true
			if len(e.Attributed) != 1 || e.Attributed[0] != "theirs.go -> B" {
				t.Errorf("owns_checked attributed = %v, want [theirs.go -> B]", e.Attributed)
			}
		}
	}
	if !found {
		t.Error("no owns_checked event recorded")
	}
}

// TestValidateNotAttributedWhenOwnerLanded checks the same path with its
// owner task landed (no longer in flight) is still outside and fails.
func TestValidateNotAttributedWhenOwnerLanded(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	otherTaskPlanned(t, dir, "B", "theirs.go")
	if err := AppendEvent(dir, Event{TS: "2026-09-12T01:00:00Z", Task: "B", Kind: "dispatched", Attempt: "r1"}); err != nil {
		t.Fatalf("AppendEvent() dispatched B error = %v", err)
	}
	if err := AppendEvent(dir, Event{TS: "2026-09-12T01:30:00Z", Task: "B", Kind: "landed"}); err != nil {
		t.Fatalf("AppendEvent() landed B error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "theirs.go"), []byte("package b\n"), 0o644); err != nil {
		t.Fatalf("write theirs.go: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.OwnsOK || res.OK() {
		t.Errorf("OwnsOK = %v, want false (B has landed, no longer in flight)", res.OwnsOK)
	}
	if len(res.Outside) != 1 || res.Outside[0] != "theirs.go" {
		t.Errorf("outside = %v, want [theirs.go]", res.Outside)
	}
	if len(res.Attributed) != 0 {
		t.Errorf("attributed = %v, want nothing", res.Attributed)
	}
}

// TestValidateNoOwnerStaysOutside checks a stray path no task's brief owns is
// still outside and fails, and never appears in Attributed.
func TestValidateNoOwnerStaysOutside(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "nobody.go"), []byte("package n\n"), 0o644); err != nil {
		t.Fatalf("write nobody.go: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.OwnsOK || res.OK() {
		t.Errorf("OwnsOK = %v, want false", res.OwnsOK)
	}
	if len(res.Outside) != 1 || res.Outside[0] != "nobody.go" {
		t.Errorf("outside = %v, want [nobody.go]", res.Outside)
	}
	if len(res.Attributed) != 0 {
		t.Errorf("attributed = %v, want nothing", res.Attributed)
	}
}

// TestValidateOwnPathNeverAttributed checks a changed path inside the
// validated task's own owns never appears in Outside or Attributed.
func TestValidateOwnPathNeverAttributed(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package x\n// change\n"), 0o644); err != nil {
		t.Fatalf("rewrite a.go: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OwnsOK || !res.OK() {
		t.Errorf("OwnsOK = %v, want true (a.go is T1's own)", res.OwnsOK)
	}
	if len(res.Outside) != 0 || len(res.Attributed) != 0 {
		t.Errorf("outside/attributed = %v/%v, want nothing", res.Outside, res.Attributed)
	}
}

// initTaskNeedsState is initTask plus a needs-state: line in the brief header
// (issue #136), so callers can exercise the isolated-workdir refusal.
func initTaskNeedsState(t *testing.T, gates []string, needsState string) (string, error) {
	dir := t.TempDir()
	if _, err := Init(dir, false); err != nil {
		return "", fmt.Errorf("Init() error = %w", err)
	}
	initRepo(t, dir)
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".flywheel/\nflywheel.md\n"), 0o644); err != nil {
		return "", fmt.Errorf("write .gitignore: %w", err)
	}
	brief := "owns: a.go\nneeds: none\nneeds-state: " + needsState + "\n"
	for _, g := range gates {
		brief = brief + "gate: " + g + "\n"
	}
	brief = brief + "\n# TASK: needs-state\n"
	if err := os.WriteFile(filepath.Join(dir, "brief.txt"), []byte(brief), 0o644); err != nil {
		return "", fmt.Errorf("write brief: %w", err)
	}
	if err := AppendEvent(dir, Event{TS: "2026-09-16T00:00:00Z", Task: "T1", Kind: "planned", Brief: "brief.txt"}); err != nil {
		return "", fmt.Errorf("AppendEvent() error = %w", err)
	}
	git(t, dir, []string{"add", "-A"})
	git(t, dir, []string{"commit", "-m", "brief"})
	return dir, nil
}

// TestValidateNeedsStateMissingRefusesBeforeGates checks a declared
// needs-state: path missing from an isolated --workdir refuses with exit-5
// shaped output (Refused set, OK() false) before any gate runs, and names
// the path (issue #136).
func TestValidateNeedsStateMissingRefusesBeforeGates(t *testing.T) {
	t.Parallel()
	dir, err := initTaskNeedsState(t, []string{"exit 0"}, "data/db.sqlite")
	if err != nil {
		t.Fatalf("initTaskNeedsState() error = %v", err)
	}
	wt := t.TempDir()
	initRepo(t, wt)
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir, Workdir: wt})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.OK() {
		t.Error("OK() = true, want false: needs-state path is missing")
	}
	if len(res.Gates) != 0 {
		t.Errorf("gates = %v, want none run", res.Gates)
	}
	if !strings.Contains(res.Refused, "needs-state") || !strings.Contains(res.Refused, "data/db.sqlite") {
		t.Errorf("refused = %q, want it to name needs-state and data/db.sqlite", res.Refused)
	}
}

// TestValidateNeedsStateCarriedFileRunsGates checks carrying a declared file
// satisfies needs-state: the file is copied into the workdir and the gates
// then run (issue #136).
func TestValidateNeedsStateCarriedFileRunsGates(t *testing.T) {
	t.Parallel()
	dir, err := initTaskNeedsState(t, []string{"test -f data/db.sqlite"}, "data/db.sqlite")
	if err != nil {
		t.Fatalf("initTaskNeedsState() error = %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
		t.Fatalf("mkdir data: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "data", "db.sqlite"), []byte("data\n"), 0o644); err != nil {
		t.Fatalf("write db.sqlite: %v", err)
	}
	wt := t.TempDir()
	initRepo(t, wt)
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir, Workdir: wt, Carry: []string{"data/db.sqlite"}})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.Refused != "" {
		t.Errorf("refused = %q, want empty (the path was carried)", res.Refused)
	}
	if len(res.Gates) != 1 || res.Gates[0].RC != 0 {
		t.Errorf("gates = %v, want one passing gate", res.Gates)
	}
	if !res.OwnsOK || !res.OK() {
		t.Errorf("OwnsOK/OK = %v/%v, want true/true: a carried needs-state path is never outside owns; outside = %v", res.OwnsOK, res.OK(), res.Outside)
	}
	if _, err := os.Stat(filepath.Join(wt, "data", "db.sqlite")); err != nil {
		t.Errorf("carried file missing from workdir: %v", err)
	}
}

// TestValidateNeedsStateCarriedDirectoryRunsGates checks carrying a declared
// directory copies it recursively (issue #136).
func TestValidateNeedsStateCarriedDirectoryRunsGates(t *testing.T) {
	t.Parallel()
	dir, err := initTaskNeedsState(t, []string{"test -f sub/nested/carried.txt"}, "sub/")
	if err != nil {
		t.Fatalf("initTaskNeedsState() error = %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "sub", "nested"), 0o755); err != nil {
		t.Fatalf("mkdir sub/nested: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "nested", "carried.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatalf("write carried.txt: %v", err)
	}
	wt := t.TempDir()
	initRepo(t, wt)
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir, Workdir: wt, Carry: []string{"sub/"}})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.Refused != "" {
		t.Errorf("refused = %q, want empty (the directory was carried)", res.Refused)
	}
	if len(res.Gates) != 1 || res.Gates[0].RC != 0 {
		t.Errorf("gates = %v, want one passing gate", res.Gates)
	}
	if !res.OwnsOK || !res.OK() {
		t.Errorf("OwnsOK/OK = %v/%v, want true/true: a carried needs-state directory is never outside owns; outside = %v", res.OwnsOK, res.OK(), res.Outside)
	}
	if _, err := os.Stat(filepath.Join(wt, "sub", "nested", "carried.txt")); err != nil {
		t.Errorf("carried directory contents missing from workdir: %v", err)
	}
}

// TestValidateCarryMissingUnderDirErrors checks a --carry path that does not
// exist under dir is an error naming it (issue #136).
func TestValidateCarryMissingUnderDirErrors(t *testing.T) {
	t.Parallel()
	dir, err := initTaskNeedsState(t, []string{"exit 0"}, "ghost.txt")
	if err != nil {
		t.Fatalf("initTaskNeedsState() error = %v", err)
	}
	wt := t.TempDir()
	initRepo(t, wt)
	_, err = ValidateTask(dir, "T1", ValidateOptions{Dir: dir, Workdir: wt, Carry: []string{"ghost.txt"}})
	if err == nil {
		t.Fatal("ValidateTask() accepted a --carry path missing under dir")
	}
	if !strings.Contains(err.Error(), "ghost.txt") {
		t.Errorf("error = %v, want it to name ghost.txt", err)
	}
}

// TestValidateNeedsStateNoWorkdirIsNoOp checks that with no --workdir the
// tree is the repo, so needs-state: is satisfied by definition and nothing
// is copied (issue #136).
func TestValidateNeedsStateNoWorkdirIsNoOp(t *testing.T) {
	t.Parallel()
	dir, err := initTaskNeedsState(t, []string{"exit 0"}, "never/there.txt")
	if err != nil {
		t.Fatalf("initTaskNeedsState() error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.Refused != "" {
		t.Errorf("refused = %q, want empty (no --workdir: needs-state is a no-op)", res.Refused)
	}
	if !res.OK() {
		t.Errorf("OK() = false, want true: %+v", res)
	}
}

// TestValidateBaselinedPathNotAttributed checks a baselined path is excused
// by the baseline, not counted as attributed, even when another in-flight
// task's brief would also own it.
func TestValidateBaselinedPathNotAttributed(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	otherTaskPlanned(t, dir, "B", "b.txt")
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("lead's edit\n"), 0o644); err != nil {
		t.Fatalf("write b.txt: %v", err)
	}
	dispatchedWithBaseline(t, dir)
	if err := AppendEvent(dir, Event{TS: "2026-09-12T01:30:00Z", Task: "B", Kind: "dispatched", Attempt: "r1"}); err != nil {
		t.Fatalf("AppendEvent() dispatched B error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OwnsOK || !res.OK() {
		t.Errorf("OwnsOK = %v, want true (b.txt is baselined)", res.OwnsOK)
	}
	if len(res.Attributed) != 0 {
		t.Errorf("attributed = %v, want nothing (baseline excuses first)", res.Attributed)
	}
}

// initTaskOwns is initTask with a custom owns list, so a test can own files
// beyond the committed a.go.
func initTaskOwns(t *testing.T, owns []string, gates []string) (string, error) {
	dir := t.TempDir()
	if _, err := Init(dir, false); err != nil {
		return "", fmt.Errorf("Init() error = %w", err)
	}
	initRepo(t, dir)
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".flywheel/\nflywheel.md\n"), 0o644); err != nil {
		return "", fmt.Errorf("write .gitignore: %w", err)
	}
	brief := "owns: " + strings.Join(owns, ", ") + "\nneeds: none\n"
	for _, g := range gates {
		brief = brief + "gate: " + g + "\n"
	}
	brief = brief + "\n# TASK: gauges\n"
	if err := os.WriteFile(filepath.Join(dir, "brief.txt"), []byte(brief), 0o644); err != nil {
		return "", fmt.Errorf("write brief: %w", err)
	}
	if err := AppendEvent(dir, Event{TS: "2026-09-12T00:00:00Z", Task: "T1", Kind: "planned", Brief: "brief.txt"}); err != nil {
		return "", fmt.Errorf("AppendEvent() error = %w", err)
	}
	git(t, dir, []string{"add", "-A"})
	git(t, dir, []string{"commit", "-m", "brief"})
	return dir, nil
}

// TestValidateFilesRecordsMarkdownShape checks a validated task whose owns
// include a Markdown file records that file's line and heading counts both on
// GaugeResult.Files and on the owns_checked event, with the JSON field names
// "path", "lines" and "headings" in the ledger (issue #130).
func TestValidateFilesRecordsMarkdownShape(t *testing.T) {
	t.Parallel()
	dir, err := initTaskOwns(t, []string{"a.go", "doc.md"}, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTaskOwns() error = %v", err)
	}
	doc := "# Title\n\none\n## Section A\ntwo\n## Section B\nthree\n"
	if err := os.WriteFile(filepath.Join(dir, "doc.md"), []byte(doc), 0o644); err != nil {
		t.Fatalf("write doc.md: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if len(res.Files) != 1 {
		t.Fatalf("files = %v, want one entry for doc.md", res.Files)
	}
	f := res.Files[0]
	if f.Path != "doc.md" || f.Lines != 7 || f.Headings != 3 {
		t.Errorf("file = %+v, want doc.md 7 lines 3 headings", f)
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	found := false
	for _, e := range evs {
		if e.Kind == "owns_checked" {
			found = true
			if len(e.Files) != 1 || e.Files[0].Path != "doc.md" || e.Files[0].Lines != 7 || e.Files[0].Headings != 3 {
				t.Errorf("owns_checked files = %v, want doc.md 7 lines 3 headings", e.Files)
			}
		}
	}
	if !found {
		t.Error("no owns_checked event recorded")
	}
	b, err := os.ReadFile(filepath.Join(dir, ".flywheel", "events.jsonl"))
	if err != nil {
		t.Fatalf("read events.jsonl: %v", err)
	}
	if !strings.Contains(string(b), `"lines":7`) || !strings.Contains(string(b), `"headings":3`) {
		t.Error("owns_checked event JSON missing \"lines\":7 or \"headings\":3")
	}
}

// TestValidateFilesNonMarkdownZeroHeadings checks a non-Markdown owned file
// records its line count with zero headings, and that headings is omitted from
// the event JSON when zero (issue #130).
func TestValidateFilesNonMarkdownZeroHeadings(t *testing.T) {
	t.Parallel()
	dir, err := initTaskOwns(t, []string{"a.go", "notes.txt"}, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTaskOwns() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("one\ntwo\nthree\n"), 0o644); err != nil {
		t.Fatalf("write notes.txt: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if len(res.Files) != 1 {
		t.Fatalf("files = %v, want one entry for notes.txt", res.Files)
	}
	f := res.Files[0]
	if f.Path != "notes.txt" || f.Lines != 3 || f.Headings != 0 {
		t.Errorf("file = %+v, want notes.txt 3 lines 0 headings", f)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".flywheel", "events.jsonl"))
	if err != nil {
		t.Fatalf("read events.jsonl: %v", err)
	}
	if strings.Contains(string(b), `"headings"`) {
		t.Error("non-markdown owns_checked event JSON carries a headings field, want it omitted")
	}
}

// TestValidateFilesSkipsOutsideOwns checks a changed file outside owns is not
// measured: it fails the owns check but never appears in Files (issue #130).
func TestValidateFilesSkipsOutsideOwns(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "stray.md"), []byte("# H\nbody\n"), 0o644); err != nil {
		t.Fatalf("write stray.md: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.OwnsOK {
		t.Error("OwnsOK = true, want false (stray.md is outside owns)")
	}
	if len(res.Files) != 0 {
		t.Errorf("files = %v, want nothing outside owns", res.Files)
	}
}

// TestValidateFilesATXHeadingRule checks the simple, documented ATX rule: a
// '#' inside a fenced code block still counts only when the whole line is a
// real ATX heading (first non-space characters are one to six '#' followed by
// a space); a mid-line '#' never counts. No fenced-code tracking (issue #130).
func TestValidateFilesATXHeadingRule(t *testing.T) {
	t.Parallel()
	dir, err := initTaskOwns(t, []string{"a.go", "code.md"}, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTaskOwns() error = %v", err)
	}
	doc := "```go\n# comment in fence\nx := 1 // # not a heading\n```\n# Real heading\n"
	if err := os.WriteFile(filepath.Join(dir, "code.md"), []byte(doc), 0o644); err != nil {
		t.Fatalf("write code.md: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if len(res.Files) != 1 {
		t.Fatalf("files = %v, want one entry for code.md", res.Files)
	}
	f := res.Files[0]
	if f.Path != "code.md" || f.Lines != 5 || f.Headings != 2 {
		t.Errorf("file = %+v, want code.md 5 lines 2 headings (the fenced # line counts, the mid-line # does not)", f)
	}
}

// TestValidateFilesSkipsUnreadable checks a changed owned file that can no
// longer be read (deleted) is skipped, not measured as zero lines (issue
// #130).
func TestValidateFilesSkipsUnreadable(t *testing.T) {
	t.Parallel()
	dir, err := initTaskOwns(t, []string{"a.go", "gone.txt"}, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTaskOwns() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gone.txt"), []byte("byebye\n"), 0o644); err != nil {
		t.Fatalf("write gone.txt: %v", err)
	}
	git(t, dir, []string{"add", "gone.txt"})
	git(t, dir, []string{"commit", "-m", "add gone.txt"})
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatalf("remove gone.txt: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if len(res.Files) != 0 {
		t.Errorf("files = %v, want nothing (gone.txt is deleted, cannot be read)", res.Files)
	}
}

// TestValidateLeadEditClaimsLeadEdit is the regression guard for issue #228:
// dispatch a unit, change a file the unit does not own, record a lead_edit
// claiming it, then validate: the path is reported under attributed as
// "lead <session>", outside is empty, and the reading is clean.
func TestValidateLeadEditClaimsLeadEdit(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	dispatchedWithBaseline(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("lead's mid-wave edit\n"), 0o644); err != nil {
		t.Fatalf("write b.txt: %v", err)
	}
	if err := AppendEvent(dir, Event{Kind: "lead_edit", Session: "lead-1", Owns: []string{"b.txt"}, Baseline: claimBaselineOf(t, dir, "b.txt"), Note: "recorded a learning while T1 ran"}); err != nil {
		t.Fatalf("AppendEvent() lead_edit error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OwnsOK || !res.OK() {
		t.Errorf("OwnsOK/OK = %v/%v, want true/true; outside = %v", res.OwnsOK, res.OK(), res.Outside)
	}
	if len(res.Outside) != 0 {
		t.Errorf("outside = %v, want nothing", res.Outside)
	}
	if len(res.Attributed) != 1 || res.Attributed[0] != "b.txt -> lead lead-1" {
		t.Errorf("attributed = %v, want [b.txt -> lead lead-1]", res.Attributed)
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	for _, e := range evs {
		if e.Kind == "owns_checked" {
			if len(e.Attributed) != 1 || e.Attributed[0] != "b.txt -> lead lead-1" {
				t.Errorf("owns_checked attributed = %v, want [b.txt -> lead lead-1]", e.Attributed)
			}
			if len(e.Outside) != 0 {
				t.Errorf("owns_checked outside = %v, want nothing", e.Outside)
			}
		}
	}
}

// TestValidateLeadEditWithoutClaimStillOutside checks the same path with no
// lead_edit is still reported outside and fails the reading: the relaxation
// must not move the existing behaviour (issue #228).
func TestValidateLeadEditWithoutClaimStillOutside(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	dispatchedWithBaseline(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("lead's mid-wave edit\n"), 0o644); err != nil {
		t.Fatalf("write b.txt: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.OwnsOK || res.OK() {
		t.Errorf("OwnsOK = %v, want false (no lead_edit covers b.txt)", res.OwnsOK)
	}
	if len(res.Outside) != 1 || res.Outside[0] != "b.txt" {
		t.Errorf("outside = %v, want [b.txt]", res.Outside)
	}
	if len(res.Attributed) != 0 {
		t.Errorf("attributed = %v, want nothing", res.Attributed)
	}
}

// TestValidateLeadEditWorkerSessionDoesNotExcuse checks a lead_edit recorded
// by a worker session of the task being validated never excuses the path: it
// stays outside, so a worker cannot excuse its own stray (issue #228).
func TestValidateLeadEditWorkerSessionDoesNotExcuse(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	dispatchedWithBaseline(t, dir)
	if err := AppendEvent(dir, Event{TS: "2026-09-12T01:10:00Z", Task: "T1", Kind: "started", Session: "w1"}); err != nil {
		t.Fatalf("AppendEvent() started error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("edit\n"), 0o644); err != nil {
		t.Fatalf("write b.txt: %v", err)
	}
	if err := AppendEvent(dir, Event{Kind: "lead_edit", Session: "w1", Owns: []string{"b.txt"}, Baseline: claimBaselineOf(t, dir, "b.txt")}); err != nil {
		t.Fatalf("AppendEvent() lead_edit error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.OwnsOK || res.OK() {
		t.Errorf("OwnsOK = %v, want false (the claiming session is T1's worker session)", res.OwnsOK)
	}
	if len(res.Outside) != 1 || res.Outside[0] != "b.txt" {
		t.Errorf("outside = %v, want [b.txt]", res.Outside)
	}
	if len(res.Attributed) != 0 {
		t.Errorf("attributed = %v, want nothing", res.Attributed)
	}
}

// TestValidateLeadEditAfterReadingDoesNotExcuse checks a lead_edit whose TS
// is after the reading never excuses the path: a claim must not retroactively
// bless a stray an earlier validation already reported (issue #228).
func TestValidateLeadEditAfterReadingDoesNotExcuse(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	dispatchedWithBaseline(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("edit\n"), 0o644); err != nil {
		t.Fatalf("write b.txt: %v", err)
	}
	future := time.Now().Add(time.Hour).Format(time.RFC3339Nano)
	if err := AppendEvent(dir, Event{TS: future, Kind: "lead_edit", Session: "lead-1", Owns: []string{"b.txt"}, Baseline: claimBaselineOf(t, dir, "b.txt")}); err != nil {
		t.Fatalf("AppendEvent() lead_edit error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.OwnsOK || res.OK() {
		t.Errorf("OwnsOK = %v, want false (the claim postdates the reading)", res.OwnsOK)
	}
	if len(res.Outside) != 1 || res.Outside[0] != "b.txt" {
		t.Errorf("outside = %v, want [b.txt]", res.Outside)
	}
	if len(res.Attributed) != 0 {
		t.Errorf("attributed = %v, want nothing", res.Attributed)
	}
}

// TestValidateLeadEditWrongPathDoesNotExcuse checks a lead_edit claiming
// a/b.go never excuses a different changed path a/c.go: the matching rule is
// ownsContains, not a prefix or directory claim (issue #228).
func TestValidateLeadEditWrongPathDoesNotExcuse(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	dispatchedWithBaseline(t, dir)
	if err := os.MkdirAll(filepath.Join(dir, "a"), 0o755); err != nil {
		t.Fatalf("mkdir a: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a", "c.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatalf("write a/c.go: %v", err)
	}
	if err := AppendEvent(dir, Event{Kind: "lead_edit", Session: "lead-1", Owns: []string{"a/b.go"}, Baseline: claimBaselineOf(t, dir, "a/b.go")}); err != nil {
		t.Fatalf("AppendEvent() lead_edit error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.OwnsOK || res.OK() {
		t.Errorf("OwnsOK = %v, want false (a/c.go is not covered by the claim on a/b.go)", res.OwnsOK)
	}
	if len(res.Outside) != 1 || res.Outside[0] != "a/c.go" {
		t.Errorf("outside = %v, want [a/c.go]", res.Outside)
	}
	if len(res.Attributed) != 0 {
		t.Errorf("attributed = %v, want nothing", res.Attributed)
	}
}

// TestValidateLeadEditClaimStopsWhenContentChanged is the regression guard
// for issue #258: a claim covers a path only while the path's current content
// still hashes to the value the claim recorded. The first reading is clean;
// the path then changes again, and a second reading reports it outside — the
// lead declared one edit, never a permanent exemption for the path.
func TestValidateLeadEditClaimStopsWhenContentChanged(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	dispatchedWithBaseline(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("lead's mid-wave edit\n"), 0o644); err != nil {
		t.Fatalf("write b.txt: %v", err)
	}
	if err := AppendEvent(dir, Event{Kind: "lead_edit", Session: "lead-1", Owns: []string{"b.txt"}, Baseline: claimBaselineOf(t, dir, "b.txt")}); err != nil {
		t.Fatalf("AppendEvent() lead_edit error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OwnsOK || !res.OK() {
		t.Fatalf("first reading OwnsOK/OK = %v/%v, want true/true; outside = %v", res.OwnsOK, res.OK(), res.Outside)
	}
	if len(res.Attributed) != 1 || res.Attributed[0] != "b.txt -> lead lead-1" {
		t.Fatalf("first reading attributed = %v, want [b.txt -> lead lead-1]", res.Attributed)
	}
	// Someone edits b.txt again: the claim was bound to the content declared
	// at claim time, so it must no longer cover the path.
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("someone else's later edit\n"), 0o644); err != nil {
		t.Fatalf("rewrite b.txt: %v", err)
	}
	res, err = ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() second reading error = %v", err)
	}
	if res.OwnsOK || res.OK() {
		t.Errorf("second reading OwnsOK/OK = %v/%v, want false/false (the content changed after the claim)", res.OwnsOK, res.OK())
	}
	if len(res.Outside) != 1 || res.Outside[0] != "b.txt" {
		t.Errorf("second reading outside = %v, want [b.txt]", res.Outside)
	}
	if len(res.Attributed) != 0 {
		t.Errorf("second reading attributed = %v, want nothing", res.Attributed)
	}
}

// TestValidateLeadEditDeletionMarkerExcusesAbsentPath checks a claim that
// records a deletion marker ("deleted") excuses a path while it is still
// absent, and stops excusing it once the file reappears: "I deleted this
// file" is an edit like any other, bound to the state it declared (issue
// #258).
func TestValidateLeadEditDeletionMarkerExcusesAbsentPath(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gone.txt"), []byte("committed\n"), 0o644); err != nil {
		t.Fatalf("write gone.txt: %v", err)
	}
	git(t, dir, []string{"add", "gone.txt"})
	git(t, dir, []string{"commit", "-m", "add gone.txt"})
	dispatchedWithBaseline(t, dir)
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatalf("remove gone.txt: %v", err)
	}
	if err := AppendEvent(dir, Event{Kind: "lead_edit", Session: "lead-1", Owns: []string{"gone.txt"}, Baseline: claimBaselineOf(t, dir, "gone.txt")}); err != nil {
		t.Fatalf("AppendEvent() lead_edit error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OwnsOK || !res.OK() {
		t.Fatalf("OwnsOK/OK = %v/%v, want true/true (the deletion is claimed); outside = %v", res.OwnsOK, res.OK(), res.Outside)
	}
	if len(res.Attributed) != 1 || res.Attributed[0] != "gone.txt -> lead lead-1" {
		t.Errorf("attributed = %v, want [gone.txt -> lead lead-1]", res.Attributed)
	}
	// The file reappears: the deletion marker no longer covers it.
	if err := os.WriteFile(filepath.Join(dir, "gone.txt"), []byte("back again\n"), 0o644); err != nil {
		t.Fatalf("recreate gone.txt: %v", err)
	}
	res, err = ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() second reading error = %v", err)
	}
	if res.OwnsOK || res.OK() {
		t.Errorf("second reading OwnsOK/OK = %v/%v, want false/false (the file reappeared)", res.OwnsOK, res.OK())
	}
	if len(res.Outside) != 1 || res.Outside[0] != "gone.txt" {
		t.Errorf("second reading outside = %v, want [gone.txt]", res.Outside)
	}
	if len(res.Attributed) != 0 {
		t.Errorf("second reading attributed = %v, want nothing", res.Attributed)
	}
}

// TestValidateLeadEditAppendedDuringPassIsHonored checks the owns check
// re-reads the event log immediately before attributing: a lead_edit appended
// while the gates ran — after ValidateTask's initial read — still covers the
// path for this reading (issue #258).
func TestValidateLeadEditAppendedDuringPassIsHonored(t *testing.T) {
	t.Parallel()
	content := "lead's mid-wave edit\n"
	sum := sha256.Sum256([]byte(content))
	claim := fmt.Sprintf(`{"kind":"lead_edit","session":"lead-1","ts":"2026-09-12T01:30:00Z","owns":["b.txt"],"baseline":{"b.txt":"%s"}}`, hex.EncodeToString(sum[:]))
	gate := fmt.Sprintf(`printf '%%s\n' '%s' >> .flywheel/events.jsonl`, claim)
	dir, err := initTask(t, []string{gate})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	dispatchedWithBaseline(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte(content), 0o644); err != nil {
		t.Fatalf("write b.txt: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if !res.OwnsOK || !res.OK() {
		t.Errorf("OwnsOK/OK = %v/%v, want true/true (the mid-pass claim must cover this reading); outside = %v", res.OwnsOK, res.OK(), res.Outside)
	}
	if len(res.Outside) != 0 {
		t.Errorf("outside = %v, want nothing", res.Outside)
	}
	if len(res.Attributed) != 1 || res.Attributed[0] != "b.txt -> lead lead-1" {
		t.Errorf("attributed = %v, want [b.txt -> lead lead-1]", res.Attributed)
	}
}

// TestValidateRecordsWorkdirOnlyWhenExternal checks the provenance field
// (issue #244): a same-dir pass records no workdir on any event — the raw log
// is unchanged — while a pass measured in an external workdir records it on
// every validated event and on owns_checked.
func TestValidateRecordsWorkdirOnlyWhenExternal(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	logFinished(t, dir, "T1", "w1")
	if _, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir}); err != nil {
		t.Fatalf("ValidateTask() same-dir error = %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, ".flywheel", "events.jsonl"))
	if err != nil {
		t.Fatalf("read events.jsonl: %v", err)
	}
	if strings.Contains(string(raw), "workdir") {
		t.Errorf("same-dir pass recorded a workdir field:\n%s", raw)
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	for _, e := range evs {
		if (e.Kind == "validated" || e.Kind == "owns_checked") && e.Workdir != "" {
			t.Errorf("%s event carries workdir %q on a same-dir pass", e.Kind, e.Workdir)
		}
	}
	external, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() external error = %v", err)
	}
	logFinished(t, external, "T1", "w1")
	if _, err := ValidateTask(external, "T1", ValidateOptions{Dir: external, Workdir: dir}); err != nil {
		t.Fatalf("ValidateTask() external error = %v", err)
	}
	evs, err = ReadEvents(external)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	// The recording normalises the workdir with absPath to canonical form
	// (filepath.Abs, then EvalSymlinks — on Windows it expands DOS 8.3 short
	// names, on Unix it follows symlinks), so the expected path is
	// canonicalised the same way: the comparison is spelling-independent on
	// any host (issue #244).
	want := absPath(dir)
	validated, ownsChecked := 0, 0
	for _, e := range evs {
		switch e.Kind {
		case "validated":
			validated++
			if e.Workdir != want {
				t.Errorf("validated workdir = %q, want the canonical path %q", e.Workdir, want)
			}
		case "owns_checked":
			ownsChecked++
			if e.Workdir != want {
				t.Errorf("owns_checked workdir = %q, want the canonical path %q", e.Workdir, want)
			}
		}
	}
	if validated == 0 || ownsChecked == 0 {
		t.Errorf("validated = %d, owns_checked = %d, want both > 0", validated, ownsChecked)
	}
}

// TestValidateIgnoredOwned checks that owned paths git ignores are reported
// (issue #363): an explicitly owned one fails the owns check, one merely under
// an owned directory is a warning, and nothing ignored reports nothing.
func TestValidateIgnoredOwned(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T, owns string) string {
		t.Helper()
		dir := t.TempDir()
		if _, err := Init(dir, false); err != nil {
			t.Fatalf("Init() error = %v", err)
		}
		initRepo(t, dir)
		if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".flywheel/\nflywheel.md\ndata/\n"), 0o644); err != nil {
			t.Fatalf("write .gitignore: %v", err)
		}
		brief := "owns: " + owns + "\nneeds: none\ngate: exit 0\n\n# TASK: ignored\n"
		if err := os.WriteFile(filepath.Join(dir, "brief.txt"), []byte(brief), 0o644); err != nil {
			t.Fatalf("write brief: %v", err)
		}
		if err := AppendEvent(dir, Event{TS: "2026-09-12T00:00:00Z", Task: "T1", Kind: "planned", Brief: "brief.txt"}); err != nil {
			t.Fatalf("AppendEvent() error = %v", err)
		}
		git(t, dir, []string{"add", "-A"})
		git(t, dir, []string{"commit", "-m", "brief"})
		return dir
	}
	write := func(t *testing.T, dir, p string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir for %s: %v", p, err)
		}
		if err := os.WriteFile(full, []byte("x\n"), 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
	}
	ownsChecked := func(t *testing.T, dir string) Event {
		t.Helper()
		evs, err := ReadEvents(dir)
		if err != nil {
			t.Fatalf("ReadEvents() error = %v", err)
		}
		for i := len(evs) - 1; i >= 0; i-- {
			if evs[i].Kind == "owns_checked" {
				return evs[i]
			}
		}
		t.Fatal("no owns_checked event")
		return Event{}
	}

	t.Run("explicitly owned ignored file fails owns", func(t *testing.T) {
		dir := setup(t, "src/data/x.txt")
		write(t, dir, "src/data/x.txt")
		res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
		if err != nil {
			t.Fatalf("ValidateTask() error = %v", err)
		}
		if res.OwnsOK || res.OK() {
			t.Errorf("OwnsOK = %v, want false", res.OwnsOK)
		}
		want := "src/data/x.txt (git-ignored)"
		if strings.Join(res.Outside, "|") != want {
			t.Errorf("Outside = %v, want [%s]", res.Outside, want)
		}
		if e := ownsChecked(t, dir); strings.Join(e.Ignored, "|") != "src/data/x.txt" {
			t.Errorf("owns_checked ignored = %v, want [src/data/x.txt]", e.Ignored)
		}
	})

	t.Run("ignored under owned directory is a warning", func(t *testing.T) {
		dir := setup(t, "src/")
		write(t, dir, "src/data/x.txt")
		write(t, dir, "src/a.txt")
		res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
		if err != nil {
			t.Fatalf("ValidateTask() error = %v", err)
		}
		if !res.OwnsOK {
			t.Errorf("OwnsOK = false, outside = %v, want true", res.Outside)
		}
		if strings.Join(res.Ignored, "|") != "src/data/" {
			t.Errorf("Ignored = %v, want [src/data/]", res.Ignored)
		}
	})

	t.Run("nothing ignored in owns", func(t *testing.T) {
		dir := setup(t, "src/")
		write(t, dir, "src/a.txt")
		write(t, dir, "data/y.txt")
		res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
		if err != nil {
			t.Fatalf("ValidateTask() error = %v", err)
		}
		if len(res.Ignored) != 0 {
			t.Errorf("Ignored = %v, want empty", res.Ignored)
		}
		if !res.OwnsOK {
			t.Errorf("OwnsOK = false, outside = %v, want true", res.Outside)
		}
	})
}

// TestValidateSiblingClaim checks a lead_edit claim naming a sibling worktree
// (claim-edit --worktree) excuses that worktree's path while the content still
// matches the claim, and never excuses the same relative path in the unit's
// own tree (issue #362).
func TestValidateSiblingClaim(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T) (dir, wt string) {
		t.Helper()
		dir, err := initTask(t, []string{"exit 0"})
		if err != nil {
			t.Fatalf("initTask() error = %v", err)
		}
		wt = t.TempDir()
		initRepo(t, wt)
		dispatchedWithWorktree(t, dir, wt)
		if err := os.WriteFile(filepath.Join(wt, "ci.yml"), []byte("another session\n"), 0o644); err != nil {
			t.Fatalf("write ci.yml: %v", err)
		}
		return dir, wt
	}
	claim := func(t *testing.T, dir, wt string) {
		t.Helper()
		if err := AppendEvent(dir, Event{TS: "2026-09-12T02:00:00Z", Kind: "lead_edit", Session: "lead-x", Owns: []string{"ci.yml"}, Baseline: claimBaselineOf(t, wt, "ci.yml"), Workdir: filepath.ToSlash(wt)}); err != nil {
			t.Fatalf("AppendEvent() lead_edit error = %v", err)
		}
	}
	validate := func(t *testing.T, dir string) GaugeResult {
		t.Helper()
		res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
		if err != nil {
			t.Fatalf("ValidateTask() error = %v", err)
		}
		return res
	}
	t.Run("no claim is outside", func(t *testing.T) {
		dir, wt := setup(t)
		res := validate(t, dir)
		if res.OwnsOK || !slices.Contains(res.Outside, wt+": ci.yml") {
			t.Errorf("OwnsOK = %v, outside = %v, want %q outside", res.OwnsOK, res.Outside, wt+": ci.yml")
		}
	})
	t.Run("claim attributes", func(t *testing.T) {
		dir, wt := setup(t)
		claim(t, dir, wt)
		res := validate(t, dir)
		want := wt + ": ci.yml -> lead lead-x"
		if !res.OwnsOK || len(res.Outside) != 0 {
			t.Errorf("OwnsOK = %v, outside = %v, want ok", res.OwnsOK, res.Outside)
		}
		if !slices.Contains(res.Attributed, want) {
			t.Errorf("attributed = %v, want it to contain %q", res.Attributed, want)
		}
	})
	t.Run("changed after the claim is outside", func(t *testing.T) {
		dir, wt := setup(t)
		claim(t, dir, wt)
		if err := os.WriteFile(filepath.Join(wt, "ci.yml"), []byte("changed again\n"), 0o644); err != nil {
			t.Fatalf("rewrite ci.yml: %v", err)
		}
		res := validate(t, dir)
		if res.OwnsOK || !slices.Contains(res.Outside, wt+": ci.yml") {
			t.Errorf("OwnsOK = %v, outside = %v, want %q outside", res.OwnsOK, res.Outside, wt+": ci.yml")
		}
	})
	t.Run("never excuses the unit's own tree", func(t *testing.T) {
		dir, wt := setup(t)
		if err := os.WriteFile(filepath.Join(dir, "ci.yml"), []byte("another session\n"), 0o644); err != nil {
			t.Fatalf("write own ci.yml: %v", err)
		}
		claim(t, dir, wt)
		res := validate(t, dir)
		if res.OwnsOK || !slices.Contains(res.Outside, "ci.yml") {
			t.Errorf("OwnsOK = %v, outside = %v, want ci.yml outside", res.OwnsOK, res.Outside)
		}
	})
}

// TestOwnsNegated checks a negated owns entry ("!path", issue #388) removes
// what it covers from the positive entries, in the literal, "dir/" and
// pattern forms, and that a negation alone owns nothing.
func TestOwnsNegated(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		owns []string
		p    string
		want bool
	}{
		{"literal negation keeps sibling", []string{"apps/inc/**", "!apps/inc/wake.h"}, "apps/inc/a.h", true},
		{"literal negation excludes", []string{"apps/inc/**", "!apps/inc/wake.h"}, "apps/inc/wake.h", false},
		{"dir negation excludes", []string{"apps/", "!apps/gen/"}, "apps/gen/x.go", false},
		{"dir negation keeps outside", []string{"apps/", "!apps/gen/"}, "apps/main.go", true},
		{"pattern negation excludes", []string{"src/", "!src/*_gen.go"}, "src/a_gen.go", false},
		{"pattern negation keeps other", []string{"src/", "!src/*_gen.go"}, "src/a.go", true},
		{"negation alone owns nothing", []string{"!apps/inc/wake.h"}, "apps/inc/a.h", false},
		{"negation alone not the negated", []string{"!apps/inc/wake.h"}, "apps/inc/wake.h", false},
		{"bookkeeping stays owned", []string{"apps/", "!.flywheel/"}, ".flywheel/log.jsonl", true},
	}
	for _, tc := range cases {
		if got := ownsContains(tc.owns, tc.p); got != tc.want {
			t.Errorf("%s: ownsContains(%v, %q) = %v, want %v", tc.name, tc.owns, tc.p, got, tc.want)
		}
	}
	if explicitlyOwned([]string{"apps/inc/wake.h", "!apps/inc/wake.h"}, "apps/inc/wake.h") {
		t.Errorf("explicitlyOwned of a negated path = true, want false")
	}
	if !covers([]string{"apps/inc/**", "!apps/inc/wake.h"}, []string{"apps/inc/**", "!apps/inc/wake.h"}) {
		t.Errorf("covers of identical owns with a negation = false, want true")
	}
}

// initQuietTask is initTask with a brief whose one gate is `gate[quiet]:`
// (issue #411), plus a fake clock that advances on every quiet poll: onPoll
// runs after each poll with its 1-based count. Another task's lease on this
// host is written live for a day.
func initQuietTask(t *testing.T, onPoll func(dir string, n int)) string {
	t.Helper()
	dir, err := initTask(t, nil)
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	brief := "owns: a.go\nneeds: none\ngate[quiet]: exit 0\n\n# TASK: quiet\n"
	if err := os.WriteFile(filepath.Join(dir, "brief.txt"), []byte(brief), 0o644); err != nil {
		t.Fatalf("write brief: %v", err)
	}
	git(t, dir, []string{"add", "-A"})
	git(t, dir, []string{"commit", "-m", "quiet brief"})
	clock := time.Now()
	oldNow, oldSleep := now, quietSleep
	t.Cleanup(func() { now, quietSleep = oldNow, oldSleep })
	now = func() time.Time { return clock }
	polls := 0
	quietSleep = func(d time.Duration) {
		polls++
		clock = clock.Add(d)
		onPoll(dir, polls)
	}
	host, _ := os.Hostname()
	exp := clock.Add(24 * time.Hour).UTC().Format(time.RFC3339)
	for _, task := range []string{"T1", "T2"} {
		if err := WriteLease(dir, Lease{Task: task, Attempt: "r1", PID: os.Getpid(), Host: host, ExpiresAt: exp}); err != nil {
			t.Fatalf("WriteLease(%s) error = %v", task, err)
		}
	}
	return dir
}

// TestQuietGateWaitsForIdle checks a quiet gate waits while another task has
// a live lease on this host — the validating task's own lease is ignored —
// and runs once that lease goes, after two polls (issue #411).
func TestQuietGateWaitsForIdle(t *testing.T) {
	// not parallel: initQuietTask swaps the package-level now and quietSleep
	polls := 0
	dir := initQuietTask(t, func(dir string, n int) {
		polls = n
		if n == 2 {
			if err := RemoveLease(dir, "T2", "r1"); err != nil {
				t.Errorf("RemoveLease() error = %v", err)
			}
		}
	})
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if polls != 2 {
		t.Errorf("polls = %d, want 2 (the gate waits until T2's lease goes)", polls)
	}
	if len(res.Gates) != 1 || res.Gates[0].RC != 0 || res.Gates[0].Inconclusive || !res.GatesOK {
		t.Errorf("gates = %+v, GatesOK = %v; want one passing gate", res.Gates, res.GatesOK)
	}
	if _, err := os.Stat(quietLockPath(dir)); !os.IsNotExist(err) {
		t.Errorf("quiet.lock still present after the gate (stat err %v)", err)
	}
}

// TestQuietGateInconclusive checks a quiet gate whose host never goes idle
// within limits.quiet_wait is recorded inconclusive with a "host busy" note,
// on the GateOut and the validated event, and never runs (issue #411).
func TestQuietGateInconclusive(t *testing.T) {
	// not parallel: initQuietTask swaps the package-level now and quietSleep
	dir := initQuietTask(t, func(string, int) {})
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	want := "host busy: T2"
	if len(res.Gates) != 1 || !res.Gates[0].Inconclusive || res.Gates[0].Note != want {
		t.Fatalf("gates = %+v, want one inconclusive gate noting %q", res.Gates, want)
	}
	if res.GatesOK {
		t.Error("GatesOK = true, want false: an unmeasured reading is not a pass")
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	found := false
	for _, e := range evs {
		if e.Kind == "validated" {
			found = true
			if e.Reason != "inconclusive" || e.Note != want || e.RC != nil {
				t.Errorf("event reason/note/rc = %q/%q/%v, want inconclusive/%q/nil", e.Reason, e.Note, e.RC, want)
			}
		}
	}
	if !found {
		t.Error("no validated event recorded")
	}
	if _, err := os.Stat(quietLockPath(dir)); !os.IsNotExist(err) {
		t.Errorf("quiet.lock still present after the timeout (stat err %v)", err)
	}
}

// TestValidateOwnsUncommitted checks validate's owns check (issue #477): while
// a path the attempt commit left uncommitted is still changed in the task
// worktree the check fails, naming it once under its reason, and it passes
// once the path is gone.
func TestValidateOwnsUncommitted(t *testing.T) {
	t.Parallel()
	dir := worktreeRepo(t) // T1 owns a.go
	if err := os.WriteFile(filepath.Join(dir, "brief.txt"), []byte("owns: a.go\nneeds: none\ngate: exit 0\n\n# TASK: test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, []string{"commit", "-am", "gate"})
	wt, err := TaskWorktree(dir, "T1")
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"a.go": "package a\n", "notes.txt": "not owned\n"} {
		if err := os.WriteFile(filepath.Join(wt, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Run(dir, RunOptions{Task: "T1", Worktree: true}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	want := []string{"left uncommitted by the attempt commit: notes.txt"}
	if res.OwnsOK || !slices.Equal(res.Outside, want) {
		t.Errorf("owns ok=%v outside=%q, want a failure naming only %q", res.OwnsOK, res.Outside, want)
	}
	if err := os.Remove(filepath.Join(wt, "notes.txt")); err != nil {
		t.Fatal(err)
	}
	res, err = ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() after removal error = %v", err)
	}
	if !res.OwnsOK || len(res.Outside) != 0 {
		t.Errorf("owns ok=%v outside=%q after removal, want a pass", res.OwnsOK, res.Outside)
	}
}
