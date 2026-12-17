package flywheel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeRunFile writes body as <dir>/.flywheel/runs/<name>.
func writeRunFile(t *testing.T, dir, name, body string) {
	t.Helper()
	runs := filepath.Join(dir, ".flywheel", "runs")
	if err := os.MkdirAll(runs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runs, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestUnnamedRunNames checks runNames matches an absolute path in every form a
// run file can carry it, ignores case, reads only the task's own run files,
// and reports ok false without one (issue #1039).
func TestUnnamedRunNames(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeRunFile(t, dir, "a.r1.jsonl", `{"cmd":"cat C:/Work/Fwd/x.go"}`+"\n")
	writeRunFile(t, dir, "a.r2.jsonl", `{"cmd":"type C:\Work\Back\y.go"}`+"\n")
	writeRunFile(t, dir, "a.c1.jsonl", `{"file_path":"C:\\Work\\Esc\\z.go"}`+"\n")
	writeRunFile(t, dir, "a-b.r1.jsonl", `{"file_path":"C:/Work/Other/o.go"}`+"\n")
	writeRunFile(t, dir, "none.r1.jsonl", "{}\n")
	writeRunFile(t, dir, "m1.r1.jsonl", `{"file_path":"D:/x\\y"}`+"\n")
	writeRunFile(t, dir, "m2.r1.jsonl", `{"file_path":"D:\\x/y"}`+"\n")
	cases := []struct {
		name, task, abs string
		named, ok       bool
	}{
		{"mixed slash root, backslash abs", "m1", `D:\x\y`, true, true},
		{"mixed slash root, slash abs", "m1", `D:/x/y`, true, true},
		{"mixed backslash root, backslash abs", "m2", `D:\x\y`, true, true},
		{"mixed backslash root, slash abs", "m2", `D:/x/y`, true, true},
		{"forward slashes", "a", `C:\Work\Fwd\x.go`, true, true},
		{"backslashes", "a", `C:/Work/Back/y.go`, true, true},
		{"json escaped", "a", `C:\Work\Esc\z.go`, true, true},
		{"different case", "a", `c:/work/FWD/X.GO`, true, true},
		{"unrelated path", "a", `C:/Work/Fwd/other.go`, false, true},
		{"other task's run file", "a", `C:/Work/Other/o.go`, false, true},
		{"no run file", "missing", `C:/Work/Fwd/x.go`, false, false},
	}
	for _, tc := range cases {
		named, ok := runNames(dir, tc.task)(tc.abs)
		if named != tc.named || ok != tc.ok {
			t.Errorf("%s: runNames(%q)(%q) = (%v, %v), want (%v, %v)", tc.name, tc.task, tc.abs, named, ok, tc.named, tc.ok)
		}
	}
}

// TestUnnamedSiblingAttributed checks a new file in a snapshotted sibling
// worktree is attributed "-> not in the unit's runs" when the unit's run file
// never names it, and stays outside when the run file names its absolute path
// or the unit has no run file (issue #1039).
func TestUnnamedSiblingAttributed(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		run        func(abs string) string // run file body; "" writes none
		attributed bool
	}{
		{"unnamed", func(string) string { return `{"cmd":"go test ./..."}` + "\n" }, true},
		{"named", func(abs string) string {
			b, _ := json.Marshal(map[string]string{"file_path": abs})
			return string(b) + "\n"
		}, false},
		{"no run file", func(string) string { return "" }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir, err := initTask(t, []string{"exit 0"})
			if err != nil {
				t.Fatalf("initTask() error = %v", err)
			}
			wt := t.TempDir()
			initRepo(t, wt)
			dispatchedWithWorktree(t, dir, wt)
			if err := os.WriteFile(filepath.Join(wt, "stray.json"), []byte("{}\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if body := tc.run(filepath.Join(wt, "stray.json")); body != "" {
				writeRunFile(t, dir, "T1.r1.jsonl", body)
			}
			res, err := ValidateTask(dir, "T1", ValidateOptions{Dir: dir})
			if err != nil {
				t.Fatalf("ValidateTask() error = %v", err)
			}
			entry := wt + ": stray.json"
			if tc.attributed {
				want := entry + " -> not in the unit's runs"
				if len(res.Attributed) != 1 || res.Attributed[0] != want {
					t.Errorf("attributed = %v, want [%s]", res.Attributed, want)
				}
				if len(res.Outside) != 0 || !res.OwnsOK {
					t.Errorf("outside = %v, OwnsOK = %v, want none and true", res.Outside, res.OwnsOK)
				}
				return
			}
			if len(res.Outside) != 1 || res.Outside[0] != entry || res.OwnsOK {
				t.Errorf("outside = %v, OwnsOK = %v, want [%s] and false", res.Outside, res.OwnsOK, entry)
			}
			for _, a := range res.Attributed {
				if strings.Contains(a, "stray.json") {
					t.Errorf("attributed = %v, want no stray.json entry", res.Attributed)
				}
			}
		})
	}
}
