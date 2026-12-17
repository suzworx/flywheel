package browser

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestBrowserSecretFieldRefused(t *testing.T) {
	t.Parallel()
	err := secretFieldError("e3")
	if !errors.Is(err, ErrRefused) {
		t.Errorf("secretFieldError = %v, want it to wrap ErrRefused", err)
	}
	if want := "type into e3: refused, it is a password field (flywheel never types passwords)"; err.Error() != want {
		t.Errorf("secretFieldError text = %q, want %q", err.Error(), want)
	}
}

func TestParseStep(t *testing.T) {
	t.Parallel()
	cases := []struct {
		line string
		want Step
		ok   bool
		err  bool
	}{
		{"", Step{}, false, false},
		{"# a comment", Step{}, false, false},
		{"open https://example.com", Step{"open", []string{"https://example.com"}}, true, false},
		{"snapshot", Step{"snapshot", nil}, true, false},
		{"snapshot x", Step{}, false, true},
		{"click e3", Step{"click", []string{"e3"}}, true, false},
		{"type e4 hello  world", Step{"type", []string{"e4", "hello  world"}}, true, false},
		{"type e4", Step{}, false, true},
		{"eval document.title + ' x'", Step{"eval", []string{"document.title + ' x'"}}, true, false},
		{"screenshot", Step{}, false, true},
		{"fly away", Step{}, false, true},
	}
	for _, c := range cases {
		got, ok, err := ParseStep(c.line)
		if (err != nil) != c.err || ok != c.ok || got.String() != c.want.String() {
			t.Errorf("ParseStep(%q) = %v %v %v, want %v %v err=%v", c.line, got, ok, err, c.want, c.ok, c.err)
		}
	}
}

func TestIsSecretField(t *testing.T) {
	t.Parallel()
	cases := []struct {
		attrs []string
		want  bool
	}{
		{[]string{"type", "text"}, false},
		{[]string{"type", "PASSWORD"}, true},
		{[]string{"name", "pw", "autocomplete", "current-password"}, true},
		{[]string{"autocomplete", "one-time-code"}, true},
		{[]string{"autocomplete", "cc-number"}, true},
		{[]string{"autocomplete", "email"}, false},
	}
	for _, c := range cases {
		if got := IsSecretField(c.attrs); got != c.want {
			t.Errorf("IsSecretField(%v) = %v, want %v", c.attrs, got, c.want)
		}
	}
}

func TestFlatten(t *testing.T) {
	t.Parallel()
	raw := `[
	 {"nodeId":"1","role":{"value":"RootWebArea"},"name":{"value":"Demo"},"childIds":["2"],"backendDOMNodeId":1},
	 {"nodeId":"2","parentId":"1","role":{"value":"generic"},"childIds":["3","4","6"],"backendDOMNodeId":2},
	 {"nodeId":"3","parentId":"2","role":{"value":"heading"},"name":{"value":"Hello"},"childIds":["5"],"backendDOMNodeId":3},
	 {"nodeId":"5","parentId":"3","role":{"value":"StaticText"},"name":{"value":"Hello"},"childIds":[],"backendDOMNodeId":7},
	 {"nodeId":"4","parentId":"2","ignored":true,"role":{"value":"none"},"childIds":[]},
	 {"nodeId":"6","parentId":"2","role":{"value":"button"},"name":{"value":"Go"},"childIds":[],"backendDOMNodeId":9}
	]`
	var nodes []axNode
	if err := json.Unmarshal([]byte(raw), &nodes); err != nil {
		t.Fatal(err)
	}
	refs := map[string]int64{}
	got := flatten(nodes, refs)
	want := "- RootWebArea \"Demo\" [ref=e1]\n  - heading \"Hello\" [ref=e2]\n    - StaticText \"Hello\" [ref=e3]\n  - button \"Go\" [ref=e4]\n"
	if s := FormatSnapshot(got); s != want {
		t.Errorf("FormatSnapshot =\n%s\nwant\n%s", s, want)
	}
	if refs["e4"] != 9 || refs["e2"] != 3 {
		t.Errorf("refs = %v, want e4->9 and e2->3", refs)
	}
	// A new node before the button keeps the button's ref.
	nodes[1].ChildIDs = []string{"3", "8", "4", "6"}
	nodes = append(nodes, axNode{NodeID: "8", ParentID: "2", Role: &axValue{Value: json.RawMessage(`"link"`)}, Name: &axValue{Value: json.RawMessage(`"New"`)}, BackendDOMNodeID: 11})
	again := FormatSnapshot(flatten(nodes, refs))
	if !strings.Contains(again, `link "New" [ref=e5]`) || !strings.Contains(again, `button "Go" [ref=e4]`) {
		t.Errorf("second snapshot =\n%s\nwant the link as e5 and the button still e4", again)
	}
}

// TestBrowserLive drives a real browser when one is installed: it opens a
// page from a file, snapshots it, types, clicks, evaluates and screenshots.
func TestBrowserLive(t *testing.T) {
	t.Parallel()
	exe, err := Find()
	if err != nil {
		t.Skipf("no browser: %v", err)
	}
	dir := t.TempDir()
	page := filepath.Join(dir, "page.html")
	html := `<!doctype html><title>Demo</title><h1>Hello</h1>
<input aria-label="Name" id="n"><input type="password" aria-label="Secret">
<button onclick="document.title='clicked '+document.getElementById('n').value">Go</button>`
	if err := os.WriteFile(page, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	// A loaded CI runner can take longer than the 30s default for Chrome to
	// start and list its pages while the rest of the shard runs in parallel.
	o := Options{Exec: exe, Timeout: 2 * time.Minute}
	if runtime.GOOS == "linux" {
		// CI runners restrict the user namespaces Chrome's sandbox needs.
		o.Args = []string{"--no-sandbox"}
	}
	b, err := Launch(o)
	if err != nil {
		t.Fatalf("Launch(%s): %v", exe, err)
	}
	defer b.Close()
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(page)}
	if runtime.GOOS == "windows" {
		u.Path = "/" + u.Path
	}
	if err := b.Open(u.String()); err != nil {
		t.Fatal(err)
	}
	nodes, err := b.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	ref := func(role, name string) string {
		for _, n := range nodes {
			if n.Role == role && n.Name == name {
				return n.Ref
			}
		}
		t.Fatalf("no %s %q in snapshot:\n%s", role, name, FormatSnapshot(nodes))
		return ""
	}
	name, secret, goBtn := ref("textbox", "Name"), ref("textbox", "Secret"), ref("button", "Go")
	if err := b.Type(secret, "hunter2"); err == nil || !strings.Contains(err.Error(), "password") {
		t.Errorf("Type into a password field = %v, want a refusal", err)
	}
	if err := b.Type(name, "Ada"); err != nil {
		t.Fatal(err)
	}
	if err := b.Click(goBtn); err != nil {
		t.Fatal(err)
	}
	got, err := b.Eval("document.title")
	if err != nil {
		t.Fatal(err)
	}
	if got != `"clicked Ada"` {
		t.Errorf("title after click = %s, want \"clicked Ada\"", got)
	}
	if _, err := b.Eval("throw new Error('boom')"); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("Eval(throw) = %v, want an error naming boom", err)
	}
	shot := filepath.Join(dir, "shot.png")
	if err := b.Screenshot(shot); err != nil {
		t.Fatal(err)
	}
	png, err := os.ReadFile(shot)
	if err != nil || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Errorf("screenshot is not a PNG: %v", err)
	}
}
