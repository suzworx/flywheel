package flywheel

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// ShellData is what one flywheel shell frame shows, read from the ledger.
type ShellData struct {
	Repo      string          // the base name of the directory the ledger is in
	Version   string          // tuiVersion()
	Workshops []ShellWorkshop // always the four, in order
	Units     []Unit          // Floor.Units, landed and withdrawn units dropped
	Working   int             // units whose Stage is "building"
	Landed    int             // Floor.Output.LandedToday
	Cost      float64         // Floor.Output.Cost
	Log       []string        // the last 200 events, HumanLine, oldest first
	Needs     []Andon         // Floor.Andon, in its order
	Browser   []string        // the last 20 browser events, shellToolLine, oldest first
	Desktop   []string        // the last 20 desktop events, shellToolLine, oldest first
}

// ShellWorkshop is one workshop's row: how many units stand in it and the longest any has
// waited since its last event (seconds, Unit.LastAge; 0 for Delivery).
type ShellWorkshop struct {
	Name   string
	Units  int
	Oldest int
}

// shellWorkshopNames is the order the shell draws the workshops in.
var shellWorkshopNames = []string{"Planning", "Build", "QC", "Delivery"}

// shellToolWindow is how many browser and desktop events the shell keeps.
const shellToolWindow = 20

// ShellWorkshopOf is the workshop a unit's stage stands in, until workshops are first-class
// (epic #960 F1): "planned" -> "Planning"; "finished", "passed", "rejected" -> "QC";
// "landed" -> "Delivery"; "withdrawn" -> ""; every other stage -> "Build".
func ShellWorkshopOf(stage string) string {
	switch stage {
	case "planned":
		return "Planning"
	case "finished", "passed", "rejected":
		return "QC"
	case "landed":
		return "Delivery"
	case "withdrawn":
		return ""
	}
	return "Build"
}

// ShellFetch reads dir's ledger at now (a Watcher Refresh, as TUIFetcherIn does) into a
// ShellData. Workshops: Planning, Build, QC, Delivery, counted over Floor.Units with
// ShellWorkshopOf; Delivery counts only landed units with LastAge < 86400 (landed today).
func ShellFetch(dir string, now time.Time) (ShellData, error) {
	return ShellFetcher(dir)(now)
}

// ShellFetcher is ShellFetch with one Watcher kept across calls, so each call reads only the
// ledger bytes appended since the last one (the live shell refetches every tick).
func ShellFetcher(dir string) func(now time.Time) (ShellData, error) {
	w := NewWatcher()
	return func(now time.Time) (ShellData, error) {
		return shellRead(&w, dir, now)
	}
}

// shellRead is one ShellFetch of dir at now through w.
func shellRead(w *Watcher, dir string, now time.Time) (ShellData, error) {
	fl, err := w.Refresh(dir, now)
	if err != nil {
		return ShellData{}, fmt.Errorf("shell data %s: %w", dir, err)
	}

	d := ShellData{
		Repo:    filepath.Base(dir),
		Version: tuiVersion(),
		Landed:  fl.Output.LandedToday,
		Cost:    fl.Output.Cost,
		Needs:   fl.Andon,
	}
	at := map[string]int{}
	for i, name := range shellWorkshopNames {
		d.Workshops = append(d.Workshops, ShellWorkshop{Name: name})
		at[name] = i
	}
	for _, u := range fl.Units {
		if u.Stage == "building" {
			d.Working++
		}
		if u.Stage != "landed" && u.Stage != "withdrawn" {
			d.Units = append(d.Units, u)
		}
		name := ShellWorkshopOf(u.Stage)
		if name == "" || (u.Stage == "landed" && u.LastAge >= 86400) {
			continue
		}
		ws := &d.Workshops[at[name]]
		ws.Units++
		if name != "Delivery" && u.LastAge > ws.Oldest {
			ws.Oldest = u.LastAge
		}
	}

	d.Log = shellTail(w.events, "", 200, HumanLine)
	d.Browser = shellTail(w.events, "browser", shellToolWindow, shellToolLine)
	d.Desktop = shellTail(w.events, "desktop", shellToolWindow, shellToolLine)
	return d, nil
}

// shellTail returns the last n events of kind (any kind when kind is ""), each as line,
// oldest first.
func shellTail(events []Event, kind string, n int, line func(Event) string) []string {
	var out []string
	for i := len(events) - 1; i >= 0 && len(out) < n; i-- {
		if kind != "" && events[i].Kind != kind {
			continue
		}
		out = append(out, line(events[i]))
	}
	slices.Reverse(out)
	return out
}

// shellToolLine is one browser or desktop event as a line: "15:04:05 <task> <note> ok", or
// "... failed: <reason>" when RC is set and not 0. The time is the event's TS in time.Local.
func shellToolLine(e Event) string {
	clock := e.TS
	if t, err := time.Parse(time.RFC3339Nano, e.TS); err == nil {
		clock = t.Local().Format("15:04:05")
	}
	outcome := "ok"
	if e.RC != nil && *e.RC != 0 {
		outcome = "failed: " + e.Reason
	}
	return oneLine.Replace(fmt.Sprintf("%s %s %s %s", clock, e.Task, e.Note, outcome))
}

// ShellHeader is the header bar: "flywheel · <repo> · <version> · working <n> · landed <n> ·
// <fmtUSD(cost)> · <needs>" where <needs> is "needs you <n>" when Needs is not empty and
// "all clear" otherwise.
func ShellHeader(d ShellData) string {
	needs := "all clear"
	if len(d.Needs) > 0 {
		needs = fmt.Sprintf("needs you %d", len(d.Needs))
	}
	return strings.Join([]string{
		"flywheel",
		d.Repo,
		d.Version,
		fmt.Sprintf("working %d", d.Working),
		fmt.Sprintf("landed %d", d.Landed),
		fmtUSD(d.Cost),
		needs,
	}, " · ")
}

// ShellLinesWorkshops is the Workshops pane: "%-9s %3d  %s" per workshop, its age "-" when
// it holds no unit or none has waited.
func ShellLinesWorkshops(d ShellData) []string {
	var out []string
	for _, ws := range d.Workshops {
		age := "-"
		if ws.Units > 0 && ws.Oldest > 0 {
			age = HumanAge(ws.Oldest)
		}
		out = append(out, fmt.Sprintf("%-9s %3d  %s", ws.Name, ws.Units, age))
	}
	return out
}

// ShellLinesUnits is the Units pane: "%-24s %-10s %s" per unit (task cut to 24, stage, and the
// run state or else the model), or "no units in flight" when there are none.
func ShellLinesUnits(d ShellData) []string {
	if len(d.Units) == 0 {
		return []string{"no units in flight"}
	}
	var out []string
	for _, u := range d.Units {
		state := u.RunState
		if state == "" {
			state = u.Model
		}
		out = append(out, fmt.Sprintf("%-24s %-10s %s", cutRunes(u.Task, 24), u.Stage, state))
	}
	return out
}

// ShellLinesLog is the Log pane: the ledger lines, then a "needs you" line for the first
// stopped unit when there is one.
func ShellLinesLog(d ShellData) []string {
	out := append([]string{}, d.Log...)
	if len(d.Needs) > 0 {
		n := d.Needs[0]
		out = append(out, fmt.Sprintf("needs you: %s is %s · y act · n skip · o open", n.Task, n.State))
	}
	return out
}

// ShellLinesBrowser is the Browser pane: the browser actions, or a hint when there are none.
func ShellLinesBrowser(d ShellData) []string {
	if len(d.Browser) == 0 {
		return []string{"no browser actions yet · flywheel browser open <url> --task <id>"}
	}
	return d.Browser
}

// ShellLinesDesktop is the Desktop pane: the desktop actions, or a hint when there are none.
func ShellLinesDesktop(d ShellData) []string {
	if len(d.Desktop) == 0 {
		return []string{"no desktop actions yet · flywheel desktop windows --task <id>"}
	}
	return d.Desktop
}
