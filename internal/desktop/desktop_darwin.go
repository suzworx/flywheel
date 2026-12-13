//go:build darwin

package desktop

// New is the macOS desktop backend: System Events through osascript, and screencapture.
func New() (Backend, error) {
	return macBackend{run: execRun}, nil
}
