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
