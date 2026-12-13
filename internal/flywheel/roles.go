package flywheel

import (
	"fmt"
	"sort"
	"strings"
)

// DefaultExpensiveModels are the model-id substrings that mark a model
// expensive when config.expensive_models is unset (F6).
var DefaultExpensiveModels = []string{"opus", "fable"}

// rolesProblems reports each roles entry whose role name is malformed or whose
// worker is not in workers[], and each blank expensive_models entry, in
// sorted role order.
func (c Config) rolesProblems() []string {
	var problems []string
	roles := make([]string, 0, len(c.Roles))
	for role := range c.Roles {
		roles = append(roles, role)
	}
	sort.Strings(roles)
	for _, role := range roles {
		if !workerNameRe.MatchString(role) {
			problems = append(problems, fmt.Sprintf("roles: role %q must match ^[a-z0-9][a-z0-9-]*$", role))
		}
		worker := c.Roles[role]
		if worker == "" {
			problems = append(problems, fmt.Sprintf("roles.%s: worker must not be empty", role))
		} else if _, ok := c.Worker(worker); !ok {
			problems = append(problems, fmt.Sprintf("roles.%s: worker %q is not in workers[]", role, worker))
		}
	}
	for i, e := range c.ExpensiveModels {
		if strings.TrimSpace(e) == "" {
			problems = append(problems, fmt.Sprintf("expensive_models[%d]: must not be empty", i))
		}
	}
	return problems
}

// RoleWorker returns the worker that roles maps role to, false when the role
// is unset or its worker is missing.
func (c Config) RoleWorker(role string) (Worker, bool) {
	name, ok := c.Roles[role]
	if !ok {
		return Worker{}, false
	}
	return c.Worker(name)
}

// ExpensiveModel reports whether model is expensive: its lowercased id contains
// a lowercased expensive_models entry, DefaultExpensiveModels when unset.
func (c Config) ExpensiveModel(model string) bool {
	expensive := c.ExpensiveModels
	if expensive == nil {
		expensive = DefaultExpensiveModels
	}
	id := strings.ToLower(model)
	for _, e := range expensive {
		if e = strings.ToLower(strings.TrimSpace(e)); e != "" && strings.Contains(id, e) {
			return true
		}
	}
	return false
}

// UnitRole is the factory role a unit of this kind runs as: "test" for a test
// unit, else "build".
func UnitRole(kind string) string {
	if kind == "test" {
		return "test"
	}
	return "build"
}

// UnitWorker returns the worker a unit runs on when flywheel run gets no
// --worker, and where it came from: the brief's worker: line, else its product
// line's worker, else the worker of its role (roles.test falls back to
// roles.build when unset), else the default worker.
func (c Config) UnitWorker(h BriefHeader) (w Worker, source string, err error) {
	if h.Worker != "" {
		named, found := c.Worker(h.Worker)
		if !found {
			return Worker{}, "", fmt.Errorf("brief names worker %q, which is not in workers[]", h.Worker)
		}
		return named, "worker: " + h.Worker, nil
	}
	line, ok, err := c.LineFor(h)
	if err != nil {
		return Worker{}, "", fmt.Errorf("unit worker: %w", err)
	}
	if ok {
		w, found := c.Worker(line.Worker)
		if !found {
			return Worker{}, "", fmt.Errorf("line %q references worker %q, which is not in workers[]", line.Name, line.Worker)
		}
		return w, "line " + line.Name, nil
	}
	role := UnitRole(h.Kind)
	if _, set := c.Roles["test"]; role == "test" && !set {
		role = "build"
	}
	if w, found := c.RoleWorker(role); found {
		return w, "roles." + role, nil
	}
	return c.DefaultWorker(), "default worker", nil
}

// modelPolicyProblem is the model-policy refusal for a build or test unit that
// would run on an expensive model: "" when the policy is off (neither roles.build
// nor roles.test is set, so it is opt-in), when the brief has an exception:, when
// UnitWorker fails (other checks report that) or when the worker's model is cheap.
func (c Config) modelPolicyProblem(h BriefHeader) string {
	_, hasBuild := c.Roles["build"]
	_, hasTest := c.Roles["test"]
	if (!hasBuild && !hasTest) || h.Exception != "" {
		return ""
	}
	w, source, err := c.UnitWorker(h)
	if err != nil || !c.ExpensiveModel(w.Model) {
		return ""
	}
	role := UnitRole(h.Kind)
	if _, set := c.Roles["test"]; role == "test" && !set {
		role = "build"
	}
	return fmt.Sprintf("model policy: a %s unit runs on worker %s (model %s, from %s), an expensive model; staff it from roles.%s or a cheap worker, or add exception: <reason>", role, w.Name, w.Model, source, role)
}
