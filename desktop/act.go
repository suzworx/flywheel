package main

import (
	"bytes"
	"context"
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
//   - diff: flywheel explain <id> --diff, read-only: the unit's unified patch in Output;
//   - evidence: flywheel explain <id> --evidence <arg>, read-only: one gate log in Output.
func (a *App) Act(action, id, arg string) (Result, error) {
	if err := checkID("task id", id); err != nil {
		return Result{}, err
	}
	switch action {
	case "diff":
		return a.do(time.Minute, "explain", id, "--diff")
	case "evidence":
		if strings.TrimSpace(arg) == "" {
			return Result{}, errors.New("evidence needs the gate log path from a validated event")
		}
		return a.do(time.Minute, "explain", id, "--evidence", arg)
	}
	defer a.invalidate()
	switch action {
	case "dispatch":
		args := []string{"run", id}
		if arg != "" {
			if err := checkID("worker", arg); err != nil {
				return Result{}, err
			}
			args = append(args, "--worker", arg)
		}
		args = append(args, "--worktree", "--session", desktopSession)
		return a.start(args)
	case "validate":
		return a.do(time.Hour, "validate", id)
	case "accept":
		return a.do(10*time.Minute, "inspect", id, "--verdict", "pass", "--session", desktopSession)
	case "sendBack":
		if strings.TrimSpace(arg) == "" {
			return Result{}, errors.New("send back needs a note saying what to fix")
		}
		return a.do(10*time.Minute, "inspect", id, "--verdict", "rework", "--note", arg, "--session", desktopSession)
	case "land":
		return a.do(time.Hour, "land", id, "--merge")
	}
	return Result{}, fmt.Errorf("unknown action %q (want dispatch, validate, accept, sendBack, land, diff or evidence)", action)
}

// start launches `flywheel <args>` without waiting: a dispatch lives as long as its worker.
func (a *App) start(args []string) (Result, error) {
	begin := time.Now()
	cmd := a.command(context.Background(), a.bin, args...)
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
	dir := filepath.Join(a.dir, ".flywheel", "briefs")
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
	tmp, err := os.CreateTemp(dir, "."+id+".*.tmp")
	if err != nil {
		return Result{}, fmt.Errorf("write %s: %w", path, err)
	}
	_, werr := tmp.WriteString(body)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmp.Name())
		return Result{}, fmt.Errorf("write %s: %w", path, errors.Join(werr, cerr))
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return Result{}, fmt.Errorf("write %s: %w", path, err)
	}
	defer a.invalidate()
	rel := filepath.ToSlash(filepath.Join(".flywheel", "briefs", id+".txt"))
	return a.do(2*time.Minute, "log", "--task", id, "--kind", "planned", "--brief", rel, "--session", desktopSession)
}
