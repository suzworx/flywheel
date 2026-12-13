package desktop

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// x11Backend drives an X11 desktop through xdotool, and takes its screenshot with ImageMagick's import.
type x11Backend struct{ run runner }

var _ Backend = x11Backend{}

// activeID is the focused window's id, 0 when no window has the focus.
func (b x11Backend) activeID() uint64 {
	out, err := b.run("xdotool", "getactivewindow")
	if err != nil {
		return 0
	}
	id, _ := strconv.ParseUint(strings.TrimSpace(out), 10, 64)
	return id
}

// window reads one window's title and its owning process by id. A failed pid lookup leaves PID 0.
func (b x11Backend) window(id uint64) (Window, error) {
	idText := strconv.FormatUint(id, 10)
	title, err := b.run("xdotool", "getwindowname", idText)
	if err != nil {
		return Window{}, fmt.Errorf("window %d: %w", id, err)
	}
	w := Window{ID: id, Title: strings.TrimSpace(title)}
	if out, err := b.run("xdotool", "getwindowpid", idText); err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(out)); err == nil && pid > 0 {
			w.PID = pid
		}
	}
	if w.PID > 0 {
		if comm, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", w.PID)); err == nil {
			w.Exe = strings.TrimSpace(string(comm))
		}
	}
	return w, nil
}

func (b x11Backend) Windows() ([]Window, error) {
	out, err := b.run("xdotool", "search", "--onlyvisible", "--name", ".")
	if err != nil {
		return nil, fmt.Errorf("list windows: %w", err)
	}
	active := b.activeID()
	var ws []Window
	for _, line := range strings.Split(out, "\n") {
		idText := strings.TrimSpace(line)
		if idText == "" {
			continue
		}
		id, err := strconv.ParseUint(idText, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("list windows: window id %q: %w", idText, err)
		}
		w, err := b.window(id)
		if err != nil {
			return nil, fmt.Errorf("list windows: %w", err)
		}
		if w.Title == "" {
			continue
		}
		w.Focused = w.ID == active
		ws = append(ws, w)
	}
	return ws, nil
}

func (b x11Backend) Foreground() (Window, bool, error) {
	out, err := b.run("xdotool", "getactivewindow")
	if err != nil {
		return Window{}, false, fmt.Errorf("foreground window: %w", err)
	}
	if strings.TrimSpace(out) == "" {
		return Window{}, false, nil
	}
	id, err := strconv.ParseUint(strings.TrimSpace(out), 10, 64)
	if err != nil {
		return Window{}, false, fmt.Errorf("foreground window: id %q: %w", strings.TrimSpace(out), err)
	}
	w, err := b.window(id)
	if err != nil {
		return Window{}, false, fmt.Errorf("foreground window: %w", err)
	}
	w.Focused = true
	return w, true, nil
}

func (b x11Backend) Focus(w Window) error {
	if _, err := b.run("xdotool", "windowactivate", "--sync", strconv.FormatUint(w.ID, 10)); err != nil {
		return fmt.Errorf("focus window %d: %w", w.ID, err)
	}
	return nil
}

func (b x11Backend) Click(x, y int) error {
	if _, err := b.run("xdotool", "mousemove", "--sync", strconv.Itoa(x), strconv.Itoa(y), "click", "1"); err != nil {
		return fmt.Errorf("click %d,%d: %w", x, y, err)
	}
	return nil
}

func (b x11Backend) Keys(text string) error {
	if _, err := b.run("xdotool", "type", "--delay", "1", "--", text); err != nil {
		return fmt.Errorf("type: %w", err)
	}
	return nil
}

func (b x11Backend) Screenshot(path string) error {
	if _, err := b.run("import", "-window", "root", path); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("screenshot %s: ImageMagick is not installed, install ImageMagick (it provides import): %w", path, err)
		}
		return fmt.Errorf("screenshot %s: %w", path, err)
	}
	return nil
}
