package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// maxRecent is how many recent projects settings.json keeps.
const maxRecent = 8

// ProjectInfo is the open project as the window shows it: Dir is "" when none is open.
type ProjectInfo struct {
	Dir       string   `json:"dir"`
	Name      string   `json:"name"`
	Branch    string   `json:"branch"`
	HasLedger bool     `json:"hasLedger"`
	Recent    []string `json:"recent"`
}

// Settings is what the app remembers between launches, in
// os.UserConfigDir()/flywheel-desktop/settings.json.
type Settings struct {
	Last            string    `json:"last"`
	Recent          []string  `json:"recent"`
	UpdateChecks    *bool     `json:"updateChecks"`    // nil means checks are on
	LastUpdateCheck time.Time `json:"lastUpdateCheck"` // when the last update check ran
}

// SettingsDir is os.UserConfigDir()/flywheel-desktop, "" when there is no config dir.
func SettingsDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "flywheel-desktop")
}

// LoadSettings reads dir/settings.json; a missing file is empty settings.
func LoadSettings(dir string) (Settings, error) {
	var s Settings
	if dir == "" {
		return s, nil
	}
	p := filepath.Join(dir, "settings.json")
	raw, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, fmt.Errorf("read %s: %w", p, err)
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return Settings{}, fmt.Errorf("read %s: %w", p, err)
	}
	return s, nil
}

// SaveSettings writes dir/settings.json atomically.
func SaveSettings(dir string, s Settings) error {
	if dir == "" {
		return nil
	}
	if s.Recent == nil {
		s.Recent = []string{}
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}
	return writeFileAtomic(filepath.Join(dir, "settings.json"), string(raw)+"\n")
}

// samePath reports whether a and b name the same directory (case-insensitively on
// Windows and macOS, whose default file systems ignore case).
func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// AddRecent puts dir first in recent, drops any other copy of it and keeps at most maxRecent.
func AddRecent(recent []string, dir string) []string {
	out := []string{dir}
	for _, r := range recent {
		if r == "" || samePath(r, dir) {
			continue
		}
		if len(out) == maxRecent {
			break
		}
		out = append(out, r)
	}
	return out
}

// isDir reports whether p is an existing directory.
func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// hasLedger reports whether dir holds a flywheel ledger (.flywheel/events.jsonl or .flywheel).
func hasLedger(dir string) bool {
	if dir == "" {
		return false
	}
	if _, err := os.Stat(filepath.Join(dir, ".flywheel", "events.jsonl")); err == nil {
		return true
	}
	return isDir(filepath.Join(dir, ".flywheel"))
}

// StartDir is the project the window opens with: arg (the --dir flag or the first
// argument) when given, else the last project when it still exists, else cwd when it
// has a ledger, else "" (no project; the window shows Open project).
func StartDir(arg string, s Settings, cwd string) (string, error) {
	if arg != "" {
		abs, err := filepath.Abs(arg)
		if err != nil {
			return "", fmt.Errorf("resolve %s: %w", arg, err)
		}
		return abs, nil
	}
	if s.Last != "" && isDir(s.Last) {
		return s.Last, nil
	}
	if cwd != "" && hasLedger(cwd) {
		return cwd, nil
	}
	return "", nil
}

// windowTitle is the window's title for the project in dir.
func windowTitle(dir string) string {
	if dir == "" {
		return "flywheel"
	}
	return filepath.Base(dir) + " — flywheel"
}

// Project is the open project: its directory, name, branch, whether it has a ledger, and
// the recent projects that still exist. With none open, Dir is "" and there is no error.
func (a *App) Project() (ProjectInfo, error) {
	dir := a.projectDir()
	info := ProjectInfo{Dir: dir, Recent: []string{}}
	if dir != "" {
		info.Name = filepath.Base(dir)
		info.Branch = a.branch(dir)
		info.HasLedger = hasLedger(dir)
	}
	s, err := LoadSettings(a.settingsDir)
	if err != nil {
		return info, err
	}
	for _, r := range s.Recent {
		if isDir(r) {
			info.Recent = append(info.Recent, r)
		}
	}
	return info, nil
}

// OpenProject shows the native folder picker and switches to the folder chosen; a
// cancelled picker leaves the project as it is and returns it.
func (a *App) OpenProject() (ProjectInfo, error) {
	if a.pickDir == nil {
		return a.Project()
	}
	chosen, err := a.pickDir(a.projectDir())
	if err != nil && pickerCancelled(err) {
		return a.Project()
	}
	if err != nil {
		info, _ := a.Project()
		return info, fmt.Errorf("choose a project folder: %w", err)
	}
	if chosen == "" {
		return a.Project()
	}
	return a.SwitchProject(chosen)
}

// SwitchProject makes dir the open project: it must be an existing directory. Reads
// cached for the old project are dropped, the window is retitled and dir becomes the last
// and first recent project in settings. Dispatched runs are their own processes and go on.
func (a *App) SwitchProject(dir string) (ProjectInfo, error) {
	if strings.TrimSpace(dir) == "" {
		return a.Project()
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ProjectInfo{}, fmt.Errorf("resolve %s: %w", dir, err)
	}
	if !isDir(abs) {
		info, _ := a.Project()
		return info, fmt.Errorf("open project %s: not a directory", abs)
	}
	a.dmu.Lock()
	a.dir = abs
	a.dmu.Unlock()
	a.invalidate()
	if a.setTitle != nil {
		a.setTitle(windowTitle(abs))
	}
	s, err := LoadSettings(a.settingsDir)
	if err != nil {
		s = Settings{} // an unreadable settings file is replaced, not fatal
	}
	s.Last, s.Recent = abs, AddRecent(s.Recent, abs)
	if err := SaveSettings(a.settingsDir, s); err != nil {
		// the switch happened; only remembering it failed
		fmt.Fprintf(os.Stderr, "flywheel-desktop: %v\n", err)
	}
	return a.Project()
}

// pickerCancelled reports whether err is the folder picker's cancel. Wails returns
// it from an internal package on Windows ("cancelled by user"), so it is matched by text.
func pickerCancelled(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "cancelled by user")
}
