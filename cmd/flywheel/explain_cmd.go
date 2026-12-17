package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/suzworx/flywheel/internal/flywheel"
)

func init() {
	register("explain", "tell one task's whole story from the ledger", runExplain)
	registerOptions("explain", "flywheel explain <task> [--json | --diff | --evidence PATH] [--dir DIR]", explainFlags)
}

// explainOptions holds the parsed explain flags.
type explainOptions struct {
	dir  string
	json bool
	diff bool
	// evidence is one recorded evidence path to print (--evidence).
	evidence string
}

// explainFlags defines explain's flags once, so help and run share them.
func explainFlags() (*flag.FlagSet, *explainOptions) {
	fs := flag.NewFlagSet("explain", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &explainOptions{}
	fs.StringVar(&o.dir, "dir", ".", "target directory")
	fs.BoolVar(&o.json, "json", false, "print the explanation as JSON (adds title, brief_text and files)")
	fs.StringVar(&o.evidence, "evidence", "", "print one evidence file the task's events recorded (a gate log under .flywheel/evidence/), capped at 1 MiB")
	fs.BoolVar(&o.diff, "diff", false, "print the unit's change as a unified patch: its landed commit, else its worktree against its base")
	return fs, o
}

// explainUsage prints the flywheel explain usage line.
func explainUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: flywheel explain <task> [--json | --diff | --evidence PATH] [--dir DIR]")
}

// runExplain implements `flywheel explain <task>`: one task's whole story
// from the ledger, in Markdown by default or JSON with --json (with the
// brief's title and text and the unit's changed files, so the desktop app
// never reads files itself), or the unit's change as a patch with --diff. It
// is read-only: it derives the task's status in memory, never writes events
// or state, and hashes a worktree only through a temporary index. With
// --evidence it prints one evidence file the task recorded, refusing any path
// outside .flywheel/evidence/. Exit 2 on a usage error, 1 on any other error,
// when --diff has no change to show or --evidence is refused.
func runExplain(args []string) {
	fs, o := explainFlags()
	pos, err := parseArgs(fs, args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "flywheel explain: %v\n", err)
		explainUsage(os.Stderr)
		os.Exit(2)
	}
	if len(pos) != 1 {
		fmt.Fprintf(os.Stderr, "flywheel explain: exactly one task id is required\n")
		explainUsage(os.Stderr)
		os.Exit(2)
	}
	modes := 0
	for _, on := range []bool{o.json, o.diff, o.evidence != ""} {
		if on {
			modes++
		}
	}
	if modes > 1 {
		fmt.Fprintf(os.Stderr, "flywheel explain: --json, --diff and --evidence are exclusive\n")
		explainUsage(os.Stderr)
		os.Exit(2)
	}
	task := pos[0]
	events, err := flywheel.ReadEvents(o.dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "flywheel explain: %v\n", err)
		os.Exit(1)
	}
	if o.evidence != "" {
		text, err := flywheel.ExplainEvidence(o.dir, events, task, o.evidence)
		if err != nil {
			fmt.Fprintf(os.Stderr, "flywheel explain --evidence: %v\n", err)
			os.Exit(1)
		}
		fmt.Print(text)
		return
	}
	if o.diff {
		patch, err := flywheel.ExplainDiff(o.dir, events, task)
		if err != nil {
			if errors.Is(err, flywheel.ErrNoChange) {
				fmt.Fprintf(os.Stderr, "flywheel explain --diff: %v\n", err)
			} else {
				fmt.Fprintf(os.Stderr, "flywheel explain --diff: no change to show: %v\n", err)
			}
			os.Exit(1)
		}
		fmt.Print(patch)
		return
	}
	var x flywheel.Explanation
	if o.json {
		x, err = flywheel.ExplainIn(o.dir, events, task)
	} else {
		x, err = flywheel.Explain(events, task)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "flywheel explain: %v\n", err)
		os.Exit(1)
	}
	if o.json {
		b, err := json.MarshalIndent(x, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "flywheel explain: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s\n", b)
	} else {
		if err := flywheel.RenderExplanation(os.Stdout, x); err != nil {
			fmt.Fprintf(os.Stderr, "flywheel explain: %v\n", err)
			os.Exit(1)
		}
	}
}
