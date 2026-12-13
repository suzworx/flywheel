//go:build linux

package desktop

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

// New is the Linux desktop backend: an X11 session driven through xdotool.
func New() (Backend, error) {
	if os.Getenv("DISPLAY") == "" {
		return nil, errors.New("no X11 display: DISPLAY is unset (Wayland sessions are not supported yet)")
	}
	if _, err := exec.LookPath("xdotool"); err != nil {
		return nil, fmt.Errorf("xdotool is not on PATH, install xdotool: %w", err)
	}
	return x11Backend{run: execRun}, nil
}
