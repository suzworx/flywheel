package browser

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestHostManifestFields(t *testing.T) {
	t.Parallel()
	exe := `C:\Program Files\flywheel\flywheel.exe`
	var m map[string]any
	if err := json.Unmarshal(HostManifest(exe), &m); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"name":        HostName,
		"description": "flywheel bridge for lent browser tabs",
		"path":        exe,
		"type":        "stdio",
	}
	for k, v := range want {
		if m[k] != v {
			t.Errorf("manifest %s = %v, want %v", k, m[k], v)
		}
	}
	origins, _ := m["allowed_origins"].([]any)
	if !reflect.DeepEqual(origins, []any{"chrome-extension://" + ExtensionID + "/"}) {
		t.Errorf("allowed_origins = %v, want the extension's origin", origins)
	}
}

func TestInstallPlanWindows(t *testing.T) {
	t.Parallel()
	manifest := `C:\bridge\com.suzworx.flywheel.json`
	steps := InstallPlan("windows", []string{"chrome", "edge", "chromium"}, `C:\Users\u`, manifest)
	reg := func(key string) InstallStep {
		return InstallStep{Run: []string{"reg", "add", `HKCU\` + key + `\NativeMessagingHosts\com.suzworx.flywheel`, "/ve", "/t", "REG_SZ", "/d", manifest, "/f"}}
	}
	want := []InstallStep{
		{Write: manifest},
		reg(`Software\Google\Chrome`),
		reg(`Software\Microsoft\Edge`),
		reg(`Software\Chromium`),
	}
	if !reflect.DeepEqual(steps, want) {
		t.Errorf("InstallPlan(windows) = %+v, want %+v", steps, want)
	}
}

func TestInstallPlanDarwinAndLinux(t *testing.T) {
	t.Parallel()
	home := "/home/u"
	manifest := "/home/u/.config/flywheel/bridge/com.suzworx.flywheel.json"
	darwin := InstallPlan("darwin", []string{"chrome", "edge"}, home, manifest)
	wantDarwin := []InstallStep{
		{Write: "/home/u/Library/Application Support/Google/Chrome/NativeMessagingHosts/com.suzworx.flywheel.json"},
		{Write: "/home/u/Library/Application Support/Microsoft Edge/NativeMessagingHosts/com.suzworx.flywheel.json"},
	}
	if !reflect.DeepEqual(darwin, wantDarwin) {
		t.Errorf("InstallPlan(darwin) = %+v, want %+v", darwin, wantDarwin)
	}
	linux := InstallPlan("linux", []string{"chrome", "edge", "chromium"}, home, manifest)
	wantLinux := []InstallStep{
		{Write: "/home/u/.config/google-chrome/NativeMessagingHosts/com.suzworx.flywheel.json"},
		{Write: "/home/u/.config/microsoft-edge/NativeMessagingHosts/com.suzworx.flywheel.json"},
		{Write: "/home/u/.config/chromium/NativeMessagingHosts/com.suzworx.flywheel.json"},
	}
	if !reflect.DeepEqual(linux, wantLinux) {
		t.Errorf("InstallPlan(linux) = %+v, want %+v", linux, wantLinux)
	}
}
