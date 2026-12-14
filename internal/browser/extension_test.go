package browser

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestExtensionManifest checks the extension's manifest: Manifest V3, exactly the permissions it
// needs, no host access, and a public key whose hash is ExtensionID.
func TestExtensionManifest(t *testing.T) {
	t.Parallel()
	path := filepath.Join("..", "..", "extension", "manifest.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var m struct {
		ManifestVersion int      `json:"manifest_version"`
		Key             string   `json:"key"`
		Permissions     []string `json:"permissions"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if m.ManifestVersion != 3 {
		t.Errorf("%s: manifest_version = %d, want 3", path, m.ManifestVersion)
	}
	want := []string{"nativeMessaging", "activeTab", "scripting", "storage"}
	if !slices.Equal(m.Permissions, want) {
		t.Errorf("%s: permissions = %v, want %v", path, m.Permissions, want)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if _, ok := raw["host_permissions"]; ok {
		t.Errorf("%s: host_permissions must be absent", path)
	}
	der, err := base64.StdEncoding.DecodeString(m.Key)
	if err != nil {
		t.Fatalf("%s: decode key: %v", path, err)
	}
	sum := sha256.Sum256(der)
	var id strings.Builder
	for _, b := range sum[:16] {
		id.WriteByte('a' + (b >> 4))
		id.WriteByte('a' + (b & 0x0f))
	}
	if id.String() != ExtensionID {
		t.Errorf("%s: key gives extension id %s, want %s", path, id.String(), ExtensionID)
	}
}

// TestExtensionBackgroundNamesHost checks that the service worker connects to the host by name.
func TestExtensionBackgroundNamesHost(t *testing.T) {
	t.Parallel()
	path := filepath.Join("..", "..", "extension", "background.js")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if !strings.Contains(string(data), `"`+HostName+`"`) {
		t.Errorf("%s: does not name the native host %q", path, HostName)
	}
}
