package flywheel

import (
	"os"
	"path/filepath"
	"testing"
)

// TestDeclaredLeadBuilt is lead-declared: a brief's built-by: line declares
// its unit lead-built for "lead", "lead:..." and "lead ..." (any case), and
// the reason is what follows "lead".
func TestDeclaredLeadBuilt(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		builtBy string
		ok      bool
		reason  string
	}{
		{"bare lead", "lead", true, ""},
		{"lead with reason", "lead: why", true, "why"},
		{"mixed case dash reason", "Lead - why", true, "why"},
		{"leader is not lead", "leader", false, ""},
		{"worker", "worker", false, ""},
		{"empty", "", false, ""},
	}
	for _, c := range cases {
		reason, ok := declaredLeadBuilt(BriefHeader{BuiltBy: c.builtBy})
		if ok != c.ok || reason != c.reason {
			t.Errorf("%s: declaredLeadBuilt(%q) = (%q, %v), want (%q, %v)", c.name, c.builtBy, reason, ok, c.reason, c.ok)
		}
	}
}

// TestParseBriefHeaderBuiltBy reads the built-by: header line from a brief
// file, and the first one wins when it repeats.
func TestParseBriefHeaderBuiltBy(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "brief.txt")
	brief := "owns: internal/x.go\nbuilt-by: lead: x\nbuilt-by: worker\n\n# TASK t: one line\n"
	if err := os.WriteFile(path, []byte(brief), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", path, err)
	}
	h, err := ParseBriefHeader(path)
	if err != nil {
		t.Fatalf("ParseBriefHeader(%s) error = %v", path, err)
	}
	if h.BuiltBy != "lead: x" {
		t.Errorf("BuiltBy = %q, want %q", h.BuiltBy, "lead: x")
	}
}
