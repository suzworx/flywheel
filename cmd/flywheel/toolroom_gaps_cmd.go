package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/suzworx/flywheel/internal/flywheel"
)

func init() {
	toolroomSubs["gaps"] = toolroomSub{usage: "gaps [--json] [--dir DIR]", run: runToolroomGaps}
	toolroomSubs["discover"] = toolroomSub{usage: "discover [--dir DIR]", run: runToolroomDiscover}
	// Rendered once after both, so their usage lines appear in the toolroom help.
	registerHelp("toolroom", toolroomUsageLines(), func() *flag.FlagSet { fs, _ := toolroomProfileFlags(); return fs })
}

// toolroomGapsOptions holds the flags of `toolroom gaps`.
type toolroomGapsOptions struct {
	asJSON bool
	dir    string
}

// toolroomGapsFlags defines gaps' flags once, so help and run share them.
func toolroomGapsFlags() (*flag.FlagSet, *toolroomGapsOptions) {
	fs := flag.NewFlagSet("toolroom gaps", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &toolroomGapsOptions{}
	fs.BoolVar(&o.asJSON, "json", false, "print the gaps as JSON")
	fs.StringVar(&o.dir, "dir", ".", "the repository to profile and read the Tool room items of")
	return fs, o
}

// toolroomDiscoverOptions holds the flags of `toolroom discover`.
type toolroomDiscoverOptions struct {
	dir string
}

// toolroomDiscoverFlags defines discover's flags once, so help and run share them.
func toolroomDiscoverFlags() (*flag.FlagSet, *toolroomDiscoverOptions) {
	fs := flag.NewFlagSet("toolroom discover", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &toolroomDiscoverOptions{}
	fs.StringVar(&o.dir, "dir", ".", "the repository to profile and read the Tool room items of")
	return fs, o
}

// runToolroomGaps prints the gaps of --dir: one line per gap, then the totals,
// or the gaps as JSON with --json. Gaps are information, so the exit is 0
// whatever they are; 1 is an error and 2 a usage error, including any
// positional argument.
func runToolroomGaps(args []string, stdout, stderr io.Writer) int {
	fs, o := toolroomGapsFlags()
	pos, err := parseArgs(fs, args)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel toolroom gaps: %v\n", err)
		toolroomUsage(stderr)
		return 2
	}
	if len(pos) > 0 {
		fmt.Fprintf(stderr, "flywheel toolroom gaps: unexpected argument %q\n", pos[0])
		toolroomUsage(stderr)
		return 2
	}
	_, gaps, err := loadToolroomGaps(o.dir)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel toolroom gaps: %v\n", err)
		return 1
	}
	if o.asJSON {
		b, err := json.MarshalIndent(gaps, "", "  ")
		if err != nil {
			fmt.Fprintf(stderr, "flywheel toolroom gaps: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, string(b))
		return 0
	}
	writeToolroomGaps(stdout, gaps)
	return 0
}

// loadToolroomGaps profiles dir and returns the profile with the gaps it leaves
// against the Tool room items in dir's ledger.
func loadToolroomGaps(dir string) (flywheel.Profile, []flywheel.Gap, error) {
	p, err := flywheel.LoadProfile(dir)
	if err != nil {
		return flywheel.Profile{}, nil, err
	}
	items, err := flywheel.ToolStatus(dir)
	if err != nil {
		return flywheel.Profile{}, nil, err
	}
	return p, flywheel.Gaps(p, flywheel.ToolNames(p, items)), nil
}

// writeToolroomGaps prints "<workshop> <status> <need> (<why>)" per gap, with
// " -> <have>" when a tool covers it, then "<m> missing, <p> present".
func writeToolroomGaps(w io.Writer, gaps []flywheel.Gap) {
	missing, present := 0, 0
	for _, g := range gaps {
		line := fmt.Sprintf("%s %s %s (%s)", g.Workshop, g.Status, g.Need, g.Why)
		if g.Status == "present" {
			line += " -> " + g.Have
			present++
		} else {
			missing++
		}
		fmt.Fprintln(w, line)
	}
	fmt.Fprintf(w, "%d missing, %d present\n", missing, present)
}

// runToolroomDiscover prints the search commands and URLs for each missing gap
// of --dir. It fetches and runs nothing; the lead runs the lines. Exit 0 on
// success, 1 an error, 2 a usage error including any positional argument.
func runToolroomDiscover(args []string, stdout, stderr io.Writer) int {
	fs, o := toolroomDiscoverFlags()
	pos, err := parseArgs(fs, args)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel toolroom discover: %v\n", err)
		toolroomUsage(stderr)
		return 2
	}
	if len(pos) > 0 {
		fmt.Fprintf(stderr, "flywheel toolroom discover: unexpected argument %q\n", pos[0])
		toolroomUsage(stderr)
		return 2
	}
	p, gaps, err := loadToolroomGaps(o.dir)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel toolroom discover: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, "# discover prints search commands; it fetches and runs nothing")
	lines := flywheel.DiscoverQueries(gaps, p)
	if len(lines) == 0 {
		fmt.Fprintln(stdout, "no missing tools")
		return 0
	}
	for _, line := range lines {
		fmt.Fprintln(stdout, line)
	}
	return 0
}
