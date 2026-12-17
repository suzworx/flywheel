package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// ProposedBrief is a unit the lead proposes in chat; Approve plans it.
type ProposedBrief struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Body  string `json:"body"` // the brief file: header (owns:, needs:, gate:) then the body
}

// LeadReply is the lead's answer: plain words, plus any proposed briefs taken out of it.
type LeadReply struct {
	Text   string          `json:"text"`
	Briefs []ProposedBrief `json:"briefs"`
}

const leadPrompt = `You are the flywheel lead for the repository in the current directory. Read AGENTS.md
(and CLAUDE.md) for the house rules; flywheel's own commands (flywheel state, flywheel explain <id>,
flywheel help <command>) show the ledger. Do not change any file and do not run any flywheel
command that writes; the person approves your proposals in the window.

Answer the person in plain words, short and direct.

When the request is work for a worker, propose one or more units. Write each as a fenced block
whose info string is brief, exactly like this:

` + "```" + `brief
id: <kebab-case-id>
title: <a short title>
owns: <comma-separated paths the worker may change>
needs: <comma-separated unit ids it depends on, or none>
gate: <one check command per gate: line; list every check, flywheel validate runs only these>
gate: <another check>

<the brief body: what to build, why, and how to verify it>
` + "```" + `

The lines after id: and title: are a valid flywheel brief header followed by a blank line and the body.

The person says:
`

// Ask sends text to the lead (claude -p in the project directory, hidden window, ten
// minute limit) and returns its answer with any proposed briefs parsed out.
func (a *App) Ask(text string) (LeadReply, error) {
	if strings.TrimSpace(text) == "" {
		return LeadReply{Briefs: []ProposedBrief{}}, fmt.Errorf("ask the lead something")
	}
	dir, err := a.needDir()
	if err != nil {
		return LeadReply{Briefs: []ProposedBrief{}}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := a.command(ctx, dir, a.claude, "-p", "--output-format", "json", leadPrompt+text)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return LeadReply{Briefs: []ProposedBrief{}}, fmt.Errorf("run %s -p: %w: %s", a.claude, err, strings.TrimSpace(errb.String()))
	}
	var res struct {
		Result  string `json:"result"`
		IsError bool   `json:"is_error"`
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		return LeadReply{Briefs: []ProposedBrief{}}, fmt.Errorf("read %s -p --output-format json: %w", a.claude, err)
	}
	if res.IsError {
		return LeadReply{Briefs: []ProposedBrief{}}, fmt.Errorf("the lead failed: %s", res.Result)
	}
	return ParseLeadReply(res.Result), nil
}

var briefBlock = regexp.MustCompile("(?s)```brief[ \t]*\r?\n(.*?)\r?\n?```")

var headerKey = regexp.MustCompile(`^[a-z][a-z_-]*:`)

// ParseLeadReply takes the fenced brief blocks out of the lead's answer. A block without
// an id: first line is left in the text.
func ParseLeadReply(s string) LeadReply {
	reply := LeadReply{Briefs: []ProposedBrief{}}
	text := briefBlock.ReplaceAllStringFunc(s, func(block string) string {
		m := briefBlock.FindStringSubmatch(block)
		b, ok := parseBrief(m[1])
		if !ok {
			return block
		}
		reply.Briefs = append(reply.Briefs, b)
		return ""
	})
	reply.Text = strings.TrimSpace(collapseBlank(text))
	return reply
}

func parseBrief(s string) (ProposedBrief, bool) {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "id:") {
		return ProposedBrief{}, false
	}
	b := ProposedBrief{ID: strings.TrimSpace(strings.TrimPrefix(lines[0], "id:"))}
	lines = lines[1:]
	// A title: line stays in the body: it is a brief header key, so the CLI
	// (flywheel explain) reports the same title the window showed.
	if len(lines) > 0 && strings.HasPrefix(lines[0], "title:") {
		b.Title = strings.TrimSpace(strings.TrimPrefix(lines[0], "title:"))
	}
	if b.Title == "" {
		for _, l := range lines {
			if t := strings.TrimSpace(strings.TrimLeft(l, "# ")); t != "" && !headerKey.MatchString(l) {
				b.Title = t
				break
			}
		}
	}
	if b.Title == "" {
		b.Title = b.ID
	}
	b.Body = strings.TrimSpace(strings.Join(lines, "\n")) + "\n"
	return b, true
}

func collapseBlank(s string) string {
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	return s
}
