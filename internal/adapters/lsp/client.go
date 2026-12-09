package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/code"
)

const stderrTail = 2048

type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > stderrTail {
		t.buf = append([]byte(nil), t.buf[len(t.buf)-stderrTail:]...)
	}
	t.mu.Unlock()
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.buf))
}

type client struct {
	spec     code.ServerSpec
	root     string
	events   code.ServerEvents
	readFile func(string) ([]byte, error)
	cmd      *exec.Cmd
	conn     *conn
	stderr   *tail

	mu   sync.Mutex
	docs map[string][]string

	exited       chan struct{}
	exitErr      error
	quiet        atomic.Bool
	shuttingDown atomic.Bool
	shutdownOnce sync.Once
	lost         atomic.Bool
	incremental  bool

	syncMu   sync.Mutex
	syncQ    []func()
	syncWake chan struct{}
}

func (c *client) enqueue(fn func()) {
	c.syncMu.Lock()
	c.syncQ = append(c.syncQ, fn)
	c.syncMu.Unlock()
	select {
	case c.syncWake <- struct{}{}:
	default:
	}
}

func (c *client) syncLoop() {
	for {
		select {
		case <-c.exited:
			return
		case <-c.syncWake:
		}
		c.syncMu.Lock()
		batch := c.syncQ
		c.syncQ = nil
		c.syncMu.Unlock()
		for _, fn := range batch {
			fn()
		}
	}
}

func (c *client) settle(ctx context.Context) {
	done := make(chan struct{})
	c.enqueue(func() { close(done) })
	select {
	case <-done:
	case <-ctx.Done():
	case <-c.exited:
	}
}

func syncsIncrementally(result json.RawMessage) bool {
	var r struct {
		Capabilities struct {
			TextDocumentSync json.RawMessage `json:"textDocumentSync"`
		} `json:"capabilities"`
	}
	if json.Unmarshal(result, &r) != nil {
		return false
	}
	var kind int
	if json.Unmarshal(r.Capabilities.TextDocumentSync, &kind) == nil {
		return kind == 2
	}
	var opts struct {
		Change int `json:"change"`
	}
	return json.Unmarshal(r.Capabilities.TextDocumentSync, &opts) == nil && opts.Change == 2
}

const lostGrace = 500 * time.Millisecond

func (c *client) watchConn() {
	select {
	case <-c.exited:
		return
	case <-c.conn.dead:
	}
	select {
	case <-c.exited:
	case <-time.After(lostGrace):
		c.lost.Store(true)
		killGroup(c.cmd)
	}
}

func start(ctx context.Context, spec code.ServerSpec, root string, events code.ServerEvents, readFile func(string) ([]byte, error)) (*client, error) {
	c := &client{
		spec: spec, root: filepath.ToSlash(root), events: events, readFile: readFile,
		docs: map[string][]string{}, exited: make(chan struct{}), stderr: &tail{}, syncWake: make(chan struct{}, 1),
	}
	cmd := exec.Command(spec.Command, spec.Args...)
	cmd.Dir = root
	detach(cmd)
	stdinR, stdinW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		stdinR.Close()
		stdinW.Close()
		return nil, err
	}
	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		stdinR.Close()
		stdinW.Close()
		stdoutR.Close()
		stdoutW.Close()
		return nil, err
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdinR, stdoutW, stderrW
	err = cmd.Start()
	stdinR.Close()
	stdoutW.Close()
	stderrW.Close()
	if err != nil {
		stdinW.Close()
		stdoutR.Close()
		stderrR.Close()
		return nil, fmt.Errorf("start %s: %w", spec.Name, err)
	}
	c.cmd = cmd
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := stderrR.Read(buf)
			c.stderr.Write(buf[:n])
			if err != nil {
				return
			}
		}
	}()
	c.conn = newConn(stdoutR, stdinW, c.onNotify, c.onRequest)
	go c.wait(stdoutR, stderrR)
	go c.watchConn()
	var result json.RawMessage
	if err := c.conn.Call(ctx, "initialize", c.initializeParams(), &result); err != nil {
		c.quiet.Store(true)
		killGroup(cmd)
		<-c.exited
		return nil, c.describe(fmt.Errorf("initialize %s: %w", spec.Name, err))
	}
	c.incremental = syncsIncrementally(result)
	c.conn.Notify("initialized", struct{}{})
	go c.syncLoop()
	return c, nil
}

func (c *client) describe(err error) error {
	if t := c.stderr.String(); t != "" {
		if i := strings.LastIndexByte(t, '\n'); i >= 0 {
			t = t[i+1:]
		}
		return fmt.Errorf("%w (%s)", err, t)
	}
	return err
}

func (c *client) wait(stdout, stderr *os.File) {
	err := c.cmd.Wait()
	c.conn.kill()
	stdout.Close()
	stderr.Close()
	if !c.shuttingDown.Load() {
		if err == nil {
			err = errors.New("exited")
		}
		if c.lost.Load() || c.conn.broken.Load() {
			err = errors.New("stopped answering (broken message stream)")
		}
		c.exitErr = c.describe(fmt.Errorf("%s %w", c.spec.Name, err))
	}
	close(c.exited)
	if !c.quiet.Load() && c.events.Exited != nil {
		c.events.Exited(c.exitErr)
	}
}

func (c *client) initializeParams() any {
	rootURI := pathToURI(c.root)
	return map[string]any{
		"processId":  os.Getpid(),
		"clientInfo": map[string]string{"name": "mdo"},
		"rootUri":    rootURI,
		"rootPath":   c.root,
		"workspaceFolders": []map[string]string{
			{"uri": rootURI, "name": filepath.Base(c.root)},
		},
		"capabilities": map[string]any{
			"general": map[string]any{"positionEncodings": []string{"utf-16"}},
			"textDocument": map[string]any{
				"synchronization":    map[string]any{"didSave": false, "dynamicRegistration": false},
				"hover":              map[string]any{"contentFormat": []string{"markdown", "plaintext"}},
				"definition":         map[string]any{"linkSupport": true},
				"references":         map[string]any{},
				"documentSymbol":     map[string]any{"hierarchicalDocumentSymbolSupport": true},
				"publishDiagnostics": map[string]any{"relatedInformation": false},
			},
			"workspace": map[string]any{
				"symbol":           map[string]any{},
				"workspaceFolders": true,
				"configuration":    true,
			},
		},
	}
}

func (c *client) onNotify(method string, params json.RawMessage) {
	if method != "textDocument/publishDiagnostics" || c.events.Diagnostics == nil {
		return
	}
	var p struct {
		URI         string          `json:"uri"`
		Diagnostics []rawDiagnostic `json:"diagnostics"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	path := uriToPath(p.URI)
	if path == "" {
		return
	}
	c.events.Diagnostics(path, convertDiagnostics(path, p.Diagnostics, c.source()))
}

func (c *client) onRequest(method string, params json.RawMessage) (any, *rpcError) {
	switch method {
	case "workspace/configuration":
		var p struct {
			Items []json.RawMessage `json:"items"`
		}
		json.Unmarshal(params, &p)
		return make([]any, len(p.Items)), nil
	case "workspace/workspaceFolders":
		return []map[string]string{{"uri": pathToURI(c.root), "name": filepath.Base(c.root)}}, nil
	case "window/workDoneProgress/create", "client/registerCapability", "client/unregisterCapability", "window/showMessageRequest", "workspace/semanticTokens/refresh", "workspace/inlayHint/refresh", "workspace/diagnostic/refresh", "workspace/codeLens/refresh":
		return nil, nil
	}
	return nil, &rpcError{Code: -32601, Message: "method not found: " + method}
}

func (c *client) lines(path string) []string {
	c.mu.Lock()
	lines, ok := c.docs[path]
	c.mu.Unlock()
	if ok {
		return lines
	}
	data, err := c.readFile(path)
	if err != nil {
		return nil
	}
	return splitLines(string(data))
}

func (c *client) source() lineSource {
	cache := map[string][]string{}
	return func(path string) []string {
		if lines, ok := cache[path]; ok {
			return lines
		}
		lines := c.lines(path)
		cache[path] = lines
		return lines
	}
}

func (c *client) Name() string { return c.spec.Name }

func (c *client) Open(path, language string, lines []string, version int) {
	c.enqueue(func() {
		c.mu.Lock()
		c.docs[path] = lines
		c.mu.Unlock()
		c.conn.Notify("textDocument/didOpen", map[string]any{
			"textDocument": map[string]any{"uri": pathToURI(path), "languageId": languageID(language), "version": version, "text": strings.Join(lines, "\n")},
		})
	})
}

func (c *client) Change(path string, edit code.LineEdit, version int) {
	c.enqueue(func() {
		c.mu.Lock()
		old := c.docs[path]
		updated := code.ApplyLineEdit(old, edit)
		c.docs[path] = updated
		c.mu.Unlock()
		change, ok := map[string]any(nil), false
		if c.incremental && !edit.Whole {
			change, ok = rangeChange(old, edit)
		}
		if !ok {
			change = map[string]any{"text": strings.Join(updated, "\n")}
		}
		c.conn.Notify("textDocument/didChange", map[string]any{
			"textDocument":   map[string]any{"uri": pathToURI(path), "version": version},
			"contentChanges": []map[string]any{change},
		})
	})
}

func rangeChange(old []string, e code.LineEdit) (map[string]any, bool) {
	n := len(old)
	if n == 0 || e.First < 0 || e.First >= n || e.OldLast < e.First {
		return nil, false
	}
	last := min(e.OldLast, n-1)
	end := func(line int) position { return position{Line: line, Character: utf16Units(old[line], len(old[line]))} }
	var from, to position
	text := strings.Join(e.Lines, "\n")
	switch {
	case last+1 < n:
		from, to = position{Line: e.First}, position{Line: last + 1}
		if len(e.Lines) > 0 {
			text += "\n"
		}
	case len(e.Lines) > 0:
		from, to = position{Line: e.First}, end(n-1)
	case e.First > 0:
		from, to = end(e.First-1), end(n-1)
	default:
		from, to = position{}, end(n-1)
	}
	return map[string]any{"range": map[string]any{"start": from, "end": to}, "text": text}, true
}

func (c *client) Close(path string) {
	c.enqueue(func() {
		c.mu.Lock()
		delete(c.docs, path)
		c.mu.Unlock()
		c.conn.Notify("textDocument/didClose", map[string]any{"textDocument": textDocument{URI: pathToURI(path)}})
	})
}

func (c *client) positionParams(src lineSource, path string, pos buffer.Pos) positionParams {
	return positionParams{TextDocument: textDocument{URI: pathToURI(path)}, Position: src.toLSP(path, pos)}
}

func (c *client) Definition(ctx context.Context, path string, pos buffer.Pos) ([]code.Location, error) {
	c.settle(ctx)
	src := c.source()
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/definition", c.positionParams(src, path, pos), &raw); err != nil {
		return nil, err
	}
	return decodeLocations(raw, src)
}

func (c *client) References(ctx context.Context, path string, pos buffer.Pos) ([]code.Location, error) {
	c.settle(ctx)
	src := c.source()
	params := struct {
		positionParams
		Context struct {
			IncludeDeclaration bool `json:"includeDeclaration"`
		} `json:"context"`
	}{positionParams: c.positionParams(src, path, pos)}
	params.Context.IncludeDeclaration = true
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/references", params, &raw); err != nil {
		return nil, err
	}
	return decodeLocations(raw, src)
}

func (c *client) Hover(ctx context.Context, path string, pos buffer.Pos) (string, error) {
	c.settle(ctx)
	var result struct {
		Contents json.RawMessage `json:"contents"`
	}
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/hover", c.positionParams(c.source(), path, pos), &raw); err != nil {
		return "", err
	}
	if t := strings.TrimSpace(string(raw)); t == "" || t == "null" {
		return "", nil
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", err
	}
	return hoverText(result.Contents), nil
}

func (c *client) DocumentSymbols(ctx context.Context, path string) ([]code.Symbol, error) {
	c.settle(ctx)
	var nodes []symbolNode
	if err := c.conn.Call(ctx, "textDocument/documentSymbol", map[string]any{"textDocument": textDocument{URI: pathToURI(path)}}, &nodes); err != nil {
		return nil, err
	}
	return flattenSymbols(nodes, path, c.source()), nil
}

func (c *client) WorkspaceSymbols(ctx context.Context, query string) ([]code.Symbol, error) {
	c.settle(ctx)
	var nodes []symbolNode
	if err := c.conn.Call(ctx, "workspace/symbol", map[string]string{"query": query}, &nodes); err != nil {
		return nil, err
	}
	src := c.source()
	out := make([]code.Symbol, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, nodeSymbol(n, "", src, 0, ""))
	}
	return out, nil
}

func (c *client) Shutdown(ctx context.Context) error {
	var result error
	c.shutdownOnce.Do(func() {
		c.settle(ctx)
		c.shuttingDown.Store(true)
		if c.conn.alive() {
			if err := c.conn.Call(ctx, "shutdown", nil, nil); err == nil || !errors.Is(err, ctx.Err()) {
				c.conn.Notify("exit", nil)
			}
		}
		select {
		case <-c.exited:
		case <-ctx.Done():
			killGroup(c.cmd)
			<-c.exited
			result = ctx.Err()
		}
	})
	<-c.exited
	return result
}
