package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// minPoll is the shortest interval between two runs of the same read command: the
// window polls, the cache answers, so a busy frontend never forks flywheel in a loop.
const minPoll = 3 * time.Second

// App is the service the window calls. It reads only what flywheel prints with --json
// and writes only by running flywheel commands, so every action stays a ledger event and
// the window never disagrees with the CLI. The one file it reads itself is a worker's run
// stream (.flywheel/runs/<task>.<attempt>.jsonl), read-only, for live turns.
type App struct {
	dmu sync.RWMutex
	dir string // the directory whose .flywheel ledger the window shows; "" when no project is open

	bin    string // the flywheel binary commands run through
	claude string // the claude binary the lead chat runs through
	now    func() time.Time

	cmu   sync.Mutex
	cache map[string]*cacheEntry

	async sync.WaitGroup // dispatched runs still going

	mu     sync.Mutex
	cancel context.CancelFunc // the running Advanced command's, or nil

	branchDir  string    // the directory branchName was read in
	branchName string    // the checkout branch, cached by branch()
	branchAt   time.Time // when branchName was read

	settingsDir string                             // where settings.json lives; "" keeps nothing
	pickDir     func(start string) (string, error) // the native folder picker; "" when cancelled
	setTitle    func(title string)                 // retitles the window
}

type cacheEntry struct {
	mu  sync.Mutex
	ok  bool
	at  time.Time
	out []byte
	err error
}

// Result is a finished command: what ran, its combined output and its exit code.
type Result struct {
	Argv   []string `json:"argv"`
	Output string   `json:"output"`
	Code   int      `json:"code"`
	Millis int64    `json:"millis"`
}

// NewApp is an App over dir that runs commands through bin.
func NewApp(dir, bin string, now func() time.Time) *App {
	return &App{dir: dir, bin: bin, claude: "claude", now: now, cache: map[string]*cacheEntry{}}
}

// errNoProject is what every method that needs a project returns while none is open.
var errNoProject = errors.New("no project open")

// projectDir is the open project's directory, "" when none is open. Every read of the
// project directory goes through it (or needDir): SwitchProject may change it at any time.
func (a *App) projectDir() string {
	a.dmu.RLock()
	defer a.dmu.RUnlock()
	return a.dir
}

// needDir is the open project's directory, or errNoProject. A method reads it once and
// uses that value throughout, so a switch mid-call never splits one action across two
// projects.
func (a *App) needDir() (string, error) {
	if d := a.projectDir(); d != "" {
		return d, nil
	}
	return "", errNoProject
}

// command is the one place the app builds a child process: every program it starts
// (flywheel, claude, anything) runs in the project directory dir with its console window
// hidden, so nothing flashes over the GUI on Windows.
func (a *App) command(ctx context.Context, dir, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	hideWindow(cmd)
	return cmd
}

// output runs `flywheel <args>` in dir and returns its stdout; a failure carries stderr.
func (a *App) output(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := a.command(ctx, dir, a.bin, args...)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return out.Bytes(), fmt.Errorf("flywheel %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return out.Bytes(), nil
}

// cached runs `flywheel <args>` in dir at most once per ttl (never more often than
// minPoll); concurrent callers of the same command share one run. The key carries dir,
// so a read still running when the project switches never answers for the new one.
func (a *App) cached(dir string, ttl time.Duration, args ...string) ([]byte, error) {
	if dir == "" {
		return nil, errNoProject
	}
	if ttl < minPoll {
		ttl = minPoll
	}
	key := dir + "\x00" + strings.Join(args, "\x00")
	a.cmu.Lock()
	e := a.cache[key]
	if e == nil {
		e = &cacheEntry{}
		a.cache[key] = e
	}
	a.cmu.Unlock()

	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ok && a.now().Sub(e.at) < ttl {
		return e.out, e.err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	e.out, e.err = a.output(ctx, dir, args...)
	e.at, e.ok = a.now(), true
	return e.out, e.err
}

// invalidate drops every cached read, after a write changed the ledger.
func (a *App) invalidate() {
	a.cmu.Lock()
	a.cache = map[string]*cacheEntry{}
	a.cmu.Unlock()
}

// do runs `flywheel <args>` in dir to completion and reports it as a Result; a non-zero
// exit is a Result, not an error.
func (a *App) do(dir string, timeout time.Duration, args ...string) (Result, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return a.runResult(ctx, dir, args)
}

func (a *App) runResult(ctx context.Context, dir string, args []string) (Result, error) {
	if dir == "" {
		return Result{}, errNoProject
	}
	start := time.Now()
	cmd := a.command(ctx, dir, a.bin, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	res := Result{Argv: append([]string{"flywheel"}, args...), Output: out.String(), Millis: time.Since(start).Milliseconds()}
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		res.Code = exit.ExitCode()
	default:
		return res, fmt.Errorf("run %s: %w", a.bin, err)
	}
	return res, nil
}

// taskID is a flywheel task id or attempt: no path separators, no dot-dot.
var taskID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

func checkID(what, id string) error {
	if !taskID.MatchString(id) || strings.Contains(id, "..") {
		return fmt.Errorf("bad %s %q", what, id)
	}
	return nil
}

// Run runs `flywheel <command>` in the ledger directory and returns its output: the
// Advanced raw-command palette. A leading "flywheel" is dropped, so pasting a whole
// command line works. One command runs at a time.
func (a *App) Run(command string) (Result, error) {
	dir, err := a.needDir()
	if err != nil {
		return Result{}, err
	}
	args, err := SplitArgs(command)
	if err != nil {
		return Result{}, err
	}
	if len(args) > 0 && (args[0] == "flywheel" || args[0] == "fw") {
		args = args[1:]
	}
	if len(args) == 0 {
		return Result{}, errors.New("type a flywheel command, for example: status")
	}
	if args[0] == "shell" || args[0] == "desktop-app" {
		return Result{}, fmt.Errorf("flywheel %s is interactive; run it in a terminal", args[0])
	}

	a.mu.Lock()
	if a.cancel != nil {
		a.mu.Unlock()
		return Result{}, errors.New("a command is still running; press Stop first")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	a.cancel = cancel
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.cancel = nil
		a.mu.Unlock()
		cancel()
	}()
	defer a.invalidate()
	return a.runResult(ctx, dir, args)
}

// Stop cancels the running Advanced command, if any, and reports whether one was running.
func (a *App) Stop() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel == nil {
		return false
	}
	a.cancel()
	return true
}

// SplitArgs splits a command line into words: whitespace separates, single or double
// quotes group, and a backslash escapes the next character outside single quotes.
func SplitArgs(s string) ([]string, error) {
	var args []string
	var cur strings.Builder
	inWord := false
	var quote rune
	escaped := false
	for _, r := range s {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped = false
		case r == '\\' && quote != '\'':
			escaped, inWord = true, true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, inWord = r, true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if inWord {
				args = append(args, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unclosed %c quote in %q", quote, s)
	}
	if escaped {
		return nil, fmt.Errorf("trailing backslash in %q", s)
	}
	if inWord {
		args = append(args, cur.String())
	}
	return args, nil
}

// FindFlywheel is the flywheel binary to run commands through: explicit when set, else
// flywheel next to this executable, else flywheel on PATH.
func FindFlywheel(explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	if exe, err := os.Executable(); err == nil {
		for _, name := range []string{"flywheel", "flywheel.exe"} {
			p := filepath.Join(filepath.Dir(exe), name)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, nil
			}
		}
	}
	p, err := exec.LookPath("flywheel")
	if err != nil {
		return "", fmt.Errorf("find the flywheel binary: put it on PATH or pass --flywheel: %w", err)
	}
	return p, nil
}
