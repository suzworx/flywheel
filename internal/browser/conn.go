// Package browser drives a Chromium-family browser (Chrome, Edge, Chromium)
// over the Chrome DevTools Protocol carried on a pipe (--remote-debugging-pipe):
// no WebSocket, no port, no server. Messages are JSON, each ended by a NUL byte.
package browser

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
)

// Conn is one CDP connection: requests out on w, responses and events in on r.
type Conn struct {
	w io.Writer

	mu      sync.Mutex
	next    int
	pending map[int]chan message
	waiters []*waiter
	err     error // set once the reader stops
	done    chan struct{}
}

// message is one CDP message: a response (ID set) or an event (Method set).
type message struct {
	ID        int             `json:"id,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// waiter receives the first event named method on session.
type waiter struct {
	session, method string
	ch              chan json.RawMessage
}

// NewConn starts reading r; every response goes to the Call that asked for
// it, every event to the waiters registered for it, the rest is dropped.
func NewConn(w io.Writer, r io.Reader) *Conn {
	c := &Conn{w: w, pending: map[int]chan message{}, done: make(chan struct{})}
	go c.read(bufio.NewReaderSize(r, 1<<20))
	return c
}

func (c *Conn) read(r *bufio.Reader) {
	defer close(c.done)
	for {
		b, err := r.ReadBytes(0)
		if err != nil {
			c.mu.Lock()
			if errors.Is(err, io.EOF) {
				err = errors.New("the browser closed the pipe")
			}
			c.err = fmt.Errorf("read the CDP pipe: %w", err)
			c.mu.Unlock()
			return
		}
		var m message
		if json.Unmarshal(b[:len(b)-1], &m) != nil {
			continue
		}
		c.mu.Lock()
		if m.ID != 0 {
			if ch, ok := c.pending[m.ID]; ok {
				delete(c.pending, m.ID)
				ch <- m
			}
		} else if m.Method != "" {
			kept := c.waiters[:0]
			for _, wt := range c.waiters {
				if wt.method == m.Method && wt.session == m.SessionID {
					wt.ch <- m.Params
					continue
				}
				kept = append(kept, wt)
			}
			c.waiters = kept
		}
		c.mu.Unlock()
	}
}

// Call sends method with params on session ("" is the browser) and returns
// the result, or the protocol's error.
func (c *Conn) Call(ctx context.Context, session, method string, params any) (json.RawMessage, error) {
	if params == nil {
		params = struct{}{}
	}
	p, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("encode %s params: %w", method, err)
	}
	ch := make(chan message, 1)
	c.mu.Lock()
	if c.err != nil {
		c.mu.Unlock()
		return nil, c.err
	}
	c.next++
	id := c.next
	c.pending[id] = ch
	c.mu.Unlock()
	b, err := json.Marshal(message{ID: id, SessionID: session, Method: method, Params: p})
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", method, err)
	}
	if _, err := c.w.Write(append(b, 0)); err != nil {
		return nil, fmt.Errorf("send %s: %w", method, err)
	}
	select {
	case m := <-ch:
		if m.Error != nil {
			return nil, fmt.Errorf("%s: %s (%d)", method, m.Error.Message, m.Error.Code)
		}
		return m.Result, nil
	case <-c.done:
		c.mu.Lock()
		defer c.mu.Unlock()
		return nil, fmt.Errorf("%s: %w", method, c.err)
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("%s: %w", method, ctx.Err())
	}
}

// Expect registers interest in the next event named method on session
// before the call that causes it, so the event cannot be missed; wait
// blocks for it.
func (c *Conn) Expect(session, method string) (wait func(ctx context.Context) (json.RawMessage, error)) {
	wt := &waiter{session: session, method: method, ch: make(chan json.RawMessage, 1)}
	c.mu.Lock()
	c.waiters = append(c.waiters, wt)
	c.mu.Unlock()
	return func(ctx context.Context) (json.RawMessage, error) {
		select {
		case p := <-wt.ch:
			return p, nil
		case <-c.done:
			c.mu.Lock()
			defer c.mu.Unlock()
			return nil, fmt.Errorf("wait for %s: %w", method, c.err)
		case <-ctx.Done():
			return nil, fmt.Errorf("wait for %s: %w", method, ctx.Err())
		}
	}
}
