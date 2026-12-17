package flywheel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// mainEditsSnapshot maps each changed path of wd to its sha, the way run.go
// records a worktree in the dispatched event's snapshot (issue #87).
func mainEditsSnapshot(t *testing.T, wd string) map[string]string {
	t.Helper()
	paths, err := changedPaths(wd)
	if err != nil {
		t.Fatalf("changedPaths(%s) error = %v", wd, err)
	}
	files := map[string]string{}
	for _, p := range paths {
		files[p] = fileSHA(wd, p)
	}
	return files
}

// mainEditsUnit makes a main checkout dir with planned task T1 (owns a.go), a
// committed notes.txt outside its owns, and a second worktree wt that T1 runs
// in, then dispatches T1 there. The snapshot holds the main checkout only:
// run.go leaves the unit's own worktree out of it (issue #1039).
func mainEditsUnit(t *testing.T) (dir, wt string) {
	t.Helper()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	wt = filepath.Join(t.TempDir(), "T1")
	git(t, dir, []string{"worktree", "add", "-b", "fw/T1", wt, "HEAD"})
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatalf("write notes.txt: %v", err)
	}
	git(t, dir, []string{"add", "notes.txt"})
	git(t, dir, []string{"commit", "-m", "notes"})
	if err := AppendEvent(dir, Event{
		TS: "2026-09-12T01:00:00Z", Task: "T1", Kind: "dispatched", Attempt: "r1", Workdir: wt,
		Worktrees: map[string]map[string]string{dir: mainEditsSnapshot(t, dir)},
	}); err != nil {
		t.Fatalf("AppendEvent() dispatched error = %v", err)
	}
	return dir, wt
}

// writeMainEditsRunFile writes T1's run file T1.r1.jsonl with one line whose
// file_path is path.
func writeMainEditsRunFile(t *testing.T, dir, path string) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"file_path": path})
	if err != nil {
		t.Fatal(err)
	}
	writeRunFile(t, dir, "T1.r1.jsonl", string(body)+"\n")
}

// TestMainCheckoutEditAttributed checks a worktree unit passes a file the lead
// creates or edits in the main checkout after dispatch, outside its owns: it
// is a note "<main>: <path> -> lead (main checkout)" and not outside (issue
// #1039), when the unit's run files are readable and none names it. A run file
// that names that file's absolute path keeps it outside, because the worker
// wrote there; so does no run file at all, because nothing shows it is not the
// worker's: the rule fails closed.
func TestMainCheckoutEditAttributed(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, file string
		named      bool
		noRunFile  bool
	}{
		{"untracked", "lead.txt", false, false},
		{"modified", "notes.txt", false, false},
		{"named by a run file", "lead.txt", true, false},
		{"no run file", "lead.txt", false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir, wt := mainEditsUnit(t)
			abs := filepath.Join(dir, tc.file)
			if err := os.WriteFile(abs, []byte("edited\n"), 0o644); err != nil {
				t.Fatalf("write %s: %v", tc.file, err)
			}
			if !tc.noRunFile {
				runPath := filepath.Join(wt, "a.go")
				if tc.named {
					runPath = abs
				}
				writeMainEditsRunFile(t, dir, runPath)
			}
			res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
			if err != nil {
				t.Fatalf("ValidateTask() error = %v", err)
			}
			entry := dir + ": " + tc.file
			if tc.named || tc.noRunFile {
				if res.OwnsOK || len(res.Outside) != 1 || res.Outside[0] != entry || len(res.Attributed) != 0 {
					t.Errorf("OwnsOK = %v, outside = %v, attributed = %v, want [%s] outside and not OK", res.OwnsOK, res.Outside, res.Attributed, entry)
				}
				return
			}
			want := entry + " -> lead (main checkout)"
			if !res.OwnsOK || len(res.Outside) != 0 || len(res.Attributed) != 1 || res.Attributed[0] != want {
				t.Errorf("OwnsOK = %v, outside = %v, attributed = %v, want OK with attributed [%s]", res.OwnsOK, res.Outside, res.Attributed, want)
			}
		})
	}
}

// TestMainCheckoutEditNonWorktree checks a unit that ran in the main checkout
// itself still fails the same untracked lead edit, as before (issue #1039).
func TestMainCheckoutEditNonWorktree(t *testing.T) {
	t.Parallel()
	dir, err := initTask(t, []string{"exit 0"})
	if err != nil {
		t.Fatalf("initTask() error = %v", err)
	}
	if err := AppendEvent(dir, Event{TS: "2026-09-12T01:00:00Z", Task: "T1", Kind: "dispatched", Attempt: "r1"}); err != nil {
		t.Fatalf("AppendEvent() dispatched error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "lead.txt"), []byte("edited\n"), 0o644); err != nil {
		t.Fatalf("write lead.txt: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	if res.OwnsOK || len(res.Outside) != 1 || res.Outside[0] != "lead.txt" || len(res.Attributed) != 0 {
		t.Errorf("OwnsOK = %v, outside = %v, attributed = %v, want [lead.txt] outside and not OK", res.OwnsOK, res.Outside, res.Attributed)
	}
}

// TestMainCheckoutEditOwnTree checks a worktree unit still fails a file outside
// its owns in its own worktree, while the lead's main-checkout edit alongside
// it is only a note (issue #1039). The unit's run file names its own a.go, so
// the main-checkout rule has readable run files to go by.
func TestMainCheckoutEditOwnTree(t *testing.T) {
	t.Parallel()
	dir, wt := mainEditsUnit(t)
	writeMainEditsRunFile(t, dir, filepath.Join(wt, "a.go"))
	if err := os.WriteFile(filepath.Join(wt, "stray.txt"), []byte("stray\n"), 0o644); err != nil {
		t.Fatalf("write stray.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "lead.txt"), []byte("edited\n"), 0o644); err != nil {
		t.Fatalf("write lead.txt: %v", err)
	}
	res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("ValidateTask() error = %v", err)
	}
	want := dir + ": lead.txt -> lead (main checkout)"
	if res.OwnsOK || len(res.Outside) != 1 || res.Outside[0] != "stray.txt" || len(res.Attributed) != 1 || res.Attributed[0] != want {
		t.Errorf("OwnsOK = %v, outside = %v, attributed = %v, want [stray.txt] outside, attributed [%s]", res.OwnsOK, res.Outside, res.Attributed, want)
	}
}
