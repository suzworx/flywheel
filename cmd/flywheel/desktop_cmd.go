package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"unicode/utf8"

	"github.com/suzworx/flywheel/internal/desktop"
	"github.com/suzworx/flywheel/internal/flywheel"
)

func init() {
	register("desktop", "drive the desktop: list windows, focus one, click, type, screenshot; every action is a ledger event of a unit whose brief has tools: desktop", runDesktop)
	registerHelp("desktop", desktopSynopsis, func() *flag.FlagSet { fs, _ := desktopFlags(); return fs })
}

// desktopSynopsis is desktop's usage line, shared by help and the usage error.
const desktopSynopsis = "flywheel desktop windows [--json] | focus <id|title> | click <x> <y> | keys <text> | screenshot <file> --task ID [--session S] [--dir DIR]"

// newDesktop opens this operating system's desktop backend. It is a package
// variable so tests swap in a fake.
var newDesktop = desktop.New

// desktopOptions holds the parsed desktop flags.
type desktopOptions struct {
	dir     string
	task    string
	session string
	json    bool
}

// desktopFlags defines desktop's flags once, so help and run share them.
func desktopFlags() (*flag.FlagSet, *desktopOptions) {
	fs := flag.NewFlagSet("desktop", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &desktopOptions{}
	fs.StringVar(&o.dir, "dir", ".", "target directory")
	fs.StringVar(&o.task, "task", os.Getenv("FLYWHEEL_TASK"), "the unit whose brief grants tools: desktop; each action is recorded against it (default $FLYWHEEL_TASK)")
	fs.StringVar(&o.session, "session", os.Getenv("FLYWHEEL_SESSION"), "the session recorded on each action (default $FLYWHEEL_SESSION)")
	fs.BoolVar(&o.json, "json", false, "windows: print the windows as an indented JSON array")
	return fs, o
}

// runDesktop implements `flywheel desktop ...`.
func runDesktop(args []string) {
	os.Exit(desktopMain(args, os.Stdout, os.Stderr))
}

// desktopAction is one parsed desktop command: its verb, its ledger note, and
// the value its verb takes (a focus match, a screenshot file, click x and y, or keys text).
type desktopAction struct {
	verb string
	note string
	arg  string
	x, y int
	text string
}

// parseDesktopAction checks a verb and its arguments before anything runs, and
// names the action for the ledger. keys records only the character count.
func parseDesktopAction(verb string, rest []string) (desktopAction, error) {
	a := desktopAction{verb: verb}
	switch verb {
	case "windows":
		if len(rest) != 0 {
			return a, fmt.Errorf("windows takes no arguments")
		}
		a.note = "windows"
	case "focus", "screenshot":
		if len(rest) != 1 {
			return a, fmt.Errorf("%s needs one argument", verb)
		}
		a.arg = rest[0]
		a.note = verb + " " + a.arg
	case "click":
		if len(rest) != 2 {
			return a, fmt.Errorf("click needs <x> <y>")
		}
		x, errx := strconv.Atoi(rest[0])
		y, erry := strconv.Atoi(rest[1])
		if errx != nil || erry != nil {
			return a, fmt.Errorf("click needs integer <x> <y>, got %q %q", rest[0], rest[1])
		}
		a.x, a.y = x, y
		a.note = fmt.Sprintf("click %d %d", x, y)
	case "keys":
		if len(rest) == 0 {
			return a, fmt.Errorf("keys needs <text>")
		}
		a.text = strings.Join(rest, " ")
		a.note = fmt.Sprintf("keys (%d characters)", utf8.RuneCountInString(a.text))
	default:
		return a, fmt.Errorf("unknown action %q", verb)
	}
	return a, nil
}

// desktopMain runs one desktop command and returns the exit code: 0 ok, 1 an
// action, the backend or the state failed, 2 usage (a bad verb or argument, no
// --task), 6 the unit's brief does not grant the desktop, or a browser has the
// keyboard. Every action is recorded in the ledger before its error is reported.
func desktopMain(args []string, stdout, stderr io.Writer) int {
	fs, o := desktopFlags()
	pos, err := parseArgs(fs, args)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel desktop: %v\n", err)
		fmt.Fprintln(stderr, "usage: "+desktopSynopsis)
		return 2
	}
	if len(pos) == 0 {
		fmt.Fprintln(stderr, "usage: "+desktopSynopsis)
		return 2
	}
	a, err := parseDesktopAction(pos[0], pos[1:])
	if err != nil {
		fmt.Fprintf(stderr, "flywheel desktop: %v\n", err)
		fmt.Fprintln(stderr, "usage: "+desktopSynopsis)
		return 2
	}
	if o.task == "" {
		fmt.Fprintln(stderr, "flywheel desktop: name the unit with --task (or FLYWHEEL_TASK): every desktop action is a ledger event of a unit whose brief has a `tools: desktop` line")
		return 2
	}
	if err := flywheel.ToolGrant(o.dir, o.task, "desktop"); err != nil {
		fmt.Fprintf(stderr, "flywheel desktop: %v\n", err)
		return 6
	}
	dir, err := filepath.Abs(o.dir)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel desktop: %v\n", err)
		return 1
	}
	b, err := newDesktop()
	if err != nil {
		return finishDesktop(dir, o, a.note, 1, err, stderr)
	}
	rc, err := runDesktopAction(b, a, o.json, stdout)
	return finishDesktop(dir, o, a.note, rc, err, stderr)
}

// runDesktopAction performs a on b, printing its output to stdout (windows as
// JSON when asJSON). It returns the exit code for a failure: 6 when a browser
// has the keyboard, else 1.
func runDesktopAction(b desktop.Backend, a desktopAction, asJSON bool, stdout io.Writer) (int, error) {
	switch a.verb {
	case "windows":
		ws, err := b.Windows()
		if err != nil {
			return 1, fmt.Errorf("list windows: %w", err)
		}
		if err := printWindows(stdout, ws, asJSON); err != nil {
			return 1, err
		}
	case "focus":
		ws, err := b.Windows()
		if err != nil {
			return 1, fmt.Errorf("list windows: %w", err)
		}
		w, err := desktop.Find(ws, a.arg)
		if err != nil {
			return 1, err
		}
		if err := b.Focus(w); err != nil {
			return 1, fmt.Errorf("focus window %d: %w", w.ID, err)
		}
	case "click", "keys":
		if err := desktop.GuardInput(b); err != nil {
			return 6, err
		}
		if a.verb == "click" {
			if err := b.Click(a.x, a.y); err != nil {
				return 1, fmt.Errorf("click: %w", err)
			}
			break
		}
		if err := b.Keys(a.text); err != nil {
			return 1, fmt.Errorf("keys: %w", err)
		}
	case "screenshot":
		if err := b.Screenshot(a.arg); err != nil {
			return 1, fmt.Errorf("screenshot %s: %w", a.arg, err)
		}
		fmt.Fprintf(stdout, "wrote %s\n", a.arg)
	}
	return 0, nil
}

// finishDesktop records one action in the ledger and reports its error. It
// returns rc when the action failed, 0 when it succeeded, and 1 when the
// ledger itself could not be written.
func finishDesktop(dir string, o *desktopOptions, note string, rc int, err error, stderr io.Writer) int {
	if rerr := flywheel.RecordTool(dir, "desktop", o.task, o.session, note, err); rerr != nil {
		fmt.Fprintf(stderr, "flywheel desktop: %v\n", rerr)
		return 1
	}
	if err != nil {
		fmt.Fprintf(stderr, "flywheel desktop: %v\n", err)
		return rc
	}
	return 0
}

// printWindows writes ws as a table, with the foreground window's ID marked
// "*", or as an indented JSON array when asJSON.
func printWindows(w io.Writer, ws []desktop.Window, asJSON bool) error {
	if asJSON {
		if ws == nil {
			ws = []desktop.Window{}
		}
		data, err := json.MarshalIndent(ws, "", "  ")
		if err != nil {
			return fmt.Errorf("encode windows: %w", err)
		}
		_, err = fmt.Fprintf(w, "%s\n", data)
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tPID\tEXE\tTITLE")
	for _, win := range ws {
		id := strconv.FormatUint(win.ID, 10)
		if win.Focused {
			id = "*" + id
		}
		fmt.Fprintf(tw, "%s\t%d\t%s\t%s\n", id, win.PID, win.Exe, win.Title)
	}
	return tw.Flush()
}
