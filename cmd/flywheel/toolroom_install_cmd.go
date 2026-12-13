package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/suzworx/flywheel/internal/flywheel"
)

func init() {
	toolroomSubs["install"] = toolroomSub{usage: "install <path> --as NAME [--replace] [--dir DIR]", run: runToolroomInstall}
	// Rendered again so the install usage line appears in the toolroom help,
	// as toolroom_approve_cmd.go does for approve.
	registerHelp("toolroom", toolroomUsageLines(), func() *flag.FlagSet { fs, _ := toolroomProfileFlags(); return fs })
}

// toolroomInstallOptions holds the flags of `toolroom install`.
type toolroomInstallOptions struct {
	as      string
	replace bool
	dir     string
}

// toolroomInstallFlags defines install's flags once, so help and run share them.
func toolroomInstallFlags() (*flag.FlagSet, *toolroomInstallOptions) {
	fs := flag.NewFlagSet("toolroom install", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &toolroomInstallOptions{}
	fs.StringVar(&o.as, "as", "", "the name the tree is installed under")
	fs.BoolVar(&o.replace, "replace", false, "replace an installed tree of the same name")
	fs.StringVar(&o.dir, "dir", ".", "the repository whose ledger records the install and whose skills dir receives it")
	return fs, o
}

// runToolroomInstall copies the approved tree at <path> into the repository's
// skills dir and prints "tool_installed <sha256> <dest>". It exits 0 when the
// tree is installed, 1 on an error, 2 on a usage error and 6 when a rule
// refuses it (no approval, a reject, a changed tree, or an existing install).
func runToolroomInstall(args []string, stdout, stderr io.Writer) int {
	fs, o := toolroomInstallFlags()
	pos, err := parseArgs(fs, args)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel toolroom install: %v\n", err)
		toolroomUsage(stderr)
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintf(stderr, "flywheel toolroom install: want one <path>, got %d arguments\n", len(pos))
		toolroomUsage(stderr)
		return 2
	}
	if o.as == "" {
		fmt.Fprintf(stderr, "flywheel toolroom install: --as is required\n")
		toolroomUsage(stderr)
		return 2
	}
	dest, sha, err := flywheel.ToolInstall(o.dir, flywheel.ToolInstallOptions{Path: pos[0], Name: o.as, Replace: o.replace})
	if err != nil {
		fmt.Fprintf(stderr, "flywheel toolroom install: %v\n", err)
		if flywheel.IsRuleRefusal(err) {
			return 6
		}
		return 1
	}
	fmt.Fprintf(stdout, "tool_installed %s %s\n", sha, dest)
	return 0
}
