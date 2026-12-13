//go:build windows

package browser

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// attachPipe hands the browser its two pipe ends. exec.Cmd.ExtraFiles is not
// supported on Windows, so the ends are inheritable handles listed in
// SysProcAttr.AdditionalInheritedHandles and named to Chromium with
// --remote-debugging-io-pipes=<read>,<write> (handle values), which Chromium
// reads on Windows in place of file descriptors 3 and 4.
func attachPipe(cmd *exec.Cmd, browserReads, browserWrites *os.File) error {
	hs := []syscall.Handle{syscall.Handle(browserReads.Fd()), syscall.Handle(browserWrites.Fd())}
	for _, h := range hs {
		if err := syscall.SetHandleInformation(h, syscall.HANDLE_FLAG_INHERIT, syscall.HANDLE_FLAG_INHERIT); err != nil {
			return fmt.Errorf("make the CDP pipe inheritable: %w", err)
		}
	}
	cmd.Args = append(cmd.Args, fmt.Sprintf("--remote-debugging-io-pipes=%d,%d", hs[0], hs[1]))
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.AdditionalInheritedHandles = append(cmd.SysProcAttr.AdditionalInheritedHandles, hs...)
	return nil
}
