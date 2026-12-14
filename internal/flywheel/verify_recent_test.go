package flywheel

import (
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"
)

func TestRecentTasksSinceFiltersLandedAndInspected(t *testing.T) {
	t.Parallel()
	since := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	events := []Event{
		{TS: "2026-02-01T00:00:00Z", Task: "before", Kind: "landed"},
		{TS: "2026-03-01T00:00:00Z", Task: "edge", Kind: "landed"},
		{TS: "2026-04-01T00:00:00Z", Task: "a", Kind: "landed"},
		{TS: "2026-04-02T00:00:00Z", Task: "b", Kind: "inspected"},
		{TS: "2026-04-03T00:00:00Z", Task: "a", Kind: "inspected"},
		{TS: "2026-04-04T00:00:00Z", Task: "c", Kind: "planned"},
		{TS: "2026-04-05T00:00:00Z", Task: "d", Kind: "dispatched"},
		{TS: "not-a-time", Task: "bad", Kind: "landed"},
		{TS: "2026-02-15T00:00:00Z", Task: "early", Kind: "inspected"},
	}
	if got, want := RecentTasks(events, since), []string{"a", "b"}; !slices.Equal(got, want) {
		t.Errorf("RecentTasks since %s = %v, want %v", since, got, want)
	}
	if got, want := RecentTasks(events, time.Time{}), []string{"before", "edge", "a", "b", "early"}; !slices.Equal(got, want) {
		t.Errorf("RecentTasks with zero since = %v, want %v", got, want)
	}
}

func TestLastReleaseTagNoTag(t *testing.T) {
	t.Parallel()
	dir := gitTestRepo(t)
	gitTestRun(t, dir, nil, "commit", "-q", "--allow-empty", "-m", "first")
	if tag, at, ok := LastReleaseTag(dir); ok {
		t.Errorf("LastReleaseTag with no tag = (%q, %s, true), want ok false", tag, at)
	}
}

func TestLastReleaseTagNewest(t *testing.T) {
	t.Parallel()
	dir := gitTestRepo(t)
	gitTestRun(t, dir, []string{"GIT_AUTHOR_DATE=2026-01-01T10:00:00Z", "GIT_COMMITTER_DATE=2026-01-01T10:00:00Z"},
		"commit", "-q", "--allow-empty", "-m", "first")
	gitTestRun(t, dir, nil, "tag", "v0.1.0")
	gitTestRun(t, dir, []string{"GIT_AUTHOR_DATE=2026-03-01T10:00:00Z", "GIT_COMMITTER_DATE=2026-03-01T10:00:00Z"},
		"commit", "-q", "--allow-empty", "-m", "second")
	gitTestRun(t, dir, nil, "tag", "v0.2.0")
	tag, at, ok := LastReleaseTag(dir)
	if !ok || tag != "v0.2.0" {
		t.Fatalf("LastReleaseTag = (%q, %s, %v), want v0.2.0 ok", tag, at, ok)
	}
	if want := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC); !at.Equal(want) {
		t.Errorf("LastReleaseTag time = %s, want %s", at, want)
	}
}

func TestLastReleaseTagNotRepository(t *testing.T) {
	t.Parallel()
	if tag, at, ok := LastReleaseTag(t.TempDir()); ok {
		t.Errorf("LastReleaseTag outside a repository = (%q, %s, true), want ok false", tag, at)
	}
}

// gitTestRepo returns a fresh temp repository with no commits.
func gitTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitTestRun(t, dir, nil, "init", "-q")
	return dir
}

// gitTestRun runs git in dir with a fixed identity and LF line endings; env
// entries are added to the inherited environment for this command only.
func gitTestRun(t *testing.T, dir string, env []string, args ...string) {
	t.Helper()
	full := append([]string{"-C", dir, "-c", "core.autocrlf=false", "-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Env = append(os.Environ(), env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
