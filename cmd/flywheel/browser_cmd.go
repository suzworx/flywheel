package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/suzworx/flywheel/internal/browser"
	"github.com/suzworx/flywheel/internal/flywheel"
)

func init() {
	register("browser", "drive a headless browser: open, snapshot, click, type, eval, screenshot or run a script; every step is a ledger event of a unit whose brief has tools: browser", runBrowser)
	registerOptions("browser", browserSynopsis, browserFlags)
}

// browserSynopsis is browser's usage line, shared by help and the usage error.
const browserSynopsis = "flywheel browser open <url> | snapshot | click <ref> | type <ref> <text> | eval <js> | screenshot <file> | run <script|-> --task ID [--session S] [--headed] [--lent] [--dir DIR]"

// browserOptions holds the parsed browser flags.
type browserOptions struct {
	dir     string
	task    string
	session string
	headed  bool
	lent    bool
}

// browserFlags defines browser's flags once, so help and run share them.
func browserFlags() (*flag.FlagSet, *browserOptions) {
	fs := flag.NewFlagSet("browser", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &browserOptions{}
	fs.StringVar(&o.dir, "dir", ".", "target directory")
	fs.StringVar(&o.task, "task", os.Getenv("FLYWHEEL_TASK"), "the unit whose brief grants tools: browser; each step is recorded against it (default $FLYWHEEL_TASK)")
	fs.StringVar(&o.session, "session", os.Getenv("FLYWHEEL_SESSION"), "the session recorded on each step (default $FLYWHEEL_SESSION)")
	fs.BoolVar(&o.headed, "headed", false, "show the browser window instead of running headless")
	fs.BoolVar(&o.lent, "lent", false, "drive a tab you lent with the flywheel browser extension, not a browser launched here (snapshot, click, type, screenshot, run)")
	return fs, o
}

// runBrowser implements `flywheel browser ...`.
func runBrowser(args []string) {
	os.Exit(browserMain(args, os.Stdout, os.Stderr))
}

// browserUsage prints the flywheel browser usage line.
func browserUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: "+browserSynopsis)
}

// browserMain runs one browser command and returns the exit code: 0 ok, 1 a
// step, the browser or the state failed, 2 usage (a bad step or script, no
// --task), 6 the unit's brief does not grant the browser or a rule refuses a
// step (a secret field). Every step is recorded in the ledger before its error
// is reported.
func browserMain(args []string, stdout, stderr io.Writer) int {
	fs, o := browserFlags()
	pos, err := parseArgs(fs, args)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel browser: %v\n", err)
		browserUsage(stderr)
		return 2
	}
	if len(pos) == 0 {
		browserUsage(stderr)
		return 2
	}
	verb, rest := pos[0], pos[1:]
	var steps []browser.Step
	if verb == "run" {
		if len(rest) != 1 {
			browserUsage(stderr)
			return 2
		}
		if steps, err = browserScript(rest[0]); err != nil {
			fmt.Fprintf(stderr, "flywheel browser: %v\n", err)
			return 2
		}
	} else {
		s, ok, err := browser.ParseStep(verb + " " + strings.Join(rest, " "))
		if err != nil {
			fmt.Fprintf(stderr, "flywheel browser: %v\n", err)
			browserUsage(stderr)
			return 2
		}
		if !ok {
			browserUsage(stderr)
			return 2
		}
		steps = []browser.Step{s}
	}
	if o.lent {
		if err := browserLentRefusal(steps); err != nil {
			fmt.Fprintf(stderr, "flywheel browser: %v\n", err)
			return 2
		}
	}
	if o.task == "" {
		fmt.Fprintln(stderr, "flywheel browser: name the unit with --task (or FLYWHEEL_TASK): every browser action is a ledger event of a unit whose brief has a `tools: browser` line")
		return 2
	}
	if err := flywheel.ToolGrant(o.dir, o.task, "browser"); err != nil {
		fmt.Fprintf(stderr, "flywheel browser: %v\n", err)
		return 6
	}
	dir, err := filepath.Abs(o.dir)
	if err != nil {
		fmt.Fprintf(stderr, "flywheel browser: %v\n", err)
		return 1
	}
	if o.lent {
		return browserLent(dir, o, steps, verb == "run", stdout, stderr)
	}
	// Each unit has its own page and profile, so units that run at the same
	// time never share a browser profile (a browser refuses a profile in use).
	home := filepath.Join(dir, ".flywheel", "browser", o.task)
	page, err := readBrowserState(filepath.Join(home, "state.json"))
	if err != nil {
		fmt.Fprintf(stderr, "flywheel browser: %v\n", err)
		return 1
	}
	if steps[0].Verb != "open" && page == "" {
		fmt.Fprintln(stderr, "flywheel browser: no page is open: run flywheel browser open <url> first")
		return 1
	}
	b, err := browser.Launch(browser.Options{Profile: filepath.Join(home, "profile"), Headed: o.headed})
	if err != nil {
		fmt.Fprintf(stderr, "flywheel browser: %v\n", err)
		return 1
	}
	defer b.Close()
	// A command whose first step is not open continues on the page the last
	// command left. That navigation is not a step of its own, so it is not
	// recorded; a failure to reach the page is reported.
	if steps[0].Verb != "open" {
		if err := b.Open(page); err != nil {
			fmt.Fprintf(stderr, "flywheel browser: %v\n", err)
			return 1
		}
	}
	return browserSteps(b, dir, home, o, steps, verb == "run", stdout, stderr)
}

// browserSteps runs steps on b in order and saves the page it ends on.
func browserSteps(b *browser.Browser, dir, home string, o *browserOptions, steps []browser.Step, echo bool, stdout, stderr io.Writer) int {
	code := runSteps(b.Do, dir, o, steps, echo, stdout, stderr)
	if err := savePage(b, home); err != nil {
		fmt.Fprintf(stderr, "flywheel browser: %v\n", err)
		code = 1
	}
	return code
}

// runSteps runs steps through do in order, recording each as a ledger event
// before its error is reported. echo prints each step's line before its output
// (run mode). It stops at the first error.
func runSteps(do func(browser.Step) (string, error), dir string, o *browserOptions, steps []browser.Step, echo bool, stdout, stderr io.Writer) int {
	code := 0
	for _, s := range steps {
		note := browserNote(s)
		if echo {
			fmt.Fprintf(stdout, "> %s\n", note)
		}
		out, stepErr := do(s)
		rc := 1
		if errors.Is(stepErr, browser.ErrRefused) {
			rc = 6
		}
		if err := flywheel.RecordToolRC(dir, "browser", o.task, o.session, note, rc, stepErr); err != nil {
			fmt.Fprintf(stderr, "flywheel browser: %v\n", err)
			code = 1
			break
		}
		if stepErr != nil {
			fmt.Fprintf(stderr, "flywheel browser: %v\n", stepErr)
			code = rc
			break
		}
		if out != "" {
			fmt.Fprintln(stdout, out)
		}
	}
	return code
}

// browserNote is a step's ledger note: the step line, except that type records
// its character count, never the text typed.
func browserNote(s browser.Step) string {
	if s.Verb == "type" {
		return fmt.Sprintf("type %s (%d characters)", s.Args[0], utf8.RuneCountInString(s.Args[1]))
	}
	return s.String()
}

// browserState is the page a browser command leaves behind, kept in
// .flywheel/browser/<task>/state.json.
type browserState struct {
	URL string `json:"url"`
}

// readBrowserState returns the URL the state file at path holds, or "" when
// there is no state yet.
func readBrowserState(path string) (string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	var st browserState
	if err := json.Unmarshal(data, &st); err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	return st.URL, nil
}

// savePage writes the page b is on to the unit's state file in home, so the
// next command continues on it. The write is atomic: a temporary file, then a
// rename.
func savePage(b *browser.Browser, home string) error {
	url, err := b.URL()
	if err != nil {
		return fmt.Errorf("read the page's URL: %w", err)
	}
	path := filepath.Join(home, "state.json")
	data, err := json.Marshal(browserState{URL: url})
	if err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "state-*.tmp")
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	_, werr := tmp.Write(append(data, '\n'))
	if err := errors.Join(werr, tmp.Close()); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// browserScript parses a run script before anything launches: one step per
// line, with blank lines and # comments skipped, and an error names its line.
// path "-" reads stdin.
func browserScript(path string) ([]browser.Step, error) {
	name, r := path, io.Reader(os.Stdin)
	if path == "-" {
		name = "stdin"
	} else {
		f, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("open script %s: %w", path, err)
		}
		defer f.Close()
		r = f
	}
	var steps []browser.Step
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		s, ok, err := browser.ParseStep(sc.Text())
		if err != nil {
			return nil, fmt.Errorf("script %s line %d: %w", name, n, err)
		}
		if ok {
			steps = append(steps, s)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read script %s: %w", name, err)
	}
	if len(steps) == 0 {
		return nil, fmt.Errorf("script %s has no steps", name)
	}
	return steps, nil
}

// browserLentRefusal refuses a step a lent tab cannot take: the tab is the
// user's own page, so flywheel does not navigate it or run script in it.
func browserLentRefusal(steps []browser.Step) error {
	for _, s := range steps {
		if s.Verb == "open" || s.Verb == "eval" {
			return errors.New("open and eval are not available on a lent tab")
		}
	}
	return nil
}

// browserLent runs steps on a tab the user lent: each goes through the bridge
// mailbox to the extension instead of a browser launched here, and is recorded
// as a ledger event like any other step.
func browserLent(dir string, o *browserOptions, steps []browser.Step, echo bool, stdout, stderr io.Writer) int {
	bridge, err := browser.BridgeDir()
	if err != nil {
		fmt.Fprintf(stderr, "flywheel browser: %v\n", err)
		return 1
	}
	do := func(s browser.Step) (string, error) {
		return browserLentStep(bridge, s)
	}
	return runSteps(do, dir, o, steps, echo, stdout, stderr)
}

// lentError is the lent tab's error msg. The extension refuses a secret field
// with "refused: ..."; that keeps its text and wraps browser.ErrRefused, so the
// step exits 6.
func lentError(msg string) error {
	if strings.HasPrefix(msg, "refused") {
		return fmt.Errorf("%w%s", browser.ErrRefused, strings.TrimPrefix(msg, "refused"))
	}
	return errors.New(msg)
}

// browserLentStep sends one step to the lent tab and waits for its answer. A
// screenshot's image is written to the file the step names.
func browserLentStep(bridge string, s browser.Step) (string, error) {
	resp, err := browser.Ask(bridge, browser.Request{Verb: s.Verb, Args: s.Args}, 30*time.Second, time.Now)
	if err != nil {
		return "", err
	}
	if !resp.OK {
		if resp.Error == "" {
			return "", fmt.Errorf("%s: the lent tab failed", s.Verb)
		}
		return "", lentError(resp.Error)
	}
	if s.Verb == "screenshot" {
		data, err := base64.StdEncoding.DecodeString(resp.Data)
		if err != nil {
			return "", fmt.Errorf("screenshot %s: decode: %w", s.Args[0], err)
		}
		if err := os.WriteFile(s.Args[0], data, 0o644); err != nil {
			return "", fmt.Errorf("screenshot: write %s: %w", s.Args[0], err)
		}
	}
	return resp.Output, nil
}
