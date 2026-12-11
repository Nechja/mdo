package grammar

import "mdoffice/internal/plugin"

func (p *Plugin) declareOptions() {
	p.h.DeclareOptions(plugin.OptionSpec{Key: detectOption, Label: "Servers to detect", Kind: plugin.OptionList, Default: []string{},
		Description: "Comma-separated Name=URL pairs to probe (empty = local Ollama, LM Studio, llama.cpp)."})
	p.h.DeclareOptions(plugin.OptionSpec{Key: thinkingOption, Label: "Let the model think first", Kind: plugin.OptionBool, Default: false,
		Description: "Enable reasoning mode (slower; some models time out). Off requests direct answers."})
}
