package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/suzworx/flywheel/internal/browser"
	"github.com/suzworx/flywheel/internal/flywheel"
)

func init() {
	register("tour", "run the Design workshop's gauge tour on a prototype in a headless browser and record its counts", runTour)
	registerHelp("tour", tourSynopsis, func() *flag.FlagSet { fs, _ := tourFlags(); return fs })
}

// tourSynopsis is tour's usage line, shared by help and the usage error.
const tourSynopsis = "flywheel tour <url|file> --task ID [--script FILE] [--cfg JSON] [--out FILE] [--viewport WxH] [--session S] [--dir DIR]"

// tourOptions holds the parsed tour flags.
type tourOptions struct {
	dir      string
	task     string
	session  string
	script   string
	cfg      string
	out      string
	viewport string
	timeout  time.Duration
}

// tourFlags defines tour's flags once, so help and run share them.
func tourFlags() (*flag.FlagSet, *tourOptions) {
	fs := flag.NewFlagSet("tour", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &tourOptions{}
	fs.StringVar(&o.dir, "dir", ".", "target directory")
	fs.StringVar(&o.task, "task", os.Getenv("FLYWHEEL_TASK"), "the unit whose brief grants tools: browser; the tour is recorded against it (default $FLYWHEEL_TASK)")
	fs.StringVar(&o.session, "session", os.Getenv("FLYWHEEL_SESSION"), "the session recorded on the tour (default $FLYWHEEL_SESSION)")
	fs.StringVar(&o.script, "script", "", "the tour script (default <dir>/skills/flywheel-designer/assets/design-tour.js)")
	fs.StringVar(&o.cfg, "cfg", "", "a JSON object assigned to window.__tourCfg before the tour runs")
	fs.StringVar(&o.out, "out", "", "write the full report here as indented JSON")
	fs.StringVar(&o.viewport, "viewport", "390x844", "the window size, WxH")
	fs.DurationVar(&o.timeout, "timeout", 5*time.Minute, "the longest one browser step may take, the tour included")
	return fs, o
}

// runTour implements `flywheel tour ...`.
func runTour(args []string) {
	os.Exit(tourMain(args, os.Stdout, os.Stderr))
}

// tourMain runs the gauge tour and returns the exit code: 0 the tour ran and
// every gauge other than screens is zero, 1 it could not run, 2 usage, 5 a
// gauge is above zero, 6 the unit's brief does not grant the browser. The
// counts are one browser event in the ledger.
func tourMain(args []string, stdout, stderr io.Writer) int {
	fs, o := tourFlags()
	pos, err := parseArgs(fs, args)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel tour: %v\n", err)
		return tourUsage(stderr)
	}
	if len(pos) != 1 {
		return tourUsage(stderr)
	}
	w, h, err := parseViewport(o.viewport)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel tour: %v\n", err)
		return 2
	}
	if o.cfg != "" {
		var cfg map[string]any
		if err := json.Unmarshal([]byte(o.cfg), &cfg); err != nil || cfg == nil {
			fmt.Fprintf(stderr, "flywheel tour: --cfg %q is not a JSON object\n", o.cfg)
			return 2
		}
	}
	if o.task == "" {
		fmt.Fprintln(stderr, "flywheel tour: name the unit with --task (or FLYWHEEL_TASK): the tour is a ledger event of a unit whose brief has a `tools: browser` line")
		return 2
	}
	if err := flywheel.ToolGrant(o.dir, o.task, "browser"); err != nil {
		fmt.Fprintf(stderr, "flywheel tour: %v\n", err)
		return 6
	}
	dir, err := filepath.Abs(o.dir)
	if err != nil {
		return tourFail(stderr, err)
	}
	script := o.script
	if script == "" {
		script = filepath.Join(dir, "skills", "flywheel-designer", "assets", "design-tour.js")
	}
	src, err := os.ReadFile(script)
	if err != nil {
		return tourFail(stderr, fmt.Errorf("read the tour script %s: %w", script, err))
	}
	target, err := tourURL(pos[0])
	if err != nil {
		return tourFail(stderr, err)
	}
	b, err := browser.Launch(browser.Options{Viewport: [2]int{w, h}, Timeout: o.timeout})
	if err != nil {
		return tourFail(stderr, err)
	}
	defer b.Close()
	note := "tour " + target + " " + o.viewport
	countsJSON, err := tourRun(b, target, o.cfg, string(src))
	if err != nil {
		if rerr := flywheel.RecordTool(dir, "browser", o.task, o.session, note, err); rerr != nil {
			return tourFail(stderr, rerr)
		}
		return tourFail(stderr, err)
	}
	var counts map[string]float64
	if err := json.Unmarshal([]byte(countsJSON), &counts); err != nil {
		return tourFail(stderr, fmt.Errorf("the tour counts are not numbers: %w", err))
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, []byte(countsJSON)); err != nil {
		return tourFail(stderr, err)
	}
	if err := flywheel.RecordTool(dir, "browser", o.task, o.session, note+" "+compact.String(), nil); err != nil {
		return tourFail(stderr, err)
	}
	if o.out != "" {
		if err := tourSaveReport(b, o.out); err != nil {
			return tourFail(stderr, err)
		}
	}
	fmt.Fprintln(stdout, tourLine(counts))
	if o.out != "" {
		fmt.Fprintf(stdout, "wrote %s\n", o.out)
	}
	for k, v := range counts {
		if k != "screens" && v > 0 {
			return 5
		}
	}
	return 0
}

// tourUsage prints the usage line and returns the usage exit code.
func tourUsage(w io.Writer) int {
	fmt.Fprintln(w, "usage: "+tourSynopsis)
	return 2
}

// tourFail reports err and returns the exit code for a tour that could not run.
func tourFail(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "flywheel tour: %v\n", err)
	return 1
}

// tourRun opens target, sets the config, runs the script and returns the
// counts JSON the tour resolves to.
func tourRun(b *browser.Browser, target, cfg, script string) (string, error) {
	if err := b.Open(target); err != nil {
		return "", err
	}
	if cfg != "" {
		if _, err := b.Eval("window.__tourCfg = " + cfg + "; true"); err != nil {
			return "", fmt.Errorf("set the tour config: %w", err)
		}
	}
	if _, err := b.Eval(script + "\n; true"); err != nil {
		return "", fmt.Errorf("run the tour script: %w", err)
	}
	counts, err := b.Eval("window.__tour")
	if err != nil {
		return "", fmt.Errorf("run the tour: %w", err)
	}
	if counts == "null" {
		return "", errors.New("the tour script did not set window.__tour")
	}
	return counts, nil
}

// tourSaveReport writes the tour's window.__tourReport to path as indented JSON.
func tourSaveReport(b *browser.Browser, path string) error {
	raw, err := b.Eval("window.__tourReport")
	if err != nil {
		return fmt.Errorf("read the tour report: %w", err)
	}
	if raw == "null" {
		return errors.New("the tour script did not set window.__tourReport")
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(raw), "", "  "); err != nil {
		return fmt.Errorf("decode the tour report: %w", err)
	}
	if err := os.WriteFile(path, append(buf.Bytes(), '\n'), 0o644); err != nil {
		return fmt.Errorf("write the report %s: %w", path, err)
	}
	return nil
}

// tourURL is arg itself when it has a scheme, else the absolute file:// URL
// of the file it names.
func tourURL(arg string) (string, error) {
	if u, err := url.Parse(arg); err == nil && len(u.Scheme) > 1 {
		return arg, nil
	}
	abs, err := filepath.Abs(arg)
	if err != nil {
		return "", fmt.Errorf("tour %s: %w", arg, err)
	}
	p := filepath.ToSlash(abs)
	if runtime.GOOS == "windows" {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String(), nil
}

// parseViewport reads WxH, both sides above zero.
func parseViewport(s string) (int, int, error) {
	ws, hs, ok := strings.Cut(s, "x")
	w, werr := strconv.Atoi(ws)
	h, herr := strconv.Atoi(hs)
	if !ok || werr != nil || herr != nil || w <= 0 || h <= 0 {
		return 0, 0, fmt.Errorf("--viewport %q: want WxH with both sides above zero, e.g. 390x844", s)
	}
	return w, h, nil
}

// tourLine prints the counts as "screens 12 · errors 0 · contrast 2": screens
// first, then errors, the rest sorted.
func tourLine(counts map[string]float64) string {
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if ri, rj := tourRank(keys[i]), tourRank(keys[j]); ri != rj {
			return ri < rj
		}
		return keys[i] < keys[j]
	})
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + " " + strconv.FormatFloat(counts[k], 'f', -1, 64)
	}
	return strings.Join(parts, " · ")
}

// tourRank orders the counts for tourLine.
func tourRank(k string) int {
	switch k {
	case "screens":
		return 0
	case "errors":
		return 1
	}
	return 2
}
