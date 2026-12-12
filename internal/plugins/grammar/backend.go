package grammar

import (
	"fmt"
	"net"
	"net/url"
	"strings"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/ports"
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

func parseProbeTargets(value any) []ports.GrammarProbeTarget {
	list, ok := value.([]any)
	if !ok {
		return nil
	}
	var targets []ports.GrammarProbeTarget
	for _, item := range list {
		text, _ := item.(string)
		name, base, found := strings.Cut(text, "=")
		if !found || strings.TrimSpace(name) == "" || strings.TrimSpace(base) == "" {
			continue
		}
		targets = append(targets, ports.GrammarProbeTarget{Name: strings.TrimSpace(name), BaseURL: strings.TrimSpace(base)})
	}
	return targets
}

func (p *Plugin) probeTargets() []ports.GrammarProbeTarget {
	var targets []ports.GrammarProbeTarget
	if p.port != nil {
		targets = p.port.DefaultProbeTargets()
	}
	if value, ok := p.h.Options().Value(detectOption); ok {
		if listed := parseProbeTargets(value); len(listed) > 0 {
			targets = listed
		}
	}
	if g := p.h.Settings().Grammar; g.Provider == settings.GrammarOpenAI {
		return withConfiguredServer(targets, g.BaseURL, g.APIKey)
	}
	return targets
}

func withConfiguredServer(targets []ports.GrammarProbeTarget, base, key string) []ports.GrammarProbeTarget {
	host := hostOf(base)
	if strings.TrimSpace(base) == "" || host == "" {
		return targets
	}
	for _, t := range targets {
		if hostOf(t.BaseURL) == host {
			return targets
		}
	}
	return append(targets, ports.GrammarProbeTarget{Name: configuredServer, BaseURL: base, APIKey: key})
}

func (p *Plugin) confirmedHosts() []string {
	return p.h.Options().Strings(confirmedOption, nil)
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
	return p.h.Options().Bool(thinkingOption, false)
}

func (p *Plugin) newModelChecker(g settings.Grammar) (ports.ModelGrammarChecker, error) {
	if p.port == nil {
		return nil, fmt.Errorf("grammar backend unavailable")
	}
	reasoning := "none"
	if p.thinking() {
		reasoning = ""
	}
	return p.port.NewModel(ports.GrammarModelConfig{BaseURL: g.BaseURL, Model: g.Model, APIKey: g.APIKey, Timeout: g.Timeout(), Reasoning: reasoning})
}

func (p *Plugin) modelChecker(g settings.Grammar) (ports.ModelGrammarChecker, error) {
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
