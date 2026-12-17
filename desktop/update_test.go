package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// resetUpdate clears the shared update state for a test.
func resetUpdate() {
	update.release = nil
	update.ready = ""
	update.info = UpdateInfo{State: stateIdle}
}

func setVersion(t *testing.T, v string) {
	t.Helper()
	version = v
	t.Cleanup(func() { version = "dev" })
}

func setBase(t *testing.T, base string) {
	t.Helper()
	updateAPIBase = base
	t.Cleanup(func() { updateAPIBase = realUpdateAPIBase })
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func assertContent(t *testing.T, path, want string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if string(b) != want {
		t.Errorf("%s = %q, want %q", path, b, want)
	}
}

func TestCompareVersion(t *testing.T) {
	t.Parallel()
	cases := []struct {
		a, b string
		want int
	}{
		{"0.9.0", "0.10.0", -1},
		{"1.0.0", "0.99.0", 1},
		{"0.89.0", "0.89.0", 0},
		{"v1.2.3", "v1.2.4", -1},
		{"1.2", "1.2.0", 0},
		{"1.0.0", "1.0.0.0", 0},
	}
	for _, c := range cases {
		if got := compareVersion(c.a, c.b); got != c.want {
			t.Errorf("compareVersion(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestUpdateAssetName(t *testing.T) {
	t.Parallel()
	got := updateAssetName("0.89.0")
	var want string
	switch runtime.GOOS {
	case "windows":
		want = "flywheel-desktop-0.89.0-windows-" + runtime.GOARCH + ".zip"
	case "linux":
		want = "flywheel-desktop-0.89.0-linux-" + runtime.GOARCH + ".tar.gz"
	case "darwin":
		want = "flywheel-desktop-0.89.0-macos-universal.dmg"
	}
	if got != want {
		t.Errorf("updateAssetName = %q, want %q", got, want)
	}
	if !strings.Contains(got, "0.89.0") {
		t.Errorf("updateAssetName %q misses the version", got)
	}
}

func TestCheckUpdateURL(t *testing.T) {
	t.Parallel()
	cases := []struct {
		raw string
		ok  bool
	}{
		{"https://github.com/suzworx/flywheel/releases/download/v1/a.zip", true},
		{"https://api.github.com/repos/suzworx/flywheel/releases/latest", true},
		{"https://objects.githubusercontent.com/x", true},
		{"https://release-assets.githubusercontent.com/x", true},
		{"http://github.com/x", false},           // not https
		{"https://evil.com/x", false},            // disallowed host
		{"https://github.com.evil.com/x", false}, // lookalike subdomain
		{"ftp://github.com/x", false},            // wrong scheme
	}
	for _, c := range cases {
		u, err := url.Parse(c.raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := checkUpdateURL(u); (err == nil) != c.ok {
			t.Errorf("checkUpdateURL(%q) = %v, want ok=%v", c.raw, err, c.ok)
		}
	}
}

func buildZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	zw := zip.NewWriter(out)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

func buildTarGz(t *testing.T, path string, files map[string]string) {
	t.Helper()
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	for name, content := range files {
		hdr := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(content)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
}

func checkExtracted(t *testing.T, dir string, names [2]string) {
	t.Helper()
	assertContent(t, filepath.Join(dir, names[0]), "desktop")
	assertContent(t, filepath.Join(dir, names[1]), "cli")
	for _, bad := range []string{"evil", "ignore.txt", "subdir"} {
		if _, err := os.Stat(filepath.Join(dir, bad)); !os.IsNotExist(err) {
			t.Errorf("unexpected extracted path %s", bad)
		}
	}
}

func TestExtractKeepsOnlyKnownNames(t *testing.T) {
	t.Parallel()
	names := executableNames()
	files := map[string]string{
		names[0]:            "desktop",
		names[1]:            "cli",
		"../evil":           "bad",
		"subdir/ignore.txt": "no",
	}
	t.Run("zip", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		archive := filepath.Join(dir, "a.zip")
		buildZip(t, archive, files)
		dest := filepath.Join(dir, "out")
		if err := extractZip(dest, archive); err != nil {
			t.Fatal(err)
		}
		checkExtracted(t, dest, names)
	})
	t.Run("tar.gz", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		archive := filepath.Join(dir, "a.tar.gz")
		buildTarGz(t, archive, files)
		dest := filepath.Join(dir, "out")
		if err := extractTarGz(dest, archive); err != nil {
			t.Fatal(err)
		}
		checkExtracted(t, dest, names)
	})
}

func TestSwapExecutables(t *testing.T) {
	t.Parallel()
	names := executableNames()
	write := func(dir, name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("success", func(t *testing.T) {
		t.Parallel()
		target, src := t.TempDir(), t.TempDir()
		write(target, names[0], "old-desktop")
		write(target, names[1], "old-cli")
		write(src, names[0], "new-desktop")
		write(src, names[1], "new-cli")
		if err := swapExecutables(target, src); err != nil {
			t.Fatal(err)
		}
		assertContent(t, filepath.Join(target, names[0]), "new-desktop")
		assertContent(t, filepath.Join(target, names[1]), "new-cli")
		assertContent(t, filepath.Join(target, names[0]+".old"), "old-desktop")
		assertContent(t, filepath.Join(target, names[1]+".old"), "old-cli")
	})
	t.Run("rollback", func(t *testing.T) {
		t.Parallel()
		target, src := t.TempDir(), t.TempDir()
		write(target, names[0], "old-desktop")
		write(target, names[1], "old-cli")
		write(src, names[0], "new-desktop") // names[1] missing: the swap fails partway
		if err := swapExecutables(target, src); err == nil {
			t.Fatal("swap with a missing file: want an error")
		}
		assertContent(t, filepath.Join(target, names[0]), "old-desktop")
		assertContent(t, filepath.Join(target, names[1]), "old-cli")
		for _, n := range names {
			if _, err := os.Stat(filepath.Join(target, n+".old")); !os.IsNotExist(err) {
				t.Errorf("leftover backup %s.old after rollback", n)
			}
		}
	})
}

// servedRelease is an httptest server standing in for the GitHub API and asset download.
type servedRelease struct {
	srv  *httptest.Server
	reqs atomic.Int64 // how many times /releases/latest was fetched
}

func serveRelease(t *testing.T, latest, assetName string, assetBody []byte, checksums string) *servedRelease {
	t.Helper()
	r := &servedRelease{}
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/releases/latest":
			r.reqs.Add(1)
			json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v" + latest,
				"html_url": "https://github.com/suzworx/flywheel/releases/tag/v" + latest,
				"body":     "release notes",
				"assets": []map[string]any{
					{"name": assetName, "browser_download_url": r.srv.URL + "/" + assetName, "size": len(assetBody)},
					{"name": "desktop-checksums.txt", "browser_download_url": r.srv.URL + "/desktop-checksums.txt", "size": len(checksums)},
				},
			})
		case "/desktop-checksums.txt":
			w.Write([]byte(checksums))
		case "/" + assetName:
			w.Write(assetBody)
		default:
			http.NotFound(w, req)
		}
	}))
	return r
}

// buildAsset builds the platform's update archive carrying the two known files.
func buildAsset(t *testing.T) []byte {
	t.Helper()
	names := executableNames()
	files := map[string]string{names[0]: "new-desktop", names[1]: "new-cli"}
	var buf bytes.Buffer
	switch runtime.GOOS {
	case "windows":
		zw := zip.NewWriter(&buf)
		for name, content := range files {
			w, err := zw.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte(content)); err != nil {
				t.Fatal(err)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
	case "linux":
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		for name, content := range files {
			hdr := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(content)), Typeflag: tar.TypeReg}
			if err := tw.WriteHeader(hdr); err != nil {
				t.Fatal(err)
			}
			if _, err := tw.Write([]byte(content)); err != nil {
				t.Fatal(err)
			}
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := gz.Close(); err != nil {
			t.Fatal(err)
		}
	default: // darwin: a dmg is not extracted
		return []byte("dmg-bytes")
	}
	return buf.Bytes()
}

func TestDevBuildNeverUpdates(t *testing.T) {
	// not parallel: mutates version, updateAPIBase and the shared update state
	setVersion(t, "dev")
	resetUpdate()
	r := serveRelease(t, "0.2.0", updateAssetName("0.2.0"), []byte("x"), "0  x\n")
	defer r.srv.Close()
	setBase(t, r.srv.URL)

	a := NewApp("", "flywheel", time.Now)
	info, err := a.CheckForUpdate()
	if err != nil {
		t.Fatal(err)
	}
	if info.State != stateDev || info.Available {
		t.Errorf("dev build = %+v, want state dev and no update", info)
	}
	if r.reqs.Load() != 0 {
		t.Errorf("dev build hit the network %d times", r.reqs.Load())
	}
}

func TestDownloadUpdateChecksumMismatch(t *testing.T) {
	// not parallel: mutates version, updateAPIBase and the shared update state
	setVersion(t, "0.1.0")
	resetUpdate()
	latest := "0.2.0"
	assetName := updateAssetName(latest)
	assetBody := []byte("the new program")
	r := serveRelease(t, latest, assetName, assetBody, strings.Repeat("0", 64)+"  "+assetName+"\n")
	defer r.srv.Close()
	setBase(t, r.srv.URL)

	a := NewApp("", "flywheel", time.Now)
	a.settingsDir = t.TempDir()

	if _, err := a.CheckForUpdate(); err != nil {
		t.Fatal(err)
	}
	info, err := a.DownloadUpdate()
	if err == nil {
		t.Fatalf("DownloadUpdate with a bad checksum: want an error, got %+v", info)
	}
	if info.State != stateError {
		t.Errorf("state = %q, want %q", info.State, stateError)
	}
	if _, err := os.Stat(filepath.Join(a.updateDir(latest), assetName)); !os.IsNotExist(err) {
		t.Errorf("downloaded file still present after a checksum mismatch")
	}
}

func TestUpdateStatusChecksWhenStale(t *testing.T) {
	// not parallel: mutates version, updateAPIBase and the shared update state
	setVersion(t, "0.1.0")
	resetUpdate()
	latest := "0.2.0"
	assetName := updateAssetName(latest)
	assetBody := []byte("payload")
	r := serveRelease(t, latest, assetName, assetBody, sha256Hex(assetBody)+"  "+assetName+"\n")
	defer r.srv.Close()
	setBase(t, r.srv.URL)

	clock := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	a := NewApp("", "flywheel", func() time.Time { return clock })
	a.settingsDir = t.TempDir()

	info, err := a.UpdateStatus()
	if err != nil {
		t.Fatal(err)
	}
	if info.State != stateAvailable || !info.Available {
		t.Errorf("first status = %+v, want available", info)
	}
	if r.reqs.Load() != 1 {
		t.Fatalf("first status fetched the release %d times, want 1", r.reqs.Load())
	}

	if _, err := a.UpdateStatus(); err != nil {
		t.Fatal(err)
	}
	if r.reqs.Load() != 1 {
		t.Errorf("a fresh status fetched again: %d requests", r.reqs.Load())
	}

	clock = clock.Add(25 * time.Hour)
	if _, err := a.UpdateStatus(); err != nil {
		t.Fatal(err)
	}
	if r.reqs.Load() != 2 {
		t.Errorf("a stale status fetched %d times, want 2", r.reqs.Load())
	}
}

func TestSetUpdateChecksPersists(t *testing.T) {
	// not parallel: mutates the shared update state
	resetUpdate()
	a := NewApp("", "flywheel", time.Now)
	a.settingsDir = t.TempDir()

	info, err := a.SetUpdateChecks(false)
	if err != nil {
		t.Fatal(err)
	}
	if info.Checks {
		t.Errorf("SetUpdateChecks(false) returned checks true")
	}
	s, err := LoadSettings(a.settingsDir)
	if err != nil {
		t.Fatal(err)
	}
	if s.UpdateChecks == nil || *s.UpdateChecks {
		t.Errorf("UpdateChecks not persisted off: %+v", s.UpdateChecks)
	}

	if info, err := a.SetUpdateChecks(true); err != nil || !info.Checks {
		t.Errorf("SetUpdateChecks(true) = %+v, %v", info, err)
	}
	s, _ = LoadSettings(a.settingsDir)
	if s.UpdateChecks == nil || !*s.UpdateChecks {
		t.Errorf("UpdateChecks not persisted on: %+v", s.UpdateChecks)
	}
}

func TestDownloadUpdateExtractsAndIsReady(t *testing.T) {
	// not parallel: mutates version, updateAPIBase and the shared update state
	setVersion(t, "0.1.0")
	resetUpdate()
	latest := "0.2.0"
	assetName := updateAssetName(latest)
	assetBody := buildAsset(t)
	r := serveRelease(t, latest, assetName, assetBody, sha256Hex(assetBody)+"  "+assetName+"\n")
	defer r.srv.Close()
	setBase(t, r.srv.URL)

	a := NewApp("", "flywheel", time.Now)
	a.settingsDir = t.TempDir()

	if _, err := a.CheckForUpdate(); err != nil {
		t.Fatal(err)
	}
	info, err := a.DownloadUpdate()
	if err != nil {
		t.Fatal(err)
	}
	if info.State != stateReady {
		t.Fatalf("state = %q, want %q", info.State, stateReady)
	}
	dir := a.updateDir(latest)
	if runtime.GOOS == "darwin" {
		assertContent(t, filepath.Join(dir, assetName), string(assetBody))
		return
	}
	names := executableNames()
	assertContent(t, filepath.Join(dir, names[0]), "new-desktop")
	assertContent(t, filepath.Join(dir, names[1]), "new-cli")
}

func TestUpdateStatusAutoCheckFailureIsNotAnError(t *testing.T) {
	// not parallel: mutates version, updateAPIBase and the shared update state
	setVersion(t, "0.1.0")
	resetUpdate()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusInternalServerError)
	}))
	defer srv.Close()
	setBase(t, srv.URL)

	a := NewApp("", "flywheel", time.Now)
	a.settingsDir = t.TempDir()

	info, err := a.UpdateStatus()
	if err != nil {
		t.Fatalf("automatic check failure returned an error: %v", err)
	}
	if info.State != stateError || info.Error == "" {
		t.Errorf("info = %+v, want state error with an Error", info)
	}
	s, _ := LoadSettings(a.settingsDir)
	if !s.LastUpdateCheck.IsZero() {
		t.Errorf("LastUpdateCheck recorded after a failed automatic check: %v", s.LastUpdateCheck)
	}

	if _, err := a.CheckForUpdate(); err == nil {
		t.Error("CheckForUpdate: want the error on a failed check")
	}
}

func TestSwapExecutablesMissingCLI(t *testing.T) {
	t.Parallel()
	names := executableNames()
	write := func(dir, name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("cli absent installs without backup", func(t *testing.T) {
		t.Parallel()
		target, src := t.TempDir(), t.TempDir()
		write(target, names[0], "old-desktop") // no CLI next to the app
		write(src, names[0], "new-desktop")
		write(src, names[1], "new-cli")
		if err := swapExecutables(target, src); err != nil {
			t.Fatal(err)
		}
		assertContent(t, filepath.Join(target, names[0]), "new-desktop")
		assertContent(t, filepath.Join(target, names[0]+".old"), "old-desktop")
		assertContent(t, filepath.Join(target, names[1]), "new-cli")
		if _, err := os.Stat(filepath.Join(target, names[1]+".old")); !os.IsNotExist(err) {
			t.Errorf("unexpected %s.old for a file installed with no backup", names[1])
		}
	})

	t.Run("desktop must exist", func(t *testing.T) {
		t.Parallel()
		target, src := t.TempDir(), t.TempDir()
		write(target, names[1], "old-cli") // only the CLI, no desktop
		write(src, names[0], "new-desktop")
		write(src, names[1], "new-cli")
		if err := swapExecutables(target, src); err == nil {
			t.Fatal("swap with the desktop missing: want an error")
		}
		if _, err := os.Stat(filepath.Join(target, names[0])); !os.IsNotExist(err) {
			t.Errorf("desktop was installed despite a missing current file")
		}
		assertContent(t, filepath.Join(target, names[1]), "old-cli")
	})
}

func TestDownloadUpdateWhileDownloading(t *testing.T) {
	// not parallel: mutates version, updateAPIBase and the shared update state
	setVersion(t, "0.1.0")
	resetUpdate()
	latest := "0.2.0"
	assetName := updateAssetName(latest)
	assetBody := buildAsset(t)
	checksums := sha256Hex(assetBody) + "  " + assetName + "\n"

	release := make(chan struct{})
	assetStarted := make(chan struct{})
	var hits atomic.Int64
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v" + latest,
				"html_url": "https://github.com/suzworx/flywheel/releases/tag/v" + latest,
				"body":     "notes",
				"assets": []map[string]any{
					{"name": assetName, "browser_download_url": srv.URL + "/" + assetName, "size": len(assetBody)},
					{"name": "desktop-checksums.txt", "browser_download_url": srv.URL + "/desktop-checksums.txt", "size": len(checksums)},
				},
			})
		case "/desktop-checksums.txt":
			w.Write([]byte(checksums))
		case "/" + assetName:
			if hits.Add(1) == 1 {
				close(assetStarted)
			}
			<-release
			w.Write(assetBody)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	setBase(t, srv.URL)

	a := NewApp("", "flywheel", time.Now)
	a.settingsDir = t.TempDir()

	if _, err := a.CheckForUpdate(); err != nil {
		t.Fatal(err)
	}

	type result struct {
		info UpdateInfo
		err  error
	}
	done := make(chan result, 1)
	go func() {
		info, err := a.DownloadUpdate()
		done <- result{info, err}
	}()

	select {
	case <-assetStarted:
	case <-time.After(10 * time.Second):
		t.Fatal("first download never reached the asset")
	}

	info, err := a.DownloadUpdate()
	if err != nil {
		t.Fatal(err)
	}
	if info.State != stateDownloading {
		t.Errorf("second DownloadUpdate state = %q, want %q", info.State, stateDownloading)
	}
	if hits.Load() != 1 {
		t.Errorf("second DownloadUpdate started another download: %d asset hits", hits.Load())
	}

	close(release)
	res := <-done
	if res.err != nil {
		t.Fatalf("first DownloadUpdate: %v", res.err)
	}
	if res.info.State != stateReady {
		t.Errorf("first DownloadUpdate = %+v, want state ready", res.info)
	}
}

func TestSettingsPreserveOtherFields(t *testing.T) {
	// not parallel: SetUpdateChecks mutates the shared update state
	resetUpdate()
	a := NewApp("", "flywheel", time.Now)
	a.settingsDir = t.TempDir()
	proj := t.TempDir()

	// turn checks off, then remember a project: UpdateChecks stays off
	if _, err := a.SetUpdateChecks(false); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SwitchProject(proj); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSettings(a.settingsDir)
	if err != nil {
		t.Fatal(err)
	}
	if s.UpdateChecks == nil || *s.UpdateChecks {
		t.Errorf("UpdateChecks lost after switching project: %+v", s.UpdateChecks)
	}
	if s.Last != proj || len(s.Recent) == 0 {
		t.Errorf("Last/Recent not recorded: last=%q recent=%v", s.Last, s.Recent)
	}

	// the reverse: switch to another project, then change checks; Last and Recent stay
	proj2 := t.TempDir()
	if _, err := a.SwitchProject(proj2); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetUpdateChecks(true); err != nil {
		t.Fatal(err)
	}
	s, _ = LoadSettings(a.settingsDir)
	if s.Last != proj2 {
		t.Errorf("Last lost after SetUpdateChecks: %q", s.Last)
	}
	if len(s.Recent) < 2 {
		t.Errorf("Recent lost after SetUpdateChecks: %v", s.Recent)
	}
	if s.UpdateChecks == nil || !*s.UpdateChecks {
		t.Errorf("UpdateChecks not set on: %+v", s.UpdateChecks)
	}
}
