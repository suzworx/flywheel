package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The states an update can be in, as the window shows them.
const (
	stateDev         = "dev"
	stateIdle        = "idle"
	stateAvailable   = "available"
	stateDownloading = "downloading"
	stateReady       = "ready"
	stateError       = "error"
)

const (
	updateInterval = 24 * time.Hour // check again no more than once a day
	updateTimeout  = 5 * time.Minute
	maxUpdateSize  = 400 << 20 // 400 MB, both the asset and any response body
)

// realUpdateAPIBase is the GitHub API base; tests point updateAPIBase at httptest.
const realUpdateAPIBase = "https://api.github.com/repos/suzworx/flywheel"

var updateAPIBase = realUpdateAPIBase

// allowedUpdateHosts are the only hosts an update URL may name.
var allowedUpdateHosts = map[string]bool{
	"github.com":                           true,
	"api.github.com":                       true,
	"objects.githubusercontent.com":        true,
	"release-assets.githubusercontent.com": true,
}

// UpdateInfo is what the update methods return to the window.
type UpdateInfo struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
	State     string `json:"state"`
	Checks    bool   `json:"checks"`
	LastCheck string `json:"lastCheck"`
	Notes     string `json:"notes"`
	URL       string `json:"url"`
	Asset     string `json:"asset"`
	Error     string `json:"error"`
	Manual    bool   `json:"manual"`
}

type releaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type releaseInfo struct {
	TagName string         `json:"tag_name"`
	HTMLURL string         `json:"html_url"`
	Body    string         `json:"body"`
	Assets  []releaseAsset `json:"assets"`

	version string // TagName without the "v"
}

// update is the process-wide update state: one window, one shared state.
var update = struct {
	mu      sync.Mutex
	release *releaseInfo
	ready   string // the extracted directory, or the dmg path on macOS
	info    UpdateInfo
}{info: UpdateInfo{State: stateIdle}}

// compareVersion compares two numeric major.minor.patch versions: -1, 0 or 1.
func compareVersion(a, b string) int {
	pa := strings.Split(strings.TrimPrefix(a, "v"), ".")
	pb := strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < 3; i++ {
		na := versionPart(pa, i)
		nb := versionPart(pb, i)
		if na < nb {
			return -1
		}
		if na > nb {
			return 1
		}
	}
	return 0
}

// versionPart is the i'th numeric part of a split version, 0 when absent or non-numeric.
func versionPart(p []string, i int) int {
	if i >= len(p) {
		return 0
	}
	n, _ := strconv.Atoi(p[i])
	return n
}

// updateAssetName is the release asset for this platform, at the given version.
func updateAssetName(version string) string {
	switch runtime.GOOS {
	case "windows":
		return fmt.Sprintf("flywheel-desktop-%s-windows-%s.zip", version, runtime.GOARCH)
	case "linux":
		return fmt.Sprintf("flywheel-desktop-%s-linux-%s.tar.gz", version, runtime.GOARCH)
	case "darwin":
		return fmt.Sprintf("flywheel-desktop-%s-macos-universal.dmg", version)
	}
	return ""
}

// checksOn reports whether update checks are enabled: a nil UpdateChecks means on.
func checksOn(s Settings) bool {
	return s.UpdateChecks == nil || *s.UpdateChecks
}

// formatTime renders a time for the window, "" for the zero time.
func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// checkUpdateURL returns an error unless u is https on a known GitHub host.
func checkUpdateURL(u *url.URL) error {
	if u.Scheme != "https" {
		return fmt.Errorf("update URL %s is not https", u)
	}
	if !allowedUpdateHosts[u.Hostname()] {
		return fmt.Errorf("update host %q is not allowed", u.Hostname())
	}
	return nil
}

// allowListOn reports whether host allow-listing is enforced: the base is the real one,
// not a test override pointing at a local httptest server.
func allowListOn() bool { return updateAPIBase == realUpdateAPIBase }

// newUpdateClient is the shared client: a 5 minute timeout and, against the real base, a
// redirect check that refuses anything off the allow-list.
func newUpdateClient() *http.Client {
	c := &http.Client{Timeout: updateTimeout}
	if allowListOn() {
		c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("stopped after 10 redirects")
			}
			return checkUpdateURL(req.URL)
		}
	}
	return c
}

// checkURL applies the allow-list to an absolute update URL. It is only called against the
// real base; a test server's http URL is trusted.
func checkURL(raw string) error {
	if !allowListOn() {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	return checkUpdateURL(u)
}

// fetchRelease downloads and parses the latest release.
func fetchRelease() (*releaseInfo, error) {
	raw := releaseURL()
	if err := checkURL(raw); err != nil {
		return nil, err
	}
	resp, err := newUpdateClient().Get(raw)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("check for updates: %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxUpdateSize+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxUpdateSize {
		return nil, fmt.Errorf("release metadata exceeds %d bytes", maxUpdateSize)
	}
	var rel releaseInfo
	if err := json.Unmarshal(body, &rel); err != nil {
		return nil, fmt.Errorf("parse release: %w", err)
	}
	rel.version = strings.TrimPrefix(rel.TagName, "v")
	return &rel, nil
}

// releaseURL is the latest-release endpoint.
func releaseURL() string { return updateAPIBase + "/releases/latest" }

// asset returns the release asset named name.
func (r *releaseInfo) asset(name string) (releaseAsset, bool) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return releaseAsset{}, false
}

// snapshotLocked is the info to report from the stored state and the settings on disk.
func (a *App) snapshotLocked() UpdateInfo {
	info := update.info
	info.Current = version
	info.Manual = runtime.GOOS == "darwin"
	s, _ := LoadSettings(a.settingsDir)
	info.Checks = checksOn(s)
	info.LastCheck = formatTime(s.LastUpdateCheck)
	return info
}

// checkLocked fetches the latest release and records the outcome; the lock is held.
func (a *App) checkLocked() (UpdateInfo, error) {
	if version == "dev" {
		update.info = UpdateInfo{Current: version, State: stateDev}
		return update.info, nil
	}
	rel, err := fetchRelease()
	if err != nil {
		// Keep whatever the last check learned; only mark the state and the error.
		info := update.info
		info.Current = version
		info.State = stateError
		info.Error = err.Error()
		update.info = info
		return update.info, err
	}
	update.release = rel
	info := UpdateInfo{
		Current: version,
		Latest:  rel.version,
		Notes:   rel.Body,
		URL:     rel.HTMLURL,
		Asset:   updateAssetName(rel.version),
	}
	if compareVersion(rel.version, version) > 0 {
		info.Available = true
		info.State = stateAvailable
	} else {
		info.State = stateIdle
	}
	update.info = info
	a.recordCheck()
	return update.info, nil
}

// recordCheck remembers a successful check so UpdateStatus waits updateInterval.
func (a *App) recordCheck() {
	s, err := LoadSettings(a.settingsDir)
	if err != nil {
		s = Settings{}
	}
	s.LastUpdateCheck = a.now()
	_ = SaveSettings(a.settingsDir, s)
}

// CheckForUpdate checks now and returns the state.
func (a *App) CheckForUpdate() (UpdateInfo, error) {
	update.mu.Lock()
	defer update.mu.Unlock()
	if _, err := a.checkLocked(); err != nil {
		return update.info, err
	}
	return a.snapshotLocked(), nil
}

// UpdateStatus is the current state, checking now first when checks are on, the build is
// not dev, and the last check was more than updateInterval ago (or never).
func (a *App) UpdateStatus() (UpdateInfo, error) {
	update.mu.Lock()
	defer update.mu.Unlock()
	if version == "dev" {
		update.info = UpdateInfo{Current: version, State: stateDev}
		return update.info, nil
	}
	s, _ := LoadSettings(a.settingsDir)
	if checksOn(s) && a.now().Sub(s.LastUpdateCheck) > updateInterval {
		if _, err := a.checkLocked(); err != nil {
			// An automatic check failing (offline, GitHub down) must not surface as an
			// error banner: report the state and let the next poll retry. LastUpdateCheck
			// was not recorded, so the next poll still counts as stale.
			return a.snapshotLocked(), nil
		}
	}
	return a.snapshotLocked(), nil
}

// SetUpdateChecks saves the checks setting and returns the current state.
func (a *App) SetUpdateChecks(on bool) (UpdateInfo, error) {
	update.mu.Lock()
	defer update.mu.Unlock()
	s, err := LoadSettings(a.settingsDir)
	if err != nil {
		s = Settings{}
	}
	v := on
	s.UpdateChecks = &v
	if err := SaveSettings(a.settingsDir, s); err != nil {
		return update.info, err
	}
	update.info.Checks = on
	return a.snapshotLocked(), nil
}

// DownloadUpdate downloads and verifies the asset for this platform, then extracts it.
func (a *App) DownloadUpdate() (UpdateInfo, error) {
	update.mu.Lock()
	if version == "dev" {
		update.info = UpdateInfo{Current: version, State: stateDev}
		info := update.info
		update.mu.Unlock()
		return info, nil
	}
	if update.info.State == stateDownloading {
		info := a.snapshotLocked()
		update.mu.Unlock()
		return info, nil
	}
	if update.release == nil {
		if _, err := a.checkLocked(); err != nil {
			info := update.info
			update.mu.Unlock()
			return info, err
		}
	}
	if !update.info.Available {
		info := a.snapshotLocked()
		update.mu.Unlock()
		return info, nil
	}
	update.info.State = stateDownloading
	update.info.Error = ""
	rel := update.release
	update.mu.Unlock()

	// The download and extraction can take minutes; do them without the lock so
	// UpdateStatus and SetUpdateChecks stay responsive.
	ready, err := a.download(rel)

	update.mu.Lock()
	defer update.mu.Unlock()
	if err != nil {
		update.info.State = stateError
		update.info.Error = err.Error()
		return update.info, err
	}
	update.ready = ready
	update.info.State = stateReady
	update.info.Error = ""
	return a.snapshotLocked(), nil
}

// updateDir is SettingsDir()/updates/VERSION.
func (a *App) updateDir(version string) string {
	return filepath.Join(a.settingsDir, "updates", version)
}

// download fetches the asset for rel, verifies its checksum and extracts it; returns the
// ready path (the extracted directory, or the dmg file on macOS). It runs without holding
// update.mu.
func (a *App) download(rel *releaseInfo) (string, error) {
	name := updateAssetName(rel.version)
	asset, ok := rel.asset(name)
	if !ok {
		return "", fmt.Errorf("release %s has no %s asset", rel.TagName, name)
	}
	sums, ok := rel.asset("desktop-checksums.txt")
	if !ok {
		return "", fmt.Errorf("release %s has no desktop-checksums.txt", rel.TagName)
	}
	checksums, err := a.fetchText(sums.BrowserDownloadURL)
	if err != nil {
		return "", err
	}
	want, err := parseChecksums(checksums, name)
	if err != nil {
		return "", err
	}
	dir := a.updateDir(rel.version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create %s: %w", dir, err)
	}
	dest := filepath.Join(dir, name)
	if err := a.downloadVerified(asset.BrowserDownloadURL, dest, want); err != nil {
		_ = os.Remove(dest)
		return "", err
	}
	if runtime.GOOS == "darwin" {
		return dest, nil // the verified dmg is ready; no extraction
	}
	if err := extractUpdate(dir, dest); err != nil {
		return "", fmt.Errorf("extract %s: %w", dest, err)
	}
	return dir, nil
}

// fetchText downloads a small update file and returns its bytes.
func (a *App) fetchText(raw string) ([]byte, error) {
	if err := checkURL(raw); err != nil {
		return nil, err
	}
	resp, err := newUpdateClient().Get(raw)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", raw, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxUpdateSize+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxUpdateSize {
		return nil, fmt.Errorf("download %s exceeds %d bytes", raw, maxUpdateSize)
	}
	return b, nil
}

// downloadVerified streams raw to dest, checking its sha256 against wantHex.
func (a *App) downloadVerified(raw, dest, wantHex string) error {
	if err := checkURL(raw); err != nil {
		return err
	}
	resp, err := newUpdateClient().Get(raw)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", raw, resp.Status)
	}
	if resp.ContentLength > maxUpdateSize {
		return fmt.Errorf("download %s is %d bytes, over the %d byte cap", raw, resp.ContentLength, maxUpdateSize)
	}
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(resp.Body, maxUpdateSize+1))
	cerr := out.Close()
	if err != nil {
		return err
	}
	if cerr != nil {
		return cerr
	}
	if n > maxUpdateSize {
		return fmt.Errorf("download %s exceeds %d bytes", raw, maxUpdateSize)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != wantHex {
		return fmt.Errorf("checksum mismatch for %s: got %s want %s", filepath.Base(dest), got, wantHex)
	}
	return nil
}

// parseChecksums returns the hex for name from a sha256sum-style list, an error when the
// line is missing.
func parseChecksums(data []byte, name string) (string, error) {
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(strings.TrimRight(line, "\r"))
		if len(fields) == 2 && fields[1] == name {
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("desktop-checksums.txt has no line for %s", name)
}

// extractUpdate extracts the archive at path into dir, keeping only the two known files.
func extractUpdate(dir, path string) error {
	switch {
	case strings.HasSuffix(path, ".zip"):
		return extractZip(dir, path)
	case strings.HasSuffix(path, ".tar.gz"):
		return extractTarGz(dir, path)
	}
	return fmt.Errorf("unknown archive %s", path)
}

// extractZip extracts only the two known file names from a zip.
func extractZip(dir, path string) error {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name, ok := allowedEntry(f.Name)
		if !ok {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = writeExtracted(dir, name, rc)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// extractTarGz extracts only the two known file names from a .tar.gz.
func extractTarGz(dir, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if !hdr.FileInfo().Mode().IsRegular() {
			continue
		}
		name, ok := allowedEntry(hdr.Name)
		if !ok {
			continue
		}
		if err := writeExtracted(dir, name, tr); err != nil {
			return err
		}
	}
	return nil
}

// allowedEntry reports whether an archive entry is one of the two known files, returning
// the flat file name to write; any other path (including "../evil") is ignored.
func allowedEntry(name string) (string, bool) {
	base := filepath.Base(filepath.FromSlash(name))
	for _, n := range executableNames() {
		if base == n {
			return n, true
		}
	}
	return "", false
}

// writeExtracted writes r to dir/name.
func writeExtracted(dir, name string, r io.Reader) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, cerr := io.Copy(out, r)
	cerr2 := out.Close()
	return errors.Join(cerr, cerr2)
}

// swapExecutables moves the two new executables in srcDir over the ones in targetDir,
// keeping each current file as <name>.old; a failed step rolls back what was moved. The
// CLI (names[1]) may be absent next to the app (it can live on PATH); it is then installed
// with no backup. flywheel-desktop itself (names[0]) must be present.
func swapExecutables(targetDir, srcDir string) error {
	names := executableNames()
	type step struct{ cur, backup string }
	var done []step
	rollback := func() {
		for i := len(done) - 1; i >= 0; i-- {
			_ = os.Remove(done[i].cur)
			if done[i].backup != "" {
				_ = os.Rename(done[i].backup, done[i].cur)
			}
		}
	}
	for i, name := range names {
		newf := filepath.Join(srcDir, name)
		if _, err := os.Stat(newf); err != nil {
			rollback()
			return fmt.Errorf("update file %s: %w", name, err)
		}
		cur := filepath.Join(targetDir, name)
		backup := cur + ".old"
		_, statErr := os.Stat(cur)
		if statErr != nil && !os.IsNotExist(statErr) {
			rollback()
			return fmt.Errorf("check %s: %w", cur, statErr)
		}
		if os.IsNotExist(statErr) {
			// No current file to back up: install straight over it. The app itself must
			// still be there, so this is only allowed for the CLI.
			if i == 0 {
				rollback()
				return fmt.Errorf("current %s is missing", name)
			}
			done = append(done, step{cur: cur, backup: ""})
			if err := moveFile(newf, cur); err != nil {
				rollback()
				return fmt.Errorf("install %s: %w", cur, err)
			}
			continue
		}
		if err := os.Rename(cur, backup); err != nil {
			rollback()
			return fmt.Errorf("back up %s: %w", cur, err)
		}
		done = append(done, step{cur: cur, backup: backup})
		if err := moveFile(newf, cur); err != nil {
			rollback()
			return fmt.Errorf("install %s: %w", cur, err)
		}
	}
	return nil
}

// moveFile renames src to dst, copying when the rename crosses volumes.
func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Remove(src)
}

// executableDir is the directory holding this executable, symlinks resolved.
func executableDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Dir(exe), nil
}

// startNew launches the freshly installed flywheel-desktop with the same arguments, then
// quits this process.
func startNew(target string) error {
	exe := filepath.Join(target, executableNames()[0])
	cmd := exec.Command(exe, os.Args[1:]...)
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("restart %s: %w", exe, err)
	}
	application.Get().Quit()
	return nil
}

// RestartToUpdate installs the ready update and restarts, or opens the dmg on macOS.
func (a *App) RestartToUpdate() error {
	update.mu.Lock()
	ready := update.ready
	state := update.info.State
	update.mu.Unlock()
	if state != stateReady || ready == "" {
		return fmt.Errorf("no update is ready to install")
	}
	return restartToUpdate(a, ready)
}
