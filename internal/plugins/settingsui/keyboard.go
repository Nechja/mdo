package settingsui

import (
	"slices"
	"strings"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/keys"
)

type keyScope struct {
	scope plugin.Scope
	view  string
}

func scopeOf(c plugin.Command) keyScope { return keyScope{scope: c.Scope, view: c.View} }

func (a keyScope) overlaps(b keyScope) bool {
	if a.scope != b.scope {
		return false
	}
	return a.scope != plugin.ScopeView || a.view == b.view || a.view == plugin.AnyView || b.view == plugin.AnyView
}

func (a keyScope) where() string {
	switch a.scope {
	case plugin.ScopeEditor:
		return "while writing"
	case plugin.ScopeView:
		return "in its own view"
	}
	return "everywhere else"
}

type bindingSet struct {
	order    []string
	current  map[string][]string
	defaults map[string][]string
	scopes   map[string]keyScope
}

func (b bindingSet) sharing(key, self string, sameScope bool) []string {
	var out []string
	for _, id := range b.order {
		if id != self && slices.Contains(b.current[id], key) && b.scopes[id].overlaps(b.scopes[self]) == sameScope {
			out = append(out, id)
		}
	}
	return out
}

func (b bindingSet) holders(key, self string) []string { return b.sharing(key, self, true) }

func (b bindingSet) elsewhere(key, self string) []string { return b.sharing(key, self, false) }

func (b bindingSet) chordStartedBy(key, self string, scope keyScope) (command, binding string, found bool) {
	for _, id := range b.order {
		if id == self || !b.scopes[id].overlaps(scope) {
			continue
		}
		for _, bound := range b.current[id] {
			if strings.HasPrefix(bound, key+" ") {
				return id, bound, true
			}
		}
	}
	return "", "", false
}

func (b bindingSet) boundAlone(key, self string, scope keyScope) (command string, found bool) {
	for _, id := range b.order {
		if id != self && slices.Contains(b.current[id], key) && b.scopes[id].overlaps(scope) {
			return id, true
		}
	}
	return "", false
}

type bindingChange map[string][]string

func (b bindingSet) rebind(id, key string) bindingChange {
	return bindingChange{id: {key}}
}

func (b bindingSet) add(id, key string) bindingChange {
	if slices.Contains(b.current[id], key) {
		return bindingChange{}
	}
	return bindingChange{id: append(slices.Clone(b.current[id]), key)}
}

func (b bindingSet) removeLast(id string) bindingChange {
	keys := b.current[id]
	if len(keys) == 0 {
		return bindingChange{}
	}
	return bindingChange{id: slices.Clone(keys[:len(keys)-1])}
}

func (b bindingSet) takeFrom(change bindingChange, key string, holders []string, compensation string) bindingChange {
	for i, other := range holders {
		kept := slices.DeleteFunc(slices.Clone(b.current[other]), func(k string) bool { return k == key })
		if i == 0 && compensation != "" && compensation != key && !slices.Contains(kept, compensation) {
			kept = append(kept, compensation)
		}
		change[other] = kept
	}
	return change
}

func (b bindingSet) apply(overrides map[string][]string, change bindingChange) {
	for id, bound := range change {
		if slices.Equal(bound, b.defaults[id]) {
			delete(overrides, id)
			continue
		}
		overrides[id] = slices.Clone(bound)
		if overrides[id] == nil {
			overrides[id] = []string{}
		}
	}
}

func displayKeys(bound []string) string {
	shown := make([]string, len(bound))
	for i, k := range bound {
		shown[i] = keys.Display(k)
	}
	return strings.Join(shown, ", ")
}

func normalizeAll(bound []string) []string {
	out := make([]string, 0, len(bound))
	for _, k := range bound {
		if n := keys.Normalize(k); n != "" {
			out = append(out, n)
		}
	}
	return out
}

func reachability(key string, enhanced bool) string {
	switch {
	case !keys.RequiresEnhancement(key):
		return "works in every terminal"
	case enhanced:
		return "needs a kitty-protocol terminal, like this one"
	}
	return "needs a kitty-protocol terminal, which this one is not"
}

const unsendableMark = "*"

func (d *dialog) markedKeys(bound []string) string {
	shown := make([]string, len(bound))
	for i, k := range bound {
		shown[i] = keys.Display(k)
		if !d.enhanced() && keys.RequiresEnhancement(k) {
			shown[i] += unsendableMark
		}
	}
	return strings.Join(shown, ", ")
}

func (d *dialog) unsendableNote(command string) string {
	if d.enhanced() {
		return ""
	}
	for _, k := range d.h.AllCommandKeys(command) {
		if keys.RequiresEnhancement(k) {
			return unsendableMark + " this terminal can't send " + keys.Display(k)
		}
	}
	return ""
}
