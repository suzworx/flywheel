package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/suzworx/flywheel/internal/flywheel"
)

func init() {
	toolroomSubs["approve"] = toolroomSub{usage: "approve <path> --verdict approve|reject --session S --note TEXT [--dir DIR] [--same-session-reason TEXT]", run: runToolroomApprove}
	// Rendered again so the approve usage line appears in the toolroom help,
	// as toolroom_vet_cmd.go does for vet.
	registerHelp("toolroom", toolroomUsageLines(), func() *flag.FlagSet { fs, _ := toolroomProfileFlags(); return fs })
}

// toolroomApproveOptions holds the flags of `toolroom approve`.
type toolroomApproveOptions struct {
	verdict string
	session string
	note    string
	dir     string
	// sameSessionReason lets the session that scanned or authored the tree approve it.
	sameSessionReason string
}

// toolroomApproveFlags defines approve's flags once, so help and run share them.
func toolroomApproveFlags() (*flag.FlagSet, *toolroomApproveOptions) {
	fs := flag.NewFlagSet("toolroom approve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &toolroomApproveOptions{}
	fs.StringVar(&o.verdict, "verdict", "", "approve or reject the reviewed tree")
	fs.StringVar(&o.session, "session", "", "the reviewer's session")
	fs.StringVar(&o.note, "note", "", "why the verdict was reached")
	fs.StringVar(&o.dir, "dir", ".", "the repository whose ledger records the verdict")
	fs.StringVar(&o.sameSessionReason, "same-session-reason", "", "why the session that vetted or authored the tree may approve it")
	return fs, o
}

// runToolroomApprove records the reviewer's verdict on the tree at <path>. It
// exits 0 when the verdict is recorded, 1 on an error, 2 on a usage error and
// 6 when a rule refuses it (no vet of the tree, or the tree changed since).
func runToolroomApprove(args []string, stdout, stderr io.Writer) int {
	fs, o := toolroomApproveFlags()
	pos, err := parseArgs(fs, args)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel toolroom approve: %v\n", err)
		toolroomUsage(stderr)
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintf(stderr, "flywheel toolroom approve: want one <path>, got %d arguments\n", len(pos))
		toolroomUsage(stderr)
		return 2
	}
	if o.verdict != "approve" && o.verdict != "reject" {
		fmt.Fprintf(stderr, "flywheel toolroom approve: --verdict must be approve or reject, got %q\n", o.verdict)
		toolroomUsage(stderr)
		return 2
	}
	if o.session == "" || o.note == "" {
		fmt.Fprintf(stderr, "flywheel toolroom approve: --session and --note are required\n")
		toolroomUsage(stderr)
		return 2
	}
	sha, err := flywheel.ToolApprove(o.dir, flywheel.ToolApproveOptions{
		Path: pos[0], Verdict: o.verdict, Session: o.session, Note: o.note, SameSessionReason: o.sameSessionReason,
	})
	if err != nil {
		fmt.Fprintf(stderr, "flywheel toolroom approve: %v\n", err)
		if flywheel.IsRuleRefusal(err) {
			return 6
		}
		return 1
	}
	fmt.Fprintf(stdout, "tool_vetted %s %s %s\n", o.verdict, sha, pos[0])
	return 0
}
