package flywheel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestIntegrationStaleWarning: a configured integration branch rel that
// resolves warns when the checkout is on another branch, or when rel is
// already merged into origin/main; a checkout on rel, a detached HEAD and an
// unmerged rel stay silent.
func TestIntegrationStaleWarning(t *testing.T) {
	t.Parallel()
	// repo is a main repository with a second branch rel at the same commit.
	repo := func(t *testing.T) (dir, tip string) {
		dir = branchRepo(t, "main")
		git(t, dir, []string{"branch", "rel"})
		return dir, git(t, dir, []string{"rev-parse", "HEAD"})
	}
	// check asserts the warning for rel: none when want is empty, else one that
	// contains every want substring.
	check := func(t *testing.T, dir string, want ...string) {
		t.Helper()
		got := integrationStaleWarning(dir, "rel")
		if len(want) == 0 {
			if got != "" {
				t.Errorf("warning = %q; want none", got)
			}
			return
		}
		if got == "" {
			t.Fatalf("warning = \"\"; want one naming %q", want)
		}
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("warning = %q; want it to contain %q", got, w)
			}
		}
	}
	t.Run("on the branch, no origin", func(t *testing.T) {
		t.Parallel()
		dir, _ := repo(t)
		git(t, dir, []string{"checkout", "-q", "rel"})
		check(t, dir)
	})
	t.Run("on another branch", func(t *testing.T) {
		t.Parallel()
		dir, _ := repo(t)
		check(t, dir, "rel", "main", "flywheel config set integration.branch main")
	})
	t.Run("merged into origin/main", func(t *testing.T) {
		t.Parallel()
		dir, tip := repo(t)
		git(t, dir, []string{"checkout", "-q", "rel"})
		git(t, dir, []string{"update-ref", "refs/remotes/origin/main", tip})
		check(t, dir, "merged into origin/main", "flywheel config set integration.branch main")
	})
	t.Run("extra commit not on origin/main", func(t *testing.T) {
		t.Parallel()
		dir, mainTip := repo(t)
		git(t, dir, []string{"checkout", "-q", "rel"})
		git(t, dir, []string{"commit", "-q", "--allow-empty", "-m", "extra"})
		git(t, dir, []string{"update-ref", "refs/remotes/origin/main", mainTip})
		check(t, dir)
	})
	t.Run("detached HEAD", func(t *testing.T) {
		t.Parallel()
		dir, tip := repo(t)
		git(t, dir, []string{"checkout", "-q", "--detach", tip})
		check(t, dir)
	})
}

// TestDoctorIntegrationStale: doctor's warning for a configured, resolving
// integration branch is the stale warning, and its line names the branch.
func TestDoctorIntegrationStale(t *testing.T) {
	t.Parallel()
	dir := branchRepo(t, "main")
	git(t, dir, []string{"branch", "rel"})
	setIntegration(t, dir, "rel")
	line, w := DoctorIntegrationBranch(dir)
	if line != "integration branch: rel (integration.branch)" {
		t.Errorf("line = %q", line)
	}
	for _, want := range []string{"rel", "main", "flywheel config set integration.branch main"} {
		if !strings.Contains(w, want) {
			t.Errorf("warning = %q; want it to contain %q", w, want)
		}
	}
	git(t, dir, []string{"checkout", "-q", "rel"})
	git(t, dir, []string{"update-ref", "refs/remotes/origin/main", git(t, dir, []string{"rev-parse", "HEAD"})})
	if _, w := DoctorIntegrationBranch(dir); !strings.Contains(w, "merged into origin/main") {
		t.Errorf("merged warning = %q; want it to name origin/main", w)
	}
}

// TestTaskWorktreeStaleIntegrationWarning: a dispatch whose integration.branch
// is stale still starts the task from it and says so in the note; it never
// refuses.
func TestTaskWorktreeStaleIntegrationWarning(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, err := Init(dir, false); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	initRepo(t, dir)
	git(t, dir, []string{"branch", "-M", "main"})
	git(t, dir, []string{"branch", "rel"})
	setIntegration(t, dir, "rel")
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".flywheel/\nflywheel.md\n"), 0o644); err != nil {
		t.Fatalf("write .gitignore: %v", err)
	}

	wt, note, err := TaskWorktreeFromNote(dir, "S1", "")
	if err != nil {
		t.Fatalf("TaskWorktreeFromNote() error = %v", err)
	}
	for _, want := range []string{"starts from rel (integration.branch)", "warning: integration.branch is rel but the checkout is on main"} {
		if !strings.Contains(note, want) {
			t.Errorf("note = %q, want it to contain %q", note, want)
		}
	}
	if _, err := os.Stat(wt); err != nil {
		t.Errorf("worktree directory does not exist: %v", err)
	}
}
