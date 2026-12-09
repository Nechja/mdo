package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var errQuiet = errors.New("model server stopped answering")

type activity struct {
	r     io.Reader
	touch func()
}

func (a *activity) Read(p []byte) (int, error) {
	n, err := a.r.Read(p)
	if n > 0 {
		a.touch()
	}
	return n, err
}

func (c *Checker) post(ctx, parent context.Context, payload []byte) (status int, content string, errBody []byte, reasoned bool, err error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	first := c.cfg.Timeout
	if !c.Warm() {
		first += c.cfg.ColdStart
	}
	watchdog := time.AfterFunc(first, func() { cancel(errQuiet) })
	c.watch(watchdog)
	defer c.unwatch(watchdog)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return 0, "", nil, false, &Error{Kind: KindConfig, Message: fmt.Sprintf("invalid model server URL %q", c.base), Err: err}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream, application/json")
	if c.cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return 0, "", nil, false, c.streamError(ctx, parent, err)
	}
	defer resp.Body.Close()
	ok := resp.StatusCode == http.StatusOK
	body := &activity{r: io.LimitReader(resp.Body, maxReplySize), touch: func() {
		if ok {
			c.answered()
		}
		c.stillWorking()
	}}
	if !ok {
		data, err := io.ReadAll(body)
		if err != nil {
			return 0, "", nil, false, c.streamError(ctx, parent, err)
		}
		return resp.StatusCode, "", data, false, nil
	}
	if strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		content, reasoned, err = readEvents(body)
	} else {
		var data []byte
		if data, err = io.ReadAll(body); err == nil {
			content, reasoned, err = assistantText(data)
		}
	}
	if err != nil && KindOf(err) == 0 {
		return 0, "", nil, false, c.streamError(ctx, parent, err)
	}
	return http.StatusOK, content, nil, reasoned, err
}

func (c *Checker) watch(t *time.Timer) {
	c.watchMu.Lock()
	defer c.watchMu.Unlock()
	if c.watchdogs == nil {
		c.watchdogs = map[*time.Timer]bool{}
	}
	c.watchdogs[t] = true
}

func (c *Checker) unwatch(t *time.Timer) {
	t.Stop()
	c.watchMu.Lock()
	defer c.watchMu.Unlock()
	delete(c.watchdogs, t)
}

func (c *Checker) stillWorking() {
	c.watchMu.Lock()
	defer c.watchMu.Unlock()
	for t := range c.watchdogs {
		t.Reset(c.cfg.Timeout)
	}
}

func (c *Checker) streamError(ctx, parent context.Context, err error) error {
	if parent.Err() == nil && errors.Is(context.Cause(ctx), errQuiet) {
		return &Error{Kind: KindTimeout, Message: c.timeoutMessage(), Err: err}
	}
	return c.transportError(parent, err)
}

type streamEvent struct {
	Choices []struct {
		Delta struct {
			Content          json.RawMessage `json:"content"`
			Reasoning        string          `json:"reasoning"`
			ReasoningContent string          `json:"reasoning_content"`
		} `json:"delta"`
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error json.RawMessage `json:"error"`
}

func readEvents(r io.Reader) (string, bool, error) {
	var out strings.Builder
	reasoned := false
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), maxReplySize)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		data, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			break
		}
		var ev streamEvent
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		if len(ev.Error) > 0 && string(ev.Error) != "null" {
			return "", reasoned, &Error{Kind: KindServer, Message: "model server error: " + serverMessage([]byte(`{"error":`+string(ev.Error)+`}`))}
		}
		for _, ch := range ev.Choices {
			reasoned = reasoned || ch.Delta.Reasoning != "" || ch.Delta.ReasoningContent != ""
			out.WriteString(textOf(ch.Delta.Content))
			out.WriteString(textOf(ch.Message.Content))
		}
	}
	if err := sc.Err(); err != nil {
		return "", reasoned, err
	}
	return out.String(), reasoned, nil
}

func textOf(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for _, p := range parts {
			b.WriteString(p.Text)
		}
		return b.String()
	}
	return ""
}
