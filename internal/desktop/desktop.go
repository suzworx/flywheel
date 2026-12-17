// Package desktop drives the desktop the way a person does: it lists the
// top-level windows, brings one to the front, clicks, types and takes a
// screenshot. One backend per operating system, all standard library: on
// Windows user32 and gdi32 through syscall; on macOS and Linux the system's
// own tools.
package desktop

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Window is one top-level window.
type Window struct {
	ID      uint64 `json:"id"`      // the window handle (Windows HWND, X11 window id)
	Title   string `json:"title"`   // its title bar text
	PID     int    `json:"pid"`     // the owning process, 0 when unknown
	Exe     string `json:"exe"`     // the owning process's executable name, "" when unknown
	Focused bool   `json:"focused"` // it is the foreground window
}

// Backend is one operating system's desktop.
type Backend interface {
	// Windows lists the visible top-level windows that have a title.
	Windows() ([]Window, error)
	// Focus brings w to the front.
	Focus(w Window) error
	// Foreground is the window that has the keyboard, ok false when none.
	Foreground() (w Window, ok bool, err error)
	// Click presses and releases the left mouse button at screen pixel (x, y).
	Click(x, y int) error
	// Keys types text as key presses into the foreground window; "\n" is Enter.
	Keys(text string) error
	// Screenshot writes a PNG of the whole screen to path.
	Screenshot(path string) error
}

// ErrUnsupported is returned by a backend this operating system lacks.
var ErrUnsupported = errors.New("the desktop bridge is not supported on this operating system")

// browserExes are the browsers the desktop bridge never clicks or types
// into: a browser is driven only through flywheel browser, where page text is
// data and passwords are refused.
var browserExes = []string{"chrome", "msedge", "firefox", "brave", "opera", "vivaldi", "safari", "chromium", "arc",
	"google chrome", "microsoft edge", "google-chrome", "chromium-browser"}

// IsBrowser reports whether exe (a path or a name, any case, with or without
// .exe) is a web browser.
func IsBrowser(exe string) bool {
	exe = strings.ToLower(exe)
	if i := strings.LastIndexAny(exe, `/\`); i >= 0 {
		exe = exe[i+1:]
	}
	exe = strings.TrimSuffix(exe, ".exe")
	for _, b := range browserExes {
		if exe == b {
			return true
		}
	}
	return false
}

// GuardInput refuses input while a browser has the keyboard: browsers are
// read-only to the desktop bridge (a screenshot still sees them).
func GuardInput(b Backend) error {
	w, ok, err := b.Foreground()
	if err != nil {
		return fmt.Errorf("read the foreground window: %w", err)
	}
	if ok && IsBrowser(w.Exe) {
		return fmt.Errorf("%w: the foreground window %q is a browser (%s); browsers are read-only to the desktop bridge, drive them with flywheel browser", ErrRefused, w.Title, w.Exe)
	}
	return nil
}

// ErrRefused marks input a rule refused, such as a click while a browser has
// the keyboard. A refused step exits 6; never retry it.
var ErrRefused = errors.New("refused")

// Find is the window match names: its id in decimal or 0x hex, else the one
// window whose title contains match (case-insensitive). No match, or more
// than one, is an error that lists the candidates.
func Find(ws []Window, match string) (Window, error) {
	if match == "" {
		return Window{}, errors.New("name a window by its id or part of its title")
	}
	if id, err := strconv.ParseUint(match, 0, 64); err == nil {
		for _, w := range ws {
			if w.ID == id {
				return w, nil
			}
		}
	}
	var hits []Window
	for _, w := range ws {
		if strings.Contains(strings.ToLower(w.Title), strings.ToLower(match)) {
			hits = append(hits, w)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return Window{}, fmt.Errorf("no window matches %q", match)
	}
	var names []string
	for _, w := range hits {
		names = append(names, fmt.Sprintf("%d %q", w.ID, w.Title))
	}
	return Window{}, fmt.Errorf("%d windows match %q, name one by id: %s", len(hits), match, strings.Join(names, ", "))
}
