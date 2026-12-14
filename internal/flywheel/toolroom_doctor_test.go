package flywheel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// doctorInstalled is a temp repo whose tree tools/alpha is vetted, approved and
// installed at .claude/skills/alpha. It returns the repo, the tree's ledger key
// and the install dir, relative to the repo.
func doctorInstalled(t *testing.T) (dir, key, dest string) {
	t.Helper()
	dir = statusRepo(t)
	tree := statusTree(t, dir, "tools/alpha", "alpha v1\n")
	statusVet(t, dir, tree, "approve")
	key = statusKey(t, dir, tree)
	dest = ".claude/skills/alpha"
	statusTree(t, dir, dest, "alpha v1\n")
	sha, err := TreeHash(tree)
	if err != nil {
		t.Fatal(err)
	}
	if err := AppendEvent(dir, Event{Kind: "tool_installed", Path: key, SHA256: sha, Paths: []string{dest}}); err != nil {
		t.Fatal(err)
	}
	return dir, key, dest
}

func TestDoctorToolroomWarningsNoDrift(t *testing.T) {
	t.Parallel()
	dir, _, _ := doctorInstalled(t)
	if got := DoctorToolroomWarnings(dir); got != nil {
		t.Errorf("DoctorToolroomWarnings(no drift) = %q, want nil", got)
	}
}

func TestDoctorToolroomWarningsDrifted(t *testing.T) {
	t.Parallel()
	dir, key, dest := doctorInstalled(t)
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(dest), "SKILL.md"), []byte("alpha edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := DoctorToolroomWarnings(dir)
	if len(got) != 1 {
		t.Fatalf("DoctorToolroomWarnings(drifted) = %q, want one warning", got)
	}
	for _, want := range []string{
		"toolroom: " + dest + " drifted: installed ",
		"flywheel toolroom install " + key + " --as alpha --replace",
		"vet and approve the edited tree",
	} {
		if !strings.Contains(got[0], want) {
			t.Errorf("DoctorToolroomWarnings(drifted) = %q, want it to contain %q", got[0], want)
		}
	}
}

func TestDoctorToolroomWarningsMissing(t *testing.T) {
	t.Parallel()
	dir, key, dest := doctorInstalled(t)
	if err := os.RemoveAll(filepath.Join(dir, filepath.FromSlash(dest))); err != nil {
		t.Fatal(err)
	}
	got := DoctorToolroomWarnings(dir)
	if len(got) != 1 {
		t.Fatalf("DoctorToolroomWarnings(missing) = %q, want one warning", got)
	}
	want := "toolroom: " + dest + " is missing: installed "
	if !strings.HasPrefix(got[0], want) {
		t.Errorf("DoctorToolroomWarnings(missing) = %q, want prefix %q", got[0], want)
	}
	if !strings.Contains(got[0], "flywheel toolroom install "+key+" --as alpha") {
		t.Errorf("DoctorToolroomWarnings(missing) = %q, want the reinstall command", got[0])
	}
}

func TestDoctorToolroomWarningsNoLedger(t *testing.T) {
	t.Parallel()
	if got := DoctorToolroomWarnings(t.TempDir()); got != nil {
		t.Errorf("DoctorToolroomWarnings(no ledger) = %q, want nil", got)
	}
}
