package mcp

import (
	"context"
	"encoding/json"

	"mdoffice/internal/app"
)

type Env struct {
	Workspace   *app.Workspace
	Root        string
	Write       bool
	CodeProject bool
}

type Content struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type Result struct {
	Content           []Content `json:"content"`
	StructuredContent any       `json:"structuredContent,omitempty"`
	IsError           bool      `json:"isError,omitempty"`
}

type Annotations struct {
	Title           string `json:"title,omitempty"`
	ReadOnlyHint    bool   `json:"readOnlyHint"`
	DestructiveHint bool   `json:"destructiveHint"`
	IdempotentHint  bool   `json:"idempotentHint"`
	OpenWorldHint   bool   `json:"openWorldHint"`
}

type Tool struct {
	Name         string                                                          `json:"name"`
	Title        string                                                          `json:"title,omitempty"`
	Description  string                                                          `json:"description"`
	InputSchema  json.RawMessage                                                 `json:"inputSchema"`
	OutputSchema json.RawMessage                                                 `json:"outputSchema,omitempty"`
	Annotations  Annotations                                                     `json:"annotations"`
	Call         func(ctx context.Context, args json.RawMessage) (Result, error) `json:"-"`
}

func Text(s string) Result { return Result{Content: []Content{{Type: "text", Text: s}}} }

func Fail(s string) Result { return Result{Content: []Content{{Type: "text", Text: s}}, IsError: true} }
