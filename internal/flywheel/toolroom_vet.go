package flywheel

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// VetFile is one regular file of a tree under review: its slash path from the
// tree root, its size, and whether it is executable (an execute bit, or a
// script or program extension).
type VetFile struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Exec bool   `json:"exec"`
}

// VetFinding is one line a rule flagged: the file, the 1-based line (0 for a
// whole-file finding), the rule name and the trimmed line, at most 160
// characters.
type VetFinding struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Rule string `json:"rule"`
	Text string `json:"text"`
}

// VetReport is what the reviewer reads before a fetched skill or tool is
// installed: the tree hash that pins what was reviewed, every file and every
// finding. Vet never decides; the verdict is recorded by `toolroom approve`.
type VetReport struct {
	Path     string       `json:"path"`
	SHA256   string       `json:"sha256"`
	Files    []VetFile    `json:"files"`
	Findings []VetFinding `json:"findings"`
}

// Vet limits: text files over vetMaxText bytes, or with a NUL in the first
// vetSniff bytes, are not scanned; a finding shows at most vetTextLen characters.
const (
	vetMaxText = 1 << 20
	vetSniff   = 8 << 10
	vetTextLen = 160
)

// vetEntry is one regular file under a tree: its slash path and its absolute path.
type vetEntry struct {
	rel  string
	abs  string
	info fs.FileInfo
}

// vetEntries lists the regular files under dir sorted by slash path, skipping
// .git. A symlink or other irregular file is an error: the hash must pin what
// a reviewer read, and a link can point anywhere.
func vetEntries(dir string) ([]vetEntry, error) {
	var es []vetEntry
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != dir && d.Name() == ".git" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s: not a regular file (symlink or special file)", p)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		es = append(es, vetEntry{rel: filepath.ToSlash(rel), abs: p, info: info})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("vet %s: %w", dir, err)
	}
	slices.SortFunc(es, func(a, b vetEntry) int { return strings.Compare(a.rel, b.rel) })
	return es, nil
}

// TreeHash is the SHA-256 hex that pins a tree: over every regular file under
// dir (skipping .git), in sorted forward-slash path order, the lines
// "path\x00sha256(content)\n". Line endings are hashed as stored.
func TreeHash(dir string) (string, error) {
	es, err := vetEntries(dir)
	if err != nil {
		return "", err
	}
	return hashEntries(es)
}

// hashEntries hashes the entries as TreeHash defines it.
func hashEntries(es []vetEntry) (string, error) {
	tree := sha256.New()
	for _, e := range es {
		sum, err := fileSHA256(e.abs)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(tree, "%s\x00%s\n", e.rel, sum)
	}
	return hex.EncodeToString(tree.Sum(nil)), nil
}

// fileSHA256 is the SHA-256 hex of one file's content.
func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", fmt.Errorf("hash %s: %w", p, err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("hash %s: %w", p, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// vetExecExts are the extensions that make a file executable for the review.
var vetExecExts = []string{".sh", ".ps1", ".bat", ".cmd", ".exe", ".py", ".js", ".mjs", ".rb"}

// isExec reports whether a file has an execute bit or one of vetExecExts.
func isExec(rel string, mode fs.FileMode) bool {
	return mode.Perm()&0o111 != 0 || slices.Contains(vetExecExts, strings.ToLower(path.Ext(rel)))
}

// vetRule is one text rule: match reports whether a lowercased line of file (a
// slash path) trips it.
type vetRule struct {
	name  string
	match func(file, lower string) bool
}

// vetPipe matches curl or wget piped into a shell, iex or Invoke-Expression,
// and a pipe into python.
var vetPipe = regexp.MustCompile(`(curl|wget)[^|]*\|\s*(sudo\s+)?(sh|bash|zsh)\b|\biex\b|invoke-expression|\|\s*python`)

// vetRules are the text rules; a line can trip several.
var vetRules = []vetRule{
	{"pipe-to-shell", func(_, l string) bool { return vetPipe.MatchString(l) }},
	{"install-hook", func(f, l string) bool {
		return path.Base(f) == "package.json" && containsAny(l, `"postinstall"`, `"preinstall"`, `"prepare"`)
	}},
	{"network", func(_, l string) bool { return containsAny(l, "http://", "https://") }},
	{"secrets", func(_, l string) bool {
		return containsAny(l, ".ssh/", ".env", "credentials", "api_key", "apikey", "token=", "aws_secret")
	}},
	{"prompt-injection", func(_, l string) bool {
		return containsAny(l, "ignore previous instructions", "ignore all previous", "disregard your",
			"you are now", "do not tell the user", "without asking the user")
	}},
}

// containsAny reports whether s holds any of subs.
func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// scanFile returns the rule findings of one text file. A file over vetMaxText
// bytes, or with a NUL in its first vetSniff bytes, is not text and has none.
func scanFile(e vetEntry) ([]VetFinding, error) {
	if e.info.Size() > vetMaxText {
		return nil, nil
	}
	b, err := os.ReadFile(e.abs)
	if err != nil {
		return nil, fmt.Errorf("scan %s: %w", e.abs, err)
	}
	if bytes.IndexByte(b[:min(len(b), vetSniff)], 0) >= 0 {
		return nil, nil
	}
	var found []VetFinding
	for i, line := range strings.Split(string(b), "\n") {
		lower := strings.ToLower(line)
		for _, r := range vetRules {
			if r.match(e.rel, lower) {
				text := clipText(strings.TrimSpace(line))
				found = append(found, VetFinding{File: e.rel, Line: i + 1, Rule: r.name, Text: text})
			}
		}
	}
	return found, nil
}

// clipText keeps the first vetTextLen characters of s.
func clipText(s string) string {
	if r := []rune(s); len(r) > vetTextLen {
		return string(r[:vetTextLen])
	}
	return s
}

// Vet lists the tree under dir and flags what the rules find in it. The report
// carries the TreeHash, every file sorted by path, and the findings sorted by
// file, line and rule. Nothing in the tree is executed.
func Vet(dir string) (VetReport, error) {
	es, err := vetEntries(dir)
	if err != nil {
		return VetReport{}, err
	}
	sum, err := hashEntries(es)
	if err != nil {
		return VetReport{}, err
	}
	rep := VetReport{Path: dir, SHA256: sum, Files: []VetFile{}, Findings: []VetFinding{}}
	for _, e := range es {
		exec := isExec(e.rel, e.info.Mode())
		rep.Files = append(rep.Files, VetFile{Path: e.rel, Size: e.info.Size(), Exec: exec})
		if exec {
			rep.Findings = append(rep.Findings, VetFinding{File: e.rel, Rule: "executable", Text: "executable file"})
		}
		found, err := scanFile(e)
		if err != nil {
			return VetReport{}, err
		}
		rep.Findings = append(rep.Findings, found...)
	}
	slices.SortStableFunc(rep.Findings, func(a, b VetFinding) int {
		return cmp.Or(strings.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), strings.Compare(a.Rule, b.Rule))
	})
	return rep, nil
}
