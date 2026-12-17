package flywheel

import (
	"path/filepath"
	"slices"
	"testing"
)

// opencodeV2Adapter returns an opencode adapter that reports the installed
// OpenCode version v, so Command takes the 2.x or 1.x branch.
func opencodeV2Adapter(v string) opencodeAdapter {
	return opencodeAdapter{version: func() string { return v }}
}

func TestOpencodeV2CommandDropsPure(t *testing.T) {
	t.Parallel()
	prompt := filepath.Join(t.TempDir(), "brief.txt")
	_, args := opencodeV2Adapter("2.5.1").Command(RunRequest{
		Task: "T1", Attempt: "c1", Title: "T1-c1", Model: "m1", Variant: "high",
		Session: "ses_x", PromptFile: prompt,
	})
	want := []string{"run", "-m", "m1#high", "--auto", "--format", "json", "--archived", "--title", "T1-c1", "--session", "ses_x", freshMessage, "--file", prompt}
	if !slices.Equal(args, want) {
		t.Errorf("args = %v, want %v", args, want)
	}
	if slices.Contains(args, "--pure") {
		t.Errorf("args = %v, contain --pure", args)
	}
	if slices.Contains(args, "--variant") {
		t.Errorf("args = %v, contain --variant", args)
	}
}

func TestOpencodeV2NoVariant(t *testing.T) {
	t.Parallel()
	prompt := filepath.Join(t.TempDir(), "brief.txt")
	_, args := opencodeV2Adapter("2.0.0").Command(RunRequest{
		Task: "T1", Attempt: "c1", Title: "T1-c1", Model: "m1", PromptFile: prompt,
	})
	want := []string{"run", "-m", "m1", "--auto", "--format", "json", "--archived", "--title", "T1-c1", freshMessage, "--file", prompt}
	if !slices.Equal(args, want) {
		t.Errorf("args = %v, want %v", args, want)
	}
}

func TestOpencodeV1CommandUnchanged(t *testing.T) {
	t.Parallel()
	prompt := filepath.Join(t.TempDir(), "brief.txt")
	req := RunRequest{Task: "T1", Attempt: "r1", Title: "T1-r1", Model: "m1", PromptFile: prompt}
	want := []string{"run", "--pure", "-m", "m1", "--auto", "--format", "json", "--title", "T1-r1", freshMessage, "--file", prompt}
	for _, a := range []opencodeAdapter{opencodeV2Adapter("1.14.3"), {}} {
		_, args := a.Command(req)
		if !slices.Equal(args, want) {
			t.Errorf("version %v: args = %v, want %v", a.version != nil, args, want)
		}
	}
}

func TestOpencodeMajor(t *testing.T) {
	t.Parallel()
	cases := map[string]int{"2.5.1": 2, "10.0": 10, "": 0, "x": 0}
	for v, want := range cases {
		if got := opencodeMajor(v); got != want {
			t.Errorf("opencodeMajor(%q) = %d, want %d", v, got, want)
		}
	}
}
