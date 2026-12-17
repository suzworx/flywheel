package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSettingsRoundTrip(t *testing.T) {
	t.Parallel()
	cfg := filepath.Join(t.TempDir(), "flywheel-desktop")
	if s, err := LoadSettings(cfg); err != nil || s.Last != "" || len(s.Recent) != 0 {
		t.Fatalf("LoadSettings on a missing file = %+v, %v; want empty, nil", s, err)
	}
	want := Settings{Last: "/a", Recent: []string{"/a", "/b"}}
	if err := SaveSettings(cfg, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSettings(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip = %+v, want %+v", got, want)
	}
	tmps, _ := filepath.Glob(filepath.Join(cfg, "*.tmp"))
	if len(tmps) != 0 {
		t.Errorf("temp files left behind: %v", tmps)
	}
}

func TestAddRecentCapsAndDedupes(t *testing.T) {
	t.Parallel()
	var r []string
	for i := 0; i < 12; i++ {
		r = AddRecent(r, fmt.Sprintf("/p%d", i))
	}
	if len(r) != maxRecent {
		t.Fatalf("len = %d, want %d: %v", len(r), maxRecent, r)
	}
	if r[0] != "/p11" || r[maxRecent-1] != "/p4" {
		t.Errorf("order = %v, want /p11 first and /p4 last", r)
	}
	r = AddRecent(r, "/p7")
	if r[0] != "/p7" || len(r) != maxRecent {
		t.Errorf("re-adding /p7 = %v", r)
	}
	n := 0
	for _, p := range r {
		if p == "/p7" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("/p7 appears %d times in %v", n, r)
	}
}

func TestStartDir(t *testing.T) {
	t.Parallel()
	ledger := ledgerDir(t)
	plain := t.TempDir()
	gone := filepath.Join(plain, "gone")
	cases := []struct {
		name, arg string
		s         Settings
		cwd, want string
	}{
		{"flag wins", plain, Settings{Last: ledger}, ledger, plain},
		{"last project", "", Settings{Last: ledger}, plain, ledger},
		{"last gone, cwd has ledger", "", Settings{Last: gone}, ledger, ledger},
		{"cwd without ledger", "", Settings{}, plain, ""},
	}
	for _, c := range cases {
		got, err := StartDir(c.arg, c.s, c.cwd)
		if err != nil || got != c.want {
			t.Errorf("%s: StartDir = %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}

func TestSwitchProject(t *testing.T) {
	t.Parallel()
	cfg := t.TempDir()
	a := NewApp("", fakeFlywheel(t, nil), time.Now)
	a.settingsDir = cfg
	var mu sync.Mutex
	var titles []string
	a.setTitle = func(s string) { mu.Lock(); titles = append(titles, s); mu.Unlock() }

	with, without := ledgerDir(t), t.TempDir()
	info, err := a.SwitchProject(with)
	if err != nil {
		t.Fatal(err)
	}
	if info.Dir != with || !info.HasLedger || info.Name != filepath.Base(with) {
		t.Errorf("switch to a ledger dir = %+v", info)
	}
	info, err = a.SwitchProject(without)
	if err != nil {
		t.Fatal(err)
	}
	if info.Dir != without || info.HasLedger {
		t.Errorf("switch to a plain dir = %+v", info)
	}
	if !reflect.DeepEqual(info.Recent, []string{without, with}) {
		t.Errorf("recent = %v, want [%s %s]", info.Recent, without, with)
	}
	if _, err := a.SwitchProject(filepath.Join(without, "missing")); err == nil {
		t.Error("switch to a missing dir: want an error")
	}
	if a.projectDir() != without {
		t.Errorf("a failed switch moved the project to %q", a.projectDir())
	}
	s, err := LoadSettings(cfg)
	if err != nil || s.Last != without {
		t.Errorf("settings = %+v, %v; want last %s", s, err, without)
	}
	mu.Lock()
	defer mu.Unlock()
	if want := []string{windowTitle(with), windowTitle(without)}; !reflect.DeepEqual(titles, want) {
		t.Errorf("titles = %q, want %q", titles, want)
	}
}

func TestSwitchProjectDropsTheOldProjectsReads(t *testing.T) {
	t.Parallel()
	a := NewApp("", fakeFlywheel(t, nil), time.Now)
	one, two := ledgerDir(t), ledgerDir(t)
	if _, err := a.SwitchProject(one); err != nil {
		t.Fatal(err)
	}
	if _, err := a.cached(one, minPoll, "status"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SwitchProject(two); err != nil {
		t.Fatal(err)
	}
	res, err := a.Run("status")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Output, filepath.Base(two)) {
		t.Errorf("after the switch flywheel ran in the wrong dir:\n%s", res.Output)
	}
}

func TestOpenProjectCancelledKeepsTheProject(t *testing.T) {
	t.Parallel()
	dir := ledgerDir(t)
	a := NewApp(dir, fakeFlywheel(t, nil), time.Now)
	a.pickDir = func(string) (string, error) { return "", nil }
	info, err := a.OpenProject()
	if err != nil || info.Dir != dir {
		t.Errorf("cancelled OpenProject = %+v, %v; want dir %s", info, err, dir)
	}
	a.pickDir = func(string) (string, error) { return "", errors.New("cancelled by user") }
	if info, err := a.OpenProject(); err != nil || info.Dir != dir {
		t.Errorf("OpenProject cancelled with the Windows error = %+v, %v; want dir %s, no error", info, err, dir)
	}
	other := t.TempDir()
	a.pickDir = func(string) (string, error) { return other, nil }
	if info, err := a.OpenProject(); err != nil || info.Dir != other {
		t.Errorf("OpenProject = %+v, %v; want dir %s", info, err, other)
	}
}

func TestNoProjectErrors(t *testing.T) {
	t.Parallel()
	a := NewApp("", fakeFlywheel(t, nil), time.Now)
	info, err := a.Project()
	if err != nil || info.Dir != "" || info.Recent == nil {
		t.Errorf("Project with none open = %+v, %v; want empty dir, non-nil recent", info, err)
	}
	calls := map[string]func() error{
		"Run":     func() error { _, err := a.Run("status"); return err },
		"Units":   func() error { _, err := a.Units(); return err },
		"Workers": func() error { _, err := a.Workers(); return err },
		"Unit":    func() error { _, err := a.Unit("x"); return err },
		"Factory": func() error { _, err := a.Factory(); return err },
		"Cost":    func() error { _, err := a.Cost(); return err },
		"Act":     func() error { _, err := a.Act("validate", "x", ""); return err },
		"Approve": func() error { _, err := a.Approve("x", "body"); return err },
		"Turns":   func() error { _, err := a.Turns("x", "1", 0); return err },
		"Ask":     func() error { _, err := a.Ask("hi"); return err },
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, errNoProject) {
			t.Errorf("%s with no project: err = %v, want %q", name, err, errNoProject)
		}
	}
	if _, err := os.Stat(filepath.Join(".flywheel", "briefs", "x.txt")); err == nil {
		t.Error("Approve with no project wrote a brief into the working directory")
	}
}

func TestMergePath(t *testing.T) {
	t.Parallel()
	cases := []struct {
		login, current string
		extra          []string
		want           string
	}{
		{"/opt/homebrew/bin:/usr/bin", "/usr/bin:/bin", []string{"/usr/local/bin", "/bin"},
			"/opt/homebrew/bin:/usr/bin:/bin:/usr/local/bin"},
		{"", "/usr/bin:/bin", nil, "/usr/bin:/bin"},
		{"/a::/b/", "/b:/a", []string{"", "/c"}, "/a:/b/:/c"},
	}
	for _, c := range cases {
		if got := MergePath(":", c.login, c.current, c.extra); got != c.want {
			t.Errorf("MergePath(%q, %q, %q) = %q, want %q", c.login, c.current, c.extra, got, c.want)
		}
	}
	if got := shellPath("motd noise\n" + pathMarker + "/x:/y\n"); got != "/x:/y" {
		t.Errorf("shellPath = %q", got)
	}
	if got := shellPath("no marker"); got != "" {
		t.Errorf("shellPath without a marker = %q", got)
	}
}
