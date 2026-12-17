package browser

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// ErrRefused marks a step a rule refused, such as typing into a secret field.
// A refused step exits 6; never retry it.
var ErrRefused = errors.New("refused")

// secretFieldError is Type's refusal for ref, a password, one-time-code or card
// field; it wraps ErrRefused.
func secretFieldError(ref string) error {
	return fmt.Errorf("type into %s: %w, it is a password field (flywheel never types passwords)", ref, ErrRefused)
}

// Node is one line of a snapshot: an accessibility node the page exposes,
// with the ref that click and type take.
type Node struct {
	Ref   string `json:"ref,omitempty"` // e1, e2, ... in document order; "" for a node with no DOM node
	Role  string `json:"role"`
	Name  string `json:"name,omitempty"`
	Value string `json:"value,omitempty"`
	Depth int    `json:"depth"`
}

// axNode is one node of Accessibility.getFullAXTree.
type axNode struct {
	NodeID           string   `json:"nodeId"`
	Ignored          bool     `json:"ignored"`
	Role             *axValue `json:"role"`
	Name             *axValue `json:"name"`
	Value            *axValue `json:"value"`
	ChildIDs         []string `json:"childIds"`
	ParentID         string   `json:"parentId"`
	BackendDOMNodeID int64    `json:"backendDOMNodeId"`
}

type axValue struct {
	Value json.RawMessage `json:"value"`
}

func (v *axValue) text() string {
	if v == nil || len(v.Value) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(v.Value, &s) == nil {
		return s
	}
	return string(v.Value)
}

// skipRoles are structure without meaning to a reader; their children are
// kept, one level up.
var skipRoles = map[string]bool{"none": true, "generic": true, "InlineTextBox": true, "LineBreak": true}

// Snapshot reads the page's accessibility tree (Accessibility.getFullAXTree).
// The first snapshot of a page numbers its nodes e1, e2, ... in document
// order, so the same page in the same state numbers the same way in a fresh
// browser and a ref from one command still names the same element in the
// next. Later snapshots of the same page keep every ref already given and
// number new nodes after the highest, so typing into a field (which adds
// text nodes) never moves the refs of the elements after it.
func (b *Browser) Snapshot() ([]Node, error) {
	var tree struct {
		Nodes []axNode `json:"nodes"`
	}
	if err := b.call("Accessibility.getFullAXTree", nil, &tree); err != nil {
		return nil, fmt.Errorf("snapshot: %w", err)
	}
	if b.refs == nil {
		b.refs = map[string]int64{}
	}
	return flatten(tree.Nodes, b.refs), nil
}

// flatten walks the tree from its root depth first and returns the nodes a
// reader sees. refs maps each ref already given to its backend DOM node; a
// node without one gets the next number, added to refs.
func flatten(all []axNode, refs map[string]int64) []Node {
	byID := map[string]*axNode{}
	for i := range all {
		byID[all[i].NodeID] = &all[i]
	}
	byNode := map[int64]string{}
	for r, id := range refs {
		byNode[id] = r
	}
	var out []Node
	var walk func(n *axNode, depth int)
	walk = func(n *axNode, depth int) {
		role := n.Role.text()
		name := strings.TrimSpace(n.Name.text())
		keep := !n.Ignored && !(skipRoles[role] && name == "") && role != "InlineTextBox"
		if role == "StaticText" && name == "" {
			keep = false
		}
		next := depth
		if keep {
			nd := Node{Role: role, Name: name, Value: n.Value.text(), Depth: depth}
			if id := n.BackendDOMNodeID; id != 0 {
				if r, ok := byNode[id]; ok {
					nd.Ref = r
				} else {
					nd.Ref = fmt.Sprintf("e%d", len(refs)+1)
					refs[nd.Ref], byNode[id] = id, nd.Ref
				}
			}
			out = append(out, nd)
			next = depth + 1
		}
		for _, id := range n.ChildIDs {
			if c, ok := byID[id]; ok {
				walk(c, next)
			}
		}
	}
	for i := range all {
		if all[i].ParentID == "" {
			walk(&all[i], 0)
			break
		}
	}
	return out
}

// FormatSnapshot prints nodes one per line, indented by depth:
// `- button "Save" [ref=e7]`.
func FormatSnapshot(nodes []Node) string {
	var sb strings.Builder
	for _, n := range nodes {
		sb.WriteString(strings.Repeat("  ", n.Depth))
		sb.WriteString("- ")
		sb.WriteString(n.Role)
		if n.Name != "" {
			fmt.Fprintf(&sb, " %q", n.Name)
		}
		if n.Value != "" {
			fmt.Fprintf(&sb, " value=%q", n.Value)
		}
		if n.Ref != "" {
			fmt.Fprintf(&sb, " [ref=%s]", n.Ref)
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

// node is the backend DOM node ref names, snapshotting first when no
// snapshot was taken on this page yet.
func (b *Browser) node(ref string) (int64, error) {
	if b.refs == nil {
		if _, err := b.Snapshot(); err != nil {
			return 0, err
		}
	}
	id, ok := b.refs[ref]
	if !ok {
		return 0, fmt.Errorf("no element %s in the page's snapshot; run snapshot to see the refs", ref)
	}
	return id, nil
}

// Click scrolls ref's element into view and clicks its centre with the
// left mouse button.
func (b *Browser) Click(ref string) error {
	id, err := b.node(ref)
	if err != nil {
		return err
	}
	_ = b.call("DOM.scrollIntoViewIfNeeded", map[string]any{"backendNodeId": id}, nil)
	var box struct {
		Model struct {
			Content []float64 `json:"content"`
		} `json:"model"`
	}
	if err := b.call("DOM.getBoxModel", map[string]any{"backendNodeId": id}, &box); err != nil {
		return fmt.Errorf("click %s: %w", ref, err)
	}
	q := box.Model.Content
	if len(q) < 8 {
		return fmt.Errorf("click %s: the element has no box", ref)
	}
	x, y := (q[0]+q[2]+q[4]+q[6])/4, (q[1]+q[3]+q[5]+q[7])/4
	for _, t := range []string{"mouseMoved", "mousePressed", "mouseReleased"} {
		p := map[string]any{"type": t, "x": x, "y": y}
		if t != "mouseMoved" {
			p["button"], p["clickCount"] = "left", 1
		}
		if err := b.call("Input.dispatchMouseEvent", p, nil); err != nil {
			return fmt.Errorf("click %s: %w", ref, err)
		}
	}
	return nil
}

// Type focuses ref's element and inserts text. It refuses a password field:
// flywheel never types a password.
func (b *Browser) Type(ref, text string) error {
	id, err := b.node(ref)
	if err != nil {
		return err
	}
	var d struct {
		Node struct {
			NodeName   string   `json:"nodeName"`
			Attributes []string `json:"attributes"`
		} `json:"node"`
	}
	if err := b.call("DOM.describeNode", map[string]any{"backendNodeId": id}, &d); err != nil {
		return fmt.Errorf("type into %s: %w", ref, err)
	}
	if IsSecretField(d.Node.Attributes) {
		return secretFieldError(ref)
	}
	if err := b.call("DOM.focus", map[string]any{"backendNodeId": id}, nil); err != nil {
		return fmt.Errorf("type into %s: %w", ref, err)
	}
	if err := b.call("Input.insertText", map[string]any{"text": text}, nil); err != nil {
		return fmt.Errorf("type into %s: %w", ref, err)
	}
	return nil
}

// IsSecretField reports whether a DOM node's attributes (name, value pairs)
// mark a password or one-time-code field.
func IsSecretField(attrs []string) bool {
	for i := 0; i+1 < len(attrs); i += 2 {
		k, v := strings.ToLower(attrs[i]), strings.ToLower(attrs[i+1])
		switch {
		case k == "type" && v == "password":
			return true
		case k == "autocomplete" && (strings.Contains(v, "password") || strings.Contains(v, "one-time-code") || strings.HasPrefix(v, "cc-")):
			return true
		}
	}
	return false
}

// Screenshot writes a PNG of the page's viewport to path.
func (b *Browser) Screenshot(path string) error {
	var r struct {
		Data string `json:"data"`
	}
	if err := b.call("Page.captureScreenshot", map[string]any{"format": "png"}, &r); err != nil {
		return fmt.Errorf("screenshot: %w", err)
	}
	png, err := base64.StdEncoding.DecodeString(r.Data)
	if err != nil {
		return fmt.Errorf("screenshot: decode: %w", err)
	}
	if err := os.WriteFile(path, png, 0o644); err != nil {
		return fmt.Errorf("screenshot: write %s: %w", path, err)
	}
	return nil
}
