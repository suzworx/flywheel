//go:build !windows

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// FixPath gives a window launched from Finder, the Start menu or a .desktop file the PATH
// the user's terminal has: a GUI launch gets a bare system PATH, so flywheel, git and
// the agents installed by Homebrew, Go or npm would not be found. It runs the login shell
// once ($SHELL, else /bin/zsh, else /bin/bash; five seconds at most), puts its PATH
// entries in front of the current ones and appends the usual install directories.
func FixPath() {
	login := ""
	shells := []string{os.Getenv("SHELL"), "/bin/zsh", "/bin/bash"}
	for _, sh := range shells {
		if sh == "" {
			continue
		}
		if _, err := os.Stat(sh); err != nil {
			continue
		}
		if p := loginShellPath(sh); p != "" {
			login = p
			break
		}
	}
	var extra []string
	extra = append(extra, "/opt/homebrew/bin", "/usr/local/bin")
	if home, err := os.UserHomeDir(); err == nil {
		for _, d := range []string{".local/bin", "go/bin", ".bun/bin", ".npm-global/bin"} {
			extra = append(extra, filepath.Join(home, d))
		}
	}
	os.Setenv("PATH", MergePath(string(os.PathListSeparator), login, os.Getenv("PATH"), extra))
}

// loginShellPath is the PATH a login shell sh reports, "" when it fails.
func loginShellPath(sh string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, sh, "-l", "-c", `printf '%s%s' "`+pathMarker+`" "$PATH"`)
	cmd.WaitDelay = time.Second // a profile's background child must not hold the pipe open
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return shellPath(string(out))
}
