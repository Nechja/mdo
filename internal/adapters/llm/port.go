package llm

import (
	"context"

	"mdoffice/internal/adapters/llm/rules"
	"mdoffice/internal/ports"
)

type backendPort struct{}

var _ ports.GrammarBackend = backendPort{}
var _ ports.ModelGrammarChecker = (*Checker)(nil)

func NewPort() ports.GrammarBackend { return backendPort{} }

func (backendPort) Rules() ports.GrammarChecker { return rules.New() }

func (backendPort) NewModel(cfg ports.GrammarModelConfig) (ports.ModelGrammarChecker, error) {
	return New(Config{
		BaseURL:   cfg.BaseURL,
		Model:     cfg.Model,
		APIKey:    cfg.APIKey,
		Timeout:   cfg.Timeout,
		Reasoning: cfg.Reasoning,
	})
}

func (backendPort) DefaultProbeTargets() []ports.GrammarProbeTarget { return DefaultProbeTargets() }

func (backendPort) Detect(ctx context.Context, targets []ports.GrammarProbeTarget) []ports.GrammarServer {
	return Detect(ctx, targets)
}

func (backendPort) WithProgress(ctx context.Context, report func(ports.GrammarProgress)) context.Context {
	return WithProgress(ctx, report)
}

func (backendPort) ErrorKind(err error) ports.GrammarErrorKind { return KindOf(err) }
