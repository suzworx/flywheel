package flywheel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBriefTitle(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{"colon", "# TASK: a title here\nowns: x\n", "a title here"},
		{"no colon", "# TASK a title\n", "a title"},
		{"crlf", "# TASK: a title\r\nowns: x\r\n", "a title"},
		{"later line", "intro\n# TASK: second\n", "second"},
		{"spaces", "# TASK:   spaced out  \n", "spaced out"},
		{"no task line", "# Plan\nowns: x\n", ""},
		{"empty", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := BriefTitle([]byte(c.content)); got != c.want {
				t.Fatalf("BriefTitle(%q) = %q, want %q", c.content, got, c.want)
			}
		})
	}
}

func TestDuplicateTitleWords(t *testing.T) {
	t.Parallel()
	// The id prefix, stop words, words under four characters and the
	// plural fold: "commands" and "worktrees" become "command" and "worktree".
	got := titleWords("sibling-ledger: commands run in a sibling fw/<task> worktrees")
	if want := "command,sibling,worktree"; strings.Join(sharedWords(got, got), ",") != want {
		t.Fatalf("titleWords = %v, want %s", sharedWords(got, got), want)
	}
	stopOnly := titleWords("this uses units without flywheel into each every make")
	if len(stopOnly) != 0 {
		t.Fatalf("stop words kept: %v", sharedWords(stopOnly, stopOnly))
	}
	// A word that is only a plural of a stop word is dropped after the fold.
	if got := titleWords("tasks"); len(got) != 0 {
		t.Fatalf("titleWords(tasks) = %v, want none", sharedWords(got, got))
	}
}

// writeDuplicateBrief writes a brief with the given title and owns under dir
// and returns its repo-relative path, as a planned event records it.
func writeDuplicateBrief(t *testing.T, dir, name, title string, owns ...string) string {
	t.Helper()
	rel := filepath.Join("briefs", name+".md")
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	content := "# TASK: " + title + "\nowns: " + strings.Join(owns, ", ") + "\ngate: go test ./...\n"
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write brief: %v", err)
	}
	return rel
}

const (
	// The two titles that were built twice in parallel (see the task brief).
	ledgerMainTitle    = "commands run in a sibling fw/<task> worktree use the main ledger"
	ledgerSiblingTitle = "a sibling worktree on fw/<task> uses the main checkout's ledger without --dir"
)

func TestDuplicateWarningsSharedOwnsAndTitle(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	rel := writeDuplicateBrief(t, dir, "ledger-main", ledgerMainTitle, "internal/flywheel/worktree.go")
	events := []Event{{Task: "ledger-main", Kind: "planned", Brief: rel}}
	h := BriefHeader{Owns: []string{"internal/flywheel/worktree.go"}}

	got := DuplicateWarnings(dir, events, "ledger-sibling", h, ledgerSiblingTitle)
	if len(got) != 1 {
		t.Fatalf("DuplicateWarnings = %q, want one warning", got)
	}
	want := "warning: ledger-main (planned) may be the same work: shared title words ledger, main, sibling, worktree; shared owns internal/flywheel/worktree.go; check before building, or order it with needs: ledger-main"
	if got[0] != want {
		t.Fatalf("warning =\n%q\nwant\n%q", got[0], want)
	}
}

func TestDuplicateWarningsTitleRuleWithoutSharedOwns(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	rel := writeDuplicateBrief(t, dir, "ledger-main", ledgerMainTitle, "internal/flywheel/worktree.go")
	events := []Event{{Task: "ledger-main", Kind: "planned", Brief: rel}}
	h := BriefHeader{Owns: []string{"internal/flywheel/other.go"}}

	// Shared title words: ledger, main, sibling, worktree (4). The smaller set
	// holds 5 words, so 4 covers 80%: the title rule alone warns, with no owns
	// part in the message.
	got := DuplicateWarnings(dir, events, "ledger-sibling", h, ledgerSiblingTitle)
	if len(got) != 1 {
		t.Fatalf("DuplicateWarnings = %q, want one warning from the 60%% title rule", got)
	}
	if strings.Contains(got[0], "shared owns") {
		t.Fatalf("warning names owns that do not overlap: %q", got[0])
	}
}

func TestDuplicateWarningsUnrelatedTitleSharedOwns(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	rel := writeDuplicateBrief(t, dir, "ledger-main", ledgerMainTitle, "internal/flywheel/worktree.go")
	events := []Event{{Task: "ledger-main", Kind: "planned", Brief: rel}}
	h := BriefHeader{Owns: []string{"internal/flywheel/worktree.go"}}

	// Owns overlap, but the titles share no words: not the same work.
	got := DuplicateWarnings(dir, events, "dashboard", h, "render the factory dashboard colours")
	if len(got) != 0 {
		t.Fatalf("DuplicateWarnings = %q, want none", got)
	}
}

func TestDuplicateWarningsSkipsLandedOther(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	rel := writeDuplicateBrief(t, dir, "ledger-main", ledgerMainTitle, "internal/flywheel/worktree.go")
	events := []Event{
		{Task: "ledger-main", Kind: "planned", Brief: rel},
		{Task: "ledger-main", Kind: "landed"},
	}
	h := BriefHeader{Owns: []string{"internal/flywheel/worktree.go"}}

	// The same work already landed: nothing in flight to warn about.
	got := DuplicateWarnings(dir, events, "ledger-sibling", h, ledgerSiblingTitle)
	if len(got) != 0 {
		t.Fatalf("DuplicateWarnings = %q, want none for a landed task", got)
	}
}
