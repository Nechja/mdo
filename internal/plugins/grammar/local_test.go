package grammar

import (
	"testing"

	"mdoffice/internal/adapters/llm"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

func TestOnlyLocalTargetsAreProbedFromTheGuide(t *testing.T) {
	got := onlyLocal([]llm.ProbeTarget{
		{Name: "Ollama", BaseURL: "http://localhost:11434/v1"},
		{Name: "Box", BaseURL: "http://192.168.1.20:11434/v1"},
		{Name: "LM Studio", BaseURL: "http://127.0.0.1:1234/v1"},
		{Name: configuredServer, BaseURL: "https://api.example.com/v1", APIKey: "k"},
		{Name: "v6", BaseURL: "http://[::1]:8080/v1"},
		{Name: "Sneaky", BaseURL: "http://localhost.example.com/v1"},
	})
	var names []string
	for _, t := range got {
		names = append(names, t.Name)
	}
	if len(names) != 3 || names[0] != "Ollama" || names[1] != "LM Studio" || names[2] != "v6" {
		t.Fatalf("local targets = %v", names)
	}
}

func TestUseLocalTurnsGrammarOnWithThatServer(t *testing.T) {
	g := settings.Default().Grammar
	g.APIKey = "remote-key"
	g.BaseURL = "https://api.example.com/v1"
	useLocal(&g, plugin.LocalServer{Name: "Ollama", BaseURL: "http://127.0.0.1:11434/v1", Model: "mistral:7b"})
	if !g.Enabled || g.Provider != settings.GrammarOpenAI || g.BaseURL != "http://127.0.0.1:11434/v1" || g.Model != "mistral:7b" || g.APIKey != "" {
		t.Fatalf("grammar = %+v", g)
	}
	g.APIKey = "local-key"
	useLocal(&g, plugin.LocalServer{Name: "Ollama", BaseURL: "http://127.0.0.1:11434/v1/", Model: "qwen2.5:7b"})
	if g.APIKey != "local-key" || g.Model != "qwen2.5:7b" {
		t.Fatalf("re-choosing the same server lost its key: %+v", g)
	}
}
