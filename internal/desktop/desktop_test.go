package desktop

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestIsBrowser(t *testing.T) {
	t.Parallel()
	for exe, want := range map[string]bool{
		"chrome.exe": true, `C:\Program Files\Microsoft\Edge\Application\msedge.exe`: true, "Firefox": true,
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome": true, "notepad.exe": false, "WindowsTerminal.exe": false, "": false,
	} {
		if got := IsBrowser(exe); got != want {
			t.Errorf("IsBrowser(%q) = %v, want %v", exe, got, want)
		}
	}
}

func TestFind(t *testing.T) {
	t.Parallel()
	ws := []Window{{ID: 10, Title: "Notes - Notepad"}, {ID: 0x2a, Title: "Terminal"}, {ID: 7, Title: "notes.txt - Editor"}}
	if w, err := Find(ws, "42"); err != nil || w.ID != 42 {
		t.Errorf("Find(42) = %v, %v; want id 42", w, err)
	}
	if w, err := Find(ws, "0x2a"); err != nil || w.ID != 42 {
		t.Errorf("Find(0x2a) = %v, %v; want id 42", w, err)
	}
	if w, err := Find(ws, "notepad"); err != nil || w.ID != 10 {
		t.Errorf("Find(notepad) = %v, %v; want id 10", w, err)
	}
	if _, err := Find(ws, "notes"); err == nil || !strings.Contains(err.Error(), "2 windows match") {
		t.Errorf("Find(notes) = %v, want an ambiguity error", err)
	}
	if _, err := Find(ws, "calc"); err == nil {
		t.Error("Find(calc) found a window, want none")
	}
}

// fakeBackend is a Backend whose foreground window is fixed.
type fakeBackend struct {
	Backend
	fg Window
}

func (f fakeBackend) Foreground() (Window, bool, error) { return f.fg, f.fg.ID != 0, nil }

func TestGuardInput(t *testing.T) {
	t.Parallel()
	if err := GuardInput(fakeBackend{fg: Window{ID: 1, Title: "Inbox", Exe: "msedge.exe"}}); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Errorf("GuardInput(browser) = %v, want a refusal", err)
	}
	if err := GuardInput(fakeBackend{fg: Window{ID: 1, Title: "x", Exe: "notepad.exe"}}); err != nil {
		t.Errorf("GuardInput(notepad) = %v, want nil", err)
	}
	if err := GuardInput(fakeBackend{}); err != nil {
		t.Errorf("GuardInput(no foreground) = %v, want nil", err)
	}
}

func TestDesktopGuardInputRefused(t *testing.T) {
	t.Parallel()
	err := GuardInput(fakeBackend{fg: Window{ID: 1, Title: "Inbox", Exe: "msedge.exe"}})
	if !errors.Is(err, ErrRefused) {
		t.Errorf("GuardInput(browser) = %v, want it to wrap ErrRefused", err)
	}
	if err != nil && !strings.HasPrefix(err.Error(), `refused: the foreground window "Inbox" is a browser`) {
		t.Errorf("GuardInput(browser) text = %q, want the refusal text unchanged", err.Error())
	}
}

// TestBackendLive lists windows and takes a screenshot on a real desktop;
// FLYWHEEL_DESKTOP_LIVE=1 turns it on (CI runners have no desktop to see).
func TestBackendLive(t *testing.T) {
	t.Parallel()
	if os.Getenv("FLYWHEEL_DESKTOP_LIVE") != "1" {
		t.Skip("set FLYWHEEL_DESKTOP_LIVE=1 to drive the real desktop")
	}
	b, err := New()
	if err != nil {
		t.Skipf("no backend on %s: %v", runtime.GOOS, err)
	}
	ws, err := b.Windows()
	if err != nil {
		t.Fatal(err)
	}
	if len(ws) == 0 {
		t.Error("Windows() listed no window")
	}
	shot := filepath.Join(t.TempDir(), "screen.png")
	if err := b.Screenshot(shot); err != nil {
		t.Fatal(err)
	}
	png, err := os.ReadFile(shot)
	if err != nil || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Errorf("screenshot is not a PNG: %v", err)
	}
}
