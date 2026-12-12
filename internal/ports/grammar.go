package ports

import (
	"context"
	"time"
)

type GrammarModel struct {
	ID   string
	Size string
}

type GrammarProbeTarget struct {
	Name    string
	BaseURL string
	APIKey  string
}

type GrammarServer struct {
	Name    string
	BaseURL string
	Models  []GrammarModel
}

type GrammarProgress struct {
	Done, Total int
	Start, End  int
	Issues      []GrammarIssue
}

type GrammarErrorKind int

const (
	GrammarErrUnreachable GrammarErrorKind = iota + 1
	GrammarErrModelNotFound
	GrammarErrTimeout
	GrammarErrBadOutput
	GrammarErrAuth
	GrammarErrServer
	GrammarErrConfig
)

type GrammarModelConfig struct {
	BaseURL   string
	Model     string
	APIKey    string
	Timeout   time.Duration
	Reasoning string
}

type ModelGrammarChecker interface {
	GrammarChecker
	BaseURL() string
	Warm() bool
	Models(ctx context.Context) ([]GrammarModel, error)
	Ping(ctx context.Context) error
}

type GrammarBackend interface {
	Rules() GrammarChecker
	NewModel(cfg GrammarModelConfig) (ModelGrammarChecker, error)
	DefaultProbeTargets() []GrammarProbeTarget
	Detect(ctx context.Context, targets []GrammarProbeTarget) []GrammarServer
	WithProgress(ctx context.Context, report func(GrammarProgress)) context.Context
	ErrorKind(err error) GrammarErrorKind
}
