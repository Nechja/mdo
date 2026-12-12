package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"

	"mdoffice/internal/ports"
)

type ErrorKind = ports.GrammarErrorKind

const (
	KindUnreachable   ErrorKind = ports.GrammarErrUnreachable
	KindModelNotFound ErrorKind = ports.GrammarErrModelNotFound
	KindTimeout       ErrorKind = ports.GrammarErrTimeout
	KindBadOutput     ErrorKind = ports.GrammarErrBadOutput
	KindAuth          ErrorKind = ports.GrammarErrAuth
	KindServer        ErrorKind = ports.GrammarErrServer
	KindConfig        ErrorKind = ports.GrammarErrConfig
)

type Error struct {
	Kind    ErrorKind
	Message string
	Err     error
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Unwrap() error { return e.Err }

func KindOf(err error) ErrorKind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return 0
}

var errRedirect = errors.New("redirect refused")

func refuseRedirect(req *http.Request, _ []*http.Request) error {
	return fmt.Errorf("%w to %s", errRedirect, req.URL.Redacted())
}

func (c *Checker) transportError(parent context.Context, err error) error {
	if errors.Is(err, errRedirect) {
		return &Error{Kind: KindServer, Message: fmt.Sprintf("model server at %s tried to redirect the request elsewhere; set its final URL instead", c.base), Err: err}
	}
	if perr := parent.Err(); perr != nil {
		if errors.Is(perr, context.Canceled) {
			return perr
		}
		return &Error{Kind: KindTimeout, Message: c.timeoutMessage(), Err: perr}
	}
	var ne net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
		return &Error{Kind: KindTimeout, Message: c.timeoutMessage(), Err: err}
	}
	return &Error{
		Kind:    KindUnreachable,
		Message: fmt.Sprintf("no model server at %s (is %s running?)", c.base, c.flavor.product),
		Err:     err,
	}
}

func (c *Checker) timeoutMessage() string {
	if c.cfg.Model == "" {
		return fmt.Sprintf("model server at %s timed out", c.base)
	}
	return fmt.Sprintf("model %s timed out (still loading, or too slow for this text?)", c.cfg.Model)
}

func (c *Checker) statusError(status int, body []byte) error {
	detail := serverMessage(body)
	lower := strings.ToLower(detail)
	modelish := strings.Contains(lower, "model")
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return &Error{Kind: KindAuth, Message: fmt.Sprintf("model server at %s rejected the API key", c.base)}
	case c.cfg.Model != "" && modelish &&
		(status == http.StatusNotFound || strings.Contains(lower, "not found") ||
			strings.Contains(lower, "does not exist") || strings.Contains(lower, "no such")):
		return &Error{Kind: KindModelNotFound, Message: c.modelNotFoundMessage()}
	case status == http.StatusNotFound && c.cfg.Model != "" && json.Valid(body):

		return &Error{Kind: KindModelNotFound, Message: c.modelNotFoundMessage()}
	case status == http.StatusNotFound:
		return &Error{Kind: KindServer, Message: fmt.Sprintf("no chat API at %s (should the URL end in /v1?)", c.base)}
	}
	msg := fmt.Sprintf("model server error (HTTP %d)", status)
	if detail != "" {
		msg += ": " + detail
	}
	return &Error{Kind: KindServer, Message: msg}
}

func (c *Checker) modelNotFoundMessage() string {
	if c.flavor.pullHint {
		return fmt.Sprintf("model %s not found (try: ollama pull %s)", c.cfg.Model, c.cfg.Model)
	}
	return fmt.Sprintf("model %s not found (load it in %s)", c.cfg.Model, c.flavor.product)
}

func serverMessage(body []byte) string {
	var env struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
	}
	msg := ""
	if json.Unmarshal(body, &env) == nil {
		var obj struct {
			Message string `json:"message"`
		}
		var s string
		switch {
		case json.Unmarshal(env.Error, &s) == nil:
			msg = s
		case json.Unmarshal(env.Error, &obj) == nil:
			msg = obj.Message
		}
		if msg == "" {
			msg = env.Message
		}
	} else {
		msg = string(body)
	}
	msg = strings.Join(strings.Fields(msg), " ")
	if len(msg) > 160 {
		msg = strings.ToValidUTF8(msg[:160], "") + "…"
	}
	return msg
}
