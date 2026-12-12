package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/textproto"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

var ErrExited = errors.New("language server is not running")

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string {
	return fmt.Sprintf("language server error %d: %s", e.Code, e.Message)
}

type incoming struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

type outRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type outNotification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type outResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result"`
}

type outError struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Error   rpcError        `json:"error"`
}

type reply struct {
	result json.RawMessage
	err    *rpcError
}

type conn struct {
	out io.WriteCloser

	mu      sync.Mutex
	queue   [][]byte
	wake    chan struct{}
	nextID  int64
	pending map[int64]chan reply

	dead     chan struct{}
	deadOnce sync.Once
	broken   atomic.Bool

	notify  func(method string, params json.RawMessage)
	request func(method string, params json.RawMessage) (any, *rpcError)
}

func newConn(in io.Reader, out io.WriteCloser, notify func(string, json.RawMessage), request func(string, json.RawMessage) (any, *rpcError)) *conn {
	c := &conn{
		out: out, wake: make(chan struct{}, 1), pending: map[int64]chan reply{},
		dead: make(chan struct{}), notify: notify, request: request,
	}
	go c.write()
	go c.read(in)
	return c
}

func (c *conn) kill() { c.deadOnce.Do(func() { close(c.dead) }) }

func (c *conn) alive() bool {
	select {
	case <-c.dead:
		return false
	default:
		return true
	}
}

func (c *conn) enqueue(v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	frame := append([]byte("Content-Length: "+strconv.Itoa(len(body))+"\r\n\r\n"), body...)
	c.mu.Lock()
	c.queue = append(c.queue, frame)
	c.mu.Unlock()
	select {
	case c.wake <- struct{}{}:
	default:
	}
	return nil
}

func (c *conn) write() {
	defer c.out.Close()
	for {
		select {
		case <-c.dead:
			return
		case <-c.wake:
		}
		c.mu.Lock()
		batch := c.queue
		c.queue = nil
		c.mu.Unlock()
		for _, frame := range batch {
			if _, err := c.out.Write(frame); err != nil {
				c.kill()
				return
			}
		}
	}
}

func (c *conn) read(in io.Reader) {
	defer c.kill()
	r := bufio.NewReaderSize(in, 64<<10)
	tp := textproto.NewReader(r)
	for {
		header, err := tp.ReadMIMEHeader()
		if err != nil {
			return
		}
		n, err := strconv.Atoi(strings.TrimSpace(header.Get("Content-Length")))
		if err != nil || n < 0 || n > 256<<20 {
			c.broken.Store(true)
			return
		}
		body := make([]byte, n)
		if _, err := io.ReadFull(r, body); err != nil {
			c.broken.Store(true)
			return
		}
		var m incoming
		if json.Unmarshal(body, &m) != nil {
			continue
		}
		c.dispatch(m)
	}
}

func (c *conn) dispatch(m incoming) {
	rawID := strings.TrimSpace(string(m.ID))
	hasID := len(rawID) > 0 && rawID != "null"
	switch {
	case m.Method != "" && hasID:
		result, err := c.request(m.Method, m.Params)
		if err != nil {
			_ = c.enqueue(outError{JSONRPC: "2.0", ID: m.ID, Error: *err})
			return
		}
		_ = c.enqueue(outResponse{JSONRPC: "2.0", ID: m.ID, Result: result})
	case m.Method != "":
		c.notify(m.Method, m.Params)
	case hasID:
		id, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil {
			return
		}
		c.mu.Lock()
		ch, ok := c.pending[id]
		delete(c.pending, id)
		c.mu.Unlock()
		if ok {
			ch <- reply{result: m.Result, err: m.Error}
		}
	}
}

func (c *conn) Notify(method string, params any) {
	if c.alive() {
		_ = c.enqueue(outNotification{JSONRPC: "2.0", Method: method, Params: params})
	}
}

func (c *conn) Call(ctx context.Context, method string, params any, result any) error {
	if !c.alive() {
		return ErrExited
	}
	ch := make(chan reply, 1)
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	c.pending[id] = ch
	c.mu.Unlock()
	if err := c.enqueue(outRequest{JSONRPC: "2.0", ID: id, Method: method, Params: params}); err != nil {
		c.forget(id)
		return err
	}
	select {
	case r := <-ch:
		if r.err != nil {
			return r.err
		}
		if result == nil || len(r.result) == 0 {
			return nil
		}
		return json.Unmarshal(r.result, result)
	case <-ctx.Done():
		c.forget(id)
		c.Notify("$/cancelRequest", map[string]int64{"id": id})
		return ctx.Err()
	case <-c.dead:
		c.forget(id)
		return ErrExited
	}
}

func (c *conn) forget(id int64) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}
