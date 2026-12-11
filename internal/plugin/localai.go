package plugin

import "mdoffice/internal/core/settings"

type LocalServer struct {
	Name    string
	BaseURL string
	Model   string
}

type LocalAI struct {
	Find func(done func([]LocalServer))
	Use  func(g *settings.Grammar, server LocalServer)
}

const localAIKey = "plugin.local-ai"

func LocalAIOf(h sharer) *LocalAI {
	return h.Shared(localAIKey, func() any { return &LocalAI{} }).(*LocalAI)
}
