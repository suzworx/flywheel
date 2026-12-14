package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/suzworx/flywheel/internal/flywheel"
	"github.com/suzworx/flywheel/internal/term"
)

func init() {
	register("shell", "one terminal workspace: workshops, units, the ledger log, browser and desktop", runShell)
	registerHelp("shell", "flywheel shell [flags]", func() *flag.FlagSet { fs, _ := shellFlags(); return fs })
}

// shellOptions holds the parsed shell flags.
type shellOptions struct {
	dir      string
	plain    bool
	interval time.Duration
	width    int
	height   int
	now      string
	keys     string
	frames   bool
}

// shellFlags defines shell's flags once, so help and run share them.
func shellFlags() (*flag.FlagSet, *shellOptions) {
	fs := flag.NewFlagSet("shell", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &shellOptions{}
	fs.StringVar(&o.dir, "dir", ".", "target directory")
	fs.BoolVar(&o.plain, "plain", false, "print the plain report once (no boxes, no colour) and exit")
	fs.DurationVar(&o.interval, "interval", 2*time.Second, "refresh interval in live mode")
	fs.IntVar(&o.width, "width", 100, "render width in columns, for --frames")
	fs.IntVar(&o.height, "height", 30, "render height in rows, for --frames")
	fs.StringVar(&o.now, "now", "", "RFC3339 instant to render at; makes a screenshot reproducible")
	fs.StringVar(&o.keys, "keys", "", `keys to press, for --frames: space-separated j, :, <enter>, <esc>, <ctrl-a>, "typed run"`)
	fs.BoolVar(&o.frames, "frames", false, "render the shell headlessly after each --keys token and print the frames as JSON")
	return fs, o
}

// runShell is flywheel shell: the live workspace on a terminal, or the plain report when the
// output cannot show boxes, or the headless frames with --frames.
func runShell(args []string) {
	fs, o := shellFlags()
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "flywheel shell: %v\n", err)
		usage(os.Stderr)
		os.Exit(2)
	}
	resolveLedgerDir(fs, os.Stderr) // a task or sibling worktree uses the main ledger (#395)
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "flywheel shell: unexpected argument %q\n", fs.Arg(0))
		usage(os.Stderr)
		os.Exit(2)
	}
	if o.interval <= 0 {
		fmt.Fprintf(os.Stderr, "flywheel shell: --interval must be positive, got %v\n", o.interval)
		usage(os.Stderr)
		os.Exit(2)
	}
	clock, err := clockFor(o.now)
	if err != nil {
		fmt.Fprintf(os.Stderr, "flywheel shell: --now %q is not RFC3339: %v\n", o.now, err)
		usage(os.Stderr)
		os.Exit(2)
	}
	if o.frames {
		if o.width <= 0 || o.height <= 0 {
			fmt.Fprintf(os.Stderr, "flywheel shell: --width and --height must be positive, got %dx%d\n", o.width, o.height)
			usage(os.Stderr)
			os.Exit(2)
		}
		if _, err := flywheel.ParseKeySeq(o.keys); err != nil {
			fmt.Fprintf(os.Stderr, "flywheel shell: --keys: %v\n", err)
			usage(os.Stderr)
			os.Exit(2)
		}
	} else if o.keys != "" {
		fmt.Fprintln(os.Stderr, "flywheel shell: --keys needs --frames")
		usage(os.Stderr)
		os.Exit(2)
	}
	if o.frames {
		if o.now != "" {
			// A fixed --now also fixes the zone the frames show times in, as factory does.
			time.Local = clock().Location()
		}
		frames, err := flywheel.ShellFrames(o.dir, o.keys, o.width, o.height, clock())
		if err != nil {
			fmt.Fprintf(os.Stderr, "flywheel shell: %v\n", err)
			os.Exit(1)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(frames); err != nil {
			fmt.Fprintf(os.Stderr, "flywheel shell: %v\n", err)
			os.Exit(1)
		}
		return
	}
	// The plain report when the output cannot draw boxes (no ANSI terminal), when there is no
	// keyboard to drive the workspace, when TERM is dumb, or when --plain asks for it.
	if o.plain || os.Getenv("TERM") == "dumb" || !flywheel.EnableANSI() || !term.IsTerminal(os.Stdin) {
		d, err := flywheel.ShellFetch(o.dir, clock())
		if err != nil {
			fmt.Fprintf(os.Stderr, "flywheel shell: %v\n", err)
			os.Exit(1)
		}
		fmt.Print(flywheel.ShellPlain(d))
		return
	}
	err = flywheel.RunShell(os.Stdin, os.Stdout, flywheel.ShellOptions{
		Dir:      o.dir,
		Interval: o.interval,
		Now:      clock,
		Color:    os.Getenv("NO_COLOR") == "",
		Motion:   os.Getenv("FLYWHEEL_REDUCED_MOTION") != "1",
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "flywheel shell: %v\n", err)
		os.Exit(1)
	}
}
