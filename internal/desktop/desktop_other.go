//go:build !windows && !darwin && !linux

package desktop

// New is this operating system's desktop backend: none yet here.
func New() (Backend, error) { return nil, ErrUnsupported }
