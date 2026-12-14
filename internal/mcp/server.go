package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
)

const (
	LatestProtocol = "2025-06-18"
	MaxMessage     = 16 << 20

	codeParse          = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternal       = -32603
)

var Protocols = []string{LatestProtocol, "2025-03-26", "2024-11-05"}

type Options struct {
	Name         string
	Version      string
	Instructions string
	Tools        []Tool
	Logf         func(format string, args ...any)
}

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type call struct {
	id     json.RawMessage
	tool   Tool
	args   json.RawMessage
	ctx    context.Context
	cancel context.CancelFunc
}

type server struct {
	opts  Options
	tools map[string]Tool
	order []Tool

	writeMu sync.Mutex
	out     io.Writer

	mu       sync.Mutex
	inflight map[string]*call
	canceled map[string]bool
}

func Serve(ctx context.Context, in io.Reader, out io.Writer, opts Options) error {
	if opts.Logf == nil {
		opts.Logf = func(string, ...any) {}
	}
	s := &server{opts: opts, out: out, tools: map[string]Tool{}, inflight: map[string]*call{}, canceled: map[string]bool{}}
	for _, t := range opts.Tools {
		if _, dup := s.tools[t.Name]; dup {
			return fmt.Errorf("tool %q is listed twice", t.Name)
		}
		s.tools[t.Name] = t
		s.order = append(s.order, t)
	}
	queue := make(chan *call, 64)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for c := range queue {
			s.run(c)
		}
	}()
	err := s.read(ctx, bufio.NewReaderSize(in, 64<<10), queue)
	close(queue)
	<-done
	return err
}

func (s *server) read(ctx context.Context, r *bufio.Reader, queue chan<- *call) error {
	for {
		if ctx.Err() != nil {
			return nil
		}
		line, tooLong, err := readLine(r)
		if tooLong {
			s.fail(nil, codeInvalidRequest, fmt.Sprintf("message is larger than %d bytes", MaxMessage))
		} else if len(line) > 0 {
			s.handle(ctx, line, queue)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func readLine(r *bufio.Reader) (line []byte, tooLong bool, err error) {
	var buf []byte
	for {
		chunk, err := r.ReadSlice('\n')
		if !tooLong {
			if len(buf)+len(chunk) > MaxMessage+2 {
				tooLong, buf = true, nil
			} else {
				buf = append(buf, chunk...)
			}
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if tooLong {
			return nil, true, err
		}
		return bytes.TrimSpace(buf), false, err
	}
}

func (s *server) handle(ctx context.Context, line []byte, queue chan<- *call) {
	if line[0] == '[' {
		s.fail(nil, codeInvalidRequest, "batches are not supported; send one message per line")
		return
	}
	if line[0] != '{' && json.Valid(line) {
		s.fail(nil, codeInvalidRequest, "a message must be a JSON object")
		return
	}
	var m message
	if err := json.Unmarshal(line, &m); err != nil {
		s.fail(nil, codeParse, "parse error: "+err.Error())
		return
	}
	notification := len(m.ID) == 0
	if m.Method == "" {
		if notification || m.Result != nil || m.Error != nil {
			return
		}
		s.fail(m.ID, codeInvalidRequest, "missing method")
		return
	}
	if m.JSONRPC != "2.0" {
		if !notification {
			s.fail(m.ID, codeInvalidRequest, `jsonrpc must be "2.0"`)
		}
		return
	}
	if !notification && !validID(m.ID) {
		s.fail(nil, codeInvalidRequest, "id must be a string or a number")
		return
	}
	if notification {
		s.notify(m)
		return
	}
	switch m.Method {
	case "initialize":
		s.initialize(m)
	case "ping":
		s.reply(m.ID, struct{}{})
	case "tools/list":
		s.list(m)
	case "tools/call":
		if c := s.prepare(ctx, m); c != nil {
			select {
			case queue <- c:
			case <-ctx.Done():
				s.abortCall(c)
			}
		}
	default:
		s.fail(m.ID, codeMethodNotFound, "method not found: "+m.Method)
	}
}

func validID(id json.RawMessage) bool {
	switch id[0] {
	case '"':
		var s string
		return json.Unmarshal(id, &s) == nil
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		var n json.Number
		return json.Unmarshal(id, &n) == nil
	}
	return false
}

func idKey(id json.RawMessage) string { return string(bytes.TrimSpace(id)) }

func (s *server) abortCall(c *call) {
	key := idKey(c.id)
	s.mu.Lock()
	delete(s.inflight, key)
	delete(s.canceled, key)
	s.mu.Unlock()
	c.cancel()
}

func (s *server) notify(m message) {
	if m.Method != "notifications/cancelled" {
		return
	}
	var p struct {
		RequestID json.RawMessage `json:"requestId"`
	}
	if json.Unmarshal(m.Params, &p) != nil || len(p.RequestID) == 0 {
		return
	}
	key := idKey(p.RequestID)
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.inflight[key]; ok {
		s.canceled[key] = true
		c.cancel()
	}
}

func (s *server) initialize(m message) {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(m.Params) > 0 {
		if err := json.Unmarshal(m.Params, &p); err != nil {
			s.opts.Logf("mcp: initialize params: %v", err)
		}
	}
	version := LatestProtocol
	if slices.Contains(Protocols, p.ProtocolVersion) {
		version = p.ProtocolVersion
	}
	result := map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
		"serverInfo":      map[string]any{"name": s.opts.Name, "version": s.opts.Version},
	}
	if s.opts.Instructions != "" {
		result["instructions"] = s.opts.Instructions
	}
	s.reply(m.ID, result)
}

func (s *server) list(m message) {
	var p struct {
		Cursor string `json:"cursor"`
	}
	if len(m.Params) > 0 && json.Unmarshal(m.Params, &p) != nil {
		s.fail(m.ID, codeInvalidParams, "params must be an object")
		return
	}
	if p.Cursor != "" {
		s.fail(m.ID, codeInvalidParams, "unknown cursor")
		return
	}
	tools := make([]Tool, len(s.order))
	for i, t := range s.order {
		if len(t.InputSchema) == 0 {
			t.InputSchema = json.RawMessage(`{"type":"object"}`)
		}
		tools[i] = t
	}
	s.reply(m.ID, map[string]any{"tools": tools})
}

func (s *server) prepare(ctx context.Context, m message) *call {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if json.Unmarshal(m.Params, &p) != nil {
		s.fail(m.ID, codeInvalidParams, "params must be an object with a tool name")
		return nil
	}
	tool, ok := s.tools[p.Name]
	if !ok || tool.Call == nil {
		s.fail(m.ID, codeInvalidParams, fmt.Sprintf("unknown tool %q", p.Name))
		return nil
	}
	args := bytes.TrimSpace(p.Arguments)
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage(`{}`)
	}
	key := idKey(m.ID)
	s.mu.Lock()
	if _, busy := s.inflight[key]; busy {
		s.mu.Unlock()
		s.fail(m.ID, codeInvalidRequest, "a request with this id is still running")
		return nil
	}
	callCtx, cancel := context.WithCancel(ctx)
	c := &call{id: m.ID, tool: tool, args: args, ctx: callCtx, cancel: cancel}
	s.inflight[key] = c
	s.mu.Unlock()
	return c
}

func (s *server) run(c *call) {
	result := s.invoke(c)
	key := idKey(c.id)
	s.mu.Lock()
	canceled := s.canceled[key]
	delete(s.inflight, key)
	delete(s.canceled, key)
	s.mu.Unlock()
	c.cancel()
	if canceled {
		return
	}
	s.reply(c.id, result)
}

func (s *server) invoke(c *call) (result Result) {
	if c.ctx.Err() != nil {
		return Fail("The request was cancelled.")
	}
	if c.args[0] != '{' {
		return Fail("arguments must be a JSON object")
	}
	defer func() {
		if r := recover(); r != nil {
			s.opts.Logf("mcp: tool %s panicked: %v", c.tool.Name, r)
			result = Fail(fmt.Sprintf("Internal error in %s: %v", c.tool.Name, r))
		}
	}()
	result, err := c.tool.Call(c.ctx, c.args)
	if err != nil {
		s.opts.Logf("mcp: tool %s: %v", c.tool.Name, err)
		return Fail(fmt.Sprintf("Internal error in %s: %v", c.tool.Name, err))
	}
	if result.Content == nil {
		result.Content = []Content{}
	}
	return result
}

func (s *server) reply(id json.RawMessage, result any) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	data, err := json.Marshal(response{JSONRPC: "2.0", ID: id, Result: result})
	if err == nil && len(data) > MaxMessage {
		data, err = json.Marshal(response{JSONRPC: "2.0", ID: id, Result: Fail("The result is too large to send; ask for less at a time.")})
	}
	if err != nil {
		data, _ = json.Marshal(response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: codeInternal, Message: "could not encode the result: " + err.Error()}})
	}
	s.emit(data)
}

func (s *server) fail(id json.RawMessage, code int, text string) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.writeError(id, code, text)
}

func (s *server) writeError(id json.RawMessage, code int, text string) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	data, _ := json.Marshal(response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: text}})
	s.emit(data)
}

func (s *server) emit(data []byte) {
	if _, err := s.out.Write(append(data, '\n')); err != nil {
		s.opts.Logf("mcp: write: %v", err)
	}
}
