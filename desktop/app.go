package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/suzworx/flywheel/internal/flywheel"
)

// App is the service the window calls: it reads the same ShellData the terminal shell
// draws (flywheel.ShellFetcher), so the window and `flywheel shell` never disagree, and
// it runs typed commands through the flywheel binary, so every action stays a ledger event.
type App struct {
	dir   string // the directory whose .flywheel ledger the window shows
	bin   string // the flywheel binary commands run through
	now   func() time.Time
	fetch func(time.Time) (flywheel.ShellData, error)

	mu     sync.Mutex
	cancel context.CancelFunc // the running command's, or nil
}

// Snapshot is one frame of the window: the shell data plus where it was read.
type Snapshot struct {
	Dir  string
	Bin  string
	At   string // RFC3339
	Data flywheel.ShellData
}

// Result is a finished command: what ran, its combined output and its exit code.
type Result struct {
	Argv   []string
	Output string
	Code   int
	Millis int64
}

// NewApp is an App over dir that runs commands through bin.
func NewApp(dir, bin string, now func() time.Time) *App {
	return &App{dir: dir, bin: bin, now: now, fetch: flywheel.ShellFetcher(dir)}
}

// Snapshot reads the ledger now. The fetcher keeps one Watcher, so each call reads only
// the bytes appended since the last.
func (a *App) Snapshot() (Snapshot, error) {
	a.mu.Lock()
	fetch := a.fetch
	a.mu.Unlock()
	t := a.now()
	d, err := fetch(t)
	if err != nil {
		return Snapshot{}, fmt.Errorf("read ledger in %s: %w", a.dir, err)
	}
	return Snapshot{Dir: a.dir, Bin: a.bin, At: t.Format(time.RFC3339), Data: d}, nil
}

// Run runs `flywheel <command>` in the ledger directory and returns its output. A leading
// "flywheel" is dropped, so pasting a whole command line works. One command runs at a time.
func (a *App) Run(command string) (Result, error) {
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

	start := time.Now()
	cmd := exec.CommandContext(ctx, a.bin, args...)
	cmd.Dir = a.dir
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	hideWindow(cmd)
	err = cmd.Run()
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

// Stop cancels the running command, if any, and reports whether one was running.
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
