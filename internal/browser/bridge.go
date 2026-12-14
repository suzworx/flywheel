package browser

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// HostName is the native messaging host's name; ExtensionID the extension's fixed id (its
// manifest carries the matching public key).
const HostName = "com.suzworx.flywheel"
const ExtensionID = "pcoccnbgnbgngmmgmbjienndoaggnmed"

const (
	maxReadMessage  = 64 << 20 // the largest message a browser sends a host
	maxWriteMessage = 1 << 20  // the largest message a host sends a browser
	hostFresh       = 5 * time.Second
	requestMaxAge   = 60 * time.Second
	heartbeatEvery  = 200 * time.Millisecond
	pollEvery       = 50 * time.Millisecond
)

// ErrNoLentTab is what Ask reports when no lent tab can take a request.
var ErrNoLentTab = errors.New("no lent tab: open Chrome or Edge with the flywheel extension and click its toolbar button on the tab to lend")

// BridgeDir is the mailbox directory: $FLYWHEEL_BRIDGE_DIR, else <os.UserConfigDir()>/flywheel/bridge.
func BridgeDir() (string, error) {
	if dir := os.Getenv("FLYWHEEL_BRIDGE_DIR"); dir != "" {
		return dir, nil
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("bridge dir: %w", err)
	}
	return filepath.Join(cfg, "flywheel", "bridge"), nil
}

// ReadMessage reads one native message (a uint32 little-endian length, then that many bytes of
// JSON) into v. A length over 64 MiB is an error.
func ReadMessage(r io.Reader, v any) error {
	var n uint32
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
		return fmt.Errorf("read message length: %w", err)
	}
	if n > maxReadMessage {
		return fmt.Errorf("message of %d bytes is over the 64 MiB limit", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return fmt.Errorf("read message: %w", err)
	}
	if err := json.Unmarshal(buf, v); err != nil {
		return fmt.Errorf("decode message: %w", err)
	}
	return nil
}

// WriteMessage writes v as one native message. A message over 1 MiB, Chrome's limit for
// host-to-browser messages, is an error.
func WriteMessage(w io.Writer, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode message: %w", err)
	}
	if len(data) > maxWriteMessage {
		return fmt.Errorf("message of %d bytes is over the 1 MiB limit", len(data))
	}
	buf := make([]byte, 4+len(data))
	binary.LittleEndian.PutUint32(buf, uint32(len(data)))
	copy(buf[4:], data)
	if _, err := w.Write(buf); err != nil {
		return fmt.Errorf("write message: %w", err)
	}
	return nil
}

// Request is one action for the lent tab; Response its answer. Data is a base64 PNG for
// screenshot.
type Request struct {
	ID   string   `json:"id"`
	Verb string   `json:"verb"`
	Args []string `json:"args,omitempty"`
	At   string   `json:"at"` // RFC3339 when written
}

// Response is the extension's answer to one Request.
type Response struct {
	ID     string `json:"id"`
	OK     bool   `json:"ok"`
	Output string `json:"output,omitempty"`
	Error  string `json:"error,omitempty"`
	Data   string `json:"data,omitempty"`
}

// HostStatus is the heartbeat the host writes to <dir>/host.json about every 500ms.
type HostStatus struct {
	PID  int       `json:"pid"`
	At   string    `json:"at"`
	Tabs []LentTab `json:"tabs"`
}

// LentTab is one tab the user lent with the extension's toolbar button.
type LentTab struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

// ReadHost reads the heartbeat in dir/host.json. live is false when there is none, or when it
// is older than 5s at now; err is set only for a file that cannot be read or decoded.
func ReadHost(dir string, now time.Time) (HostStatus, bool, error) {
	path := filepath.Join(dir, "host.json")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return HostStatus{}, false, nil
	}
	if err != nil {
		return HostStatus{}, false, fmt.Errorf("read %s: %w", path, err)
	}
	var st HostStatus
	if err := json.Unmarshal(data, &st); err != nil {
		return HostStatus{}, false, fmt.Errorf("read %s: %w", path, err)
	}
	at, err := time.Parse(time.RFC3339, st.At)
	if err != nil || now.Sub(at) > hostFresh {
		return st, false, nil
	}
	return st, true, nil
}

// Ask sends req through the mailbox in dir and waits up to timeout for its response. It
// refuses at once when no lent tab can take it: no fresh host.json, or one that lists no tab.
func Ask(dir string, req Request, timeout time.Duration, now func() time.Time) (Response, error) {
	st, live, err := ReadHost(dir, now())
	if err != nil {
		return Response{}, err
	}
	if !live || len(st.Tabs) == 0 {
		return Response{}, ErrNoLentTab
	}
	if req.ID, err = newID(); err != nil {
		return Response{}, err
	}
	req.At = now().UTC().Format(time.RFC3339)
	reqPath := filepath.Join(dir, "requests", req.ID+".json")
	respPath := responsePath(dir, req.ID)
	if err := writeJSONAtomic(reqPath, req); err != nil {
		return Response{}, err
	}
	poll := time.NewTicker(pollEvery)
	defer poll.Stop()
	expired := time.NewTimer(timeout)
	defer expired.Stop()
	for {
		data, err := os.ReadFile(respPath)
		if err == nil {
			os.Remove(respPath)
			var resp Response
			if err := json.Unmarshal(data, &resp); err != nil {
				return Response{}, fmt.Errorf("read %s: %w", respPath, err)
			}
			return resp, nil
		}
		if !os.IsNotExist(err) {
			return Response{}, fmt.Errorf("read %s: %w", respPath, err)
		}
		select {
		case <-poll.C:
		case <-expired.C:
			os.Remove(reqPath)
			return Response{}, fmt.Errorf("%s: no answer from the lent tab within %s", req.Verb, timeout)
		}
	}
}

// responsePath is the mailbox file that holds the answer to request id.
func responsePath(dir, id string) string {
	return filepath.Join(dir, "responses", id+".json")
}

// newID is a request id: 8 random bytes in hex.
func newID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("request id: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// validID reports whether id can name a mailbox file: hex digits only.
func validID(id string) bool {
	return id != "" && strings.Trim(id, "0123456789abcdef") == ""
}

// writeJSONAtomic writes v as JSON to path through a temporary file and a rename, so a reader
// never sees half a file.
func writeJSONAtomic(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	_, werr := tmp.Write(data)
	if err := errors.Join(werr, tmp.Close()); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// inbound is one message from the extension: a status update, or the answer to a request.
type inbound struct {
	Type string    `json:"type"`
	Tabs []LentTab `json:"tabs"`
	Response
}

// Host runs the host side of the bridge until in ends. A goroutine reads messages from the
// extension: a {"type":"status"} message updates the lent tabs, any other is a Response, written
// to dir/responses. Every 200ms the host writes host.json and forwards each file in dir/requests
// to out (then removes it); while no tab is lent, or a request is older than 60s, it answers the
// request at once instead.
func Host(dir string, in io.Reader, out io.Writer, now func() time.Time) error {
	for _, sub := range []string{"requests", "responses"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return fmt.Errorf("create %s: %w", dir, err)
		}
	}
	type received struct {
		msg inbound
		err error
	}
	msgs := make(chan received)
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			var m inbound
			err := ReadMessage(in, &m)
			select {
			case msgs <- received{m, err}:
			case <-done:
				return
			}
			if err != nil {
				return
			}
		}
	}()
	defer os.Remove(filepath.Join(dir, "host.json"))
	var tabs []LentTab
	if err := writeHost(dir, tabs, now()); err != nil {
		return err
	}
	beat := time.NewTicker(heartbeatEvery)
	defer beat.Stop()
	for {
		select {
		case r := <-msgs:
			if errors.Is(r.err, io.EOF) {
				return nil // the browser closed the pipe: the host is done
			}
			if r.err != nil {
				return r.err
			}
			if r.msg.Type == "status" {
				tabs = r.msg.Tabs
				continue
			}
			if !validID(r.msg.ID) {
				continue
			}
			if err := writeJSONAtomic(responsePath(dir, r.msg.ID), r.msg.Response); err != nil {
				return err
			}
		case <-beat.C:
			if err := writeHost(dir, tabs, now()); err != nil {
				return err
			}
			if err := forward(dir, tabs, out, now()); err != nil {
				return err
			}
		}
	}
}

// writeHost writes the heartbeat: this process, the time and the lent tabs.
func writeHost(dir string, tabs []LentTab, at time.Time) error {
	if tabs == nil {
		tabs = []LentTab{}
	}
	return writeJSONAtomic(filepath.Join(dir, "host.json"), HostStatus{PID: os.Getpid(), At: at.UTC().Format(time.RFC3339), Tabs: tabs})
}

// forward sends each request file in dir/requests to out, or answers it at once when no tab is
// lent or it is older than 60s, then removes the file.
func forward(dir string, tabs []LentTab, out io.Writer, now time.Time) error {
	reqDir := filepath.Join(dir, "requests")
	entries, err := os.ReadDir(reqDir)
	if err != nil {
		return fmt.Errorf("read %s: %w", reqDir, err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		path := filepath.Join(reqDir, e.Name())
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue // Ask gave up on it and removed it
		}
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		var req Request
		if err := json.Unmarshal(data, &req); err != nil || !validID(req.ID) {
			os.Remove(path)
			continue
		}
		reason := ""
		if at, err := time.Parse(time.RFC3339, req.At); err == nil && now.Sub(at) > requestMaxAge {
			reason = "expired"
		} else if len(tabs) == 0 {
			reason = "no lent tab"
		}
		if reason != "" {
			if err := writeJSONAtomic(responsePath(dir, req.ID), Response{ID: req.ID, Error: reason}); err != nil {
				return err
			}
		} else if err := WriteMessage(out, req); err != nil {
			return err
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove %s: %w", path, err)
		}
	}
	return nil
}
