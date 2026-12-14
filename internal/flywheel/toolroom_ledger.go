package flywheel

import (
	"fmt"
	"path/filepath"
)

// ToolPathKey is the Path every tool_* event records for the tree at path: the
// slash-separated path relative to dir when path is dir or inside it, else the
// absolute path with forward slashes. One tree has one key, whichever way it
// was named on the command line.
func ToolPathKey(dir, path string) (string, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("toolroom key for %s: %w", path, err)
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("toolroom key for %s: %w", path, err)
	}
	if rel, err := filepath.Rel(absDir, absPath); err == nil && filepath.IsLocal(rel) {
		return filepath.ToSlash(rel), nil
	}
	return filepath.ToSlash(absPath), nil
}

// RecordToolScan appends a tool_scanned event for the tree at path, whose tree
// hash is sha, to the ledger in dir. Vet records every tree it reads this way,
// so approve can refuse a tree that was never vetted or changed since. session
// (optional) is the session that read the report or authored the tree; approve
// refuses it as the reviewer (R2).
func RecordToolScan(dir, path, sha, session string) error {
	key, err := ToolPathKey(dir, path)
	if err != nil {
		return err
	}
	if err := AppendEvent(dir, Event{Kind: "tool_scanned", Path: key, SHA256: sha, Session: session}); err != nil {
		return fmt.Errorf("record scan of %s: %w", path, err)
	}
	return nil
}

// LatestToolEvent returns the last event of kind whose Path is key.
func LatestToolEvent(events []Event, kind, key string) (Event, bool) {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == kind && events[i].Path == key {
			return events[i], true
		}
	}
	return Event{}, false
}

// ToolApproveOptions is one reviewer's verdict on the tree at Path: Verdict is
// approve or reject, Session the reviewer's session and Note why.
type ToolApproveOptions struct {
	Path    string
	Verdict string
	Session string
	Note    string
	// SameSessionReason, when set, lets Session approve a tree it scanned or
	// authored (R2); it is recorded on the tool_vetted event as Reason.
	SameSessionReason string
}

// ToolApprove records the reviewer's verdict on the tree at o.Path, bound to
// the exact bytes reviewed: the tree must still hash to the sha its latest
// tool_scanned recorded, else the verdict is refused (R1). A reject verdict is
// recorded under the same checks. It returns the recorded tree hash.
func ToolApprove(dir string, o ToolApproveOptions) (string, error) {
	if o.Verdict != "approve" && o.Verdict != "reject" {
		return "", fmt.Errorf("toolroom approve %s: verdict %q is not approve or reject", o.Path, o.Verdict)
	}
	if o.Session == "" {
		return "", fmt.Errorf("toolroom approve %s: a session is required", o.Path)
	}
	if o.Note == "" {
		return "", fmt.Errorf("toolroom approve %s: a note is required", o.Path)
	}
	sha, err := TreeHash(o.Path)
	if err != nil {
		return "", fmt.Errorf("toolroom approve %s: %w", o.Path, err)
	}
	key, err := ToolPathKey(dir, o.Path)
	if err != nil {
		return "", err
	}
	events, err := ReadEvents(dir)
	if err != nil {
		return "", fmt.Errorf("toolroom approve %s: %w", o.Path, err)
	}
	scan, ok := LatestToolEvent(events, "tool_scanned", key)
	if !ok {
		return "", &RuleRefusal{Rule: "tool-not-vetted", Fix: fmt.Sprintf(
			"no toolroom vet of %s is recorded; run flywheel toolroom vet %s and read its report first", key, o.Path)}
	}
	if scan.SHA256 != sha {
		return "", &RuleRefusal{Rule: "tool-changed-since-vet", Fix: fmt.Sprintf(
			"%s hashes %s now but was vetted at %s; run flywheel toolroom vet %s again and review the new report",
			key, toolShort(sha), toolShort(scan.SHA256), o.Path)}
	}
	// R2: a session that scanned or authored the tree (any tool_scanned for the
	// key, not only the latest) is not independent and may approve only with a reason.
	for _, ev := range events {
		if ev.Kind == "tool_scanned" && ev.Path == key && ev.Session == o.Session && o.SameSessionReason == "" {
			return "", &RuleRefusal{Rule: "tool-reviewer-not-independent", Fix: fmt.Sprintf(
				"session %s vetted %s; approve it from another session, or pass --same-session-reason TEXT to record why one session may",
				o.Session, key)}
		}
	}
	ev := Event{Kind: "tool_vetted", Path: key, SHA256: sha, Verdict: o.Verdict, Session: o.Session, Note: o.Note, Reason: o.SameSessionReason}
	if err := AppendEvent(dir, ev); err != nil {
		return "", fmt.Errorf("toolroom approve %s: %w", o.Path, err)
	}
	return sha, nil
}

// toolShort is the 12-character prefix of a tree hash, for a refusal's fix.
func toolShort(sha string) string {
	return sha[:min(12, len(sha))]
}
