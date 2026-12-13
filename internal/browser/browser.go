package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Find is the browser to launch: $FLYWHEEL_BROWSER when set, else the first
// Chrome, Edge or Chromium found in the usual install places, then on PATH.
func Find() (string, error) {
	if p := os.Getenv("FLYWHEEL_BROWSER"); p != "" {
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("FLYWHEEL_BROWSER %s: %w", p, err)
		}
		return p, nil
	}
	var places []string
	switch runtime.GOOS {
	case "windows":
		for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LocalAppData")} {
			if root == "" {
				continue
			}
			places = append(places,
				filepath.Join(root, "Google", "Chrome", "Application", "chrome.exe"),
				filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(root, "Chromium", "Application", "chrome.exe"))
		}
	case "darwin":
		places = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		}
	}
	for _, p := range places {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome", "msedge", "microsoft-edge"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	return "", errors.New("no Chrome, Edge or Chromium found; set FLYWHEEL_BROWSER to the browser's executable")
}

// Options configure Launch.
type Options struct {
	Exec     string        // the browser executable; "" is Find()
	Profile  string        // the user data directory; "" is a temporary one, removed by Close
	Headed   bool          // show a window instead of running headless
	Args     []string      // extra command-line switches
	Timeout  time.Duration // the longest one step may take; 0 is 30s
	Viewport [2]int        // window width and height; zero is 1280x800
}

// Browser is one launched browser with one page attached.
type Browser struct {
	cmd     *exec.Cmd
	conn    *Conn
	toB     *os.File // our end the browser reads
	fromB   *os.File // our end the browser writes
	session string   // the page's flat session
	tmp     string   // a temporary profile to remove
	timeout time.Duration
	refs    map[string]int64 // snapshot ref -> backend DOM node id
}

// Launch starts the browser with the DevTools protocol on a pipe and
// attaches to its first page.
func Launch(o Options) (*Browser, error) {
	if o.Exec == "" {
		p, err := Find()
		if err != nil {
			return nil, err
		}
		o.Exec = p
	}
	if o.Timeout <= 0 {
		o.Timeout = 30 * time.Second
	}
	if o.Viewport == [2]int{} {
		o.Viewport = [2]int{1280, 800}
	}
	b := &Browser{timeout: o.Timeout}
	if o.Profile == "" {
		d, err := os.MkdirTemp("", "flywheel-browser-")
		if err != nil {
			return nil, fmt.Errorf("create a browser profile: %w", err)
		}
		o.Profile, b.tmp = d, d
	} else if err := os.MkdirAll(o.Profile, 0o755); err != nil {
		return nil, fmt.Errorf("create the browser profile %s: %w", o.Profile, err)
	}
	args := []string{"--remote-debugging-pipe", "--user-data-dir=" + o.Profile, "--no-first-run",
		"--no-default-browser-check", "--disable-extensions", fmt.Sprintf("--window-size=%d,%d", o.Viewport[0], o.Viewport[1])}
	if !o.Headed {
		args = append(args, "--headless=new", "--hide-scrollbars", "--mute-audio")
	}
	args = append(args, o.Args...)
	args = append(args, "about:blank")
	cmd := exec.Command(o.Exec, args...)
	brR, ourW, err := os.Pipe()
	if err != nil {
		b.cleanup()
		return nil, fmt.Errorf("create the CDP pipe: %w", err)
	}
	ourR, brW, err := os.Pipe()
	if err != nil {
		brR.Close()
		ourW.Close()
		b.cleanup()
		return nil, fmt.Errorf("create the CDP pipe: %w", err)
	}
	if err := attachPipe(cmd, brR, brW); err != nil {
		brR.Close()
		brW.Close()
		ourR.Close()
		ourW.Close()
		b.cleanup()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		brR.Close()
		brW.Close()
		ourR.Close()
		ourW.Close()
		b.cleanup()
		return nil, fmt.Errorf("start %s: %w", o.Exec, err)
	}
	// The browser holds its own copies of its ends now.
	brR.Close()
	brW.Close()
	b.cmd, b.toB, b.fromB = cmd, ourW, ourR
	b.conn = NewConn(ourW, ourR)
	if err := b.attach(); err != nil {
		b.Close()
		return nil, err
	}
	return b, nil
}

func (b *Browser) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), b.timeout)
}

// call sends method to the attached page.
func (b *Browser) call(method string, params any, out any) error {
	ctx, cancel := b.ctx()
	defer cancel()
	res, err := b.conn.Call(ctx, b.session, method, params)
	if err != nil {
		return err
	}
	if out != nil {
		if err := json.Unmarshal(res, out); err != nil {
			return fmt.Errorf("decode the %s result: %w", method, err)
		}
	}
	return nil
}

// attach finds the browser's first page and attaches to it in flat mode.
func (b *Browser) attach() error {
	ctx, cancel := b.ctx()
	defer cancel()
	var targets struct {
		TargetInfos []struct {
			TargetID string `json:"targetId"`
			Type     string `json:"type"`
		} `json:"targetInfos"`
	}
	var id string
	// The first page can take a moment to appear after the pipe opens.
	for id == "" {
		res, err := b.conn.Call(ctx, "", "Target.getTargets", nil)
		if err != nil {
			return fmt.Errorf("list the browser's pages: %w", err)
		}
		if err := json.Unmarshal(res, &targets); err != nil {
			return fmt.Errorf("decode Target.getTargets: %w", err)
		}
		for _, t := range targets.TargetInfos {
			if t.Type == "page" {
				id = t.TargetID
				break
			}
		}
		if id == "" {
			select {
			case <-ctx.Done():
				return errors.New("the browser opened no page")
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	res, err := b.conn.Call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": id, "flatten": true})
	if err != nil {
		return fmt.Errorf("attach to the page: %w", err)
	}
	var att struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(res, &att); err != nil {
		return fmt.Errorf("decode Target.attachToTarget: %w", err)
	}
	b.session = att.SessionID
	for _, m := range []string{"Page.enable", "DOM.enable", "Runtime.enable"} {
		if err := b.call(m, nil, nil); err != nil {
			return err
		}
	}
	return nil
}

// Close asks the browser to quit, then kills it if it lingers, and removes a
// temporary profile.
func (b *Browser) Close() error {
	if b.conn != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _ = b.conn.Call(ctx, "", "Browser.close", nil)
		cancel()
	}
	if b.toB != nil {
		b.toB.Close()
	}
	if b.cmd != nil && b.cmd.Process != nil {
		exited := make(chan struct{})
		go func() { _ = b.cmd.Wait(); close(exited) }()
		select {
		case <-exited:
		case <-time.After(5 * time.Second):
			_ = b.cmd.Process.Kill()
			<-exited
		}
	}
	if b.fromB != nil {
		b.fromB.Close()
	}
	b.cleanup()
	return nil
}

func (b *Browser) cleanup() {
	if b.tmp != "" {
		// The browser may hold profile files a moment after it exits.
		for i := 0; i < 10; i++ {
			if os.RemoveAll(b.tmp) == nil {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		b.tmp = ""
	}
}

// Open navigates the page to url and waits for its load event.
func (b *Browser) Open(url string) error {
	if strings.TrimSpace(url) == "" {
		return errors.New("open: no URL")
	}
	wait := b.conn.Expect(b.session, "Page.loadEventFired")
	var nav struct {
		ErrorText string `json:"errorText"`
	}
	if err := b.call("Page.navigate", map[string]any{"url": url}, &nav); err != nil {
		return fmt.Errorf("open %s: %w", url, err)
	}
	if nav.ErrorText != "" {
		return fmt.Errorf("open %s: %s", url, nav.ErrorText)
	}
	ctx, cancel := b.ctx()
	defer cancel()
	if _, err := wait(ctx); err != nil {
		return fmt.Errorf("open %s: %w", url, err)
	}
	b.refs = nil
	return nil
}

// URL is the page's current address.
func (b *Browser) URL() (string, error) {
	v, err := b.Eval("location.href")
	if err != nil {
		return "", err
	}
	var s string
	if err := json.Unmarshal([]byte(v), &s); err != nil {
		return "", fmt.Errorf("decode location.href: %w", err)
	}
	return s, nil
}

// Eval evaluates js in the page, awaiting a promise, and returns the result
// as JSON ("null" for undefined); a thrown exception is an error.
func (b *Browser) Eval(js string) (string, error) {
	var r struct {
		Result struct {
			Type  string          `json:"type"`
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception *struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	if err := b.call("Runtime.evaluate", map[string]any{"expression": js, "returnByValue": true, "awaitPromise": true}, &r); err != nil {
		return "", fmt.Errorf("eval: %w", err)
	}
	if e := r.ExceptionDetails; e != nil {
		msg := e.Text
		if e.Exception != nil && e.Exception.Description != "" {
			msg = e.Exception.Description
		}
		return "", fmt.Errorf("eval: %s", firstLine(msg))
	}
	if len(r.Result.Value) == 0 {
		return "null", nil
	}
	return string(r.Result.Value), nil
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(s, "\n")
	return l
}
