package grammar

import (
	"testing"

	"mdoffice/internal/adapters/llm"
)

func names(ids ...string) []llm.Model {
	out := make([]llm.Model, len(ids))
	for i, id := range ids {
		out[i] = llm.Model{ID: id}
	}
	return out
}

func TestTheModelPickerPrefersTheConfiguredModelThenAnEverydayOne(t *testing.T) {
	cases := []struct {
		models     []llm.Model
		configured string
		want       string
	}{
		{names("deepseek-r1:8b", "gemma4:26b", "gemma4:e4b", "gpt-oss:20b"), "llama3.2", "gemma4:e4b"},
		{names("deepseek-r1:8b", "gemma4:26b", "gemma4:e4b", "gpt-oss:20b"), "gpt-oss:20b", "gpt-oss:20b"},
		{names("llama3.2:latest", "mistral:7b"), "llama3.2", "llama3.2:latest"},
		{names("all-minilm:latest", "codellama:7b", "qwen2.5:7b"), "", "qwen2.5:7b"},
		{names("deepseek-r1:8b", "qwen2.5-coder:7b", "some-model"), "", "some-model"},
		{names("llama3.2:1b", "llama3.1:8b", "llama3.3:70b"), "", "llama3.1:8b"},
		{[]llm.Model{{ID: "gemma4:e4b", Size: "8.0B"}, {ID: "gemma4:26b", Size: "25.8B"}}, "", "gemma4:e4b"},
		{names("local-model"), "", "local-model"},
	}
	for _, c := range cases {
		got := preferredModel(c.models, c.configured)
		if got < 0 || c.models[got].ID != c.want {
			t.Errorf("%v with %q configured: got index %d, want %s", c.models, c.configured, got, c.want)
		}
	}
	if preferredModel(nil, "x") != -1 {
		t.Errorf("an empty list must select nothing")
	}
}
