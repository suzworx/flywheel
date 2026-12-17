//go:build !windows

package main

import "os/exec"

// hideWindow does nothing off Windows: there is no console window to hide.
func hideWindow(cmd *exec.Cmd) {}
