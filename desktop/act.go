package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// desktopSession is the lead session the window records its actions under.
const desktopSession = "desktop"

// Act runs one lead action on a unit through the flywheel CLI:
//   - dispatch: flywheel run <id> [--worker <arg>] --worktree --session desktop, started
//     in the background (the run streams to its own run file; Act returns at once);
//   - validate: flywheel validate <id>;
//   - accept: flywheel inspect <id> --verdict pass --session desktop;
//   - sendBack: flywheel inspect <id> --verdict rework --note <arg> --session desktop;
//   - land: flywheel land <id> --merge (from the unit's worktree through the local queue);
//     with a reason, flywheel land <id> --merge --allow-untriaged <reason> (T9);
//   - diff: flywheel explain <id> --diff, read-only: the unit's unified patch in Output;
//   - evidence: flywheel explain <id> --evidence <arg>, read-only: one gate log in Output.
func (a *App) Act(action, id, arg string) (Result, error) {
	dir, err := a.needDir()
	if err != nil {
		return Result{}, err
	}
	if err := checkID("task id", id); err != nil {
		return Result{}, err
	}
	switch action {
	case "diff":
		return a.do(dir, time.Minute, "explain", id, "--diff")
	case "evidence":
		if strings.TrimSpace(arg) == "" {
			return Result{}, errors.New("evidence needs the gate log path from a validated event")
		}
		return a.do(dir, time.Minute, "explain", id, "--evidence", arg)
	}
	defer a.invalidate()
	switch action {
	case "dispatch":
		args := []string{"run", id, "--worktree"}
		if c, ok := a.correctionArgs(dir, id); ok {
			args = c
		}
		if arg != "" {
			if err := checkID("worker", arg); err != nil {
				return Result{}, err
			}
			args = append(args, "--worker", arg)
		}
		args = append(args, "--session", desktopSession)
		return a.start(dir, args)
	case "validate":
		return a.do(dir, time.Hour, "validate", id)
	case "accept":
		return a.do(dir, 10*time.Minute, "inspect", id, "--verdict", "pass", "--session", desktopSession)
	case "sendBack":
		if strings.TrimSpace(arg) == "" {
			return Result{}, errors.New("send back needs a note saying what to fix")
		}
		if err := a.writeCorrection(dir, id, arg); err != nil {
			return Result{}, err
		}
		return a.do(dir, 10*time.Minute, "inspect", id, "--verdict", "rework", "--note", arg, "--session", desktopSession)
	case "land":
		if strings.TrimSpace(arg) == "" {
			return a.do(dir, time.Hour, "land", id, "--merge")
		}
		return a.do(dir, time.Hour, "land", id, "--merge", "--allow-untriaged", arg)
	}
	return Result{}, fmt.Errorf("unknown action %q (want dispatch, validate, accept, sendBack, land, diff or evidence)", action)
}

// start launches `flywheel <args>` without waiting: a dispatch lives as long as its worker.
func (a *App) start(dir string, args []string) (Result, error) {
	begin := time.Now()
	cmd := a.command(context.Background(), dir, a.bin, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	res := Result{Argv: append([]string{"flywheel"}, args...)}
	if err := cmd.Start(); err != nil {
		return res, fmt.Errorf("start %s: %w", a.bin, err)
	}
	a.async.Add(1)
	go func() {
		defer a.async.Done()
		_ = cmd.Wait() // the outcome is a ledger event; the window reads it from state
		a.invalidate()
	}()
	res.Output = "started"
	res.Millis = time.Since(begin).Milliseconds()
	return res, nil
}

// briefID is a kebab-case unit id the window may create.
var briefID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// Approve writes a proposed brief to .flywheel/briefs/<id>.txt and records the plan:
// flywheel log --task <id> --kind planned --brief <path> --session desktop. It refuses a
// bad id and never overwrites an existing brief.
func (a *App) Approve(id, body string) (Result, error) {
	if !briefID.MatchString(id) || strings.Contains(id, "--") {
		return Result{}, fmt.Errorf("bad unit id %q: use lower-case kebab-case, for example fix-land-warning", id)
	}
	if strings.TrimSpace(body) == "" {
		return Result{}, fmt.Errorf("brief %s is empty", id)
	}
	proj, err := a.needDir()
	if err != nil {
		return Result{}, err
	}
	dir := filepath.Join(proj, ".flywheel", "briefs")
	path := filepath.Join(dir, id+".txt")
	if _, err := os.Stat(path); err == nil {
		return Result{}, fmt.Errorf("brief %s already exists; pick another id", path)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Result{}, fmt.Errorf("check %s: %w", path, err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Result{}, fmt.Errorf("create %s: %w", dir, err)
	}
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	if err := writeFileAtomic(path, body); err != nil {
		return Result{}, err
	}
	defer a.invalidate()
	rel := filepath.ToSlash(filepath.Join(".flywheel", "briefs", id+".txt"))
	return a.do(proj, 2*time.Minute, "log", "--task", id, "--kind", "planned", "--brief", rel, "--session", desktopSession)
}

// writeFileAtomic writes body to path through a temp file and a rename.
func writeFileAtomic(path, body string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	_, werr := tmp.WriteString(body)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("write %s: %w", path, errors.Join(werr, cerr))
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// deltaPath is the unit's default correction delta, the file `flywheel run
// --resume` sends when no --delta is given.
func (a *App) deltaPath(dir, id string) (abs, rel string) {
	rel = filepath.ToSlash(filepath.Join(".flywheel", "briefs", id+".delta.txt"))
	return filepath.Join(dir, filepath.FromSlash(rel)), rel
}

// writeCorrection records a send-back note as the unit's correction delta, so
// the next dispatch carries it to the worker instead of re-sending the brief.
func (a *App) writeCorrection(dir, id, note string) error {
	abs, _ := a.deltaPath(dir, id)
	body := "Correction from the owner (the unit was sent back):\n\n" + strings.TrimSpace(note) +
		"\n\nThe brief .flywheel/briefs/" + id + ".txt still applies; change only what this correction asks.\n"
	return writeFileAtomic(abs, body)
}

// correctionArgs is the flywheel run argv for a unit sent back with a pending
// correction: a resume of the worker's session with the delta when it has one,
// else a fresh session in a worktree whose prompt is the delta. ok is false
// when the unit has no pending correction.
func (a *App) correctionArgs(dir, id string) (args []string, ok bool) {
	abs, rel := a.deltaPath(dir, id)
	if _, err := os.Stat(abs); err != nil {
		return nil, false
	}
	raw, err := a.cached(dir, minPoll, "state", "--json")
	if err != nil {
		return nil, false
	}
	var st struct {
		Tasks []struct {
			ID, Verdict, Session string
		} `json:"tasks"`
	}
	if json.Unmarshal(raw, &st) != nil {
		return nil, false
	}
	for _, t := range st.Tasks {
		if t.ID != id || t.Verdict != "rework" {
			continue
		}
		if t.Session != "" {
			return []string{"run", id, "--resume", "--delta", rel}, true
		}
		return []string{"run", id, "--delta", rel, "--worktree"}, true
	}
	return nil, false
}
