package flywheel

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
)

// ToolInstalled is one install of a Tool room tree: Dest is the install dir (a
// slash path relative to the repository), SHA256 the tree hash recorded when it
// was installed and Current the tree hash of Dest now, "" when it is missing.
// Drift is set when Current differs from SHA256, which a missing dest is too.
type ToolInstalled struct {
	Dest    string `json:"dest"`
	SHA256  string `json:"sha256"`
	Current string `json:"current"`
	Drift   bool   `json:"drift"`
}

// ToolItem is one Tool room tree as the ledger knows it. Scanned is the latest
// tool_scanned hash; Verdict, Approved and Session come from the latest
// tool_vetted; Source is the tree's hash now, "" when it is missing. Changed is
// set when Source differs from Approved (or from Scanned, with no verdict).
// Installs holds the latest install per dest, sorted by dest, and State is
// installed, approved, rejected or vetted, in that order of precedence.
type ToolItem struct {
	Key      string          `json:"key"`
	Scanned  string          `json:"scanned"`
	Verdict  string          `json:"verdict"`
	Approved string          `json:"approved"`
	Session  string          `json:"session"`
	Source   string          `json:"source"`
	Changed  bool            `json:"changed"`
	Installs []ToolInstalled `json:"installs"`
	State    string          `json:"state"`
}

// ToolStatus reads the Tool room state recorded in the ledger of dir: one item
// per tree key on any tool_* event, sorted by key. A tree that is missing
// hashes as "" rather than failing; any other hash error is returned.
func ToolStatus(dir string) ([]ToolItem, error) {
	events, err := ReadEvents(dir)
	if err != nil {
		return nil, fmt.Errorf("toolroom status %s: %w", dir, err)
	}
	keys := map[string]bool{}
	for _, e := range events {
		if e.Kind == "tool_scanned" || e.Kind == "tool_vetted" || e.Kind == "tool_installed" {
			keys[e.Path] = true
		}
	}
	items := []ToolItem{}
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		item, err := toolItem(dir, key, events)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// toolItem builds the state of the tree key from the ledger's events.
func toolItem(dir, key string, events []Event) (ToolItem, error) {
	item := ToolItem{Key: key, Installs: []ToolInstalled{}}
	if scan, ok := LatestToolEvent(events, "tool_scanned", key); ok {
		item.Scanned = scan.SHA256
	}
	vet, hasVet := LatestToolEvent(events, "tool_vetted", key)
	if hasVet {
		item.Verdict, item.Approved, item.Session = vet.Verdict, vet.SHA256, vet.Session
	}
	src, err := toolTreeHash(toolSourcePath(dir, key))
	if err != nil {
		return ToolItem{}, err
	}
	item.Source = src
	base := item.Scanned
	if hasVet {
		base = item.Approved
	}
	item.Changed = src != "" && src != base

	latest := map[string]Event{}
	for _, e := range events {
		if e.Kind == "tool_installed" && e.Path == key && len(e.Paths) == 1 {
			latest[e.Paths[0]] = e
		}
	}
	for _, dest := range slices.Sorted(maps.Keys(latest)) {
		inst := latest[dest]
		cur, err := toolTreeHash(filepath.Join(dir, filepath.FromSlash(dest)))
		if err != nil {
			return ToolItem{}, err
		}
		item.Installs = append(item.Installs, ToolInstalled{
			Dest: dest, SHA256: inst.SHA256, Current: cur, Drift: cur != inst.SHA256,
		})
	}

	switch {
	case len(item.Installs) > 0:
		item.State = "installed"
	case item.Verdict == "approve":
		item.State = "approved"
	case item.Verdict == "reject":
		item.State = "rejected"
	default:
		item.State = "vetted"
	}
	return item, nil
}

// toolSourcePath is the tree a Tool room key names: the key joined to dir when
// it is relative, else the key itself.
func toolSourcePath(dir, key string) string {
	p := filepath.FromSlash(key)
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(dir, p)
}

// toolTreeHash is TreeHash of p, or "" when p does not exist.
func toolTreeHash(p string) (string, error) {
	sha, err := TreeHash(p)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("toolroom status %s: %w", p, err)
	}
	return sha, nil
}
