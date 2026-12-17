//go:build windows

package main

// executableNames are the two known files an update archive carries, in the order they
// are swapped.
func executableNames() [2]string {
	return [2]string{"flywheel-desktop.exe", "flywheel.exe"}
}

// restartToUpdate installs the ready update and restarts the app.
func restartToUpdate(a *App, ready string) error {
	target, err := executableDir()
	if err != nil {
		return err
	}
	if err := swapExecutables(target, ready); err != nil {
		return err
	}
	return startNew(target)
}
