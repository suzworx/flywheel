package flywheel

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/suzworx/flywheel/internal/term"
)

// fakeFile is a regular-file os.FileInfo for injected stat lookups.
type fakeFile struct{}

func (fakeFile) Name() string       { return "bash.exe" }
func (fakeFile) Size() int64        { return 1 }
func (fakeFile) Mode() fs.FileMode  { return 0o755 }
func (fakeFile) ModTime() time.Time { return time.Time{} }
func (fakeFile) IsDir() bool        { return false }
func (fakeFile) Sys() any           { return nil }

// fakeShellHost resolves names from path and stats only the files in present.
func fakeShellHost(goos string, path map[string]string, present ...string) shellHost {
	have := map[string]bool{}
	for _, p := range present {
		have[p] = true
	}
	return shellHost{
		goos: goos,
		lookPath: func(name string) (string, error) {
			if p, ok := path[name]; ok {
				return p, nil
			}
			return "", errors.New("not found")
		},
		stat: func(p string) (os.FileInfo, error) {
			if have[p] {
				return fakeFile{}, nil
			}
			return nil, fs.ErrNotExist
		},
		systemRoot: `C:\Windows`,
	}
}

func TestShellArgv(t *testing.T) {
	t.Parallel()
	const gitBash = `C:\Program Files\Git\bin\bash.exe`
	cases := []struct {
		name string
		host shellHost
		want []string
	}{
		{"windows git bash beats WSL", fakeShellHost("windows",
			map[string]string{"git": `C:\Program Files\Git\cmd\git.exe`, "bash": `C:\Windows\System32\bash.exe`}, gitBash),
			[]string{gitBash, "-c", "x"}},
		{"windows git in mingw64 usr bash", fakeShellHost("windows",
			map[string]string{"git": `C:\Git\mingw64\bin\git.exe`}, `C:\Git\usr\bin\bash.exe`),
			[]string{`C:\Git\usr\bin\bash.exe`, "-c", "x"}},
		{"windows only WSL no git", fakeShellHost("windows",
			map[string]string{"bash": `C:\Windows\System32\bash.exe`}),
			[]string{"cmd", "/C", "x"}},
		{"windows non-WSL bash no git", fakeShellHost("windows",
			map[string]string{"bash": `C:\msys64\usr\bin\bash.exe`}),
			[]string{`C:\msys64\usr\bin\bash.exe`, "-c", "x"}},
		{"linux bash", fakeShellHost("linux", map[string]string{"bash": "/usr/bin/bash"}),
			[]string{"/usr/bin/bash", "-c", "x"}},
		{"linux no bash", fakeShellHost("linux", nil), []string{"sh", "-c", "x"}},
	}
	for _, c := range cases {
		if got := c.host.argv("x"); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: argv = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestShellIsWSLBash(t *testing.T) {
	t.Parallel()
	cases := map[string]bool{
		`C:\Windows\System32\bash.exe`:                             true,
		`c:/windows/system32/BASH.EXE`:                             true,
		`C:\Windows\SysWOW64\bash.exe`:                             true,
		`C:\Users\me\AppData\Local\Microsoft\WindowsApps\bash.exe`: true,
		`C:\Program Files\Git\bin\bash.exe`:                        false,
		`C:\Program Files\Git\usr\bin\bash.exe`:                    false,
		`D:\tools\bash.exe`:                                        false,
	}
	for p, want := range cases {
		if got := isWSLBash(p, `C:\Windows`); got != want {
			t.Errorf("isWSLBash(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestShellWSLOnPath(t *testing.T) {
	t.Parallel()
	h := fakeShellHost("windows", map[string]string{"bash": `C:\Windows\System32\bash.exe`})
	if wsl, chosen, ok := h.wslOnPath(); !ok || wsl != `C:\Windows\System32\bash.exe` || chosen != "cmd /C" {
		t.Errorf("wslOnPath = %q, %q, %v", wsl, chosen, ok)
	}
	if _, _, ok := fakeShellHost("linux", map[string]string{"bash": "/bin/bash"}).wslOnPath(); ok {
		t.Errorf("wslOnPath on linux = true")
	}
}

// shellSample is the ShellData the shell tests draw: two units, a need for task t1, log lines
// for t1 and t2, one unit building.
func shellSample() ShellData {
	return ShellData{
		Repo:    "demo",
		Version: "v0.86.0",
		Workshops: []ShellWorkshop{
			{Name: "Planning", Units: 1, Oldest: 120},
			{Name: "Build", Units: 2, Oldest: 240},
			{Name: "QC", Units: 1, Oldest: 60},
			{Name: "Delivery"},
		},
		Units: []Unit{
			{Task: "t1", Stage: "building", Model: "claude-haiku-5-5", LastAge: 180},
			{Task: "t2", Stage: "planned"},
		},
		Working: 1,
		Landed:  5,
		Cost:    0.42,
		Log:     []string{"12:01 planned t1", "12:02 dispatched t1 attempt 1", "12:03 planned t2"},
		Needs:   []Andon{{Task: "t1", State: "inspecting"}},
		Browser: []string{"12:04:00 t1 open ok"},
		Desktop: []string{"12:05:00 t2 windows failed: no bridge"},
	}
}

// shellPress presses the keys of seq (ParseKeySeq) on s, with d as the data the keys read.
func shellPress(t *testing.T, s *Shell, d ShellData, seq string) {
	t.Helper()
	keys, err := ParseKeySeq(seq)
	if err != nil {
		t.Fatalf("ParseKeySeq(%q): %v", seq, err)
	}
	for _, k := range keys {
		for _, key := range k.Keys {
			s.Update(key, d)
		}
	}
}

func TestShellFocusKeys(t *testing.T) {
	t.Parallel()
	d := shellSample()
	s := NewShell()
	if s.Active != ShellLog {
		t.Fatalf("NewShell().Active = %d, want ShellLog", s.Active)
	}
	for _, p := range ShellPanes {
		shellPress(t, s, d, string(rune('0'+int(p))))
		if s.Active != p {
			t.Errorf("key %d: Active = %d, want %d", p, s.Active, p)
		}
	}
	// Desktop is 5, so Tab wraps to Workshops, then Units.
	shellPress(t, s, d, "<tab>")
	if s.Active != ShellWorkshops {
		t.Errorf("tab from Desktop: Active = %d, want ShellWorkshops", s.Active)
	}
	shellPress(t, s, d, "<tab>")
	if s.Active != ShellUnits {
		t.Errorf("tab from Workshops: Active = %d, want ShellUnits", s.Active)
	}
}

func TestShellCommandBar(t *testing.T) {
	t.Parallel()
	d := shellSample()
	s := NewShell()
	shellPress(t, s, d, `: "units" <enter>`)
	if s.Active != ShellUnits || s.mode != "" {
		t.Errorf(`":units" <enter>: Active = %d, mode = %q; want ShellUnits, normal mode`, s.Active, s.mode)
	}
	shellPress(t, s, d, `: "WORKSHOPS" <enter>`)
	if s.Active != ShellWorkshops {
		t.Errorf(`":WORKSHOPS" <enter>: Active = %d, want ShellWorkshops`, s.Active)
	}
	shellPress(t, s, d, `: "zz" <enter>`)
	if got, want := s.Frame(d, 120, 40).Command, `unknown command "zz": try :help`; got != want {
		t.Errorf(`":zz" <enter>: command row = %q, want %q`, got, want)
	}
	shellPress(t, s, d, `: "help" <enter>`)
	if !s.help {
		t.Error(`":help" <enter>: help is off, want on`)
	}
	shellPress(t, s, d, `: "q" <enter>`)
	if !s.Quit() {
		t.Error(`":q" <enter>: Quit() = false, want true`)
	}
}

func TestShellFilter(t *testing.T) {
	t.Parallel()
	d := shellSample()
	s := NewShell()
	shellPress(t, s, d, `/ "t1"`)
	f := s.Frame(d, 120, 40)
	want := []string{"12:01 planned t1", "12:02 dispatched t1 attempt 1", "needs you: t1 is inspecting · y act · n skip · o open"}
	if !slices.Equal(f.Panes[ShellLog], want) {
		t.Errorf("filter t1 while typing: Log = %q, want %q", f.Panes[ShellLog], want)
	}
	if f.Command != "/t1" {
		t.Errorf("filter mode command row = %q, want %q", f.Command, "/t1")
	}
	shellPress(t, s, d, "<enter>")
	f = s.Frame(d, 120, 40)
	if f.Command != "" || !slices.Equal(f.Panes[ShellLog], want) {
		t.Errorf("enter keeps the filter: command = %q, Log = %q; want no command row and the filtered Log", f.Command, f.Panes[ShellLog])
	}
	shellPress(t, s, d, "<esc>")
	if got := s.Frame(d, 120, 40).Panes[ShellLog]; len(got) != 4 {
		t.Errorf("esc clears the filter: Log has %d lines, want all 4 (three ledger lines and the need)", len(got))
	}
	shellPress(t, s, d, `/ "T2" <esc>`)
	if s.filter != "" || s.mode != "" {
		t.Errorf(`esc in filter mode: filter = %q, mode = %q; want both cleared`, s.filter, s.mode)
	}
	shellPress(t, s, d, `/ "x" <backspace>`)
	if s.filter != "" {
		t.Errorf("backspace in filter mode: filter = %q, want empty", s.filter)
	}
}

func TestShellNeedKeys(t *testing.T) {
	t.Parallel()
	d := shellSample()

	s := NewShell()
	shellPress(t, s, d, "y")
	if a, ok := s.TakeAction(); !ok || !slices.Equal(a, []string{"recover", "--apply"}) {
		t.Errorf("y: TakeAction() = %q, %v; want [recover --apply], true", a, ok)
	}
	if _, ok := s.TakeAction(); ok {
		t.Error("TakeAction() a second time: ok = true, want the action cleared")
	}
	if got, want := s.Frame(d, 120, 40).Command, "running flywheel recover --apply (safe actions only)"; got != want {
		t.Errorf("y: command row = %q, want %q", got, want)
	}

	s = NewShell()
	shellPress(t, s, d, "n")
	f := s.Frame(d, 120, 40)
	if slices.ContainsFunc(f.Panes[ShellLog], func(l string) bool { return strings.Contains(l, "needs you") }) {
		t.Errorf("n: Log still shows the needs line: %q", f.Panes[ShellLog])
	}
	if strings.Contains(f.Hints, "y/n/o answer") {
		t.Errorf("n: hints = %q, want no y/n/o answer hint", f.Hints)
	}
	if f.Command != "skipped t1" {
		t.Errorf("n: command row = %q, want %q", f.Command, "skipped t1")
	}

	s = NewShell()
	shellPress(t, s, d, "2 o")
	if s.Active != ShellLog || s.filter != "t1" {
		t.Errorf("2 then o: Active = %d, filter = %q; want ShellLog and filter t1", s.Active, s.filter)
	}

	empty := d
	empty.Needs = nil
	s = NewShell()
	shellPress(t, s, empty, "y")
	if _, ok := s.TakeAction(); ok {
		t.Error("y with no need: an action was taken, want none")
	}
	if got := s.Frame(empty, 120, 40).Command; got != "nothing needs you" {
		t.Errorf("y with no need: command row = %q, want %q", got, "nothing needs you")
	}
}

func TestShellHelpAndQuit(t *testing.T) {
	t.Parallel()
	d := shellSample()
	s := NewShell()
	shellPress(t, s, d, "?")
	f := s.Frame(d, 120, 40)
	if !slices.Equal(f.Panes[ShellLog], shellHelp) {
		t.Errorf("? : Log = %q, want the key help", f.Panes[ShellLog])
	}
	shellPress(t, s, d, "<esc>")
	if s.help {
		t.Error("esc: help still on, want cleared")
	}

	s = NewShell()
	shellPress(t, s, d, "q")
	if !s.Quit() {
		t.Error("q: Quit() = false, want true")
	}

	s = NewShell()
	shellPress(t, s, d, "<ctrl-c>")
	if !s.Quit() {
		t.Error("ctrl-c in normal mode: Quit() = false, want true")
	}

	s = NewShell()
	shellPress(t, s, d, ":")
	s.Update(term.Key{Kind: term.KeyCtrlC}, d)
	if !s.Quit() {
		t.Error("ctrl-c in command mode: Quit() = false, want true")
	}

	s = NewShell()
	s.Update(term.Key{Kind: term.KeyRune, Rune: 'q', Alt: true}, d)
	if s.Quit() {
		t.Error("alt-q: Quit() = true, want Alt keys ignored")
	}
}

func TestShellSpinner(t *testing.T) {
	t.Parallel()
	d := shellSample()
	s := NewShell()
	if h := s.Frame(d, 120, 40).Header; !strings.HasPrefix(h, "* flywheel · demo") {
		t.Errorf("without Motion: header = %q, want the * spinner", h)
	}
	s.Motion, s.Tick = true, 1
	if h := s.Frame(d, 120, 40).Header; !strings.HasPrefix(h, "/ flywheel") {
		t.Errorf("Motion at tick 1: header = %q, want the / spinner", h)
	}
	s.Tick = 4
	if h := s.Frame(d, 120, 40).Header; !strings.HasPrefix(h, "| flywheel") {
		t.Errorf("Motion at tick 4: header = %q, want the | spinner", h)
	}
	d.Working = 0
	if h := s.Frame(d, 120, 40).Header; !strings.HasPrefix(h, "flywheel · demo") {
		t.Errorf("nothing working: header = %q, want no spinner", h)
	}
}

func TestShellPlainReport(t *testing.T) {
	t.Parallel()
	want := strings.Join([]string{
		"flywheel · demo · v0.86.0 · working 1 · landed 5 · $0.42 · needs you 1",
		"",
		"Workshops:",
		"  Planning    1  2m",
		"  Build       2  4m",
		"  QC          1  1m",
		"  Delivery    0  -",
		"",
		"Units:",
		"  t1                       building   claude-haiku-5-5",
		"  t2                       planned",
		"",
		"Log:",
		"  12:01 planned t1",
		"  12:02 dispatched t1 attempt 1",
		"  12:03 planned t2",
		"  needs you: t1 is inspecting · y act · n skip · o open",
		"",
		"Browser:",
		"  12:04:00 t1 open ok",
		"",
		"Desktop:",
		"  12:05:00 t2 windows failed: no bridge",
	}, "\n") + "\n"
	if got := ShellPlain(shellSample()); got != want {
		t.Errorf("ShellPlain(fixture):\n%s\nwant:\n%s", got, want)
	}
}

func TestShellFramesHeadless(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, err := Init(dir, false); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := AppendEvent(dir, Event{TS: "2026-09-27T12:00:00Z", Task: "S1", Kind: "planned"}); err != nil {
		t.Fatalf("AppendEvent: %v", err)
	}
	now := time.Date(2026, 9, 27, 12, 5, 0, 0, time.UTC)
	frames, err := ShellFrames(dir, "2 :", 80, 24, now)
	if err != nil {
		t.Fatalf("ShellFrames: %v", err)
	}
	if len(frames) != 3 {
		t.Fatalf("ShellFrames: got %d frames, want 3 for the keys \"\", 2, :", len(frames))
	}
	if frames[0].Key != "" || frames[1].Key != "2" || frames[2].Key != ":" {
		t.Fatalf("ShellFrames keys = %q, %q, %q; want \"\", 2, :", frames[0].Key, frames[1].Key, frames[2].Key)
	}
	if !strings.Contains(frames[0].Frame, "S1") {
		t.Errorf("first frame does not show the planned task S1:\n%s", frames[0].Frame)
	}
	if !strings.Contains(frames[1].Frame, "[2 Units]") {
		t.Errorf("frame after 2 does not focus Units:\n%s", frames[1].Frame)
	}
	rows := strings.Split(frames[2].Frame, "\n")
	if len(rows) != 24 || rows[22] != ":" {
		t.Errorf("frame after : has %d rows; want 24 with the command row \":\" at row 22", len(rows))
	}
	if _, err := ShellFrames(dir, "<bad", 80, 24, now); err == nil {
		t.Error("ShellFrames with an unknown key: err = nil, want one")
	}
}

// shellGoldenSizes are the sizes the golden frames are drawn at.
var shellGoldenSizes = [][2]int{{40, 20}, {80, 24}, {120, 40}, {200, 60}}

func TestShellGoldenFrames(t *testing.T) {
	t.Parallel()
	update := os.Getenv("FLYWHEEL_UPDATE_GOLDEN") == "1"
	for _, size := range shellGoldenSizes {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			t.Parallel()
			w, h := size[0], size[1]
			s := NewShell()
			got := s.View(shellSample(), w, h, false, Skin{}) + "\n"
			path := filepath.Join("testdata", "shell", fmt.Sprintf("shell-%dx%d.golden", w, h))
			if update {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatalf("make %s: %v", filepath.Dir(path), err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatalf("write golden %s: %v", path, err)
				}
				return
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read golden %s: %v (run with FLYWHEEL_UPDATE_GOLDEN=1 to write it)", path, err)
			}
			want := strings.ReplaceAll(string(raw), "\r\n", "\n")
			if got != want {
				t.Errorf("frame %dx%d differs from %s\n--- got\n%s\n--- want\n%s", w, h, path, got, want)
			}
		})
	}
}
