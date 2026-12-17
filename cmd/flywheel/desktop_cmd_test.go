package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/suzworx/flywheel/internal/desktop"
	"github.com/suzworx/flywheel/internal/flywheel"
)

// fakeDesktop is a desktop.Backend that records what it was asked to do. fg is
// the foreground window (nil: none).
type fakeDesktop struct {
	windows []desktop.Window
	fg      *desktop.Window
	focused *desktop.Window
	clicked []int
	keys    string
	shot    string
}

func (f *fakeDesktop) Windows() ([]desktop.Window, error) { return f.windows, nil }

func (f *fakeDesktop) Focus(w desktop.Window) error {
	f.focused = &w
	return nil
}

func (f *fakeDesktop) Foreground() (desktop.Window, bool, error) {
	if f.fg == nil {
		return desktop.Window{}, false, nil
	}
	return *f.fg, true, nil
}

func (f *fakeDesktop) Click(x, y int) error {
	f.clicked = []int{x, y}
	return nil
}

func (f *fakeDesktop) Keys(text string) error {
	f.keys = text
	return nil
}

func (f *fakeDesktop) Screenshot(path string) error {
	f.shot = path
	return nil
}

// desktopLedger returns a ledger dir in which unit D1 is planned on a brief
// that grants tools: desktop when granted is true.
func desktopLedger(t *testing.T, granted bool) string {
	t.Helper()
	dir := t.TempDir()
	brief := "owns: none\nneeds: none\n"
	if granted {
		brief += "tools: desktop\n"
	}
	brief += "gate: exit 0\n\n# TASK\n"
	if err := os.WriteFile(filepath.Join(dir, "brief.txt"), []byte(brief), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := flywheel.AppendEvent(dir, flywheel.Event{Task: "D1", Kind: "planned", Brief: "brief.txt"}); err != nil {
		t.Fatal(err)
	}
	return dir
}

// desktopEvents returns the desktop events of unit D1 in dir.
func desktopEvents(t *testing.T, dir string) []flywheel.Event {
	t.Helper()
	evs, err := flywheel.ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []flywheel.Event
	for _, e := range evs {
		if e.Kind == "desktop" && e.Task == "D1" {
			out = append(out, e)
		}
	}
	return out
}

// withFakeDesktop swaps newDesktop for one that returns fake (or err) and
// restores it when the test ends.
func withFakeDesktop(t *testing.T, fake desktop.Backend, err error) {
	t.Helper()
	old := newDesktop
	newDesktop = func() (desktop.Backend, error) { return fake, err }
	t.Cleanup(func() { newDesktop = old })
}

func TestDesktopUsageErrors(t *testing.T) {
	t.Parallel()
	dir := desktopLedger(t, true)
	cases := []struct {
		name string
		args []string
		rc   int
		msg  string
	}{
		{"no args", nil, 2, "usage: flywheel desktop"},
		{"unknown verb", []string{"fly", "--task", "D1", "--dir", dir}, 2, "unknown action"},
		{"click with words", []string{"click", "a", "b", "--task", "D1", "--dir", dir}, 2, "integer"},
		{"focus without a window", []string{"focus", "--task", "D1", "--dir", dir}, 2, "focus needs one argument"},
		{"windows with an extra argument", []string{"windows", "extra", "--task", "D1", "--dir", dir}, 2, "windows takes no arguments"},
		{"no task", []string{"windows", "--task=", "--dir", dir}, 2, "name the unit with --task"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var out, errb bytes.Buffer
			if rc := desktopMain(c.args, &out, &errb); rc != c.rc || !strings.Contains(errb.String(), c.msg) {
				t.Errorf("desktopMain(%v) = %d, stderr %q; want %d with %q", c.args, rc, errb.String(), c.rc, c.msg)
			}
		})
	}
}

func TestDesktopRefusals(t *testing.T) {
	t.Parallel()
	ungranted := desktopLedger(t, false)
	var out, errb bytes.Buffer
	rc := desktopMain([]string{"windows", "--task", "D1", "--dir", ungranted}, &out, &errb)
	if rc != 6 || !strings.Contains(errb.String(), "no `tools: desktop` line") {
		t.Errorf("windows on a brief without the grant = %d, stderr %q; want 6 naming the missing line", rc, errb.String())
	}
}

// TestDesktopCommands drives each action against the fake backend. It is not
// parallel: each subtest swaps the package variable newDesktop.
func TestDesktopCommands(t *testing.T) {
	windows := []desktop.Window{
		{ID: 418, PID: 4100, Exe: "notepad.exe", Title: "Untitled - Notepad", Focused: true},
		{ID: 1008, PID: 880, Exe: "Code.exe", Title: "flywheel - Visual Studio Code"},
	}
	edge := &desktop.Window{ID: 77, PID: 5150, Exe: "msedge.exe", Title: "Inbox - Edge"}

	t.Run("windows table", func(t *testing.T) {
		withFakeDesktop(t, &fakeDesktop{windows: windows}, nil)
		dir := desktopLedger(t, true)
		var out, errb bytes.Buffer
		if rc := desktopMain([]string{"windows", "--task", "D1", "--dir", dir}, &out, &errb); rc != 0 {
			t.Fatalf("windows: exit %d, stderr %q", rc, errb.String())
		}
		for _, want := range []string{"ID", "*418", "notepad.exe", "Visual Studio Code"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("windows table %q lacks %q", out.String(), want)
			}
		}
		assertDesktopEvent(t, dir, "windows", 0)
	})

	t.Run("windows json", func(t *testing.T) {
		withFakeDesktop(t, &fakeDesktop{windows: windows}, nil)
		dir := desktopLedger(t, true)
		var out, errb bytes.Buffer
		if rc := desktopMain([]string{"windows", "--json", "--task", "D1", "--dir", dir}, &out, &errb); rc != 0 {
			t.Fatalf("windows --json: exit %d, stderr %q", rc, errb.String())
		}
		var got []desktop.Window
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("windows --json printed %q: %v", out.String(), err)
		}
		if len(got) != 2 || got[0].ID != 418 || !got[0].Focused {
			t.Errorf("windows --json = %+v; want both windows, the first focused", got)
		}
		assertDesktopEvent(t, dir, "windows", 0)
	})

	t.Run("focus by title", func(t *testing.T) {
		f := &fakeDesktop{windows: windows}
		withFakeDesktop(t, f, nil)
		dir := desktopLedger(t, true)
		var out, errb bytes.Buffer
		if rc := desktopMain([]string{"focus", "visual studio", "--task", "D1", "--dir", dir}, &out, &errb); rc != 0 {
			t.Fatalf("focus: exit %d, stderr %q", rc, errb.String())
		}
		if f.focused == nil || f.focused.ID != 1008 {
			t.Errorf("focus by title focused %+v; want window 1008", f.focused)
		}
		assertDesktopEvent(t, dir, "focus visual studio", 0)
	})

	t.Run("click", func(t *testing.T) {
		f := &fakeDesktop{windows: windows}
		withFakeDesktop(t, f, nil)
		dir := desktopLedger(t, true)
		var out, errb bytes.Buffer
		if rc := desktopMain([]string{"click", "10", "20", "--task", "D1", "--dir", dir}, &out, &errb); rc != 0 {
			t.Fatalf("click: exit %d, stderr %q", rc, errb.String())
		}
		if len(f.clicked) != 2 || f.clicked[0] != 10 || f.clicked[1] != 20 {
			t.Errorf("click 10 20 clicked %v; want [10 20]", f.clicked)
		}
		assertDesktopEvent(t, dir, "click 10 20", 0)
	})

	t.Run("keys record the count, not the text", func(t *testing.T) {
		f := &fakeDesktop{windows: windows}
		withFakeDesktop(t, f, nil)
		dir := desktopLedger(t, true)
		var out, errb bytes.Buffer
		if rc := desktopMain([]string{"keys", "hello world", "--task", "D1", "--dir", dir}, &out, &errb); rc != 0 {
			t.Fatalf("keys: exit %d, stderr %q", rc, errb.String())
		}
		if f.keys != "hello world" {
			t.Errorf("keys typed %q; want %q", f.keys, "hello world")
		}
		assertDesktopEvent(t, dir, "keys (11 characters)", 0)
	})

	t.Run("click refused while a browser has the keyboard", func(t *testing.T) {
		f := &fakeDesktop{windows: windows, fg: edge}
		withFakeDesktop(t, f, nil)
		dir := desktopLedger(t, true)
		var out, errb bytes.Buffer
		rc := desktopMain([]string{"click", "10", "20", "--task", "D1", "--dir", dir}, &out, &errb)
		if rc != 6 || !strings.Contains(errb.String(), "browser") {
			t.Errorf("click with a browser in front = %d, stderr %q; want 6 naming the browser", rc, errb.String())
		}
		if f.clicked != nil {
			t.Errorf("click reached the backend with a browser in front: %v", f.clicked)
		}
		assertDesktopEvent(t, dir, "click 10 20", 6)
	})

	t.Run("no desktop backend", func(t *testing.T) {
		withFakeDesktop(t, nil, desktop.ErrUnsupported)
		dir := desktopLedger(t, true)
		var out, errb bytes.Buffer
		rc := desktopMain([]string{"windows", "--task", "D1", "--dir", dir}, &out, &errb)
		if rc != 1 || !strings.Contains(errb.String(), "flywheel desktop: ") || !strings.Contains(errb.String(), desktop.ErrUnsupported.Error()) {
			t.Errorf("windows without a backend = %d, stderr %q; want 1 with the unsupported error", rc, errb.String())
		}
		assertDesktopEvent(t, dir, "windows", 1)
	})

	t.Run("screenshot", func(t *testing.T) {
		f := &fakeDesktop{windows: windows}
		withFakeDesktop(t, f, nil)
		dir := desktopLedger(t, true)
		var out, errb bytes.Buffer
		if rc := desktopMain([]string{"screenshot", "shot.png", "--task", "D1", "--dir", dir}, &out, &errb); rc != 0 {
			t.Fatalf("screenshot: exit %d, stderr %q", rc, errb.String())
		}
		if f.shot != "shot.png" || !strings.Contains(out.String(), "wrote shot.png") {
			t.Errorf("screenshot wrote %q, printed %q; want shot.png and \"wrote shot.png\"", f.shot, out.String())
		}
		assertDesktopEvent(t, dir, "screenshot shot.png", 0)
	})
}

// assertDesktopEvent checks that the ledger holds exactly one desktop event of
// unit D1, with the note and RC wanted.
func assertDesktopEvent(t *testing.T, dir, note string, rc int) {
	t.Helper()
	evs := desktopEvents(t, dir)
	if len(evs) != 1 {
		t.Fatalf("ledger has %d desktop events, want 1", len(evs))
	}
	got := -1
	if evs[0].RC != nil {
		got = *evs[0].RC
	}
	if evs[0].Note != note || got != rc {
		t.Errorf("desktop event note %q RC %d; want note %q RC %d", evs[0].Note, got, note, rc)
	}
}
