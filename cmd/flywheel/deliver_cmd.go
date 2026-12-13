package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/suzworx/flywheel/internal/flywheel"
)

// deliverUsageLine is deliver's usage, shared by help and the usage error.
const deliverUsageLine = "flywheel deliver <goal> [--branch NAME] [--title TEXT] [--body-file PATH] [--repo OWNER/REPO] [--poll DUR] [--json] [--dir DIR]"

func init() {
	register("deliver", "take a goal from its branch to a verified deployed build: open or reuse the PR, wait for CI of deliver.ci_workflow, merge, run deliver.deploy, deliver.smoke and the deliver.verify check, and set the goal met", runDeliver)
	registerHelp("deliver", deliverUsageLine, func() *flag.FlagSet { fs, _ := deliverFlags(); return fs })
}

// deliverRun is the seam deliverMain calls; tests swap it for a fake.
var deliverRun = flywheel.Deliver

// deliverOptions holds the parsed deliver flags.
type deliverOptions struct {
	dir      string
	branch   string
	title    string
	bodyFile string
	repo     string
	poll     time.Duration
	asJSON   bool
}

// deliverFlags defines deliver's flags once, so help and run share them.
func deliverFlags() (*flag.FlagSet, *deliverOptions) {
	fs := flag.NewFlagSet("deliver", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &deliverOptions{}
	fs.StringVar(&o.dir, "dir", ".", "the repository directory")
	fs.StringVar(&o.branch, "branch", "", "the branch to deliver (default the branch checked out in --dir; a detached HEAD needs --branch)")
	fs.StringVar(&o.title, "title", "", `the PR title (default "deliver <goal>")`)
	fs.StringVar(&o.bodyFile, "body-file", "", "a file holding the PR body")
	fs.StringVar(&o.repo, "repo", "", "OWNER/REPO for gh (default gh's own repository resolution)")
	fs.DurationVar(&o.poll, "poll", 30*time.Second, "how often CI is read while it runs")
	fs.BoolVar(&o.asJSON, "json", false, "print the delivery result as indented JSON on stdout after the run, success or failure")
	return fs, o
}

// deliverBranch is the branch checked out in dir; a detached HEAD reads as "HEAD".
func deliverBranch(dir string) (string, error) {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse --abbrev-ref HEAD in %s: %w", dir, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// deliverUsage prints the error, the usage line and the exit codes, and returns 2.
func deliverUsage(w io.Writer, err error) int {
	fmt.Fprintf(w, "flywheel deliver: %v\n", err)
	fmt.Fprintln(w, "usage: "+deliverUsageLine)
	fmt.Fprintln(w, "exit: 0 delivered, 1 error, 2 usage, 3 CI failed, 4 deploy failed, 5 smoke or verify failed")
	return 2
}

// runDeliver implements `flywheel deliver <goal>`.
func runDeliver(args []string) {
	os.Exit(deliverMain(args, os.Stdout, os.Stderr))
}

// deliverMain runs the deliver steps and returns the exit code: 0 delivered,
// 1 an error, 2 usage, 3 CI failed, 4 deploy failed, 5 smoke or verify failed.
func deliverMain(args []string, stdout, stderr io.Writer) int {
	fs, o := deliverFlags()
	pos, err := parseArgs(fs, args)
	if err != nil {
		return deliverUsage(stderr, err)
	}
	if len(pos) != 1 {
		return deliverUsage(stderr, errors.New("exactly one goal id is required"))
	}
	body := ""
	if o.bodyFile != "" {
		b, err := os.ReadFile(o.bodyFile)
		if err != nil {
			return deliverUsage(stderr, fmt.Errorf("--body-file: %w", err))
		}
		body = string(b)
	}
	branch := o.branch
	if branch == "" {
		if branch, err = deliverBranch(o.dir); err != nil {
			fmt.Fprintf(stderr, "flywheel deliver: %v\n", err)
			return 1
		}
	}
	if branch == "HEAD" {
		return deliverUsage(stderr, errors.New("the checkout is detached: pass --branch"))
	}
	var forge flywheel.DeliverForge
	if o.repo != "" {
		forge = flywheel.GhTracker{Repo: o.repo}
		// gh run list and gh pr merge (the workflow runs, a non-squash
		// merge) read the repository from GH_REPO.
		os.Setenv("GH_REPO", o.repo)
	}
	var progress io.Writer
	if !o.asJSON {
		progress = stdout
	}
	res, err := deliverRun(o.dir, pos[0], flywheel.DeliverOptions{
		Branch: branch, Title: o.title, Body: body, Forge: forge, Poll: o.poll, Progress: progress,
	})
	if o.asJSON {
		b, jerr := json.MarshalIndent(res, "", "  ")
		if jerr != nil {
			fmt.Fprintf(stderr, "flywheel deliver: encode result: %v\n", jerr)
			return 1
		}
		fmt.Fprintln(stdout, string(b))
	}
	if err == nil {
		return 0
	}
	fmt.Fprintf(stderr, "flywheel deliver: %v\n", err)
	switch {
	case errors.Is(err, flywheel.ErrDeliverCI):
		return 3
	case errors.Is(err, flywheel.ErrDeliverDeploy):
		return 4
	case errors.Is(err, flywheel.ErrDeliverCheck):
		return 5
	}
	return 1
}
