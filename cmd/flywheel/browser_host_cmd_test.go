package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/suzworx/flywheel/internal/browser"
)

// TestBrowserHostInstallDryRun checks that install --dry-run prints the steps and writes
// nothing at all. not parallel: t.Setenv points FLYWHEEL_BRIDGE_DIR, which the bridge
// directory is read from, at a temp dir.
func TestBrowserHostInstallDryRun(t *testing.T) {
	bridge := t.TempDir()
	t.Setenv("FLYWHEEL_BRIDGE_DIR", bridge)
	var out, errb bytes.Buffer
	if rc := browserHostMain([]string{"install", "--dry-run"}, nil, &out, &errb); rc != 0 {
		t.Fatalf("install --dry-run = %d, stderr %q", rc, errb.String())
	}
	for _, want := range []string{"write " + bridge + string(os.PathSeparator) + browser.HostName + ".json", "NativeMessagingHosts", "dry run: nothing written or run"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("dry-run output %q lacks %q", out.String(), want)
		}
	}
	if entries, _ := os.ReadDir(bridge); len(entries) != 0 {
		t.Errorf("install --dry-run wrote %d file(s) into the bridge dir, want none", len(entries))
	}
}

// not parallel: t.Setenv points FLYWHEEL_BRIDGE_DIR at a temp dir for the status and usage checks.
func TestBrowserHostStatusAndUsage(t *testing.T) {
	t.Setenv("FLYWHEEL_BRIDGE_DIR", t.TempDir())
	var out, errb bytes.Buffer
	if rc := browserHostMain([]string{"status"}, nil, &out, &errb); rc != 0 || !strings.Contains(out.String(), "no host running") {
		t.Errorf("status with no host = %d, stdout %q; want 0 with %q", rc, out.String(), "no host running")
	}
	out.Reset()
	if rc := browserHostMain([]string{"install", "--browser", "firefox", "--dry-run"}, nil, &out, &errb); rc != 2 || !strings.Contains(errb.String(), `unknown browser "firefox"`) {
		t.Errorf("install with an unknown browser = %d, stderr %q; want 2 naming it", rc, errb.String())
	}
	if rc := browserHostMain([]string{"bogus"}, nil, &out, &errb); rc != 2 {
		t.Errorf("unknown browser-host subcommand = %d, want 2", rc)
	}
}
