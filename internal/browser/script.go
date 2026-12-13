package browser

import (
	"fmt"
	"strings"
)

// Step is one browser action: a verb and its arguments, as one line of a
// `flywheel browser run` script or one `flywheel browser <verb>` command.
type Step struct {
	Verb string   // open, snapshot, click, type, eval, screenshot
	Args []string // open <url>; click <ref>; type <ref> <text>; eval <js>; screenshot <file>
}

// Verbs are the steps a script may use, with the arguments each takes.
var Verbs = map[string]string{
	"open":       "<url>",
	"snapshot":   "",
	"click":      "<ref>",
	"type":       "<ref> <text>",
	"eval":       "<js>",
	"screenshot": "<file>",
}

// String is the step as a script line.
func (s Step) String() string {
	return strings.TrimSpace(s.Verb + " " + strings.Join(s.Args, " "))
}

// ParseStep reads one script line: the verb, then its arguments. type keeps
// the rest of the line after the ref as the text, and eval the rest of the
// line as the script, both verbatim. Blank lines and lines starting with #
// are no step (ok false).
func ParseStep(line string) (s Step, ok bool, err error) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return Step{}, false, nil
	}
	verb, rest, _ := strings.Cut(line, " ")
	rest = strings.TrimSpace(rest)
	if _, known := Verbs[verb]; !known {
		return Step{}, false, fmt.Errorf("unknown step %q: want one of open, snapshot, click, type, eval, screenshot", verb)
	}
	s = Step{Verb: verb}
	switch verb {
	case "snapshot":
		if rest != "" {
			return Step{}, false, fmt.Errorf("snapshot takes no argument, got %q", rest)
		}
	case "type":
		ref, text, found := strings.Cut(rest, " ")
		if !found || ref == "" {
			return Step{}, false, fmt.Errorf("type needs <ref> <text>, got %q", rest)
		}
		s.Args = []string{ref, text}
	default:
		if rest == "" {
			return Step{}, false, fmt.Errorf("%s needs %s", verb, Verbs[verb])
		}
		s.Args = []string{rest}
	}
	return s, true, nil
}

// Do runs one step and returns what it prints: the snapshot's lines, the
// eval's JSON result, or a one-line confirmation.
func (b *Browser) Do(s Step) (string, error) {
	switch s.Verb {
	case "open":
		if err := b.Open(s.Args[0]); err != nil {
			return "", err
		}
		return "opened " + s.Args[0], nil
	case "snapshot":
		nodes, err := b.Snapshot()
		if err != nil {
			return "", err
		}
		return strings.TrimRight(FormatSnapshot(nodes), "\n"), nil
	case "click":
		if err := b.Click(s.Args[0]); err != nil {
			return "", err
		}
		return "clicked " + s.Args[0], nil
	case "type":
		if err := b.Type(s.Args[0], s.Args[1]); err != nil {
			return "", err
		}
		return fmt.Sprintf("typed %d characters into %s", len([]rune(s.Args[1])), s.Args[0]), nil
	case "eval":
		return b.Eval(s.Args[0])
	case "screenshot":
		if err := b.Screenshot(s.Args[0]); err != nil {
			return "", err
		}
		return "wrote " + s.Args[0], nil
	}
	return "", fmt.Errorf("unknown step %q", s.Verb)
}
