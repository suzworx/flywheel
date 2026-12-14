package flywheel

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Gap is one tool a workshop needs. Status is "missing", or "present" with Have
// set to the tool that covers it; Words are the words a tool name must contain
// to cover it, and Why is the evidence the rule read.
type Gap struct {
	Workshop string   `json:"workshop"`
	Need     string   `json:"need"`
	Why      string   `json:"why"`
	Status   string   `json:"status"`
	Have     string   `json:"have"`
	Words    []string `json:"words"`
}

// ToolNames lists the tool names the Tool room knows: the skills and agents of
// p, each without its "claude:" or "opencode:" prefix, and the base name of
// every install dest in items. They are lowercased, sorted and unique.
func ToolNames(p Profile, items []ToolItem) []string {
	names := []string{}
	for _, s := range slices.Concat(p.Skills, p.Agents) {
		names = append(names, s[strings.LastIndex(s, ":")+1:])
	}
	for _, it := range items {
		for _, in := range it.Installs {
			names = append(names, path.Base(in.Dest))
		}
	}
	for i, n := range names {
		names[i] = strings.ToLower(n)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// Gaps applies the workshop rules to p, in order. A rule whose condition holds
// adds one gap, present when a name in names contains one of its words, with
// Have set to the first such name. A workshop and need appear once. The result
// is never nil, so the JSON shows [].
func Gaps(p Profile, names []string) []Gap {
	gaps := []Gap{}
	add := func(g Gap) {
		if slices.ContainsFunc(gaps, func(o Gap) bool { return o.Workshop == g.Workshop && o.Need == g.Need }) {
			return
		}
		g.Status = "missing"
		if g.Have == "" {
			g.Have = matchTool(names, g.Words)
		}
		if g.Have != "" {
			g.Status = "present"
		}
		gaps = append(gaps, g)
	}
	rule := func(workshop, need, why string, words ...string) Gap {
		return Gap{Workshop: workshop, Need: need, Why: why, Words: append([]string{}, words...)}
	}

	add(rule("planning", "a planning agent or skill", "always", "plan"))
	if len(p.UI) > 0 {
		add(rule("design", "a design-system skill", gapEvidence("ui", p.UI[0]), "design"))
	}
	for _, d := range p.Tests {
		add(rule("test", "a test skill for "+d.Name, gapEvidence("tests", d), "test", d.Name))
	}
	for _, d := range p.Stacks {
		add(rule("build", "a "+d.Name+" skill", gapEvidence("stack", d), d.Name))
	}
	add(rule("qc", "a review agent or skill", "always", "review"))
	if len(p.UI) > 0 {
		add(rule("qc", "a UI capture tool", gapEvidence("ui", p.UI[0]), "visual", "screenshot", "capture", "playwright", "browser"))
	}
	ci := rule("delivery", "a CI workflow", "a workflow in .github/workflows")
	if len(p.CI) > 0 {
		ci.Have = p.CI[0]
	}
	add(ci)
	if len(p.Deploy) > 0 {
		add(rule("delivery", "a release or deploy skill", gapEvidence("deploy", p.Deploy[0]), "deploy", "release", "ship"))
		add(rule("operate", "an observability skill", gapEvidence("deploy", p.Deploy[0]), "observ", "monitor", "logs"))
	}
	return gaps
}

// gapEvidence is a Why text that names a detected item and its marker, such as
// "ui: web-ui (package.json)".
func gapEvidence(kind string, d Detected) string {
	return fmt.Sprintf("%s: %s (%s)", kind, d.Name, d.Evidence)
}

// matchTool is the first of names that contains any of words, "" when none does.
func matchTool(names, words []string) string {
	for _, n := range names {
		for _, w := range words {
			if strings.Contains(n, w) {
				return n
			}
		}
	}
	return ""
}

// DiscoverQueries returns the printable search lines for each missing gap, in
// order: a `gh search repos` command and a github.com search URL for the query
// "<first stack name> <first need word> claude skill". Nothing is fetched or run.
func DiscoverQueries(gaps []Gap, p Profile) []string {
	lead := ""
	if len(p.Stacks) > 0 {
		lead = p.Stacks[0].Name
	}
	var lines []string
	for _, g := range gaps {
		if g.Status != "missing" {
			continue
		}
		word := ""
		if len(g.Words) > 0 {
			word = g.Words[0]
		}
		query := strings.TrimSpace(lead + " " + word)
		if word != "" && strings.Contains(word, lead) {
			query = word
		}
		search := strings.TrimSpace(query + " claude skill")
		lines = append(lines,
			fmt.Sprintf(`gh search repos "%s" --limit 10`, search),
			"https://github.com/search?q="+url.QueryEscape(search)+"&type=repositories")
	}
	return lines
}

// LoadProfile reads the profile the Tool room wrote to dir, from
// .flywheel/toolroom/profile.json, or detects the profile of dir when that file
// does not exist.
func LoadProfile(dir string) (Profile, error) {
	file := filepath.Join(dir, ".flywheel", "toolroom", "profile.json")
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return DetectProfile(dir)
	}
	if err != nil {
		return Profile{}, fmt.Errorf("read %s: %w", file, err)
	}
	var p Profile
	if err := json.Unmarshal(b, &p); err != nil {
		return Profile{}, fmt.Errorf("parse %s: %w", file, err)
	}
	return p, nil
}
