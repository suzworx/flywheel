package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/suzworx/flywheel/internal/flywheel"
)

func init() {
	toolroomSubs["status"] = toolroomSub{usage: "status [--json] [--dir DIR]", run: runToolroomStatus}
	// Rendered again so the status usage line appears in the toolroom help,
	// as toolroom_approve_cmd.go does for approve.
	registerHelp("toolroom", toolroomUsageLines(), func() *flag.FlagSet { fs, _ := toolroomProfileFlags(); return fs })
}

// toolroomStatusOptions holds the flags of `toolroom status`.
type toolroomStatusOptions struct {
	asJSON bool
	dir    string
}

// toolroomStatusFlags defines status's flags once, so help and run share them.
func toolroomStatusFlags() (*flag.FlagSet, *toolroomStatusOptions) {
	fs := flag.NewFlagSet("toolroom status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &toolroomStatusOptions{}
	fs.BoolVar(&o.asJSON, "json", false, "print the items as JSON")
	fs.StringVar(&o.dir, "dir", ".", "the repository whose ledger holds the Tool room items")
	return fs, o
}

// runToolroomStatus prints the state of every Tool room item in the ledger of
// --dir: one line per item and one per install, or the items as JSON with
// --json. Drift is information, so the exit is 0 whatever the state; 1 is an
// error and 2 a usage error, including any positional argument.
func runToolroomStatus(args []string, stdout, stderr io.Writer) int {
	fs, o := toolroomStatusFlags()
	pos, err := parseArgs(fs, args)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel toolroom status: %v\n", err)
		toolroomUsage(stderr)
		return 2
	}
	if len(pos) > 0 {
		fmt.Fprintf(stderr, "flywheel toolroom status: unexpected argument %q\n", pos[0])
		toolroomUsage(stderr)
		return 2
	}
	items, err := flywheel.ToolStatus(o.dir)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel toolroom status: %v\n", err)
		return 1
	}
	if o.asJSON {
		b, err := json.MarshalIndent(items, "", "  ")
		if err != nil {
			fmt.Fprintf(stderr, "flywheel toolroom status: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, string(b))
		return 0
	}
	writeToolStatus(stdout, items)
	return 0
}

// writeToolStatus prints the text report: "<state> <key> <sha12>[ changed]" per
// item, then "  -> <dest> ok|drift" per install, then the totals.
func writeToolStatus(w io.Writer, items []flywheel.ToolItem) {
	if len(items) == 0 {
		fmt.Fprintln(w, "no Tool room items")
		return
	}
	drifted := 0
	for _, it := range items {
		sha := it.Approved
		if sha == "" {
			sha = it.Scanned
		}
		parts := []string{it.State, it.Key}
		if sha != "" {
			parts = append(parts, sha[:min(12, len(sha))])
		}
		if it.Changed {
			parts = append(parts, "changed")
		}
		fmt.Fprintln(w, strings.Join(parts, " "))
		itemDrift := false
		for _, in := range it.Installs {
			state := "ok"
			if in.Drift {
				state = "drift"
				itemDrift = true
			}
			fmt.Fprintf(w, "  -> %s %s\n", in.Dest, state)
		}
		if itemDrift {
			drifted++
		}
	}
	fmt.Fprintf(w, "%d items, %d drifted\n", len(items), drifted)
}
