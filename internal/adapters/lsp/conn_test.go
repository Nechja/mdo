package lsp

import (
	"context"
	"encoding/json"
	"io"
	"testing"
)

func TestConnCallRejectsUnmarshalableParamsWithoutHanging(t *testing.T) {
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	c := newConn(r, w, func(string, json.RawMessage) {}, func(string, json.RawMessage) (any, *rpcError) { return nil, nil })
	defer c.kill()

	err := c.Call(context.Background(), "test/bad", make(chan int), nil)
	if err == nil {
		t.Fatal("expected marshal error for channel params")
	}
	c.mu.Lock()
	left := len(c.pending)
	c.mu.Unlock()
	if left != 0 {
		t.Fatalf("pending map leaked %d entry after failed enqueue", left)
	}
}

func TestConnDispatchTrimsWhitespaceOnResponseID(t *testing.T) {
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	c := newConn(r, w, func(string, json.RawMessage) {}, func(string, json.RawMessage) (any, *rpcError) { return nil, nil })
	defer c.kill()

	ch := make(chan reply, 1)
	c.mu.Lock()
	c.pending[42] = ch
	c.mu.Unlock()

	c.dispatch(incoming{ID: json.RawMessage(" 42 "), Result: json.RawMessage(`{"ok":true}`)})
	select {
	case rep := <-ch:
		if string(rep.result) != `{"ok":true}` {
			t.Fatalf("unexpected result: %s", rep.result)
		}
	default:
		t.Fatal("dispatch did not deliver response for whitespace-padded numeric ID")
	}
}
