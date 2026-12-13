package desktop

import (
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// runner runs one program and returns its standard output; tests fake it.
type runner func(name string, args ...string) (string, error)

// execRun is the real runner: exec.Command(name, args...).Output(), an error wrapped with the
// program's name and its stderr's first line when it is an *exec.ExitError.
func execRun(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		msg := ""
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			msg, _, _ = strings.Cut(strings.TrimSpace(string(ee.Stderr)), "\n")
		}
		if msg != "" {
			return "", fmt.Errorf("%s: %s: %w", name, msg, err)
		}
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return string(out), nil
}

// macBackend drives macOS through osascript (System Events) and screencapture.
// System Events exposes no stable window id, so Window.ID on macOS is the window's 1-based
// position in the Windows listing; Focus finds the window again by its process and its title.
// Foreground reports ID 0 for the same reason.
type macBackend struct{ run runner }

var _ Backend = macBackend{}

// macWindowsScript prints one line per window of every foreground process.
const macWindowsScript = `set out to ""
tell application "System Events"
	repeat with p in (every process whose background only is false)
		set pid to unix id of p
		set pname to name of p
		repeat with w in (every window of p)
			set out to out & pid & tab & pname & tab & (name of w) & linefeed
		end repeat
	end repeat
end tell
return out`

// macForegroundScript prints the frontmost process's pid, name and first window's title.
const macForegroundScript = `tell application "System Events"
	set p to first process whose frontmost is true
	set title to ""
	if (count of windows of p) > 0 then set title to name of window 1 of p
	return ((unix id of p) as text) & tab & (name of p) & tab & title
end tell`

// appleQuote returns s as an AppleScript string literal.
func appleQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// splitMacLine reads one "pid<TAB>process name<TAB>title" line.
func splitMacLine(line string) (pid int, exe, title string, ok bool) {
	f := strings.SplitN(line, "\t", 3)
	if len(f) != 3 {
		return 0, "", "", false
	}
	pid, err := strconv.Atoi(f[0])
	if err != nil {
		return 0, "", "", false
	}
	return pid, f[1], f[2], true
}

// parseMacWindows reads the macWindowsScript output. Window.ID is the line's 1-based position
// among the lines that parse; a window with no title is not listed. The first window of the
// frontmost process (frontPID) is Focused.
func parseMacWindows(out string, frontPID int) []Window {
	var ws []Window
	n := 0
	focusedSeen := false
	for _, line := range strings.Split(out, "\n") {
		pid, exe, title, ok := splitMacLine(line)
		if !ok {
			continue
		}
		n++
		focused := pid == frontPID && !focusedSeen
		if pid == frontPID {
			focusedSeen = true
		}
		if title == "" {
			continue
		}
		ws = append(ws, Window{ID: uint64(n), Title: title, PID: pid, Exe: exe, Focused: focused})
	}
	return ws
}

func (b macBackend) Windows() ([]Window, error) {
	fg, _, err := b.Foreground()
	if err != nil {
		return nil, fmt.Errorf("list windows: %w", err)
	}
	out, err := b.run("osascript", "-e", macWindowsScript)
	if err != nil {
		return nil, fmt.Errorf("list windows: %w", err)
	}
	return parseMacWindows(out, fg.PID), nil
}

func (b macBackend) Foreground() (Window, bool, error) {
	out, err := b.run("osascript", "-e", macForegroundScript)
	if err != nil {
		return Window{}, false, fmt.Errorf("foreground window: %w", err)
	}
	pid, exe, title, ok := splitMacLine(strings.TrimRight(out, "\r\n"))
	if !ok {
		if strings.TrimSpace(out) == "" {
			return Window{}, false, nil
		}
		return Window{}, false, fmt.Errorf("foreground window: unexpected output %q", out)
	}
	return Window{Title: title, PID: pid, Exe: exe, Focused: true}, true, nil
}

func (b macBackend) Focus(w Window) error {
	if w.PID <= 0 {
		return fmt.Errorf("focus window %q: no owning process to raise", w.Title)
	}
	script := fmt.Sprintf(`tell application "System Events"
	set frontmost of (first process whose unix id is %d) to true
	perform action "AXRaise" of (first window of (first process whose unix id is %d) whose name is %s)
end tell`, w.PID, w.PID, appleQuote(w.Title))
	if _, err := b.run("osascript", "-e", script); err != nil {
		return fmt.Errorf("focus window %q: %w", w.Title, err)
	}
	return nil
}

func (b macBackend) Click(x, y int) error {
	script := fmt.Sprintf(`tell application "System Events" to click at {%d, %d}`, x, y)
	if _, err := b.run("osascript", "-e", script); err != nil {
		return fmt.Errorf("click %d,%d: %w", x, y, err)
	}
	return nil
}

func (b macBackend) Keys(text string) error {
	if text == "" {
		return nil
	}
	lines := []string{`tell application "System Events"`}
	for i, part := range strings.Split(text, "\n") {
		if i > 0 {
			lines = append(lines, "\tkey code 36")
		}
		if part != "" {
			lines = append(lines, "\tkeystroke "+appleQuote(part))
		}
	}
	lines = append(lines, "end tell")
	if _, err := b.run("osascript", "-e", strings.Join(lines, "\n")); err != nil {
		return fmt.Errorf("type: %w", err)
	}
	return nil
}

func (b macBackend) Screenshot(path string) error {
	if _, err := b.run("screencapture", "-x", path); err != nil {
		return fmt.Errorf("screenshot %s: %w", path, err)
	}
	return nil
}
