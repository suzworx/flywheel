package flywheel

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Workshop is one stage of the value stream (docs/design/workshops.md): a
// time budget, the exit checks that end it, and who drafts and who decides.
type Workshop struct {
	Name    string   `json:"name"`              // ^[a-z0-9][a-z0-9-]*$, unique
	Budget  string   `json:"budget,omitempty"`  // a Go duration ("2m", "90s"), > 0 when set
	Exit    []string `json:"exit,omitempty"`    // exit check shell commands, none empty
	Drafts  string   `json:"drafts,omitempty"`  // the drafting role (cheap), free text
	Decides string   `json:"decides,omitempty"` // the deciding role (lead, owner), free text
	WIP     int      `json:"wip,omitempty"`     // items at once, 0 = unlimited, >= 0
}

// BudgetDuration is the workshop's time budget, 0 when unset or invalid.
func (w Workshop) BudgetDuration() time.Duration {
	d, err := time.ParseDuration(w.Budget)
	if err != nil || d <= 0 {
		return 0
	}
	return d
}

// WorkshopNamed returns the configured workshop with the exact name.
func (c Config) WorkshopNamed(name string) (Workshop, bool) {
	for _, w := range c.Workshops {
		if w.Name == name {
			return w, true
		}
	}
	return Workshop{}, false
}

// WorkshopNames returns the configured workshop names in config order.
func (c Config) WorkshopNames() []string {
	names := make([]string, 0, len(c.Workshops))
	for _, w := range c.Workshops {
		names = append(names, w.Name)
	}
	return names
}

// workshopProblems reports every invalid workshops[] entry, one problem each,
// prefixed with its index. An empty workshops section is valid.
func (c Config) workshopProblems() []string {
	var problems []string
	seen := make(map[string]bool)
	for i, w := range c.Workshops {
		where := fmt.Sprintf("workshops[%d]: ", i)
		switch {
		case w.Name == "":
			problems = append(problems, where+"name must not be empty")
		case !workerNameRe.MatchString(w.Name):
			problems = append(problems, fmt.Sprintf("%sname %q must match ^[a-z0-9][a-z0-9-]*$", where, w.Name))
		case seen[w.Name]:
			problems = append(problems, fmt.Sprintf("%sduplicate name %q", where, w.Name))
		}
		seen[w.Name] = true
		if w.Budget != "" {
			d, err := time.ParseDuration(w.Budget)
			switch {
			case err != nil:
				problems = append(problems, fmt.Sprintf("%sbudget %q is not a duration: %v", where, w.Budget, err))
			case d <= 0:
				problems = append(problems, fmt.Sprintf("%sbudget %q must be > 0", where, w.Budget))
			}
		}
		if w.WIP < 0 {
			problems = append(problems, fmt.Sprintf("%swip %d must be >= 0", where, w.WIP))
		}
		for j, e := range w.Exit {
			if strings.TrimSpace(e) == "" {
				problems = append(problems, fmt.Sprintf("%sexit[%d] must not be empty", where, j))
			}
		}
	}
	return problems
}

// workshopHeaderProblems checks a brief's workshop: line: an empty
// line is a problem, and so is a workshop (the parsed, lower-cased value) that
// names none of the configured names. With no workshops configured a set
// workshop is never a problem.
func workshopHeaderProblems(workshop string, empty bool, names []string) []string {
	var problems []string
	switch {
	case empty && len(names) > 0:
		problems = append(problems, fmt.Sprintf("workshop: line is empty; use one of: %s", strings.Join(names, ", ")))
	case empty:
		problems = append(problems, "workshop: line is empty; name the workshop or drop the line")
	}
	if workshop != "" && len(names) > 0 && !slices.Contains(names, workshop) {
		problems = append(problems, fmt.Sprintf("workshop %q is not one of: %s", workshop, strings.Join(names, ", ")))
	}
	return problems
}

// ItemWorkshop is the workshop item is in: the To of its latest transferred
// event in ledger order, "" when no transfer has moved it yet.
func ItemWorkshop(events []Event, item string) string {
	at := ""
	for _, e := range events {
		if e.Kind == "transferred" && e.Task == item {
			at = e.To
		}
	}
	return at
}

// CheckWorkshopEvent refuses a workshop event the configuration or the rules
// forbid, and is nil for every other kind. When workshops are configured,
// every non-empty From, To and Workshop must name one of them. A transfer
// (rule WS1) must leave from the workshop its item is in; an item with no
// transfer yet may leave from any From.
func CheckWorkshopEvent(cfg Config, events []Event, e Event) error {
	switch e.Kind {
	case "transferred", "skipped", "escape":
	default:
		return nil
	}
	names := cfg.WorkshopNames()
	if len(names) > 0 {
		for _, name := range []string{e.From, e.To, e.Workshop} {
			if name != "" && !slices.Contains(names, name) {
				return fmt.Errorf("workshop %q is not configured (workshops: %s)", name, strings.Join(names, ", "))
			}
		}
	}
	if e.Kind == "transferred" {
		if at := ItemWorkshop(events, e.Task); at != "" && at != e.From {
			return &RuleRefusal{Rule: "transfer", Fix: fmt.Sprintf("%s is in workshop %s, not %q; transfer it with --from %s", e.Task, at, e.From, at)}
		}
	}
	return nil
}

// AppendWorkshopEvent appends one transferred, skipped or escape event after
// CheckWorkshopEvent against the configuration and the log, under the dispatch
// lock so two transfers of one item cannot both pass the check. `flywheel log`
// and --json both append through it, so they refuse the same things.
func AppendWorkshopEvent(dir string, e Event) error {
	release, err := acquireRepoLock(dir, "dispatch.lock", defaultRepoLockTimings())
	if err != nil {
		return err
	}
	defer release()
	cfg, _, err := LoadConfig(dir)
	if err != nil {
		return fmt.Errorf("load config in %s: %w", dir, err)
	}
	events, err := ReadEvents(dir)
	if err != nil {
		return fmt.Errorf("read events in %s: %w", dir, err)
	}
	if err := CheckWorkshopEvent(cfg, events, e); err != nil {
		return err
	}
	return AppendEvent(dir, e)
}

// FloorWorkshop is one configured workshop on the floor.
type FloorWorkshop struct {
	Name    string
	Budget  string   // the configured budget, "" when none
	WIP     int      // configured limit, 0 = unlimited
	Items   []string // items whose current workshop (ItemWorkshop) is Name, sorted
	Units   int      // floor units in flight whose planned header names Name
	Skipped int      // skipped events naming Name
	Escapes int      // escape events naming Name
	Over    bool     // WIP > 0 && len(Items) > WIP
}

// buildWorkshops returns one FloorWorkshop per configured workshop, in config
// order, or nil when none is configured. Items are the distinct tasks of the
// transferred events, each placed at its current workshop; a unit counts at the
// workshop its latest planned or amended header names, unless it has landed or
// been withdrawn or rejected (the terminal stages of stageOf).
func buildWorkshops(cfg Config, events []Event, units []Unit) []FloorWorkshop {
	if len(cfg.Workshops) == 0 {
		return nil
	}
	out := make([]FloorWorkshop, 0, len(cfg.Workshops))
	idx := map[string]int{}
	for _, w := range cfg.Workshops {
		idx[w.Name] = len(out)
		out = append(out, FloorWorkshop{Name: w.Name, Budget: w.Budget, WIP: w.WIP})
	}
	header := map[string]string{}
	seen := map[string]bool{}
	for _, e := range events {
		switch {
		case e.Kind == "transferred" && !seen[e.Task]:
			seen[e.Task] = true
			if i, ok := idx[ItemWorkshop(events, e.Task)]; ok {
				out[i].Items = append(out[i].Items, e.Task)
			}
		case e.Kind == "skipped":
			if i, ok := idx[e.Workshop]; ok {
				out[i].Skipped++
			}
		case e.Kind == "escape":
			if i, ok := idx[e.Workshop]; ok {
				out[i].Escapes++
			}
		}
		if (e.Kind == "planned" || e.Kind == "amended") && e.Header != nil {
			header[e.Task] = e.Header.Workshop
		}
	}
	for _, u := range units {
		if u.Stage == "landed" || u.Stage == "withdrawn" || u.Stage == "rejected" {
			continue
		}
		if i, ok := idx[header[u.Task]]; ok {
			out[i].Units++
		}
	}
	for i := range out {
		slices.Sort(out[i].Items)
		out[i].Over = out[i].WIP > 0 && len(out[i].Items) > out[i].WIP
	}
	return out
}
