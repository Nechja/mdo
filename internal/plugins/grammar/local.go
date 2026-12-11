package grammar

import (
	"context"
	"time"

	"mdoffice/internal/adapters/llm"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

const localSearchTimeout = 4 * time.Second

func (p *Plugin) offerLocalAI() {
	ai := plugin.LocalAIOf(p.h)
	ai.Find, ai.Use = p.findLocal, useLocal
	p.h.AddDeactivateHook(func() { ai.Find, ai.Use = nil, nil })
}

func onlyLocal(targets []llm.ProbeTarget) []llm.ProbeTarget {
	var out []llm.ProbeTarget
	for _, t := range targets {
		if isLoopback(t.BaseURL) {
			out = append(out, t)
		}
	}
	return out
}

func (p *Plugin) findLocal(done func([]plugin.LocalServer)) {
	targets := onlyLocal(p.probeTargets())
	configured := p.h.Settings().Grammar.Model
	p.h.Go(func() any {
		if len(targets) == 0 {
			return []llm.Server(nil)
		}
		ctx, cancel := context.WithTimeout(context.Background(), localSearchTimeout)
		defer cancel()
		return llm.Detect(ctx, targets)
	}, func(result any) {
		servers, _ := result.([]llm.Server)
		var out []plugin.LocalServer
		for _, s := range servers {
			best := preferredModel(s.Models, configured)
			if best < 0 || !isLoopback(s.BaseURL) {
				continue
			}
			name := s.Name
			if name == configuredServer {
				name = hostOf(s.BaseURL)
			}
			out = append(out, plugin.LocalServer{Name: name, BaseURL: s.BaseURL, Model: s.Models[best].ID})
		}
		done(out)
	})
}

func useLocal(g *settings.Grammar, s plugin.LocalServer) {
	if !sameServer(g.BaseURL, s.BaseURL) {
		g.APIKey = ""
	}
	g.Enabled, g.Provider, g.BaseURL, g.Model = true, settings.GrammarOpenAI, s.BaseURL, s.Model
}
