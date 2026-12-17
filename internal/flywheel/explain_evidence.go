package flywheel

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// evidenceCap caps ExplainEvidence's output.
const evidenceCap = 1 << 20

// evidenceRoot is where gate logs and other evidence live, relative to the
// flywheel root.
const evidenceRoot = ".flywheel/evidence"

// ExplainEvidence returns one evidence file of task: p must be a path an
// event of task recorded (a validated event's path, for instance), relative
// to dir or absolute inside it, and must resolve, symlinks followed, inside
// dir's .flywheel/evidence/. Output past 1 MiB is cut with a trailing note.
func ExplainEvidence(dir string, events []Event, task, p string) (string, error) {
	if _, err := Explain(events, task); err != nil {
		return "", err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("evidence %s: %w", p, err)
	}
	rel := p
	if filepath.IsAbs(p) {
		r, err := filepath.Rel(abs, p)
		if err != nil {
			return "", fmt.Errorf("evidence %s: not under %s", p, abs)
		}
		rel = r
	}
	rel = filepath.ToSlash(rel)
	if strings.Contains("/"+rel+"/", "/../") {
		return "", fmt.Errorf("evidence %s: a path with .. is refused", p)
	}
	rel = path.Clean(rel)
	if !strings.HasPrefix(rel, evidenceRoot+"/") {
		return "", fmt.Errorf("evidence %s: not inside %s/", p, evidenceRoot)
	}
	if !recordedEvidence(abs, events, task, rel) {
		return "", fmt.Errorf("evidence %s: no event of task %s recorded it", p, task)
	}
	root, err := filepath.EvalSymlinks(filepath.Join(abs, filepath.FromSlash(evidenceRoot)))
	if err != nil {
		return "", fmt.Errorf("evidence %s: %w", p, err)
	}
	real, err := filepath.EvalSymlinks(filepath.Join(abs, filepath.FromSlash(rel)))
	if err != nil {
		return "", fmt.Errorf("evidence %s: %w", p, err)
	}
	if r, err := filepath.Rel(root, real); err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
		return "", fmt.Errorf("evidence %s: resolves outside %s/", p, evidenceRoot)
	}
	f, err := os.Open(real)
	if err != nil {
		return "", fmt.Errorf("evidence %s: %w", p, err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("evidence %s: %w", p, err)
	}
	if !st.Mode().IsRegular() {
		return "", fmt.Errorf("evidence %s: not a regular file", p)
	}
	b, err := io.ReadAll(io.LimitReader(f, evidenceCap+1))
	if err != nil {
		return "", fmt.Errorf("evidence %s: %w", p, err)
	}
	if len(b) <= evidenceCap {
		return string(b), nil
	}
	return capUTF8(b, evidenceCap) + fmt.Sprintf("\n[flywheel explain: evidence truncated at 1 MiB of %d bytes]\n", st.Size()), nil
}

// recordedEvidence reports whether an event of task recorded rel (cleaned,
// slash-separated, relative to abs) as its path, relative or absolute.
func recordedEvidence(abs string, events []Event, task, rel string) bool {
	for _, e := range events {
		if e.Task != task || e.Path == "" {
			continue
		}
		ep := e.Path
		if filepath.IsAbs(ep) {
			r, err := filepath.Rel(abs, ep)
			if err != nil {
				continue
			}
			ep = r
		}
		if path.Clean(filepath.ToSlash(ep)) == rel {
			return true
		}
	}
	return false
}
