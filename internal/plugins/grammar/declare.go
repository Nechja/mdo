package grammar

import "mdoffice/internal/plugin"

func (p *Plugin) declareOptions() {
	if declarer, ok := p.h.(plugin.OptionRegistrar); ok {
		declarer.DeclareOptions(plugin.OptionSpec{Key: detectOption, Label: "Servers to detect", Kind: plugin.OptionList, Default: []string{},
			Description: "Comma-separated Name=URL pairs probed by grammar setup; empty probes Ollama, LM Studio and llama.cpp on this computer. The configured server is always probed too."})
		declarer.DeclareOptions(plugin.OptionSpec{Key: thinkingOption, Label: "Let the model think first", Kind: plugin.OptionBool, Default: false,
			Description: "Slower, and some models fail with it on: they run out of time or answer with only their reasoning. Off asks the model to answer at once; deepseek-r1 and gpt-oss always think a little."})
	}
}
