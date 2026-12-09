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

var errTooLarge = &Error{Kind: KindBadOutput, Message: fmt.Sprintf("the model server's reply was larger than %d MB and was cut off", maxReplySize>>20)}

type capped struct {
	r    io.Reader
	left int64
}

func capReply(r io.Reader) io.Reader { return &capped{r: r, left: maxReplySize} }

func (c *capped) Read(p []byte) (int, error) {
	if c.left <= 0 {
		var probe [1]byte
		if n, err := c.r.Read(probe[:]); n > 0 {
			return 0, errTooLarge
		} else if err != nil {
			return 0, err
		}
		return 0, nil
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	return n, err
}

type watchdog struct {
	timer   *time.Timer
	started bool
}

func (c *Checker) post(ctx, parent context.Context, payload []byte) (status int, content string, errBody []byte, reasoned bool, err error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	first := c.cfg.Timeout
	if !c.Warm() {
		first += c.cfg.ColdStart
	}
	dog := &watchdog{timer: time.AfterFunc(first, func() { cancel(errQuiet) })}
	c.watch(dog)
	defer c.unwatch(dog)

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
	body := &activity{r: capReply(resp.Body), touch: func() {
		if ok {
			c.answered()
		}
		c.stillWorking(dog)
	}}
	if !ok {
		data, err := io.ReadAll(body)
		if err != nil {
			if KindOf(err) != 0 {
				return 0, "", nil, false, err
			}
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

func (c *Checker) watch(d *watchdog) {
	c.watchMu.Lock()
	defer c.watchMu.Unlock()
	if c.watchdogs == nil {
		c.watchdogs = map[*watchdog]bool{}
	}
	c.watchdogs[d] = true
}

func (c *Checker) unwatch(d *watchdog) {
	d.timer.Stop()
	c.watchMu.Lock()
	defer c.watchMu.Unlock()
	delete(c.watchdogs, d)
}

func (c *Checker) stillWorking(own *watchdog) {
	c.watchMu.Lock()
	defer c.watchMu.Unlock()
	own.started = true
	for d := range c.watchdogs {
		if d == own || !d.started {
			d.timer.Reset(c.cfg.Timeout)
		}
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
