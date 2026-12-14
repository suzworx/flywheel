package flywheel

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// GateProbe is one gate's result on the base tree, before any worker runs
// (issue #544): its 1-based index, exit code, duration and first output line.
// CannotStart is true when the gate could not start at all: the spawn failed
// (Err is set), or the shell reported 127 (command not found) or 126 (not
// executable).
type GateProbe struct {
	N           int
	RC          int
	DurMS       int64
	FirstLine   string
	Err         error
	CannotStart bool
}

// probeFirstLineMax caps a probe's FirstLine in bytes.
const probeFirstLineMax = 160

// ProbeGates runs every gate once, in order, in dir, with the runner validate
// uses, and FLYWHEEL_BASE set to dir's HEAD commit (unset when dir is not a
// git repo), so a `git diff --check "$FLYWHEEL_BASE"` gate probes cleanly.
// Gates run under dir's gates.env_allow (issue #809), as validate runs them;
// a config that cannot load makes every probe a cannot-start with its error.
func ProbeGates(dir string, gates []string) []GateProbe {
	return ProbeGatesEnv(dir, gates, nil)
}

// ProbeGatesEnv is ProbeGates for a brief whose `needs-env:` line names
// needsEnv: those names pass through gates.env_allow too (gateAllowFor), as
// they do in validate.
func ProbeGatesEnv(dir string, gates, needsEnv []string) []GateProbe {
	return ProbeGatesIn(dir, dir, gates, needsEnv)
}

// ProbeGatesIn is ProbeGatesEnv with the gates run in workdir, a git working
// tree of dir's repository (lint --probe --workdir): FLYWHEEL_BASE is workdir's
// HEAD commit, while gates.env_allow still comes from dir's config.
// ProbeGatesIn(dir, dir, ...) is ProbeGatesEnv.
func ProbeGatesIn(dir, workdir string, gates, needsEnv []string) []GateProbe {
	base := headCommit(workdir)
	probes := make([]GateProbe, 0, len(gates))
	allow, aerr := gateEnvAllowFor(dir, needsEnv)
	for i, g := range gates {
		if aerr != nil {
			probes = append(probes, GateProbe{N: i + 1, Err: aerr, CannotStart: true})
			continue
		}
		rc, dur, out, err := runGateBaseEnv(workdir, g, base, allow)
		p := GateProbe{N: i + 1, RC: rc, DurMS: dur, Err: err, FirstLine: firstLine(out)}
		p.CannotStart = err != nil || rc == 127 || rc == 126
		probes = append(probes, p)
	}
	return probes
}

// TaskIDOK reports whether s is a valid task id, ^[A-Za-z0-9._-]+$, the
// pattern every event's task must match.
func TaskIDOK(s string) bool { return taskOK(s) }

// ProbeWorkdirError returns "" when workdir is an existing directory that is
// dir itself or a git working tree of dir's repository (their git common dirs
// match), else a message naming workdir, as run's --workdir check does.
func ProbeWorkdirError(dir, workdir string) string {
	fi, err := os.Stat(workdir)
	if err != nil || !fi.IsDir() {
		return fmt.Sprintf("--workdir %s is not an existing directory", workdir)
	}
	if samePath(workdir, dir) {
		return ""
	}
	want, werr := gitCommonDir(dir)
	got, gerr := gitCommonDir(workdir)
	if werr != nil || gerr != nil || !samePath(want, got) {
		return fmt.Sprintf("--workdir %s is not a git working tree of the repository at %s", workdir, dir)
	}
	return ""
}

// RecordGateProbes appends one gate_probed event per probe for task to dir's
// ledger in a single write (issue #544). gates are the probed commands in
// probe order; Commit is dir's HEAD when dir is a git repo. Tree is dir's
// content tree hash (treeHash), empty when it cannot be computed, so red-first
// can tell a base-tree probe recorded after dispatch from one taken in the
// worker's tree (issue #833).
func RecordGateProbes(dir, task string, gates []string, probes []GateProbe) error {
	return RecordGateProbesFrom(dir, dir, task, gates, probes)
}

// RecordGateProbesFrom is RecordGateProbes for probes taken in workdir (lint
// --probe --workdir): Commit and Tree are workdir's HEAD and content tree hash,
// so a later `flywheel run --workdir` dispatch of that tree matches them, while
// the events go to dir's ledger.
func RecordGateProbesFrom(dir, workdir, task string, gates []string, probes []GateProbe) error {
	if !taskOK(task) {
		return fmt.Errorf("task %q does not match ^[A-Za-z0-9._-]+$", task)
	}
	commit := headCommit(workdir)
	tree, _ := treeHash(workdir)
	events := make([]Event, 0, len(probes))
	for _, p := range probes {
		rc := p.RC
		reason := p.FirstLine
		if p.Err != nil {
			reason = p.Err.Error()
		}
		events = append(events, Event{
			Task: task, Kind: "gate_probed", Gate: strconv.Itoa(p.N), Command: gates[p.N-1],
			RC: &rc, DurationMS: p.DurMS, Reason: reason, Commit: commit, Tree: tree,
		})
	}
	return AppendEvents(dir, events)
}

// BaseProbeFailures returns task's newest gate_probed event per gate command
// in dir's ledger whose rc is non-zero (issue #544): a gate that already
// failed on the base tree before dispatch. A command whose newest probe passed
// is absent.
func BaseProbeFailures(dir, task string) (map[string]Event, error) {
	events, err := ReadEvents(dir)
	if err != nil {
		return nil, err
	}
	return baseProbeFailures(events, task), nil
}

// baseProbeFailures is BaseProbeFailures over events already read.
func baseProbeFailures(events []Event, task string) map[string]Event {
	newest := map[string]Event{}
	for _, e := range derivationOrder(events) {
		if e.Kind == "gate_probed" && e.Task == task && e.Command != "" {
			newest[e.Command] = e
		}
	}
	out := map[string]Event{}
	for cmd, e := range newest {
		if e.RC != nil && *e.RC != 0 {
			out[cmd] = e
		}
	}
	return out
}

// firstLine returns out's first non-blank line, trimmed and cut to
// probeFirstLineMax bytes.
func firstLine(out []byte) string {
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			if len(l) > probeFirstLineMax {
				l = l[:probeFirstLineMax]
			}
			return l
		}
	}
	return ""
}
