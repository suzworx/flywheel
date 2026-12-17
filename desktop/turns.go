package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Turn is one thing a worker did, read from its run stream. A tool turn carries the
// tool's full input and, once it arrived, its full output; a result whose call was in an
// earlier page arrives as its own "result" turn with the call's id, for the window to
// attach to that call.
type Turn struct {
	Kind      string `json:"kind"` // text, thinking, tool, result, step or finish
	Text      string `json:"text"`
	Tool      string `json:"tool"`
	Detail    string `json:"detail"`    // a one-line summary (the command, the file)
	ID        string `json:"id"`        // the tool_use id / call id (tool and result turns)
	Input     string `json:"input"`     // the tool's full input, pretty-printed JSON, capped
	Output    string `json:"output"`    // the tool's result text, capped
	Truncated bool   `json:"truncated"` // input or output was cut at the cap
	IsError   bool   `json:"isError"`
	StartedAt string `json:"startedAt"` // RFC3339, when the stream carries timing
	Millis    int64  `json:"millis"`    // the call's duration, when known
}

// TurnsPage is the turns read from one offset, and the offset to read from next.
type TurnsPage struct {
	Turns  []Turn `json:"turns"`
	Offset int64  `json:"offset"`
}

// turnsChunk bounds one read: the page stops at the first line boundary past it.
const turnsChunk = 4 << 20

// ioCap bounds one tool input or output the window receives.
const ioCap = 64 << 10

// runPath is .flywheel/runs/<id>.<attempt>.jsonl, refused unless it stays inside runs.
func (a *App) runPath(dir, id, attempt string) (string, error) {
	if dir == "" {
		return "", errNoProject
	}
	if err := checkID("task id", id); err != nil {
		return "", err
	}
	if err := checkID("attempt", attempt); err != nil {
		return "", err
	}
	runs := filepath.Join(dir, ".flywheel", "runs")
	p := filepath.Join(runs, id+"."+attempt+".jsonl")
	if rel, err := filepath.Rel(runs, p); err != nil || rel != filepath.Base(p) {
		return "", fmt.Errorf("run file %s is outside %s", p, runs)
	}
	return p, nil
}

// Turns reads the run stream of a task's attempt from byte offset: only complete lines,
// so a line the worker is still writing waits for the next call. A missing file is an
// empty page; an offset past the end (a rewritten file) starts over.
func (a *App) Turns(id, attempt string, offset int64) (TurnsPage, error) {
	page := TurnsPage{Turns: []Turn{}, Offset: offset}
	p, err := a.runPath(a.projectDir(), id, attempt)
	if err != nil {
		return page, err
	}
	f, err := os.Open(p)
	if errors.Is(err, fs.ErrNotExist) {
		return page, nil
	}
	if err != nil {
		return page, fmt.Errorf("open %s: %w", p, err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return page, fmt.Errorf("stat %s: %w", p, err)
	}
	if offset < 0 || offset > st.Size() {
		offset = 0
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return page, fmt.Errorf("seek %s: %w", p, err)
	}
	r := bufio.NewReader(f)
	b := newPageBuilder()
	var consumed int64
	for consumed < turnsChunk {
		line, err := r.ReadBytes('\n')
		if len(line) == 0 || line[len(line)-1] != '\n' {
			break // EOF, or a partial line still being written
		}
		consumed += int64(len(line))
		b.add(bytes.TrimSpace(line))
		if err != nil {
			break
		}
	}
	page.Turns = b.turns
	page.Offset = offset + consumed
	return page, nil
}

// contentBlock is one block of a claude message's content.
type contentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"` // a string or a list of text blocks
	IsError   bool            `json:"is_error"`
}

// streamEvent covers the claude and opencode stream-json events the window shows.
type streamEvent struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	Model   string `json:"model"`
	// claude
	Timestamp json.RawMessage `json:"timestamp"` // claude: an RFC3339 string; opencode: Unix milliseconds
	Message   struct {
		Content json.RawMessage `json:"content"` // a list of blocks, or a plain string
	} `json:"message"`
	Result     string  `json:"result"`
	StopReason string  `json:"stop_reason"`
	TotalCost  float64 `json:"total_cost_usd"`
	NumTurns   int     `json:"num_turns"`
	// opencode
	Part struct {
		Text   string `json:"text"`
		Tool   string `json:"tool"`
		CallID string `json:"callID"`
		Reason string `json:"reason"`
		State  struct {
			Status string          `json:"status"`
			Input  json.RawMessage `json:"input"`
			Output string          `json:"output"`
			Error  string          `json:"error"`
			Time   struct {
				Start int64 `json:"start"`
				End   int64 `json:"end"`
			} `json:"time"`
		} `json:"state"`
		Cost float64 `json:"cost"`
	} `json:"part"`
}

// pageBuilder maps stream lines to turns, pairing each tool result with its call when
// both are in the page.
type pageBuilder struct {
	turns []Turn
	tools map[string]int // tool turn index by call id
}

func newPageBuilder() *pageBuilder {
	return &pageBuilder{turns: []Turn{}, tools: map[string]int{}}
}

func (b *pageBuilder) emit(t Turn) {
	if t.Kind == "tool" && t.ID != "" {
		b.tools[t.ID] = len(b.turns)
	}
	b.turns = append(b.turns, t)
}

// result attaches a tool's output to its call in this page, or emits a result turn.
func (b *pageBuilder) result(id, output string, isError bool, end time.Time) {
	out, cut := capText(output)
	if i, ok := b.tools[id]; ok {
		t := &b.turns[i]
		t.Output, t.IsError = out, isError
		t.Truncated = t.Truncated || cut
		if start, err := time.Parse(time.RFC3339Nano, t.StartedAt); err == nil && !end.IsZero() && t.Millis == 0 {
			t.Millis = end.Sub(start).Milliseconds()
		}
		return
	}
	b.emit(Turn{Kind: "result", ID: id, Output: out, IsError: isError, Truncated: cut})
}

// add maps one stream line to its turns; a line the window does not show maps to none.
func (b *pageBuilder) add(line []byte) {
	if len(line) == 0 {
		return
	}
	var e streamEvent
	if json.Unmarshal(line, &e) != nil {
		return
	}
	switch e.Type {
	case "assistant": // claude
		for _, c := range blocks(e.Message.Content) {
			switch c.Type {
			case "text":
				if strings.TrimSpace(c.Text) != "" {
					b.emit(Turn{Kind: "text", Text: c.Text})
				}
			case "thinking":
				if strings.TrimSpace(c.Thinking) != "" {
					b.emit(Turn{Kind: "thinking", Text: c.Thinking})
				}
			case "tool_use":
				in, cut := prettyInput(c.Input)
				b.emit(Turn{Kind: "tool", Tool: c.Name, ID: c.ID, Detail: inputSummary(c.Input), Input: in, Truncated: cut, StartedAt: stamp(e.Timestamp)})
			}
		}
	case "user": // claude: tool results come back in a user message
		end, _ := time.Parse(time.RFC3339Nano, stamp(e.Timestamp))
		for _, c := range blocks(e.Message.Content) {
			if c.Type == "tool_result" {
				b.result(c.ToolUseID, resultText(c.Content), c.IsError, end)
			}
		}
	case "system": // claude
		if e.Subtype == "init" {
			b.emit(Turn{Kind: "step", Text: "session started", Detail: e.Model})
		}
	case "result": // claude
		b.emit(Turn{Kind: "finish", Text: e.Result, Detail: fmt.Sprintf("%s, %d turns, $%.4f", firstNonEmpty(e.StopReason, e.Subtype), e.NumTurns, e.TotalCost)})
	case "text": // opencode
		if strings.TrimSpace(e.Part.Text) != "" {
			b.emit(Turn{Kind: "text", Text: e.Part.Text})
		}
	case "reasoning": // opencode
		if strings.TrimSpace(e.Part.Text) != "" {
			b.emit(Turn{Kind: "thinking", Text: e.Part.Text})
		}
	case "tool_use": // opencode: one part carries the call and, once done, its result
		b.opencodeTool(e)
	case "step_finish": // opencode
		kind := "step"
		if e.Part.Reason == "stop" {
			kind = "finish"
		}
		b.emit(Turn{Kind: kind, Text: e.Part.Reason, Detail: fmt.Sprintf("$%.4f", e.Part.Cost)})
	}
}

func (b *pageBuilder) opencodeTool(e streamEvent) {
	s := e.Part.State
	output, isError := s.Output, s.Status == "error"
	if isError && s.Error != "" {
		output = s.Error
		if s.Output != "" {
			output = s.Output + "\n" + s.Error
		}
	}
	done := s.Status == "completed" || s.Status == "error"
	var startedAt string
	var millis int64
	if s.Time.Start > 0 {
		startedAt = time.UnixMilli(s.Time.Start).UTC().Format(time.RFC3339Nano)
		if s.Time.End >= s.Time.Start {
			millis = s.Time.End - s.Time.Start
		}
	}
	id := e.Part.CallID
	if i, ok := b.tools[id]; ok && id != "" { // a later state of a call in this page
		t := &b.turns[i]
		if done {
			out, cut := capText(output)
			t.Output, t.IsError, t.Truncated, t.Millis = out, isError, t.Truncated || cut, millis
		}
		return
	}
	in, inCut := prettyInput(s.Input)
	out, outCut := capText(output)
	b.emit(Turn{Kind: "tool", Tool: e.Part.Tool, ID: id, Detail: inputSummary(s.Input), Input: in, Output: out,
		Truncated: inCut || outCut, IsError: isError, StartedAt: startedAt, Millis: millis})
}

// stamp is an event's timestamp as RFC3339: a string as is, Unix milliseconds converted.
func stamp(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var ms int64
	if json.Unmarshal(raw, &ms) == nil && ms > 0 {
		return time.UnixMilli(ms).UTC().Format(time.RFC3339Nano)
	}
	return ""
}

// blocks decodes a claude message's content; a plain-string content has no blocks.
func blocks(raw json.RawMessage) []contentBlock {
	var out []contentBlock
	if len(raw) == 0 || json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}

// resultText is a claude tool_result's content as text: a string as is, a list of
// blocks as their text joined (an image as a placeholder).
func resultText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []contentBlock
	if json.Unmarshal(raw, &parts) == nil {
		var lines []string
		for _, p := range parts {
			switch p.Type {
			case "text":
				lines = append(lines, p.Text)
			case "":
			default:
				lines = append(lines, "["+p.Type+"]")
			}
		}
		return strings.Join(lines, "\n")
	}
	return string(raw)
}

// prettyInput is a tool input as indented JSON, capped.
func prettyInput(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}
	var buf bytes.Buffer
	if json.Indent(&buf, raw, "", "  ") != nil {
		return capText(string(raw))
	}
	return capText(buf.String())
}

// capText cuts s at ioCap bytes, on a rune boundary, and reports whether it cut.
func capText(s string) (string, bool) {
	if len(s) <= ioCap {
		return s, false
	}
	n := ioCap
	for n > 0 && (s[n]&0xC0) == 0x80 {
		n--
	}
	return s[:n], true
}

// inputSummary is the one field of a tool input a person reads first (the command, the
// file, the pattern), else the compact input, cut to 300 characters.
func inputSummary(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) == nil {
		for _, k := range []string{"command", "file_path", "filePath", "path", "pattern", "url", "description", "prompt"} {
			if s, ok := m[k].(string); ok && s != "" {
				return clip(s, 300)
			}
		}
	}
	var buf bytes.Buffer
	if json.Compact(&buf, raw) != nil {
		return clip(string(raw), 300)
	}
	return clip(buf.String(), 300)
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}
