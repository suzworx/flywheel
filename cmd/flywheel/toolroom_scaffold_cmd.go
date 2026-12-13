package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/suzworx/flywheel/internal/flywheel"
)

func init() {
	toolroomSubs["scaffold"] = toolroomSub{usage: "scaffold <skill|agent|brief> <name> [--workshop W] [--dir DIR]", run: runToolroomScaffold}
	// toolroom_cmd.go's init rendered the toolroom usage before this file's
	// init added scaffold to toolroomSubs, so the help is rendered again here.
	registerHelp("toolroom", toolroomUsageLines(), func() *flag.FlagSet { fs, _ := toolroomProfileFlags(); return fs })
}

// toolroomScaffoldOptions holds the flags of `toolroom scaffold`.
type toolroomScaffoldOptions struct {
	dir      string
	workshop string
}

// toolroomScaffoldFlags defines scaffold's flags once, so help and run share them.
func toolroomScaffoldFlags() (*flag.FlagSet, *toolroomScaffoldOptions) {
	fs := flag.NewFlagSet("toolroom scaffold", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &toolroomScaffoldOptions{}
	fs.StringVar(&o.dir, "dir", ".", "target directory")
	fs.StringVar(&o.workshop, "workshop", "build", "workshop the skeleton is for")
	return fs, o
}

// runToolroomScaffold writes a skeleton of <kind> named <name> into --dir and
// prints "wrote <path>". Exit 0 on success, 1 on an error, 2 on a usage error
// (not two positionals, an unknown kind, a bad name), 6 when the file exists.
func runToolroomScaffold(args []string, stdout, stderr io.Writer) int {
	fs, o := toolroomScaffoldFlags()
	pos, err := parseArgs(fs, args)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel toolroom scaffold: %v\n", err)
		toolroomUsage(stderr)
		return 2
	}
	if len(pos) != 2 {
		fmt.Fprintf(stderr, "flywheel toolroom scaffold: want <kind> and <name>, got %d arguments\n", len(pos))
		toolroomUsage(stderr)
		return 2
	}
	kind, name := pos[0], pos[1]
	if _, err := flywheel.ScaffoldPath(kind, name); err != nil {
		fmt.Fprintf(stderr, "flywheel toolroom scaffold: %v\n", err)
		toolroomUsage(stderr)
		return 2
	}
	rel, err := flywheel.Scaffold(o.dir, kind, name, o.workshop)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel toolroom scaffold: %v\n", err)
		if flywheel.IsRuleRefusal(err) {
			return 6
		}
		return 1
	}
	fmt.Fprintf(stdout, "wrote %s\n", rel)
	return 0
}
