package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/suzworx/flywheel/internal/flywheel"
)

func init() {
	toolroomSubs["vet"] = toolroomSub{usage: "vet <path> [--json] [--dir DIR] [--session S]", run: runToolroomVet}
	// toolroom_cmd.go's init rendered the toolroom usage before this file's
	// init added vet to toolroomSubs, so the help is rendered again here.
	registerHelp("toolroom", toolroomUsageLines(), func() *flag.FlagSet { fs, _ := toolroomProfileFlags(); return fs })
}

// runToolroomVet prints the vet report of one path: a text report, or the
// report as JSON with --json. Findings are information, so the exit is 0 for
// every report that printed; 1 is an error (a missing path), 2 a usage error.
// When --dir holds a .flywheel dir, the scan is recorded in its ledger first.
func runToolroomVet(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("toolroom vet", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	asJSON := fs.Bool("json", false, "print the report as JSON")
	dir := fs.String("dir", ".", "the repository whose ledger records the scan")
	session := fs.String("session", "", "the session that read the report, or that authored the tree; approve refuses it as the reviewer")
	pos, err := parseArgs(fs, args)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel toolroom vet: %v\n", err)
		toolroomUsage(stderr)
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintf(stderr, "flywheel toolroom vet: want one <path>, got %d arguments\n", len(pos))
		toolroomUsage(stderr)
		return 2
	}
	rep, err := flywheel.Vet(pos[0])
	if err != nil {
		fmt.Fprintf(stderr, "flywheel toolroom vet: %v\n", err)
		return 1
	}
	if info, err := os.Stat(filepath.Join(*dir, ".flywheel")); err == nil && info.IsDir() {
		if err := flywheel.RecordToolScan(*dir, pos[0], rep.SHA256, *session); err != nil {
			fmt.Fprintf(stderr, "flywheel toolroom vet: %v\n", err)
			return 1
		}
	}
	if *asJSON {
		b, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			fmt.Fprintf(stderr, "flywheel toolroom vet: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, string(b))
		return 0
	}
	printVetReport(stdout, rep)
	return 0
}

// printVetReport prints "tree <sha256>", one line per file, one line per
// finding as "<file>:<line> <rule>: <text>", then a count line that names the
// command that records the verdict.
func printVetReport(w io.Writer, rep flywheel.VetReport) {
	fmt.Fprintf(w, "tree %s\n", rep.SHA256)
	for _, f := range rep.Files {
		exec := ""
		if f.Exec {
			exec = ", exec"
		}
		fmt.Fprintf(w, "%s (%d bytes%s)\n", f.Path, f.Size, exec)
	}
	for _, f := range rep.Findings {
		fmt.Fprintf(w, "%s:%d %s: %s\n", f.File, f.Line, f.Rule, f.Text)
	}
	fmt.Fprintf(w, "%d files, %d findings; record a verdict with flywheel toolroom approve\n",
		len(rep.Files), len(rep.Findings))
}
