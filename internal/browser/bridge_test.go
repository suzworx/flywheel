package browser

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// waitFile polls until path exists and returns its bytes, failing the test after 5s.
func waitFile(t *testing.T, path string) []byte {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		data, err := os.ReadFile(path)
		if err == nil {
			return data
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never appeared: %v", path, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestMessageRoundTrip(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	sent := Response{ID: "ab12", OK: true, Output: "hello"}
	if err := WriteMessage(&buf, sent); err != nil {
		t.Fatal(err)
	}
	if n := binary.LittleEndian.Uint32(buf.Bytes()[:4]); int(n) != buf.Len()-4 {
		t.Errorf("length prefix = %d, want the %d payload bytes", n, buf.Len()-4)
	}
	var got Response
	if err := ReadMessage(&buf, &got); err != nil {
		t.Fatal(err)
	}
	if got != sent {
		t.Errorf("round trip = %+v, want %+v", got, sent)
	}
}

func TestMessageSizeLimits(t *testing.T) {
	t.Parallel()
	big := strings.Repeat("x", 1<<20)
	if err := WriteMessage(io.Discard, Response{Output: big}); err == nil || !strings.Contains(err.Error(), "1 MiB") {
		t.Errorf("WriteMessage of over 1 MiB: err = %v, want the 1 MiB limit", err)
	}
	var hdr [4]byte
	binary.LittleEndian.PutUint32(hdr[:], 64<<20+1)
	var v Response
	if err := ReadMessage(bytes.NewReader(hdr[:]), &v); err == nil || !strings.Contains(err.Error(), "64 MiB") {
		t.Errorf("ReadMessage of a 64 MiB+1 length: err = %v, want the 64 MiB limit", err)
	}
}

func TestHostForwardsRequestAndTakesResponse(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	extR, extW := io.Pipe()   // the extension writes to the host here
	hostR, hostW := io.Pipe() // the host writes to the extension here
	done := make(chan error, 1)
	go func() { done <- Host(dir, extR, hostW, time.Now) }()
	// A host that forwards nothing would block the read below forever: close the pipe after 10s.
	watchdog := time.AfterFunc(10*time.Second, func() { hostR.Close() })
	defer watchdog.Stop()

	tabs := []LentTab{{ID: 7, Title: "Demo", URL: "https://example.com/"}}
	if err := WriteMessage(extW, map[string]any{"type": "status", "tabs": tabs}); err != nil {
		t.Fatal(err)
	}
	hostJSON := waitFile(t, filepath.Join(dir, "host.json"))
	for deadline := time.Now().Add(5 * time.Second); !bytes.Contains(hostJSON, []byte(`"Demo"`)); {
		if time.Now().After(deadline) {
			t.Fatalf("host.json never listed the lent tab: %s", hostJSON)
		}
		time.Sleep(20 * time.Millisecond)
		hostJSON = waitFile(t, filepath.Join(dir, "host.json"))
	}

	req := Request{ID: "a1", Verb: "snapshot", At: time.Now().UTC().Format(time.RFC3339)}
	if err := writeJSONAtomic(filepath.Join(dir, "requests", "a1.json"), req); err != nil {
		t.Fatal(err)
	}
	var got Request
	if err := ReadMessage(hostR, &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != "a1" || got.Verb != "snapshot" {
		t.Errorf("forwarded request = %+v, want a1 snapshot", got)
	}
	if err := WriteMessage(extW, Response{ID: "a1", OK: true, Output: "tree"}); err != nil {
		t.Fatal(err)
	}
	var resp Response
	if err := json.Unmarshal(waitFile(t, responsePath(dir, "a1")), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.Output != "tree" {
		t.Errorf("response = %+v, want ok with output tree", resp)
	}
	extW.Close()
	if err := <-done; err != nil {
		t.Errorf("Host after the extension closed: %v", err)
	}
}

func TestHostAnswersNoLentTab(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	extR, extW := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- Host(dir, extR, io.Discard, time.Now) }()

	req := Request{ID: "b1", Verb: "click", At: time.Now().UTC().Format(time.RFC3339)}
	if err := writeJSONAtomic(filepath.Join(dir, "requests", "b1.json"), req); err != nil {
		t.Fatal(err)
	}
	var resp Response
	if err := json.Unmarshal(waitFile(t, responsePath(dir, "b1")), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.OK || resp.Error != "no lent tab" {
		t.Errorf("response with no tab lent = %+v, want error %q", resp, "no lent tab")
	}
	extW.Close()
	if err := <-done; err != nil {
		t.Errorf("Host after the extension closed: %v", err)
	}
}

func TestAskFailsFastWithoutLentTab(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ask := func() error {
		_, err := Ask(dir, Request{Verb: "snapshot"}, time.Minute, time.Now)
		return err
	}
	if err := ask(); !errors.Is(err, ErrNoLentTab) {
		t.Errorf("Ask with no host.json: err = %v, want ErrNoLentTab", err)
	}
	if err := writeHost(dir, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := ask(); !errors.Is(err, ErrNoLentTab) {
		t.Errorf("Ask with a host that lists no tab: err = %v, want ErrNoLentTab", err)
	}
	if err := writeHost(dir, []LentTab{{ID: 1}}, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := ask(); !errors.Is(err, ErrNoLentTab) {
		t.Errorf("Ask with a stale host.json: err = %v, want ErrNoLentTab", err)
	}
}

func TestAskRoundTrip(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := writeHost(dir, []LentTab{{ID: 1, Title: "Demo", URL: "https://example.com/"}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	served := make(chan Request, 1)
	go playHost(dir, served)
	resp, err := Ask(dir, Request{Verb: "click", Args: []string{"e7"}}, 5*time.Second, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.Output != "ok click" {
		t.Errorf("Ask response = %+v, want ok with output %q", resp, "ok click")
	}
	if req := <-served; req.Verb != "click" || len(req.Args) != 1 || req.Args[0] != "e7" || req.ID == "" {
		t.Errorf("host saw %+v, want the click on e7 with an id", req)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "responses")); len(entries) != 0 {
		t.Errorf("Ask left %d response file(s) behind, want none", len(entries))
	}
}

// playHost plays the host side for one request: it takes the first request file it finds in
// dir/requests, sends it to served and answers it with the verb echoed back.
func playHost(dir string, served chan<- Request) {
	reqDir := filepath.Join(dir, "requests")
	for {
		entries, _ := os.ReadDir(reqDir)
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(reqDir, e.Name()))
			var req Request
			if err != nil || json.Unmarshal(data, &req) != nil {
				continue
			}
			served <- req
			writeJSONAtomic(responsePath(dir, req.ID), Response{ID: req.ID, OK: true, Output: "ok " + req.Verb})
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}
