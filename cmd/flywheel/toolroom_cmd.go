package main

import (
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/suzworx/flywheel/internal/flywheel"
)

// toolroomSub is one `flywheel toolroom <name>` subcommand. Each subcommand
// file adds its own entry to toolroomSubs from its init, so the dispatch never
// needs a new case.
type toolroomSub struct {
	usage string // the usage after "flywheel toolroom "
	run   func(args []string, stdout, stderr io.Writer) int
}

// toolroomSubs holds the Tool room subcommands by name.
var toolroomSubs = map[string]toolroomSub{}

// profileWrote is the last line of `toolroom profile`, naming the file it wrote.
const profileWrote = "wrote .flywheel/toolroom/profile.json"

func init() {
	toolroomSubs["profile"] = toolroomSub{usage: "profile [--json] [--dir DIR]", run: runToolroomProfile}
	register("toolroom", "detect what the project is built from: stacks, tests, UI, deploy, CI and agent tooling", runToolroom)
	registerHelp("toolroom", toolroomUsageLines(), func() *flag.FlagSet { fs, _ := toolroomProfileFlags(); return fs })
}

// toolroomProfileOptions holds the flags of `toolroom profile`.
type toolroomProfileOptions struct {
	dir    string
	asJSON bool
}

// toolroomProfileFlags defines profile's flags once, so help and run share them.
func toolroomProfileFlags() (*flag.FlagSet, *toolroomProfileOptions) {
	fs := flag.NewFlagSet("toolroom profile", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &toolroomProfileOptions{}
	fs.StringVar(&o.dir, "dir", ".", "target directory")
	fs.BoolVar(&o.asJSON, "json", false, "print the profile as JSON")
	return fs, o
}

// toolroomUsageLines is the single source of the toolroom usage lines, shared by
// `flywheel help toolroom` and by the usage printed after a bad invocation.
func toolroomUsageLines() string {
	var lines []string
	for _, name := range slices.Sorted(maps.Keys(toolroomSubs)) {
		lines = append(lines, "flywheel toolroom "+toolroomSubs[name].usage)
	}
	return strings.Join(lines, "\n       ")
}

// toolroomUsage prints the toolroom usage lines to w.
func toolroomUsage(w io.Writer) {
	fmt.Fprintf(w, "usage: %s\n", toolroomUsageLines())
}

// runToolroom is the `flywheel toolroom` entry point.
func runToolroom(args []string) {
	os.Exit(toolroomMain(args, os.Stdout, os.Stderr))
}

// toolroomMain dispatches to a Tool room subcommand and returns its exit code:
// 0 ok, 1 error, 2 usage (no subcommand, or an unknown one).
func toolroomMain(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintf(stderr, "flywheel toolroom: a subcommand is required\n")
		toolroomUsage(stderr)
		return 2
	}
	sub, ok := toolroomSubs[args[0]]
	if !ok {
		fmt.Fprintf(stderr, "flywheel toolroom: unknown subcommand %q\n", args[0])
		toolroomUsage(stderr)
		return 2
	}
	return sub.run(args[1:], stdout, stderr)
}

// runToolroomProfile detects the profile of --dir, writes profile.json and
// prints either its JSON (the write note goes to stderr) or one line per category.
func runToolroomProfile(args []string, stdout, stderr io.Writer) int {
	fs, o := toolroomProfileFlags()
	pos, err := parseArgs(fs, args)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel toolroom profile: %v\n", err)
		toolroomUsage(stderr)
		return 2
	}
	if len(pos) > 0 {
		fmt.Fprintf(stderr, "flywheel toolroom profile: unexpected argument %q\n", pos[0])
		toolroomUsage(stderr)
		return 2
	}
	p, err := flywheel.DetectProfile(o.dir)
	if err == nil {
		err = flywheel.WriteProfile(o.dir, p)
	}
	if err != nil {
		fmt.Fprintf(stderr, "flywheel toolroom profile: %v\n", err)
		return 1
	}
	if !o.asJSON {
		for _, line := range profileLines(p) {
			fmt.Fprintln(stdout, line)
		}
		fmt.Fprintln(stdout, profileWrote)
		return 0
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		fmt.Fprintf(stderr, "flywheel toolroom profile: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, string(b))
	fmt.Fprintln(stderr, profileWrote)
	return 0
}

// profileLines renders one line per category, such as
// "stacks: rails (app_rails), python+fastapi (agent)".
func profileLines(p flywheel.Profile) []string {
	return []string{
		"stacks: " + detectedLine(p.Stacks),
		"tests: " + detectedLine(p.Tests),
		"ui: " + detectedLine(p.UI),
		"deploy: " + detectedLine(p.Deploy),
		"runners: " + detectedLine(p.Runners),
		"ci: " + namesLine(p.CI),
		"skills: " + namesLine(p.Skills),
		"agents: " + namesLine(p.Agents),
		"docs: " + namesLine(p.Docs),
	}
}

// detectedLine groups a sorted detection list by directory, joining the names
// found in each: "python+fastapi (agent)", with the root shown as "root".
func detectedLine(ds []flywheel.Detected) string {
	if len(ds) == 0 {
		return "none"
	}
	var groups []string
	for i := 0; i < len(ds); {
		var names []string
		j := i
		for ; j < len(ds) && ds[j].Dir == ds[i].Dir; j++ {
			names = append(names, ds[j].Name)
		}
		slices.SortFunc(names, stackOrder)
		dir := ds[i].Dir
		if dir == "" {
			dir = "root"
		}
		groups = append(groups, fmt.Sprintf("%s (%s)", strings.Join(names, "+"), dir))
		i = j
	}
	return strings.Join(groups, ", ")
}

// baseStacks lead a directory's name list, in this order; the frameworks that
// follow them sort alphabetically, so "python+fastapi" and "node+react+vite".
var baseStacks = []string{"go", "rails", "ruby", "python", "node", "rust"}

// stackOrder ranks two names for printing: a base stack before anything else,
// base stacks in baseStacks order, the rest by name.
func stackOrder(a, b string) int {
	ia, ib := slices.Index(baseStacks, a), slices.Index(baseStacks, b)
	if ia < 0 {
		ia = len(baseStacks)
	}
	if ib < 0 {
		ib = len(baseStacks)
	}
	return cmp.Or(cmp.Compare(ia, ib), strings.Compare(a, b))
}

// namesLine joins a list of names, or says "none" when it is empty.
func namesLine(ss []string) string {
	if len(ss) == 0 {
		return "none"
	}
	return strings.Join(ss, ", ")
}
