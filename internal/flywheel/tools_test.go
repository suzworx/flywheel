package flywheel

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestToolsGranted(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		brief string
		want  []string
	}{
		{"browser", "owns: a.go\ntools: browser\n\n# TASK\n", []string{"browser"}},
		{"browser and desktop", "tools: browser, desktop\n\n# TASK\n", []string{"browser", "desktop"}},
		{"two lines", "tools: browser\ntools: Desktop\n\n# TASK\n", []string{"browser", "desktop"}},
		{"none", "owns: a.go\n\n# TASK\n", nil},
		{"after the header", "owns: a.go\n\n# TASK\n\ntools: browser\n", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := ToolsGranted([]byte(c.brief)); !reflect.DeepEqual(got, c.want) {
				t.Errorf("ToolsGranted = %v, want %v", got, c.want)
			}
		})
	}
}

func TestToolGrant(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "granted.txt"), []byte("owns: a.go\ntools: browser\n\n# TASK\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plain.txt"), []byte("owns: b.go\n\n# TASK\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, e := range []Event{
		{Task: "B1", Kind: "planned", Brief: "granted.txt"},
		{Task: "P1", Kind: "planned", Brief: "plain.txt"},
	} {
		if err := AppendEvent(dir, e); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name, task, tool, want string
	}{
		{"granted", "B1", "browser", ""},
		{"not granted", "B1", "desktop", "no `tools: desktop` line"},
		{"brief without the grant", "P1", "browser", "no `tools: browser` line"},
		{"unknown task", "nope", "browser", "is not planned in this ledger"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			err := ToolGrant(dir, c.task, c.tool)
			if c.want == "" {
				if err != nil {
					t.Errorf("ToolGrant(%s, %s) = %v, want nil", c.task, c.tool, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("ToolGrant(%s, %s) = %v, want an error containing %q", c.task, c.tool, err, c.want)
			}
		})
	}
}

func TestRecordTool(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := RecordTool(dir, "browser", "B1", "S1", "open file:///x", nil); err != nil {
		t.Fatal(err)
	}
	if err := RecordTool(dir, "browser", "B1", "S1", "eval boom()", errors.New("eval: boom\nat line 2")); err != nil {
		t.Fatal(err)
	}
	if err := RecordTool(dir, "desktop", "B1", "S1", "snapshot", nil); err != nil {
		t.Fatal(err)
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 3 {
		t.Fatalf("got %d events, want 3", len(evs))
	}
	ok, bad, desk := evs[0], evs[1], evs[2]
	if ok.Kind != "browser" || ok.Task != "B1" || ok.Session != "S1" || ok.Note != "open file:///x" || ok.RC == nil || *ok.RC != 0 || ok.Reason != "" {
		t.Errorf("success event = %+v, want a browser step with rc 0 and no reason", ok)
	}
	if bad.Kind != "browser" || bad.RC == nil || *bad.RC != 1 || bad.Reason != "eval: boom" {
		t.Errorf("failure event = %+v, want a browser step with rc 1 and reason %q", bad, "eval: boom")
	}
	if desk.Kind != "desktop" || desk.RC == nil || *desk.RC != 0 {
		t.Errorf("desktop event = %+v, want a desktop step with rc 0", desk)
	}
}

func TestRecordToolRC(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := RecordToolRC(dir, "browser", "B1", "S1", "type e3 x", 6, errors.New("type into e3: refused\nmore")); err != nil {
		t.Fatal(err)
	}
	if err := RecordToolRC(dir, "desktop", "B1", "S1", "click 1 2", 6, nil); err != nil {
		t.Fatal(err)
	}
	evs, err := ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 2 {
		t.Fatalf("got %d events, want 2", len(evs))
	}
	if e := evs[0]; e.RC == nil || *e.RC != 6 || e.Reason != "type into e3: refused" {
		t.Errorf("refused event = %+v, want rc 6 and reason %q", e, "type into e3: refused")
	}
	if e := evs[1]; e.RC == nil || *e.RC != 0 || e.Reason != "" {
		t.Errorf("nil-err event = %+v, want rc 0 and no reason", e)
	}
}
