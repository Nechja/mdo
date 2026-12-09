package find

import (
	"strings"

	"mdoffice/internal/plugin"
)

type keyRules struct {
	editing map[string]bool
	history map[string]bool
}

var documentHistoryCommands = map[string]bool{"editor.undo": true, "editor.redo": true}

func newKeyRules(h plugin.Host) *keyRules {
	history := map[string]bool{}
	rules := &keyRules{editing: map[string]bool{}, history: history}
	for id := range documentHistoryCommands {
		for _, binding := range h.AllCommandKeys(id) {
			history[binding] = true
		}
	}
	for _, cmd := range h.Commands() {
		for _, binding := range h.AllCommandKeys(cmd.ID) {
			if !strings.Contains(binding, " ") && cmd.Scope == plugin.ScopeEditor && !history[binding] {
				rules.editing[binding] = true
			}
		}
	}
	return rules
}

func (r *keyRules) swallows(e plugin.KeyEvent) bool {
	return e.Text != "" || r.editing[e.Key]
}

func (p *Plugin) swallows(e plugin.KeyEvent) bool {
	if p.keys == nil {
		p.keys = newKeyRules(p.h)
	}
	return p.keys.swallows(e)
}

func (p *Plugin) documentHistoryKey(e plugin.KeyEvent) bool {
	if p.keys == nil {
		p.keys = newKeyRules(p.h)
	}
	return p.keys.history[e.Key]
}
