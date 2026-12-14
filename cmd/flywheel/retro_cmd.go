package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/suzworx/flywheel/internal/flywheel"
)

const retroUsageLine = "flywheel retro <task> --session S (--changed P1,P2 | --none) --note TEXT [--dir DIR]"

// The usage lines of the three improvement subcommands. A unit named improve,
// outcome or improvements cannot be retro'd: retroMain dispatches those words.
const (
	retroImproveUsageLine      = "flywheel retro improve [--task T] [--goal G] --session S --cause TEXT --change TEXT --metric NAME --expected N [--note TEXT] [--dir DIR]"
	retroOutcomeUsageLine      = "flywheel retro outcome <I-n> --session S (--kept | --dropped) --measured N [--note TEXT] [--dir DIR]"
	retroImprovementsUsageLine = "flywheel retro improvements [--status open|kept|dropped] [--json] [--dir DIR]"
)

func init() {
	register("retro", "record the lead's retrospective on a landed unit (the agents, briefs or skills it changed, or none) and the improvements it opened or judged", runRetro)
	registerHelp("retro", retroUsageLines(), func() *flag.FlagSet { fs, _ := retroFlags(); return fs })
	registerSubHelp("retro", "improve", func() *flag.FlagSet { fs, _ := retroImproveFlags(); return fs })
	registerSubHelp("retro", "outcome", func() *flag.FlagSet { fs, _ := retroOutcomeFlags(); return fs })
	registerSubHelp("retro", "improvements", func() *flag.FlagSet { fs, _ := retroImprovementsFlags(); return fs })
}

// retroUsageLines is the single source of the retro usage lines, shared by
// `flywheel help retro` and by the usage printed after a bad invocation.
func retroUsageLines() string {
	return strings.Join([]string{retroUsageLine, retroImproveUsageLine, retroOutcomeUsageLine, retroImprovementsUsageLine}, "\n       ")
}

// retroOptions holds the parsed retro flags.
type retroOptions struct {
	dir     string
	session string
	changed string
	none    bool
	note    string
}

// retroFlags defines retro's flags once, so help and run share them.
func retroFlags() (*flag.FlagSet, *retroOptions) {
	fs := flag.NewFlagSet("retro", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &retroOptions{}
	fs.StringVar(&o.dir, "dir", ".", "the repository whose ledger records the retro")
	fs.StringVar(&o.session, "session", "", "the lead session recorded on the retro; required")
	fs.StringVar(&o.changed, "changed", "", "comma-separated repo-relative paths of the agents, briefs or skills the retro changed")
	fs.BoolVar(&o.none, "none", false, "the retro changed nothing")
	fs.StringVar(&o.note, "note", "", "what the retro found; required")
	return fs, o
}

// runRetro implements `flywheel retro` (issue #854).
func runRetro(args []string) {
	os.Exit(retroMain(args, os.Stdout, os.Stderr))
}

// retroMain records one retro and returns the exit code: 0 recorded, 1 any
// error (a missing changed path, the record failed), 2 usage, 6 a task not
// landed (rule retro-not-landed).
func retroMain(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "improve":
			return retroImproveMain(args[1:], stdout, stderr)
		case "outcome":
			return retroOutcomeMain(args[1:], stdout, stderr)
		case "improvements":
			return retroImprovementsMain(args[1:], stdout, stderr)
		}
	}
	fs, o := retroFlags()
	pos, err := parseArgs(fs, args)
	usage := func(msg string) int {
		fmt.Fprintf(stderr, "flywheel retro: %s\nusage: %s\n", msg, retroUsageLines())
		return 2
	}
	var changed []string
	for _, p := range strings.Split(o.changed, ",") {
		if p = strings.TrimSpace(p); p != "" {
			changed = append(changed, p)
		}
	}
	switch {
	case err != nil:
		return usage(err.Error())
	case len(pos) != 1:
		return usage("retro takes exactly one <task>")
	case (len(changed) > 0) == o.none:
		return usage("give exactly one of --changed and --none")
	case o.session == "":
		return usage("--session is required")
	case o.note == "":
		return usage("--note is required")
	}
	err = flywheel.Retro(o.dir, flywheel.RetroOptions{Task: pos[0], Session: o.session, Changed: changed, None: o.none, Note: o.note})
	if err != nil {
		fmt.Fprintf(stderr, "flywheel retro: %v\n", err)
		if flywheel.IsRuleRefusal(err) {
			return 6
		}
		return 1
	}
	if o.none {
		fmt.Fprintf(stdout, "retro recorded for %s: no changes\n", pos[0])
	} else {
		fmt.Fprintf(stdout, "retro recorded for %s: %s\n", pos[0], strings.Join(changed, ", "))
	}
	return 0
}

// retroImproveOptions holds the parsed flags of `flywheel retro improve`.
type retroImproveOptions struct {
	dir      string
	task     string
	goal     string
	session  string
	cause    string
	change   string
	metric   string
	expected string
	note     string
}

// retroImproveFlags defines improve's flags once, so help and run share them.
func retroImproveFlags() (*flag.FlagSet, *retroImproveOptions) {
	fs := flag.NewFlagSet("retro improve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &retroImproveOptions{}
	fs.StringVar(&o.dir, "dir", ".", "the repository whose ledger records the improvement")
	fs.StringVar(&o.task, "task", "", "the landed task the improvement belongs to (optional)")
	fs.StringVar(&o.goal, "goal", "", "the goal the improvement belongs to (optional)")
	fs.StringVar(&o.session, "session", "", "the lead session recorded on the improvement; required")
	fs.StringVar(&o.cause, "cause", "", "the cause of the overrun; required")
	fs.StringVar(&o.change, "change", "", "the change made for that cause; required")
	fs.StringVar(&o.metric, "metric", "", "the metric the change should move; required")
	fs.StringVar(&o.expected, "expected", "", "the number the metric should reach; required")
	fs.StringVar(&o.note, "note", "", "free text about the improvement")
	return fs, o
}

// retroImproveMain implements `flywheel retro improve`: it opens one
// improvement. It returns 0 recorded, 1 any error, 2 usage, 6 a rule refusal
// (a task not landed, a goal with no goal event).
func retroImproveMain(args []string, stdout, stderr io.Writer) int {
	fs, o := retroImproveFlags()
	pos, err := parseArgs(fs, args)
	usage := func(msg string) int {
		fmt.Fprintf(stderr, "flywheel retro improve: %s\nusage: %s\n", msg, retroImproveUsageLine)
		return 2
	}
	switch {
	case err != nil:
		return usage(err.Error())
	case len(pos) != 0:
		return usage("retro improve takes no positional argument")
	case o.session == "":
		return usage("--session is required")
	case o.cause == "":
		return usage("--cause is required")
	case o.change == "":
		return usage("--change is required")
	case o.metric == "":
		return usage("--metric is required")
	case o.expected == "":
		return usage("--expected is required")
	}
	id, err := flywheel.AddImprovement(o.dir, flywheel.ImprovementOptions{
		Task: o.task, Goal: o.goal, Session: o.session, Cause: o.cause, Change: o.change,
		Metric: o.metric, Expected: o.expected, Note: o.note,
	})
	if err != nil {
		return retroFail("improve", err, stderr)
	}
	fmt.Fprintf(stdout, "improvement %s recorded: %s expected %s\n", id, o.metric, o.expected)
	return 0
}

// retroFail prints a retro subcommand's error as `flywheel retro <sub>: <err>`
// and returns its exit code: 6 for a rule refusal, 1 for any other error.
func retroFail(sub string, err error, stderr io.Writer) int {
	fmt.Fprintf(stderr, "flywheel retro %s: %v\n", sub, err)
	if flywheel.IsRuleRefusal(err) {
		return 6
	}
	return 1
}

// retroOutcomeOptions holds the parsed flags of `flywheel retro outcome`.
type retroOutcomeOptions struct {
	dir      string
	session  string
	kept     bool
	dropped  bool
	measured string
	note     string
}

// retroOutcomeFlags defines outcome's flags once, so help and run share them.
func retroOutcomeFlags() (*flag.FlagSet, *retroOutcomeOptions) {
	fs := flag.NewFlagSet("retro outcome", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &retroOutcomeOptions{}
	fs.StringVar(&o.dir, "dir", ".", "the repository whose ledger records the outcome")
	fs.StringVar(&o.session, "session", "", "the lead session recorded on the outcome; required")
	fs.BoolVar(&o.kept, "kept", false, "the change stays: its metric moved as expected")
	fs.BoolVar(&o.dropped, "dropped", false, "the change is reverted: its metric did not move")
	fs.StringVar(&o.measured, "measured", "", "the metric's measured value, a number; required")
	fs.StringVar(&o.note, "note", "", "free text about the verdict")
	return fs, o
}

// retroOutcomeMain implements `flywheel retro outcome`: it closes one open
// improvement as kept or dropped. It returns 0 recorded, 1 any error, 2 usage,
// 6 a rule refusal (an unknown or already closed improvement).
func retroOutcomeMain(args []string, stdout, stderr io.Writer) int {
	fs, o := retroOutcomeFlags()
	pos, err := parseArgs(fs, args)
	usage := func(msg string) int {
		fmt.Fprintf(stderr, "flywheel retro outcome: %s\nusage: %s\n", msg, retroOutcomeUsageLine)
		return 2
	}
	switch {
	case err != nil:
		return usage(err.Error())
	case len(pos) != 1:
		return usage("retro outcome takes exactly one <I-n>")
	case o.kept == o.dropped:
		return usage("give exactly one of --kept and --dropped")
	case o.session == "":
		return usage("--session is required")
	case o.measured == "":
		return usage("--measured is required")
	}
	verdict := "kept"
	if o.dropped {
		verdict = "dropped"
	}
	err = flywheel.RecordImprovementOutcome(o.dir, flywheel.ImprovementOutcomeOptions{
		ID: pos[0], Session: o.session, Verdict: verdict, Measured: o.measured, Note: o.note,
	})
	if err != nil {
		return retroFail("outcome", err, stderr)
	}
	events, err := flywheel.ReadEvents(o.dir)
	if err != nil {
		return retroFail("outcome", err, stderr)
	}
	var metric, expected string
	for _, v := range flywheel.Improvements(events) {
		if v.ID == pos[0] {
			metric, expected = v.Metric, v.Expected
		}
	}
	fmt.Fprintf(stdout, "improvement %s %s: %s measured %s (expected %s)\n", pos[0], verdict, metric, o.measured, expected)
	return 0
}

// retroImprovementsOptions holds the parsed flags of `flywheel retro improvements`.
type retroImprovementsOptions struct {
	dir    string
	status string
	asJSON bool
}

// retroImprovementsFlags defines improvements' flags once, so help and run share them.
func retroImprovementsFlags() (*flag.FlagSet, *retroImprovementsOptions) {
	fs := flag.NewFlagSet("retro improvements", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &retroImprovementsOptions{}
	fs.StringVar(&o.dir, "dir", ".", "the repository whose ledger lists the improvements")
	fs.StringVar(&o.status, "status", "", "list only the improvements with this status: open, kept or dropped")
	fs.BoolVar(&o.asJSON, "json", false, "print the improvements as indented JSON")
	return fs, o
}

// retroImprovementsMain implements `flywheel retro improvements`: it lists the
// folded improvements, filtered by status. It returns 0 listed, 1 any error,
// 2 usage (a positional argument or a status other than open, kept or dropped).
func retroImprovementsMain(args []string, stdout, stderr io.Writer) int {
	fs, o := retroImprovementsFlags()
	pos, err := parseArgs(fs, args)
	usage := func(msg string) int {
		fmt.Fprintf(stderr, "flywheel retro improvements: %s\nusage: %s\n", msg, retroImprovementsUsageLine)
		return 2
	}
	switch {
	case err != nil:
		return usage(err.Error())
	case len(pos) != 0:
		return usage("retro improvements takes no positional argument")
	case o.status != "" && o.status != "open" && o.status != "kept" && o.status != "dropped":
		return usage("--status must be open, kept or dropped")
	}
	events, err := flywheel.ReadEvents(o.dir)
	if err != nil {
		return retroFail("improvements", err, stderr)
	}
	list := []flywheel.ImprovementView{}
	for _, v := range flywheel.Improvements(events) {
		if o.status == "" || v.Status == o.status {
			list = append(list, v)
		}
	}
	if o.asJSON {
		data, err := json.MarshalIndent(list, "", "  ")
		if err != nil {
			return retroFail("improvements", err, stderr)
		}
		fmt.Fprintln(stdout, string(data))
		return 0
	}
	if len(list) == 0 {
		fmt.Fprintln(stdout, "no improvements")
		return 0
	}
	for _, v := range list {
		fmt.Fprintln(stdout, improvementLine(v))
	}
	return 0
}

// improvementLine renders one improvement for the text listing: its id and
// status, the metric and expected value, the measured value once closed, the
// task and goal when set, then the cause and the change.
func improvementLine(v flywheel.ImprovementView) string {
	line := fmt.Sprintf("%-4s %-8s metric=%s expected=%s", v.ID, v.Status, v.Metric, v.Expected)
	if v.Status != "open" {
		line += " measured=" + v.Measured
	}
	if v.Task != "" {
		line += " task=" + v.Task
	}
	if v.Goal != "" {
		line += " goal=" + v.Goal
	}
	return line + fmt.Sprintf("  cause: %s; change: %s", v.Cause, v.Change)
}
