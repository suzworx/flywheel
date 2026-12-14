package browser

import (
	"encoding/json"
	"path"
)

// HostManifest is the native messaging host manifest JSON for exe (an absolute path).
func HostManifest(exe string) []byte {
	m := struct {
		Name           string   `json:"name"`
		Description    string   `json:"description"`
		Path           string   `json:"path"`
		Type           string   `json:"type"`
		AllowedOrigins []string `json:"allowed_origins"`
	}{
		Name:           HostName,
		Description:    "flywheel bridge for lent browser tabs",
		Path:           exe,
		Type:           "stdio",
		AllowedOrigins: []string{"chrome-extension://" + ExtensionID + "/"},
	}
	// A struct of strings always encodes; the error cannot happen.
	data, _ := json.MarshalIndent(m, "", "  ")
	return append(data, '\n')
}

// InstallStep is one thing install does: write a file, or run a command.
type InstallStep struct {
	Write string   // a file to write the manifest to, or ""
	Run   []string // a command to run, or nil
}

// InstallPlan lists the steps that register the host for goos with the named browsers
// ("chrome", "edge", "chromium"). home is the user's home directory and manifest the path of
// the host manifest's own file.
func InstallPlan(goos string, browsers []string, home, manifest string) []InstallStep {
	var steps []InstallStep
	switch goos {
	case "windows":
		steps = append(steps, InstallStep{Write: manifest})
		keys := map[string]string{
			"chrome":   `Software\Google\Chrome`,
			"edge":     `Software\Microsoft\Edge`,
			"chromium": `Software\Chromium`,
		}
		for _, b := range browsers {
			key, ok := keys[b]
			if !ok {
				continue
			}
			reg := `HKCU\` + key + `\NativeMessagingHosts\` + HostName
			steps = append(steps, InstallStep{Run: []string{"reg", "add", reg, "/ve", "/t", "REG_SZ", "/d", manifest, "/f"}})
		}
	case "darwin":
		dirs := map[string]string{
			"chrome":   "Google/Chrome",
			"edge":     "Microsoft Edge",
			"chromium": "Chromium",
		}
		for _, b := range browsers {
			if dir, ok := dirs[b]; ok {
				steps = append(steps, InstallStep{Write: path.Join(home, "Library", "Application Support", dir, "NativeMessagingHosts", HostName+".json")})
			}
		}
	default:
		dirs := map[string]string{
			"chrome":   "google-chrome",
			"edge":     "microsoft-edge",
			"chromium": "chromium",
		}
		for _, b := range browsers {
			if dir, ok := dirs[b]; ok {
				steps = append(steps, InstallStep{Write: path.Join(home, ".config", dir, "NativeMessagingHosts", HostName+".json")})
			}
		}
	}
	return steps
}
