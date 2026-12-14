package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/suzworx/flywheel/internal/flywheel"
)

const clockUsageLine = "flywheel clock <goal> [--json] [--no-signal] [--dir DIR]"

func init() {
	register("clock", "print a goal's wall time per workshop against its budgets, and record a workshop-over signal for each over-budget workshop", runClock)
	registerHelp("clock", clockUsageLine, func() *flag.FlagSet { fs, _ := clockFlags(); return fs })
}

// clockOptions holds the parsed clock flags.
type clockOptions struct {
	dir      string
	json     bool
	noSignal bool
}

// clockFlags defines clock's flags once, so help and run share them.
func clockFlags() (*flag.FlagSet, *clockOptions) {
	fs := flag.NewFlagSet("clock", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &clockOptions{}
	fs.StringVar(&o.dir, "dir", ".", "the repository whose ledger holds the goal")
	fs.BoolVar(&o.json, "json", false, "print the clock and the appended signals as JSON")
	fs.BoolVar(&o.noSignal, "no-signal", false, "do not record a workshop-over signal for an over-budget workshop")
	return fs, o
}

// clockOutput is the --json document.
type clockOutput struct {
	Clock   flywheel.ClockReport `json:"clock"`
	Signals []flywheel.Event     `json:"signals"`
}

// runClock implements `flywheel clock`.
func runClock(args []string) {
	os.Exit(clockMain(args, os.Stdout, os.Stderr))
}

// clockMain prints a goal's clock and records its workshop-over signals, and
// returns the exit code: 0 printed (an over workshop is still 0: the signal is
// the record), 1 any error, 2 usage.
func clockMain(args []string, stdout, stderr io.Writer) int {
	fs, o := clockFlags()
	pos, err := parseArgs(fs, args)
	usage := func(msg string) int {
		fmt.Fprintf(stderr, "flywheel clock: %s\nusage: %s\n", msg, clockUsageLine)
		return 2
	}
	switch {
	case err != nil:
		return usage(err.Error())
	case len(pos) != 1:
		return usage("clock takes exactly one <goal>")
	}
	goal := pos[0]

	budgets := map[string]time.Duration{}
	cfg, _, err := flywheel.LoadConfig(o.dir)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel clock: warning: no budgets, %v\n", err)
	} else {
		for _, w := range cfg.Workshops {
			if d := w.BudgetDuration(); d > 0 {
				budgets[w.Name] = d
			}
		}
	}

	events, err := flywheel.ReadEvents(o.dir)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel clock: %v\n", err)
		return 1
	}
	report, err := flywheel.Clock(events, goal, budgets)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel clock: %v\n", err)
		return 1
	}

	var signals []flywheel.Event
	if !o.noSignal {
		for _, ev := range flywheel.ClockSignals(events, report) {
			if err := flywheel.AppendEvent(o.dir, ev); err != nil {
				fmt.Fprintf(stderr, "flywheel clock: %v\n", err)
				return 1
			}
			signals = append(signals, ev)
		}
		if len(signals) > 0 {
			if _, err := flywheel.WriteState(o.dir); err != nil {
				fmt.Fprintf(stderr, "flywheel clock: %v\n", err)
				return 1
			}
		}
	}

	if o.json {
		if signals == nil {
			signals = []flywheel.Event{}
		}
		b, err := json.MarshalIndent(clockOutput{Clock: report, Signals: signals}, "", "  ")
		if err != nil {
			fmt.Fprintf(stderr, "flywheel clock: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "%s\n", b)
		return 0
	}
	fmt.Fprint(stdout, report.Text())
	for _, ev := range signals {
		fmt.Fprintf(stdout, "signal %s on %s: %s\n", ev.Signal, ev.Task, ev.Note)
	}
	return 0
}
