package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/suzworx/flywheel/internal/flywheel"
)

// writeLogWorkshops writes dir's config with the three workshops the log tests
// move items between.
func writeLogWorkshops(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".flywheel"), 0o755); err != nil {
		t.Fatalf("mkdir .flywheel: %v", err)
	}
	cfg := flywheel.DefaultConfig()
	cfg.Workshops = []flywheel.Workshop{{Name: "intake"}, {Name: "build"}, {Name: "qc"}}
	if err := flywheel.WriteConfig(dir, cfg); err != nil {
		t.Fatalf("WriteConfig() error = %v", err)
	}
}

// TestLogWorkshopTransfer checks flywheel log --kind transferred records a
// transfer with its from and to, and that a transfer leaving a workshop the
// item is no longer in is refused with exit 6 (rule WS1).
func TestLogWorkshopTransfer(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeLogWorkshops(t, dir)
	if stderr, code := runLogProcess(t, "--task", "T1", "--kind", "transferred", "--to", "intake", "--no-state", "--dir", dir); code != 0 {
		t.Fatalf("first transfer: exit %d; stderr:\n%s", code, stderr)
	}
	if stderr, code := runLogProcess(t, "--task", "T1", "--kind", "transferred", "--from", "intake", "--to", "build", "--no-state", "--dir", dir); code != 0 {
		t.Fatalf("intake to build: exit %d; stderr:\n%s", code, stderr)
	}
	stderr, code := runLogProcess(t, "--task", "T1", "--kind", "transferred", "--from", "intake", "--to", "qc", "--no-state", "--dir", dir)
	if code != 6 || !strings.Contains(stderr, "transfer:") {
		t.Errorf("transfer from intake while in build: exit %d, want 6 naming the transfer rule; stderr:\n%s", code, stderr)
	}
	events, err := flywheel.ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[1].From != "intake" || events[1].To != "build" {
		t.Errorf("events = %+v, want two transfers and the second from intake to build", events)
	}
}

// TestLogWorkshopArtifactSHA checks --artifact records the handed-over file's
// path as given and the sha256 of its bytes, read relative to --dir, and that
// a missing file exits 1.
func TestLogWorkshopArtifactSHA(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeLogWorkshops(t, dir)
	body := []byte("hello\n")
	if err := os.WriteFile(filepath.Join(dir, "brief.md"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	if stderr, code := runLogProcess(t, "--task", "T1", "--kind", "transferred", "--to", "build", "--artifact", "brief.md", "--no-state", "--dir", dir); code != 0 {
		t.Fatalf("transfer with artifact: exit %d; stderr:\n%s", code, stderr)
	}
	events, err := flywheel.ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	want := hex.EncodeToString(sum[:])
	if len(events) != 1 || events[0].Path != "brief.md" || events[0].SHA256 != want {
		t.Errorf("events = %+v, want path brief.md and sha256 %s", events, want)
	}
	if stderr, code := runLogProcess(t, "--task", "T1", "--kind", "transferred", "--to", "qc", "--artifact", "missing.md", "--no-state", "--dir", dir); code != 1 || !strings.Contains(stderr, "missing.md") {
		t.Errorf("missing artifact: exit %d, want 1 naming the file; stderr:\n%s", code, stderr)
	}
}

// TestLogWorkshopUsageErrors checks the workshop kinds' flag rules: each
// refusal is a usage error (exit 2) naming the rule, and a complete skipped
// event is recorded (exit 0).
func TestLogWorkshopUsageErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeLogWorkshops(t, dir)
	for _, tt := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"transferred without task", []string{"--kind", "transferred", "--to", "build"}, 2, "--kind transferred requires --task <id>"},
		{"transferred without to", []string{"--task", "T1", "--kind", "transferred"}, 2, "--kind transferred requires --to <workshop>"},
		{"escape without workshop", []string{"--task", "T1", "--kind", "escape", "--note", "defect"}, 2, "--kind escape requires --workshop <name>"},
		{"skipped without note", []string{"--task", "T1", "--kind", "skipped", "--workshop", "qc", "--session", "s1"}, 2, "--kind skipped requires --note <reason>"},
		{"skipped without session", []string{"--task", "T1", "--kind", "skipped", "--workshop", "qc", "--note", "no UI change"}, 2, "--kind skipped requires --session <lead>"},
		{"to on skipped", []string{"--task", "T1", "--kind", "skipped", "--workshop", "qc", "--note", "n", "--session", "s1", "--to", "build"}, 2, "--to and --artifact apply to --kind transferred only"},
		{"workshop on transferred", []string{"--task", "T1", "--kind", "transferred", "--to", "build", "--workshop", "qc"}, 2, "--workshop applies to --kind skipped or escape only"},
		{"from on skipped", []string{"--task", "T1", "--kind", "skipped", "--workshop", "qc", "--note", "n", "--session", "s1", "--from", "intake"}, 2, "--from applies to --kind transferred or escape only"},
		{"complete skipped", []string{"--task", "T1", "--kind", "skipped", "--workshop", "qc", "--note", "no UI change", "--session", "s1"}, 0, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stderr, code := runLogProcess(t, append(tt.args, "--no-state", "--dir", dir)...)
			if code != tt.code || !strings.Contains(stderr, tt.want) {
				t.Errorf("flywheel log %v = exit %d %q, want exit %d containing %q", tt.args, code, stderr, tt.code, tt.want)
			}
		})
	}
}
