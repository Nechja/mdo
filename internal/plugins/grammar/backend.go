package grammar

import (
	"fmt"
	"net"
	"net/url"
	"strings"

	"mdoffice/internal/adapters/llm"
	"mdoffice/internal/core/settings"
)

const (
	detectOption    = "detect"
	confirmedOption = "confirmed_hosts"
	thinkingOption  = "thinking"

	configuredServer = "Configured server"

	missingModelStatus = "Grammar: choose a model"
)

func effectiveProvider(g settings.Grammar) string {
	if !g.Enabled {
		return settings.GrammarOff
	}
	return g.Provider
}

func hostOf(baseURL string) string {
	raw := strings.TrimSpace(baseURL)
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Host
}

func isLoopback(baseURL string) bool {
	host := hostOf(baseURL)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func parseProbeTargets(value any) []llm.ProbeTarget {
	list, ok := value.([]any)
	if !ok {
		return nil
	}
	var targets []llm.ProbeTarget
	for _, item := range list {
		text, _ := item.(string)
		name, base, found := strings.Cut(text, "=")
		if !found || strings.TrimSpace(name) == "" || strings.TrimSpace(base) == "" {
			continue
		}
		targets = append(targets, llm.ProbeTarget{Name: strings.TrimSpace(name), BaseURL: strings.TrimSpace(base)})
	}
	return targets
}

func (p *Plugin) probeTargets() []llm.ProbeTarget {
	targets := llm.DefaultProbeTargets()
	if value, ok := p.h.Option(detectOption); ok {
		if listed := parseProbeTargets(value); len(listed) > 0 {
			targets = listed
		}
	}
	if g := p.h.Settings().Grammar; g.Provider == settings.GrammarOpenAI {
		return withConfiguredServer(targets, g.BaseURL, g.APIKey)
	}
	return targets
}

func withConfiguredServer(targets []llm.ProbeTarget, base, key string) []llm.ProbeTarget {
	host := hostOf(base)
	if strings.TrimSpace(base) == "" || host == "" {
		return targets
	}
	for _, t := range targets {
		if hostOf(t.BaseURL) == host {
			return targets
		}
	}
	return append(targets, llm.ProbeTarget{Name: configuredServer, BaseURL: base, APIKey: key})
}

func (p *Plugin) confirmedHosts() []string {
	value, _ := p.h.Option(confirmedOption)
	list, _ := value.([]any)
	var hosts []string
	for _, item := range list {
		if host, ok := item.(string); ok {
			hosts = append(hosts, host)
		}
	}
	return hosts
}

func (p *Plugin) hostConfirmed(host string) bool {
	for _, known := range p.confirmedHosts() {
		if known == host {
			return true
		}
	}
	return false
}

func (p *Plugin) rememberHost(host string) {
	hosts := []any{}
	for _, known := range p.confirmedHosts() {
		hosts = append(hosts, known)
	}
	if err := p.h.SetOption(confirmedOption, append(hosts, host)); err != nil {
		p.h.Logf("grammar: %v", err)
	}
}

func (p *Plugin) thinking() bool {
	value, _ := p.h.Option(thinkingOption)
	on, _ := value.(bool)
	return on
}

func (p *Plugin) newModelChecker(g settings.Grammar) (*llm.Checker, error) {
	reasoning := "none"
	if p.thinking() {
		reasoning = ""
	}
	return llm.New(llm.Config{BaseURL: g.BaseURL, Model: g.Model, APIKey: g.APIKey, Timeout: g.Timeout(), Reasoning: reasoning})
}

func (p *Plugin) modelChecker(g settings.Grammar) (*llm.Checker, error) {
	key := fmt.Sprint(backendOf(g), g.Timeout(), p.thinking())
	if p.checker != nil && p.checkerKey == key {
		return p.checker, nil
	}
	checker, err := p.newModelChecker(g)
	if err != nil {
		return nil, err
	}
	p.checker, p.checkerKey = checker, key
	return checker, nil
}
