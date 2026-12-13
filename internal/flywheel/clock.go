package flywheel

import (
	"fmt"
	"sort"
	"strings"
	"text/tabwriter"
	"time"
)

// ClockEntry is one timed line of a goal's clock: a unit's span (Kind "unit")
// or a note on the goal's timeline (Kind "mark", Seconds 0).
type ClockEntry struct {
	Kind     string `json:"kind"`
	Task     string `json:"task,omitempty"`
	Workshop string `json:"workshop,omitempty"`
	Start    string `json:"start"`
	End      string `json:"end"`
	Seconds  int64  `json:"seconds"`
	Note     string `json:"note,omitempty"`
}

// ClockWorkshop is one workshop's wall time for a goal: the span from its
// earliest entry to its latest. Last is the unit whose end closed the span,
// "" when only a mark did.
type ClockWorkshop struct {
	Name    string `json:"name"`
	Start   string `json:"start"`
	End     string `json:"end"`
	Seconds int64  `json:"seconds"`
	Budget  int64  `json:"budget"`
	Over    bool   `json:"over"`
	Last    string `json:"last"`
}

// ClockReport is the wall time of a goal against its workshop budgets. Budget
// is the sum of the budgets of the workshops in the report.
type ClockReport struct {
	Goal      string          `json:"goal"`
	Start     string          `json:"start"`
	End       string          `json:"end"`
	Seconds   int64           `json:"seconds"`
	Budget    int64           `json:"budget"`
	Over      bool            `json:"over"`
	Entries   []ClockEntry    `json:"entries"`
	Workshops []ClockWorkshop `json:"workshops"`
}

// clockWorkshops are the factory's workshops, any of which a note may open
// with (`delivery: merged`), besides the configured ones.
var clockWorkshops = []string{"intake", "planning", "design", "test", "build", "qc", "delivery", "operate", "feedback", "marketing"}

// clockRow is an entry with the times and log position Clock sorts and
// tie-breaks on.
type clockRow struct {
	entry ClockEntry
	start time.Time
	end   time.Time
	unit  bool
	idx   int
}

// clockAcc accumulates one workshop's span and the unit that closed it.
type clockAcc struct {
	start   time.Time
	end     time.Time
	last    string
	lastEnd time.Time
	lastIdx int
	hasLast bool
}

// Clock computes a goal's wall time from the event log alone. Its units are
// the tasks planned under the goal plus the goal's required tasks; each unit
// spans its first to its last parseable event and belongs to the workshop of
// its latest brief header ("build" when none). Notes on the goal are marks,
// placed in the workshop their `<word>:` prefix names. Budgets come from the
// configured workshops; a workshop is over when its span exceeds its budget.
// Events written after the work do not count toward any span: retro,
// improvement and improvement_outcome events, and the workshop-over signal
// ClockSignals appends, so a later clock run does not stretch a unit to now.
func Clock(events []Event, goal string, budgets map[string]time.Duration) (ClockReport, error) {
	goalIdx := -1
	for i, e := range events {
		if e.Kind == "goal" && e.Goal != nil && e.Goal.ID == goal {
			goalIdx = i
		}
	}
	var units []string
	unitSet := map[string]bool{}
	add := func(task string) {
		if task != "" && !unitSet[task] {
			unitSet[task] = true
			units = append(units, task)
		}
	}
	for i, e := range events {
		if e.Kind == "planned" && e.GoalID == goal {
			add(e.Task)
		}
		if i == goalIdx {
			for _, task := range e.Goal.Required {
				add(task)
			}
		}
	}
	if len(units) == 0 && goalIdx < 0 {
		return ClockReport{}, fmt.Errorf("goal %q has no planned units and no goal event", goal)
	}

	unitWorkshop := map[string]string{}
	spans := map[string]*clockAcc{}
	for i, e := range events {
		if !unitSet[e.Task] || clockAfterTheFact(e) {
			continue
		}
		if (e.Kind == "planned" || e.Kind == "amended") && e.Header != nil {
			unitWorkshop[e.Task] = e.Header.Workshop
		}
		ts, err := time.Parse(time.RFC3339Nano, e.TS)
		if err != nil {
			continue
		}
		sp := spans[e.Task]
		if sp == nil {
			sp = &clockAcc{start: ts, end: ts, lastIdx: i}
			spans[e.Task] = sp
		}
		if ts.Before(sp.start) {
			sp.start = ts
		}
		if !ts.Before(sp.end) {
			sp.end = ts
			sp.lastIdx = i
		}
	}
	for _, task := range units {
		if unitWorkshop[task] == "" {
			unitWorkshop[task] = "build"
		}
	}

	known := map[string]bool{}
	for _, name := range clockWorkshops {
		known[name] = true
	}
	for name := range budgets {
		known[name] = true
	}
	for _, name := range unitWorkshop {
		known[name] = true
	}

	var rows []clockRow
	for _, task := range units {
		sp := spans[task]
		if sp == nil {
			continue
		}
		rows = append(rows, clockRow{
			entry: ClockEntry{Kind: "unit", Task: task, Workshop: unitWorkshop[task], Start: sp.start.Format(time.RFC3339Nano), End: sp.end.Format(time.RFC3339Nano), Seconds: clockSeconds(sp.start, sp.end)},
			start: sp.start,
			end:   sp.end,
			unit:  true,
			idx:   sp.lastIdx,
		})
	}
	for i, e := range events {
		if e.Kind != "note" || (e.GoalID != goal && !unitSet[e.Task]) {
			continue
		}
		ts, err := time.Parse(time.RFC3339Nano, e.TS)
		if err != nil {
			continue
		}
		ws := ""
		if word, _, ok := strings.Cut(e.Note, ":"); ok && known[word] {
			ws = word
		} else if unitSet[e.Task] {
			ws = unitWorkshop[e.Task]
		}
		rows = append(rows, clockRow{
			entry: ClockEntry{Kind: "mark", Task: e.Task, Workshop: ws, Start: ts.Format(time.RFC3339Nano), End: ts.Format(time.RFC3339Nano), Note: e.Note},
			start: ts,
			end:   ts,
			idx:   i,
		})
	}
	accs := map[string]*clockAcc{}
	for _, r := range rows {
		if r.entry.Workshop == "" {
			continue
		}
		a := accs[r.entry.Workshop]
		if a == nil {
			a = &clockAcc{start: r.start, end: r.end}
			accs[r.entry.Workshop] = a
		}
		if r.start.Before(a.start) {
			a.start = r.start
		}
		if r.end.After(a.end) {
			a.end = r.end
		}
		if r.unit && (!a.hasLast || r.end.After(a.lastEnd) || (r.end.Equal(a.lastEnd) && r.idx > a.lastIdx)) {
			a.last, a.lastEnd, a.lastIdx, a.hasLast = r.entry.Task, r.end, r.idx, true
		}
	}
	names := make([]string, 0, len(accs))
	for name := range accs {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		si, sj := accs[names[i]].start, accs[names[j]].start
		if !si.Equal(sj) {
			return si.Before(sj)
		}
		return names[i] < names[j]
	})

	sort.SliceStable(rows, func(i, j int) bool {
		ri, rj := rows[i], rows[j]
		if !ri.start.Equal(rj.start) {
			return ri.start.Before(rj.start)
		}
		if ri.unit != rj.unit {
			return ri.unit
		}
		return ri.entry.Task < rj.entry.Task
	})
	report := ClockReport{Goal: goal, Entries: make([]ClockEntry, 0, len(rows)), Workshops: make([]ClockWorkshop, 0, len(names))}
	for _, r := range rows {
		report.Entries = append(report.Entries, r.entry)
	}
	for _, name := range names {
		a := accs[name]
		budget := clockBudget(budgets[name])
		seconds := clockSeconds(a.start, a.end)
		report.Workshops = append(report.Workshops, ClockWorkshop{Name: name, Start: a.start.Format(time.RFC3339Nano), End: a.end.Format(time.RFC3339Nano), Seconds: seconds, Budget: budget, Over: budget > 0 && seconds > budget, Last: a.last})
		report.Budget += budget
	}
	if len(rows) > 0 {
		start, end := rows[0].start, rows[0].end
		for _, r := range rows[1:] {
			if r.end.After(end) {
				end = r.end
			}
		}
		report.Start = start.Format(time.RFC3339Nano)
		report.End = end.Format(time.RFC3339Nano)
		report.Seconds = clockSeconds(start, end)
	}
	report.Over = report.Budget > 0 && report.Seconds > report.Budget
	return report, nil
}

func clockSeconds(from, to time.Time) int64 {
	return int64(to.Sub(from) / time.Second)
}

func clockBudget(d time.Duration) int64 {
	if d <= 0 {
		return 0
	}
	return int64(d / time.Second)
}

// ClockDuration formats seconds as m:ss under an hour and h:mm:ss from one.
func ClockDuration(s int64) string {
	if s < 3600 {
		return fmt.Sprintf("%d:%02d", s/60, s%60)
	}
	return fmt.Sprintf("%d:%02d:%02d", s/3600, s%3600/60, s%60)
}

// Text renders the clock: one line per entry, offset from the report's start,
// then a table of each workshop and the total against its budget.
func (r ClockReport) Text() string {
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	for _, e := range r.Entries {
		workshop, task, last := e.Workshop, e.Task, ClockDuration(e.Seconds)
		if workshop == "" {
			workshop = "-"
		}
		if task == "" {
			task = "mark"
		}
		if e.Kind == "mark" {
			last = fmt.Sprintf("%q", e.Note)
		}
		fmt.Fprintf(tw, "+%s\t%s\t%s\t%s\n", ClockDuration(clockOffset(r.Start, e.Start)), workshop, task, last)
	}
	tw.Flush()
	b.WriteString("\n")
	tw = tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "workshop\ttotal\tbudget")
	for _, w := range r.Workshops {
		fmt.Fprintf(tw, "%s\t%s\t%s\n", w.Name, ClockDuration(w.Seconds), clockBudgetCell(w.Budget, w.Over))
	}
	fmt.Fprintf(tw, "total\t%s\t%s\n", ClockDuration(r.Seconds), clockBudgetCell(r.Budget, r.Over))
	tw.Flush()
	return b.String()
}

// clockOffset is the seconds from the report start to at; 0 when either time
// does not parse.
func clockOffset(from, at string) int64 {
	a, errA := time.Parse(time.RFC3339Nano, from)
	t, errT := time.Parse(time.RFC3339Nano, at)
	if errA != nil || errT != nil {
		return 0
	}
	return clockSeconds(a, t)
}

// clockBudgetCell is a budget column: "-" for none, " OVER" appended when over.
func clockBudgetCell(budget int64, over bool) string {
	cell := "-"
	if budget > 0 {
		cell = ClockDuration(budget)
	}
	if over {
		cell += " OVER"
	}
	return cell
}

// ClockSignals returns a workshop-over signal for each over-budget workshop of
// the report, on the unit that closed its span (the report's last unit when
// none did). A workshop this goal already signalled gets no second one.
func ClockSignals(events []Event, r ClockReport) []Event {
	lastTask := ""
	for i := len(r.Entries) - 1; i >= 0 && lastTask == ""; i-- {
		if r.Entries[i].Kind == "unit" {
			lastTask = r.Entries[i].Task
		}
	}
	var signals []Event
	for _, w := range r.Workshops {
		if !w.Over {
			continue
		}
		task := w.Last
		if task == "" {
			task = lastTask
		}
		prefix := fmt.Sprintf("goal %s: workshop %s ", r.Goal, w.Name)
		if task == "" || clockSignalled(events, prefix) {
			continue
		}
		signals = append(signals, Event{
			Task:   task,
			Kind:   "signal",
			Signal: "workshop-over",
			Note:   fmt.Sprintf("%s%s over budget %s", prefix, ClockDuration(w.Seconds), ClockDuration(w.Budget)),
		})
	}
	return signals
}

// clockAfterTheFact reports whether e is written after the work it records, so
// it never stretches a unit's span.
func clockAfterTheFact(e Event) bool {
	switch e.Kind {
	case "retro", "improvement", "improvement_outcome":
		return true
	case "signal":
		return e.Signal == "workshop-over"
	}
	return false
}

// clockSignalled reports whether events already hold a workshop-over signal
// whose note starts with prefix.
func clockSignalled(events []Event, prefix string) bool {
	for _, e := range events {
		if e.Kind == "signal" && e.Signal == "workshop-over" && strings.HasPrefix(e.Note, prefix) {
			return true
		}
	}
	return false
}
