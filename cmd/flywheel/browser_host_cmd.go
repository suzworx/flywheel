package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/suzworx/flywheel/internal/browser"
)

func init() {
	register("browser-host", "the native messaging host that lets flywheel drive the browser tabs you lend it", runBrowserHost)
	registerHelp("browser-host", browserHostSynopsis, func() *flag.FlagSet { fs, _ := browserHostFlags(); return fs })
}

// browserHostSynopsis is browser-host's usage line, shared by help and the usage error.
const browserHostSynopsis = "flywheel browser-host [install [--browser chrome,edge] [--dry-run] | status]"

// browserHostOptions holds the parsed browser-host flags.
type browserHostOptions struct {
	browser string
	dryRun  bool
}

// browserHostFlags defines browser-host's flags once, so help and run share them.
func browserHostFlags() (*flag.FlagSet, *browserHostOptions) {
	fs := flag.NewFlagSet("browser-host", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &browserHostOptions{}
	fs.StringVar(&o.browser, "browser", "chrome,edge", "install: the browsers to register the host with (chrome, edge, chromium)")
	fs.BoolVar(&o.dryRun, "dry-run", false, "install: print the steps without writing or running anything")
	return fs, o
}

// runBrowserHost implements `flywheel browser-host ...`. Chrome starts the host with no arguments.
func runBrowserHost(args []string) {
	os.Exit(browserHostMain(args, os.Stdin, os.Stdout, os.Stderr))
}

// browserHostMain runs one browser-host command and returns the exit code: 0 ok, 1 a failure,
// 2 usage. With no subcommand it serves the extension on stdin and stdout, so nothing else may
// write to stdout in that mode.
func browserHostMain(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	dir, err := browser.BridgeDir()
	if err != nil {
		fmt.Fprintf(stderr, "flywheel browser-host: %v\n", err)
		return 1
	}
	if len(args) == 0 {
		if err := browser.Host(dir, stdin, stdout, time.Now); err != nil {
			fmt.Fprintf(stderr, "flywheel browser-host: %v\n", err)
			return 1
		}
		return 0
	}
	verb := args[0]
	if verb != "install" && verb != "status" {
		fmt.Fprintln(stderr, "usage: "+browserHostSynopsis)
		return 2
	}
	fs, o := browserHostFlags()
	pos, err := parseArgs(fs, args[1:])
	if err != nil || len(pos) > 0 {
		if err != nil {
			fmt.Fprintf(stderr, "flywheel browser-host: %v\n", err)
		}
		fmt.Fprintln(stderr, "usage: "+browserHostSynopsis)
		return 2
	}
	if verb == "status" {
		return browserHostStatus(dir, stdout, stderr)
	}
	return browserHostInstall(dir, o, stdout, stderr)
}

// browserHostInstall writes the host manifest for this executable into the bridge directory and
// carries out browser.InstallPlan for the browsers in o.browser, printing each step. --dry-run
// prints the steps and writes or runs nothing.
func browserHostInstall(dir string, o *browserHostOptions, stdout, stderr io.Writer) int {
	browsers, err := parseBrowsers(o.browser)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel browser-host: %v\n", err)
		return 2
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.Abs(exe)
	}
	if err != nil {
		fmt.Fprintf(stderr, "flywheel browser-host: locate flywheel: %v\n", err)
		return 1
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(stderr, "flywheel browser-host: %v\n", err)
		return 1
	}
	manifest := filepath.Join(dir, browser.HostName+".json")
	steps := browser.InstallPlan(runtime.GOOS, browsers, home, manifest)
	if !slices.ContainsFunc(steps, func(s browser.InstallStep) bool { return s.Write == manifest }) {
		steps = append([]browser.InstallStep{{Write: manifest}}, steps...)
	}
	data := browser.HostManifest(exe)
	for _, s := range steps {
		if s.Write != "" {
			fmt.Fprintf(stdout, "write %s\n", s.Write)
			if !o.dryRun {
				if err := writeManifest(s.Write, data); err != nil {
					fmt.Fprintf(stderr, "flywheel browser-host: %v\n", err)
					return 1
				}
			}
			continue
		}
		line := strings.Join(s.Run, " ")
		fmt.Fprintf(stdout, "run %s\n", line)
		if o.dryRun {
			continue
		}
		if out, err := exec.Command(s.Run[0], s.Run[1:]...).CombinedOutput(); err != nil {
			fmt.Fprintf(stderr, "flywheel browser-host: %s: %v\n%s", line, err, out)
			return 1
		}
	}
	if o.dryRun {
		fmt.Fprintln(stdout, "dry run: nothing written or run")
	}
	return 0
}

// parseBrowsers splits --browser's comma list and checks each name.
func parseBrowsers(list string) ([]string, error) {
	var out []string
	for _, b := range strings.Split(list, ",") {
		b = strings.TrimSpace(b)
		if !slices.Contains([]string{"chrome", "edge", "chromium"}, b) {
			return nil, fmt.Errorf("unknown browser %q: want chrome, edge or chromium", b)
		}
		out = append(out, b)
	}
	return out, nil
}

// writeManifest writes the host manifest to path, creating its directory.
func writeManifest(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// browserHostStatus prints the tabs the running host reports lent, or that no host runs.
func browserHostStatus(dir string, stdout, stderr io.Writer) int {
	st, live, err := browser.ReadHost(dir, time.Now())
	if err != nil {
		fmt.Fprintf(stderr, "flywheel browser-host: %v\n", err)
		return 1
	}
	if !live {
		fmt.Fprintln(stdout, "no host running")
		return 0
	}
	if len(st.Tabs) == 0 {
		fmt.Fprintln(stdout, "host running, no tab lent")
		return 0
	}
	for _, t := range st.Tabs {
		fmt.Fprintf(stdout, "%d\t%s\t%s\n", t.ID, t.Title, t.URL)
	}
	return 0
}
