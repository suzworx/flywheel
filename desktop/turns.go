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
)

// Turn is one thing a worker did, read from its run stream.
type Turn struct {
	Kind   string `json:"kind"` // text, tool, step or finish
	Text   string `json:"text"`
	Tool   string `json:"tool"`
	Detail string `json:"detail"`
}

// TurnsPage is the turns read from one offset, and the offset to read from next.
type TurnsPage struct {
	Turns  []Turn `json:"turns"`
	Offset int64  `json:"offset"`
}

// turnsChunk bounds one read: the page stops at the first line boundary past it.
const turnsChunk = 4 << 20

// runPath is .flywheel/runs/<id>.<attempt>.jsonl, refused unless it stays inside runs.
func (a *App) runPath(id, attempt string) (string, error) {
	if err := checkID("task id", id); err != nil {
		return "", err
	}
	if err := checkID("attempt", attempt); err != nil {
		return "", err
	}
	runs := filepath.Join(a.dir, ".flywheel", "runs")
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
	p, err := a.runPath(id, attempt)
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
	var consumed int64
	for consumed < turnsChunk {
		line, err := r.ReadBytes('\n')
		if len(line) == 0 || line[len(line)-1] != '\n' {
			break // EOF, or a partial line still being written
		}
		consumed += int64(len(line))
		page.Turns = append(page.Turns, parseTurns(bytes.TrimSpace(line))...)
		if err != nil {
			break
		}
	}
	page.Offset = offset + consumed
	return page, nil
}

// streamEvent covers the claude and opencode stream-json events the window shows.
type streamEvent struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	Model   string `json:"model"`
	// claude
	Message struct {
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	} `json:"message"`
	Result     string  `json:"result"`
	StopReason string  `json:"stop_reason"`
	TotalCost  float64 `json:"total_cost_usd"`
	NumTurns   int     `json:"num_turns"`
	// opencode
	Part struct {
		Text   string `json:"text"`
		Tool   string `json:"tool"`
		Reason string `json:"reason"`
		State  struct {
			Status string          `json:"status"`
			Input  json.RawMessage `json:"input"`
		} `json:"state"`
		Cost float64 `json:"cost"`
	} `json:"part"`
}

// parseTurns maps one stream line to its turns; a line the window does not show maps to none.
func parseTurns(line []byte) []Turn {
	if len(line) == 0 {
		return nil
	}
	var e streamEvent
	if json.Unmarshal(line, &e) != nil {
		return nil
	}
	switch e.Type {
	case "assistant": // claude
		var out []Turn
		for _, c := range e.Message.Content {
			switch c.Type {
			case "text":
				if strings.TrimSpace(c.Text) != "" {
					out = append(out, Turn{Kind: "text", Text: c.Text})
				}
			case "tool_use":
				out = append(out, Turn{Kind: "tool", Tool: c.Name, Detail: inputSummary(c.Input)})
			}
		}
		return out
	case "system": // claude
		if e.Subtype == "init" {
			return []Turn{{Kind: "step", Text: "session started", Detail: e.Model}}
		}
	case "result": // claude
		return []Turn{{Kind: "finish", Text: e.Result, Detail: fmt.Sprintf("%s, %d turns, $%.4f", firstNonEmpty(e.StopReason, e.Subtype), e.NumTurns, e.TotalCost)}}
	case "text": // opencode
		if strings.TrimSpace(e.Part.Text) != "" {
			return []Turn{{Kind: "text", Text: e.Part.Text}}
		}
	case "tool_use": // opencode
		return []Turn{{Kind: "tool", Tool: e.Part.Tool, Detail: inputSummary(e.Part.State.Input)}}
	case "step_finish": // opencode
		kind := "step"
		if e.Part.Reason == "stop" {
			kind = "finish"
		}
		return []Turn{{Kind: kind, Text: e.Part.Reason, Detail: fmt.Sprintf("$%.4f", e.Part.Cost)}}
	}
	return nil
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
