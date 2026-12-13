package flywheel

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestShellWorkshopOf(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"planned":   "Planning",
		"building":  "Build",
		"blocked":   "Build",
		"cut-off":   "Build",
		"finished":  "QC",
		"passed":    "QC",
		"rejected":  "QC",
		"landed":    "Delivery",
		"withdrawn": "",
	}
	for stage, want := range cases {
		if got := ShellWorkshopOf(stage); got != want {
			t.Errorf("ShellWorkshopOf(%q) = %q, want %q", stage, got, want)
		}
	}
}

// shellFixture is a ShellData built in the test, with no ledger behind it.
func shellFixture() ShellData {
	return ShellData{
		Repo:    "pc-worx",
		Version: "v1.2.3",
		Workshops: []ShellWorkshop{
			{Name: "Planning", Units: 2, Oldest: 90},
			{Name: "Build", Units: 1, Oldest: 0},
			{Name: "QC", Units: 0, Oldest: 0},
			{Name: "Delivery", Units: 3, Oldest: 0},
		},
		Units: []Unit{
			{Task: "fix-login", Stage: "building", RunState: "running"},
			{Task: "a-very-long-task-name-that-overflows", Stage: "planned", Model: "m1"},
		},
		Working: 1,
		Landed:  4,
		Cost:    7.25,
		Log:     []string{"10:00:00 T1 planned"},
		Needs:   []Andon{{Task: "T1", State: "silent", Age: 300}},
		Browser: []string{"10:00:01 T1 open page ok"},
		Desktop: []string{"10:00:02 T1 list windows failed: no display"},
	}
}

func TestShellHeader(t *testing.T) {
	t.Parallel()
	d := shellFixture()
	want := "flywheel · pc-worx · v1.2.3 · working 1 · landed 4 · $7.25 · needs you 1"
	if got := ShellHeader(d); got != want {
		t.Errorf("ShellHeader() = %q, want %q", got, want)
	}
	d.Needs = nil
	want = "flywheel · pc-worx · v1.2.3 · working 1 · landed 4 · $7.25 · all clear"
	if got := ShellHeader(d); got != want {
		t.Errorf("ShellHeader() without needs = %q, want %q", got, want)
	}
}

func TestShellLines(t *testing.T) {
	t.Parallel()
	d := shellFixture()

	wantWorkshops := []string{
		"Planning    2  1m",
		"Build       1  -",
		"QC          0  -",
		"Delivery    3  -",
	}
	if got := ShellLinesWorkshops(d); strings.Join(got, "\n") != strings.Join(wantWorkshops, "\n") {
		t.Errorf("ShellLinesWorkshops() = %q, want %q", got, wantWorkshops)
	}

	wantUnits := []string{
		fmt.Sprintf("%-24s %-10s %s", "fix-login", "building", "running"),
		fmt.Sprintf("%-24s %-10s %s", "a-very-long-task-name-t~", "planned", "m1"),
	}
	if got := ShellLinesUnits(d); strings.Join(got, "\n") != strings.Join(wantUnits, "\n") {
		t.Errorf("ShellLinesUnits() = %q, want %q", got, wantUnits)
	}

	wantLog := []string{"10:00:00 T1 planned", "needs you: T1 is silent · y act · n skip · o open"}
	if got := ShellLinesLog(d); strings.Join(got, "\n") != strings.Join(wantLog, "\n") {
		t.Errorf("ShellLinesLog() = %q, want %q", got, wantLog)
	}
	d.Needs = nil
	if got := ShellLinesLog(d); strings.Join(got, "\n") != "10:00:00 T1 planned" {
		t.Errorf("ShellLinesLog() without needs = %q, want only the ledger line", got)
	}

	if got := ShellLinesBrowser(d); strings.Join(got, "\n") != "10:00:01 T1 open page ok" {
		t.Errorf("ShellLinesBrowser() = %q", got)
	}
	if got := ShellLinesDesktop(d); strings.Join(got, "\n") != "10:00:02 T1 list windows failed: no display" {
		t.Errorf("ShellLinesDesktop() = %q", got)
	}
}

func TestShellLinesEmptyStates(t *testing.T) {
	t.Parallel()
	d := ShellData{Repo: "pc-worx", Version: "dev", Workshops: shellFixture().Workshops}

	if got := ShellHeader(d); !strings.HasSuffix(got, "$0.00 · all clear") {
		t.Errorf("ShellHeader() empty = %q, want it to end with \"$0.00 · all clear\"", got)
	}
	if got := ShellLinesUnits(d); len(got) != 1 || got[0] != "no units in flight" {
		t.Errorf("ShellLinesUnits() empty = %q, want \"no units in flight\"", got)
	}
	if got := ShellLinesLog(d); len(got) != 0 {
		t.Errorf("ShellLinesLog() empty = %q, want no lines", got)
	}
	wantBrowser := "no browser actions yet · flywheel browser open <url> --task <id>"
	if got := ShellLinesBrowser(d); len(got) != 1 || got[0] != wantBrowser {
		t.Errorf("ShellLinesBrowser() empty = %q, want %q", got, wantBrowser)
	}
	wantDesktop := "no desktop actions yet · flywheel desktop windows --task <id>"
	if got := ShellLinesDesktop(d); len(got) != 1 || got[0] != wantDesktop {
		t.Errorf("ShellLinesDesktop() empty = %q, want %q", got, wantDesktop)
	}
}

func TestShellToolLine(t *testing.T) {
	t.Parallel()
	const ts = "2026-12-13T10:00:05Z"
	clock, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		t.Fatalf("parse ts: %v", err)
	}
	local := clock.Local().Format("15:04:05")

	rc := 1
	ok := Event{TS: ts, Task: "T1", Kind: "browser", Note: "open page"}
	if got, want := shellToolLine(ok), local+" T1 open page ok"; got != want {
		t.Errorf("shellToolLine(ok) = %q, want %q", got, want)
	}
	failed := Event{TS: ts, Task: "T1", Kind: "desktop", Note: "list windows", RC: &rc, Reason: "no display"}
	if got, want := shellToolLine(failed), local+" T1 list windows failed: no display"; got != want {
		t.Errorf("shellToolLine(failed) = %q, want %q", got, want)
	}
}

func TestShellLinesCutLongTask(t *testing.T) {
	t.Parallel()
	d := ShellData{Units: []Unit{{Task: "abcdefghijklmnopqrstuvwxyz0123", Stage: "planned", Model: "m"}}}
	got := ShellLinesUnits(d)
	if len(got) != 1 {
		t.Fatalf("ShellLinesUnits() = %q, want one line", got)
	}
	if !strings.HasPrefix(got[0], "abcdefghijklmnopqrstuvw~ ") {
		t.Errorf("ShellLinesUnits() line = %q, want the task cut to 23 runes and \"~\"", got[0])
	}
}

func TestShellFetch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	events := []Event{
		{TS: "2026-12-13T10:00:00Z", Task: "T1", Kind: "planned", Brief: "b.txt"},
		{TS: "2026-12-13T10:00:00Z", Task: "T2", Kind: "planned", Brief: "b.txt"},
		{TS: "2026-12-13T10:01:00Z", Task: "T1", Kind: "dispatched", Attempt: "r1", Model: "m1"},
		{TS: "2026-12-13T10:01:30Z", Kind: "note", Note: "standup"},
	}
	for _, e := range events {
		if err := AppendEvent(dir, e); err != nil {
			t.Fatalf("AppendEvent() error = %v", err)
		}
	}
	now, err := time.Parse(time.RFC3339Nano, "2026-12-13T10:03:00Z")
	if err != nil {
		t.Fatalf("parse now: %v", err)
	}

	d, err := ShellFetch(dir, now)
	if err != nil {
		t.Fatalf("ShellFetch() error = %v", err)
	}
	if d.Repo != filepath.Base(dir) {
		t.Errorf("Repo = %q, want %q", d.Repo, filepath.Base(dir))
	}
	if len(d.Workshops) != 4 {
		t.Fatalf("Workshops = %d rows, want 4", len(d.Workshops))
	}
	if ws := d.Workshops[0]; ws.Name != "Planning" || ws.Units != 1 {
		t.Errorf("Planning = %+v, want 1 unit", ws)
	}
	if ws := d.Workshops[1]; ws.Name != "Build" || ws.Units != 1 {
		t.Errorf("Build = %+v, want 1 unit", ws)
	}
	if len(d.Units) != 2 {
		t.Errorf("Units = %d, want 2", len(d.Units))
	}
	if d.Working != 1 {
		t.Errorf("Working = %d, want 1", d.Working)
	}
	if len(d.Log) != len(events) {
		t.Errorf("Log = %d lines, want %d", len(d.Log), len(events))
	}
	if len(d.Browser) != 0 || len(d.Desktop) != 0 {
		t.Errorf("Browser = %q, Desktop = %q, want none (a note is not a tool action)", d.Browser, d.Desktop)
	}

	wantWorkshops := []string{
		"Planning    1  3m",
		"Build       1  2m",
		"QC          0  -",
		"Delivery    0  -",
	}
	if got := ShellLinesWorkshops(d); strings.Join(got, "\n") != strings.Join(wantWorkshops, "\n") {
		t.Errorf("ShellLinesWorkshops() = %q, want %q", got, wantWorkshops)
	}
	t.Logf("workshops:\n%s", strings.Join(ShellLinesWorkshops(d), "\n"))

	units := ShellLinesUnits(d)
	if len(units) != 2 {
		t.Fatalf("ShellLinesUnits() = %q, want two lines", units)
	}
	if want := fmt.Sprintf("%-24s %-10s ", "T1", "building"); !strings.HasPrefix(units[0], want) {
		t.Errorf("ShellLinesUnits()[0] = %q, want prefix %q", units[0], want)
	}
	if want := fmt.Sprintf("%-24s %-10s ", "T2", "planned"); !strings.HasPrefix(units[1], want) {
		t.Errorf("ShellLinesUnits()[1] = %q, want prefix %q", units[1], want)
	}
	t.Logf("units:\n%s", strings.Join(units, "\n"))
}
