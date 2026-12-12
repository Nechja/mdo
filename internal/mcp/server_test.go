package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

type peer struct {
	t     *testing.T
	in    *io.PipeWriter
	lines chan string
	done  chan error
}

func fakeTools(started chan<- struct{}) []Tool {
	return []Tool{
		{Name: "echo", Description: "echo", InputSchema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}}}`),
			Call: func(_ context.Context, args json.RawMessage) (Result, error) {
				var a struct {
					Text *string `json:"text"`
				}
				if err := json.Unmarshal(args, &a); err != nil || a.Text == nil {
					return Fail("text is required"), nil
				}
				return Text(*a.Text), nil
			}},
		{Name: "boom", Description: "panics", Call: func(context.Context, json.RawMessage) (Result, error) { panic("kaboom") }},
		{Name: "broken", Description: "errors", Call: func(context.Context, json.RawMessage) (Result, error) { return Result{}, errors.New("disk on fire") }},
		{Name: "empty", Description: "no content", Call: func(context.Context, json.RawMessage) (Result, error) { return Result{}, nil }},
		{Name: "wait", Description: "waits for cancel", Call: func(ctx context.Context, _ json.RawMessage) (Result, error) {
			if started != nil {
				started <- struct{}{}
			}
			select {
			case <-ctx.Done():
				return Fail("cancelled"), nil
			case <-time.After(10 * time.Second):
				return Text("timed out"), nil
			}
		}},
	}
}

func start(t *testing.T, tools []Tool) *peer {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	p := &peer{t: t, in: inW, lines: make(chan string, 64), done: make(chan error, 1)}
	go func() {
		err := Serve(context.Background(), inR, outW, Options{Name: "mdo", Version: "test", Instructions: "hello", Tools: tools})
		outW.Close()
		p.done <- err
	}()
	go func() {
		r := bufio.NewReader(outR)
		for {
			line, err := r.ReadString('\n')
			if line != "" {
				p.lines <- line
			}
			if err != nil {
				close(p.lines)
				return
			}
		}
	}()
	t.Cleanup(func() { inW.Close() })
	return p
}

func (p *peer) send(line string) {
	p.t.Helper()
	if _, err := io.WriteString(p.in, line+"\n"); err != nil {
		p.t.Fatalf("send: %v", err)
	}
}

type reply struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

func (p *peer) next() reply {
	p.t.Helper()
	select {
	case line, ok := <-p.lines:
		if !ok {
			p.t.Fatal("server closed its output")
		}
		var r reply
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			p.t.Fatalf("not JSON: %q", line)
		}
		if r.JSONRPC != "2.0" {
			p.t.Fatalf("jsonrpc = %q in %q", r.JSONRPC, line)
		}
		return r
	case <-time.After(5 * time.Second):
		p.t.Fatal("no reply")
	}
	return reply{}
}

func (p *peer) call(id int, name, args string) Result {
	p.t.Helper()
	p.send(`{"jsonrpc":"2.0","id":` + itoa(id) + `,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`)
	r := p.next()
	if r.Error != nil || string(r.ID) != itoa(id) {
		p.t.Fatalf("call %s: id %s error %+v", name, r.ID, r.Error)
	}
	var res Result
	if err := json.Unmarshal(r.Result, &res); err != nil {
		p.t.Fatal(err)
	}
	return res
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func (p *peer) wantError(code int) reply {
	p.t.Helper()
	r := p.next()
	if r.Error == nil || r.Error.Code != code {
		p.t.Fatalf("want error %d, got %+v result %s", code, r.Error, r.Result)
	}
	return r
}

func TestInitializeNegotiatesVersion(t *testing.T) {
	p := start(t, nil)
	for _, c := range []struct{ asked, want string }{
		{"2025-06-18", "2025-06-18"}, {"2025-03-26", "2025-03-26"}, {"2024-11-05", "2024-11-05"}, {"1999-01-01", LatestProtocol}, {"", LatestProtocol},
	} {
		p.send(`{"jsonrpc":"2.0","id":"init","method":"initialize","params":{"protocolVersion":"` + c.asked + `","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`)
		r := p.next()
		var res struct {
			ProtocolVersion string `json:"protocolVersion"`
			Capabilities    struct {
				Tools struct {
					ListChanged *bool `json:"listChanged"`
				} `json:"tools"`
			} `json:"capabilities"`
			ServerInfo   struct{ Name, Version string } `json:"serverInfo"`
			Instructions string                         `json:"instructions"`
		}
		if err := json.Unmarshal(r.Result, &res); err != nil {
			t.Fatal(err)
		}
		if string(r.ID) != `"init"` || res.ProtocolVersion != c.want || res.ServerInfo.Name != "mdo" || res.ServerInfo.Version != "test" || res.Instructions != "hello" {
			t.Fatalf("asked %q: %s", c.asked, r.Result)
		}
		if res.Capabilities.Tools.ListChanged == nil || *res.Capabilities.Tools.ListChanged {
			t.Fatalf("tools capability: %s", r.Result)
		}
	}
}

func TestNotificationsGetNoReply(t *testing.T) {
	p := start(t, nil)
	p.send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	p.send(`{"jsonrpc":"2.0","method":"notifications/whatever","params":{}}`)
	p.send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":99}}`)
	p.send(`{"jsonrpc":"2.0","id":7,"result":{}}`)
	p.send(`{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	r := p.next()
	if string(r.ID) != "1" || string(r.Result) != "{}" {
		t.Fatalf("ping: id %s result %s", r.ID, r.Result)
	}
}

func TestProtocolErrors(t *testing.T) {
	p := start(t, fakeTools(nil))
	p.send(`this is not json`)
	if r := p.wantError(codeParse); string(r.ID) != "null" {
		t.Fatalf("parse error id %s", r.ID)
	}
	p.send(`[{"jsonrpc":"2.0","id":1,"method":"ping"}]`)
	if r := p.wantError(codeInvalidRequest); string(r.ID) != "null" {
		t.Fatalf("batch id %s", r.ID)
	}
	p.send(`42`)
	p.wantError(codeInvalidRequest)
	p.send(`{"jsonrpc":"1.0","id":2,"method":"ping"}`)
	p.wantError(codeInvalidRequest)
	p.send(`{"jsonrpc":"2.0","id":{"a":1},"method":"ping"}`)
	p.wantError(codeInvalidRequest)
	p.send(`{"jsonrpc":"2.0","id":3,"method":"resources/list"}`)
	if r := p.wantError(codeMethodNotFound); string(r.ID) != "3" {
		t.Fatalf("id %s", r.ID)
	}
	p.send(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"nope","arguments":{}}}`)
	p.wantError(codeInvalidParams)
	p.send(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":"echo"}`)
	p.wantError(codeInvalidParams)
	p.send(`{"jsonrpc":"2.0","id":6,"method":"tools/list","params":{"cursor":"later"}}`)
	p.wantError(codeInvalidParams)
	p.send("\r")
	p.send(`{"jsonrpc":"2.0","id":12345678901234567890,"method":"ping"}` + "\r")
	if r := p.next(); string(r.ID) != "12345678901234567890" {
		t.Fatalf("big id not echoed exactly: %s", r.ID)
	}
}

func TestToolsList(t *testing.T) {
	p := start(t, fakeTools(nil))
	p.send(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`)
	r := p.next()
	var res struct {
		Tools []map[string]json.RawMessage `json:"tools"`
	}
	if err := json.Unmarshal(r.Result, &res); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		var name string
		json.Unmarshal(tool["name"], &name)
		names = append(names, name)
		if len(tool["inputSchema"]) == 0 || !strings.Contains(string(tool["inputSchema"]), `"object"`) {
			t.Fatalf("%s inputSchema %s", name, tool["inputSchema"])
		}
		if _, ok := tool["annotations"]; !ok {
			t.Fatalf("%s has no annotations", name)
		}
	}
	if strings.Join(names, ",") != "echo,boom,broken,empty,wait" {
		t.Fatalf("names %v", names)
	}

	empty := start(t, nil)
	empty.send(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if got := string(empty.next().Result); got != `{"tools":[]}` {
		t.Fatalf("empty list %s", got)
	}
}

func TestToolCalls(t *testing.T) {
	p := start(t, fakeTools(nil))
	if res := p.call(1, "echo", `{"text":"hi there"}`); res.IsError || len(res.Content) != 1 || res.Content[0].Text != "hi there" || res.Content[0].Type != "text" {
		t.Fatalf("echo %+v", res)
	}
	if res := p.call(2, "echo", `{}`); !res.IsError {
		t.Fatalf("missing argument should be isError: %+v", res)
	}
	if res := p.call(3, "echo", `[1,2]`); !res.IsError {
		t.Fatalf("array arguments should be isError: %+v", res)
	}
	if res := p.call(4, "echo", `null`); !res.IsError {
		t.Fatalf("null arguments reach the tool as {}: %+v", res)
	}
	if res := p.call(5, "boom", `{}`); !res.IsError || !strings.Contains(res.Content[0].Text, "kaboom") {
		t.Fatalf("panic %+v", res)
	}
	if res := p.call(6, "broken", `{}`); !res.IsError || !strings.Contains(res.Content[0].Text, "disk on fire") {
		t.Fatalf("error %+v", res)
	}
	p.send(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"empty"}}`)
	if got := string(p.next().Result); got != `{"content":[]}` {
		t.Fatalf("empty result %s", got)
	}
	if res := p.call(8, "echo", `{"text":"still alive"}`); res.Content[0].Text != "still alive" {
		t.Fatalf("after panic %+v", res)
	}
}

func TestCancelDropsResponseAndKeepsServing(t *testing.T) {
	started := make(chan struct{}, 1)
	p := start(t, fakeTools(started))
	p.send(`{"jsonrpc":"2.0","id":"slow","method":"tools/call","params":{"name":"wait","arguments":{}}}`)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("tool never started")
	}
	p.send(`{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	if r := p.next(); string(r.ID) != "1" {
		t.Fatalf("ping during a call answered as %s", r.ID)
	}
	p.send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"slow","reason":"user"}}`)
	if res := p.call(2, "echo", `{"text":"next"}`); res.Content[0].Text != "next" {
		t.Fatalf("after cancel %+v", res)
	}
}

func TestCallsAnswerInOrder(t *testing.T) {
	p := start(t, fakeTools(nil))
	for i := range 20 {
		p.send(`{"jsonrpc":"2.0","id":` + itoa(i) + `,"method":"tools/call","params":{"name":"echo","arguments":{"text":"` + itoa(i) + `"}}}`)
	}
	for i := range 20 {
		if r := p.next(); string(r.ID) != itoa(i) {
			t.Fatalf("reply %d has id %s", i, r.ID)
		}
	}
}

func TestOversizedMessage(t *testing.T) {
	p := start(t, fakeTools(nil))
	go func() {
		io.WriteString(p.in, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"text":"`)
		chunk := strings.Repeat("x", 1<<20)
		for range 17 {
			io.WriteString(p.in, chunk)
		}
		io.WriteString(p.in, "\"}}}\n")
		io.WriteString(p.in, `{"jsonrpc":"2.0","id":2,"method":"ping"}`+"\n")
	}()
	if r := p.wantError(codeInvalidRequest); string(r.ID) != "null" {
		t.Fatalf("id %s", r.ID)
	}
	if r := p.next(); string(r.ID) != "2" {
		t.Fatalf("after oversize: %s", r.ID)
	}
}

func TestEOFFinishesQueuedCallsAndExits(t *testing.T) {
	p := start(t, fakeTools(nil))
	p.send(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"text":"last"}}}`)
	p.in.Close()
	if r := p.next(); string(r.ID) != "1" {
		t.Fatalf("queued call lost: %s", r.ID)
	}
	select {
	case err := <-p.done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not exit on EOF")
	}
}

func TestDuplicateToolNamesRefused(t *testing.T) {
	tools := []Tool{{Name: "a"}, {Name: "a"}}
	if err := Serve(context.Background(), strings.NewReader(""), io.Discard, Options{Tools: tools}); err == nil {
		t.Fatal("duplicate tool names were accepted")
	}
}

func TestCancelMatchesIDWithWhitespace(t *testing.T) {
	started := make(chan struct{})
	p := start(t, fakeTools(started))
	p.send(`{"jsonrpc":"2.0","id": "req-1" ,"method":"tools/call","params":{"name":"wait"}}`)
	<-started
	p.send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"req-1"}}`)
	p.send(`{"jsonrpc":"2.0","id":2,"method":"ping"}`)
	if r := p.next(); string(r.ID) != "2" {
		t.Fatalf("expected ping response (id 2) after cancelling whitespace-padded id, got %s", r.ID)
	}
}

func TestContextCancelExitsWhenCallQueueIsFull(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go func() { _, _ = io.Copy(io.Discard, outR) }()

	started := make(chan struct{}, 1)
	tools := []Tool{{
		Name: "block",
		Call: func(callCtx context.Context, _ json.RawMessage) (Result, error) {
			select {
			case started <- struct{}{}:
			default:
			}
			<-callCtx.Done()
			return Fail("cancelled"), nil
		},
	}}
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, inR, outW, Options{Name: "mdo", Version: "test", Tools: tools})
		_ = outW.Close()
	}()

	// Fill active worker (1) + 64-slot queue + 1 overflowing call so read() blocks on queue <- c.
	go func() {
		for i := 1; i <= 70; i++ {
			if _, err := fmt.Fprintf(inW, `{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"block"}}`+"\n", i); err != nil {
				return
			}
		}
	}()
	<-started
	time.Sleep(20 * time.Millisecond)
	cancel()
	_ = inW.Close()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve returned error on cancel: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Serve deadlocked when context was canceled with a full call queue")
	}
}
