package flywheel

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ToolInstallOptions is one install: Path the tree under review, Name the dir
// it is installed as, Replace whether an installed tree of that name may be
// replaced.
type ToolInstallOptions struct {
	Path    string
	Name    string
	Replace bool
}

// ToolInstall copies the tree at o.Path into the skills dir as o.Name, only when
// its latest tool_vetted verdict is approve and the bytes still hash to the
// approved tree hash (R1). Nothing is executed. It records a tool_installed
// event and returns the installed dir relative to dir, and the tree hash.
func ToolInstall(dir string, o ToolInstallOptions) (dest, sha string, err error) {
	if !workerNameRe.MatchString(o.Name) {
		return "", "", fmt.Errorf("toolroom install %s: name %q must match ^[a-z0-9][a-z0-9-]*$", o.Path, o.Name)
	}
	cfg, _, err := LoadConfig(dir)
	if err != nil {
		return "", "", fmt.Errorf("toolroom install %s: %w", o.Path, err)
	}
	key, err := ToolPathKey(dir, o.Path)
	if err != nil {
		return "", "", err
	}
	events, err := ReadEvents(dir)
	if err != nil {
		return "", "", fmt.Errorf("toolroom install %s: %w", o.Path, err)
	}
	v, ok := LatestToolEvent(events, "tool_vetted", key)
	if !ok {
		return "", "", &RuleRefusal{Rule: "tool-not-approved", Fix: fmt.Sprintf(
			"no toolroom approve of %s is recorded; vet it, review it, then flywheel toolroom approve %s --verdict approve", key, o.Path)}
	}
	if v.Verdict != "approve" {
		return "", "", &RuleRefusal{Rule: "tool-rejected", Fix: fmt.Sprintf(
			"the latest verdict on %s is reject (%s); install nothing", key, v.Note)}
	}
	sha, err = TreeHash(o.Path)
	if err != nil {
		return "", "", fmt.Errorf("toolroom install %s: %w", o.Path, err)
	}
	if sha != v.SHA256 {
		return "", "", &RuleRefusal{Rule: "tool-changed-since-approval", Fix: fmt.Sprintf(
			"%s hashes %s now but was approved at %s; vet and approve it again", key, toolShort(sha), toolShort(v.SHA256))}
	}
	rel := filepath.Join(filepath.FromSlash(cfg.ToolroomSkillsDir()), o.Name)
	target := filepath.Join(dir, rel)
	dest = filepath.ToSlash(rel)
	_, statErr := os.Lstat(target)
	if statErr == nil && !o.Replace {
		return "", "", &RuleRefusal{Rule: "tool-installed-exists", Fix: fmt.Sprintf("%s exists; pass --replace to replace it", dest)}
	}
	if statErr != nil && !os.IsNotExist(statErr) {
		return "", "", fmt.Errorf("toolroom install %s: %w", dest, statErr)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", "", fmt.Errorf("toolroom install %s: %w", dest, err)
	}
	tmp, err := os.MkdirTemp(filepath.Dir(target), o.Name+".tmp-")
	if err != nil {
		return "", "", fmt.Errorf("toolroom install %s: %w", dest, err)
	}
	defer os.RemoveAll(tmp) // a no-op once the copy is renamed into place
	if err := copyToolTree(o.Path, tmp); err != nil {
		return "", "", fmt.Errorf("toolroom install %s: %w", dest, err)
	}
	got, err := TreeHash(tmp)
	if err != nil {
		return "", "", fmt.Errorf("toolroom install %s: %w", dest, err)
	}
	if got != sha {
		return "", "", fmt.Errorf("toolroom install %s: the tree changed during the copy (hashed %s, copied %s)", o.Path, toolShort(sha), toolShort(got))
	}
	if err := swapToolDir(tmp, target, statErr == nil); err != nil {
		return "", "", fmt.Errorf("toolroom install %s: %w", dest, err)
	}
	if err := AppendEvent(dir, Event{Kind: "tool_installed", Path: key, SHA256: sha, Paths: []string{dest}}); err != nil {
		return "", "", fmt.Errorf("toolroom install %s: %w", o.Path, err)
	}
	return dest, sha, nil
}

// DefaultToolroomSkillsDir is the repo-relative dir approved trees are installed
// under when toolroom.skills_dir is unset.
const DefaultToolroomSkillsDir = ".flywheel/toolroom/skills"

// ToolroomConfig configures flywheel toolroom install (F5).
type ToolroomConfig struct {
	// SkillsDir is the repo-relative dir installed trees go under; "" means DefaultToolroomSkillsDir.
	SkillsDir string `json:"skills_dir,omitempty"`
}

// ToolroomSkillsDir is the repo-relative dir installed trees go under.
func (c Config) ToolroomSkillsDir() string {
	if c.Toolroom == nil || c.Toolroom.SkillsDir == "" {
		return DefaultToolroomSkillsDir
	}
	return c.Toolroom.SkillsDir
}

// toolroomProblems reports a toolroom.skills_dir that is not a local relative path.
func (c Config) toolroomProblems() []string {
	if c.Toolroom == nil || c.Toolroom.SkillsDir == "" {
		return nil
	}
	if !filepath.IsLocal(filepath.FromSlash(c.Toolroom.SkillsDir)) {
		return []string{fmt.Sprintf("toolroom.skills_dir %q must be a relative path inside the repository", c.Toolroom.SkillsDir)}
	}
	return nil
}

// copyToolTree copies every file vetEntries lists under src into dst at the
// same slash path, keeping each file's permission bits. Nothing is run.
func copyToolTree(src, dst string) error {
	es, err := vetEntries(src)
	if err != nil {
		return err
	}
	for _, e := range es {
		if err := copyToolFile(e, filepath.Join(dst, filepath.FromSlash(e.rel))); err != nil {
			return err
		}
	}
	return nil
}

// copyToolFile copies one regular file of a tree to dst, creating its parent dirs.
func copyToolFile(e vetEntry, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("copy %s: %w", e.abs, err)
	}
	in, err := os.Open(e.abs)
	if err != nil {
		return fmt.Errorf("copy %s: %w", e.abs, err)
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, e.info.Mode().Perm())
	if err != nil {
		return fmt.Errorf("copy %s: %w", e.abs, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return fmt.Errorf("copy %s: %w", e.abs, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("copy %s: %w", e.abs, err)
	}
	return nil
}

// swapToolDir renames the copied tmp into target. When exists, the old target
// is moved aside and removed only once the new tree is in place; a failed swap
// puts the old tree back.
func swapToolDir(tmp, target string, exists bool) error {
	if !exists {
		return os.Rename(tmp, target)
	}
	old := target + ".old"
	if err := os.RemoveAll(old); err != nil {
		return fmt.Errorf("replace %s: %w", target, err)
	}
	if err := os.Rename(target, old); err != nil {
		return fmt.Errorf("replace %s: %w", target, err)
	}
	if err := os.Rename(tmp, target); err != nil {
		return fmt.Errorf("replace %s: %w", target, errors.Join(err, os.Rename(old, target)))
	}
	if err := os.RemoveAll(old); err != nil {
		return fmt.Errorf("replace %s: %w", target, err)
	}
	return nil
}
