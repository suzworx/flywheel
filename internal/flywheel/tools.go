package flywheel

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ToolsGranted is the tools a brief's header grants on its `tools:` lines (comma
// or space separated, lower-cased, repeated lines accumulate): ["browser"],
// ["browser","desktop"]. Header lines are the lines before the first blank line
// followed by a '#' heading, as in ParseBriefHeaderBytes; use cutKey from
// brief.go.
func ToolsGranted(brief []byte) []string {
	var granted []string
	for _, line := range toolHeaderLines(brief) {
		key, val, ok := cutKey(line)
		if !ok || key != "tools" {
			continue
		}
		for _, name := range strings.FieldsFunc(strings.ToLower(val), isToolSeparator) {
			if !slices.Contains(granted, name) {
				granted = append(granted, name)
			}
		}
	}
	return granted
}

// isToolSeparator reports whether r separates the names on a tools: line.
func isToolSeparator(r rune) bool {
	return r == ',' || r == ' ' || r == '\t'
}

// toolHeaderLines returns the header lines of a brief's bytes, read as
// ParseBriefHeaderBytes reads them: up to the first blank line a '#' heading
// follows, within its first 40 lines. Indented continuation lines carry no key
// and are dropped.
func toolHeaderLines(brief []byte) []string {
	raw := strings.Split(string(brief), "\n")
	var lines []string
	for i := 0; i < len(raw) && i < 40; i++ {
		line := strings.TrimSuffix(raw[i], "\r")
		if strings.TrimSpace(line) == "" {
			if j := i + 1; j < len(raw) && strings.HasPrefix(strings.TrimSpace(raw[j]), "#") {
				break
			}
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

// ToolGrant returns nil when task's brief grants tool. Otherwise it returns an
// error the caller reports with exit 6: no such task ("unit %q is not planned in
// this ledger"), no brief, an unreadable brief, or a brief without the grant. A
// relative brief path is relative to dir.
func ToolGrant(dir, task, tool string) error {
	evs, err := ReadEvents(dir)
	if err != nil {
		return fmt.Errorf("read the ledger in %s: %w", dir, err)
	}
	planned, brief := false, ""
	for _, ts := range Derive(evs).Tasks {
		if ts.ID == task {
			planned, brief = true, ts.Brief
		}
	}
	if !planned {
		return fmt.Errorf("unit %q is not planned in this ledger", task)
	}
	if brief == "" {
		return fmt.Errorf("unit %q has no brief to read its tools from", task)
	}
	path := brief
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read unit %q's brief %s: %w", task, path, err)
	}
	if !slices.Contains(ToolsGranted(b), tool) {
		return fmt.Errorf("unit %q's brief has no `tools: %s` line; add one to the brief header and re-plan to let it drive the %s", task, tool, tool)
	}
	return nil
}

// RecordTool appends one browser or desktop event: Kind tool, Task, Session,
// Note step, RC 0 when err is nil else 1, Reason err's first line.
func RecordTool(dir, tool, task, session, step string, err error) error {
	return RecordToolRC(dir, tool, task, session, step, 1, err)
}

// RecordToolRC is RecordTool with the failure's rc given: RC 0 when err is nil
// whatever rc is, else rc (6 for a rule refusal), Reason err's first line.
func RecordToolRC(dir, tool, task, session, step string, rc int, err error) error {
	e := Event{Task: task, Kind: tool, Session: session, Note: step}
	if err == nil {
		rc = 0
	} else {
		e.Reason, _, _ = strings.Cut(err.Error(), "\n")
	}
	e.RC = &rc
	if aerr := AppendEvent(dir, e); aerr != nil {
		return fmt.Errorf("record the %s step in %s: %w", tool, dir, aerr)
	}
	return nil
}
