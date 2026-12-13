//go:build !windows

package browser

import (
	"os"
	"os/exec"
)

// attachPipe hands the browser its two pipe ends as file descriptors 3 (it
// reads) and 4 (it writes), where --remote-debugging-pipe expects them.
func attachPipe(cmd *exec.Cmd, browserReads, browserWrites *os.File) error {
	cmd.ExtraFiles = []*os.File{browserReads, browserWrites}
	return nil
}
