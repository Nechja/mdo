package code

import (
	"strings"

	"mdoffice/internal/plugin"
)

const (
	optionServers   = "language_servers"
	optionViewGlobs = "view_mode_paths"
	optionContext   = "search_context_lines"
)

var serverLanguages = []struct {
	key   string
	names []string
	label string
}{
	{"server_go", []string{"Go"}, "Go"},
	{"server_rust", []string{"Rust"}, "Rust"},
	{"server_python", []string{"Python", "Python 3"}, "Python"},
	{"server_typescript", []string{"JavaScript", "TypeScript", "TSX", "JSX"}, "JavaScript / TypeScript"},
	{"server_c", []string{"C", "C++", "Objective-C"}, "C / C++"},
}

var defaultViewGlobs = []string{
	"vendor/**", "node_modules/**", "third_party/**", "*.pb.go", "*_generated.*", "*.gen.*", "zz_generated*",
	"*.min.js", "*.min.css", "*.lock", "package-lock.json", "go.sum",
}

func (p *Plugin) declareOptions() {
	declarer, ok := p.h.(plugin.OptionRegistrar)
	if !ok {
		return
	}
	specs := []plugin.OptionSpec{
		{Key: optionServers, Label: "Language servers", Kind: plugin.OptionBool, Default: true,
			Description: "Start gopls, rust-analyzer, pyright, typescript-language-server or clangd when they are on PATH."},
		{Key: optionTrustAll, Label: "Trust every project", Kind: plugin.OptionBool, Default: false,
			Description: "Start language servers without asking. Servers can run code from the project (build scripts, proc macros, go list), so leave this off for code you have not reviewed."},
		{Key: optionViewGlobs, Label: "Open in view mode", Kind: plugin.OptionList, Default: defaultViewGlobs,
			Description: "Files matching these patterns open read-only (vendored and generated code)."},
		{Key: optionContext, Label: "Search context lines", Kind: plugin.OptionInt, Default: 1, Min: 0, Max: 5,
			Description: "Lines shown around each project search result."},
	}
	for _, l := range serverLanguages {
		specs = append(specs, plugin.OptionSpec{Key: l.key, Label: l.label + " server", Kind: plugin.OptionText, Default: "",
			Description: "Command line for the " + l.label + " language server. Empty finds one on PATH; off disables it."})
	}
	declarer.DeclareOptions(specs...)
}

func (p *Plugin) option(key string) (any, bool) {
	if v, ok := p.h.Option(key); ok {
		return v, true
	}
	if r, ok := p.h.(plugin.OptionReader); ok {
		return r.PluginOption(ID, key)
	}
	return nil, false
}

func (p *Plugin) boolOption(key string, def bool) bool {
	if v, ok := p.option(key); ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return def
}

func (p *Plugin) intOption(key string, def int) int {
	v, ok := p.option(key)
	if !ok {
		return def
	}
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return def
}

func (p *Plugin) textOption(key string) string {
	if v, ok := p.option(key); ok {
		if s, ok := v.(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func (p *Plugin) listOption(key string, def []string) []string {
	v, ok := p.option(key)
	if !ok {
		return def
	}
	switch l := v.(type) {
	case []string:
		return l
	case []any:
		out := make([]string, 0, len(l))
		for _, x := range l {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return def
}

func serverKey(language string) (string, bool) {
	for _, l := range serverLanguages {
		for _, n := range l.names {
			if strings.EqualFold(n, language) {
				return l.key, true
			}
		}
	}
	return "", false
}
