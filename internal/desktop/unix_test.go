package desktop

import (
	"errors"
	"fmt"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

// fakeRun records every call and answers from canned: an xdotool call by its argv joined with
// spaces, an osascript call by the canned key its script contains. A call with no canned reply
// succeeds with no output; errs fails an xdotool call by its argv, and fail fails every call.
type fakeRun struct {
	canned map[string]string
	errs   map[string]error
	fail   error
	calls  [][]string
}

func (f *fakeRun) run(name string, args ...string) (string, error) {
	argv := append([]string{name}, args...)
	f.calls = append(f.calls, argv)
	if f.fail != nil {
		return "", f.fail
	}
	joined := strings.Join(argv, " ")
	if err, ok := f.errs[joined]; ok {
		return "", err
	}
	if name == "osascript" {
		for key, out := range f.canned {
			if strings.Contains(joined, key) {
				return out, nil
			}
		}
	} else if out, ok := f.canned[joined]; ok {
		return out, nil
	}
	return "", nil
}

func TestParseMacWindows(t *testing.T) {
	t.Parallel()
	out := "501\tTerminal\tshell\n612\tFinder\tDownloads\n612\tFinder\tHome\n"
	got := parseMacWindows(out, 612)
	want := []Window{
		{ID: 1, Title: "shell", PID: 501, Exe: "Terminal"},
		{ID: 2, Title: "Downloads", PID: 612, Exe: "Finder", Focused: true},
		{ID: 3, Title: "Home", PID: 612, Exe: "Finder"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseMacWindows = %+v, want %+v", got, want)
	}
}

func TestAppleQuote(t *testing.T) {
	t.Parallel()
	got := appleQuote(`say "hi" \ there`)
	want := `"say \"hi\" \\ there"`
	if got != want {
		t.Errorf("appleQuote = %s, want %s", got, want)
	}
}

func TestMacWindowsAndForeground(t *testing.T) {
	t.Parallel()
	f := &fakeRun{canned: map[string]string{
		"background only":   "501\tTerminal\tshell\n612\tFinder\tDownloads\n612\tFinder\tHome\n",
		"frontmost is true": "612\tFinder\tDownloads\n",
	}}
	b := macBackend{run: f.run}
	ws, err := b.Windows()
	if err != nil {
		t.Fatalf("Windows: %v", err)
	}
	wantWs := []Window{
		{ID: 1, Title: "shell", PID: 501, Exe: "Terminal"},
		{ID: 2, Title: "Downloads", PID: 612, Exe: "Finder", Focused: true},
		{ID: 3, Title: "Home", PID: 612, Exe: "Finder"},
	}
	if !reflect.DeepEqual(ws, wantWs) {
		t.Errorf("Windows = %+v, want %+v", ws, wantWs)
	}
	fg, ok, err := b.Foreground()
	if err != nil || !ok {
		t.Fatalf("Foreground ok=%v err=%v", ok, err)
	}
	wantFg := Window{Title: "Downloads", PID: 612, Exe: "Finder", Focused: true}
	if fg != wantFg {
		t.Errorf("Foreground = %+v, want %+v", fg, wantFg)
	}
}

func TestMacKeys(t *testing.T) {
	t.Parallel()
	f := &fakeRun{}
	if err := (macBackend{run: f.run}).Keys("ab\ncd"); err != nil {
		t.Fatalf("Keys: %v", err)
	}
	if len(f.calls) != 1 {
		t.Fatalf("calls = %d, want one osascript call", len(f.calls))
	}
	script := f.calls[0][2]
	last := -1
	for _, frag := range []string{`keystroke "ab"`, `key code 36`, `keystroke "cd"`} {
		i := strings.Index(script, frag)
		if i <= last {
			t.Fatalf("script %q: %s is missing or out of order", script, frag)
		}
		last = i
	}
}

func TestMacClickAndScreenshot(t *testing.T) {
	t.Parallel()
	f := &fakeRun{}
	b := macBackend{run: f.run}
	if err := b.Click(10, 20); err != nil {
		t.Fatalf("Click: %v", err)
	}
	if err := b.Screenshot("shot.png"); err != nil {
		t.Fatalf("Screenshot: %v", err)
	}
	want := [][]string{
		{"osascript", "-e", `tell application "System Events" to click at {10, 20}`},
		{"screencapture", "-x", "shot.png"},
	}
	if !reflect.DeepEqual(f.calls, want) {
		t.Errorf("calls = %q, want %q", f.calls, want)
	}
}

func TestX11Windows(t *testing.T) {
	t.Parallel()
	// Window 102's pid lookup fails and leaves PID 0. Window 103 has an empty title and is skipped.
	f := &fakeRun{
		canned: map[string]string{
			"xdotool search --onlyvisible --name .": "101\n102\n103\n",
			"xdotool getactivewindow":               "102\n",
			"xdotool getwindowname 101":             "Terminal\n",
			"xdotool getwindowpid 101":              "2000000000\n",
			"xdotool getwindowname 102":             "Editor\n",
			"xdotool getwindowname 103":             "  \n",
		},
		errs: map[string]error{"xdotool getwindowpid 102": errors.New("no such window")},
	}
	ws, err := (x11Backend{run: f.run}).Windows()
	if err != nil {
		t.Fatalf("Windows: %v", err)
	}
	want := []Window{
		{ID: 101, Title: "Terminal", PID: 2000000000},
		{ID: 102, Title: "Editor", Focused: true},
	}
	if !reflect.DeepEqual(ws, want) {
		t.Errorf("Windows = %+v, want %+v", ws, want)
	}
}

func TestX11Input(t *testing.T) {
	t.Parallel()
	f := &fakeRun{}
	b := x11Backend{run: f.run}
	if err := b.Focus(Window{ID: 102}); err != nil {
		t.Fatalf("Focus: %v", err)
	}
	if err := b.Click(5, 6); err != nil {
		t.Fatalf("Click: %v", err)
	}
	if err := b.Keys("hi"); err != nil {
		t.Fatalf("Keys: %v", err)
	}
	want := [][]string{
		{"xdotool", "windowactivate", "--sync", "102"},
		{"xdotool", "mousemove", "--sync", "5", "6", "click", "1"},
		{"xdotool", "type", "--delay", "1", "--", "hi"},
	}
	if !reflect.DeepEqual(f.calls, want) {
		t.Errorf("calls = %q, want %q", f.calls, want)
	}
}

func TestX11ScreenshotWithoutImageMagick(t *testing.T) {
	t.Parallel()
	f := &fakeRun{fail: fmt.Errorf("import: %w", exec.ErrNotFound)}
	err := (x11Backend{run: f.run}).Screenshot("shot.png")
	if !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("Screenshot err = %v, want it to wrap exec.ErrNotFound", err)
	}
	if !strings.Contains(err.Error(), "ImageMagick") {
		t.Errorf("Screenshot err = %v, want it to say to install ImageMagick", err)
	}
}
