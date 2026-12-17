//go:build !windows

package main

import (
	"os/exec"
	"runtime"
)

// executableNames are the two known files an update archive carries, in the order they
// are swapped.
func executableNames() [2]string {
	return [2]string{"flywheel-desktop", "flywheel"}
}

// restartToUpdate installs the ready update and restarts the app; on macOS the person
// installs the dmg by hand, so it just opens the dmg and returns.
func restartToUpdate(a *App, ready string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", ready).Run()
	}
	target, err := executableDir()
	if err != nil {
		return err
	}
	if err := swapExecutables(target, ready); err != nil {
		return err
	}
	return startNew(target)
}
