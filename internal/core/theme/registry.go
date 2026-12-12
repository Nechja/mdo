package theme

import (
	"fmt"
	"strings"
	"sync"
)

type Registry struct {
	mu     sync.RWMutex
	themes []*Theme
	byID   map[string]int
}

func NewRegistry() *Registry {
	r := &Registry{byID: map[string]int{}}
	for _, t := range Builtins() {
		r.byID[t.ID] = len(r.themes)
		r.themes = append(r.themes, t)
	}
	return r
}

var idAliases = map[string]string{
	"pride": "rainbow", "lgbt": "rainbow", "lgbtq": "rainbow",
	"progress-pride": "progress",
	"transgender":    "trans",
	"bi":             "bisexual",
	"pan":            "pansexual",
	"enby":           "nonbinary", "non-binary": "nonbinary", "nb": "nonbinary",
	"ace":          "asexual",
	"aro":          "aromantic",
	"hc":           "high-contrast",
	"hc-warm":      "high-contrast-warm",
	"rosepine":     "rose-pine",
	"deuteranopia": "red-green-safe",
	"protanopia":   "red-green-safe",
	"tritanopia":   "tritanopia-safe",
	"colorblind":   "okabe-ito",
	"mono":         "monochrome",
}

func NormalizeID(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		} else {
			dash = true
		}
	}
	return b.String()
}

func (r *Registry) List() []*Theme {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]*Theme(nil), r.themes...)
}

func (r *Registry) Get(id string) (*Theme, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	i, ok := r.index(id)
	if !ok {
		return nil, false
	}
	return r.themes[i], true
}

func (r *Registry) index(id string) (int, bool) {
	n := NormalizeID(id)
	if i, ok := r.byID[n]; ok {
		return i, true
	}
	family, variant := n, ""
	for _, v := range []string{"-dark", "-light"} {
		if strings.HasSuffix(n, v) {
			family, variant = strings.TrimSuffix(n, v), v
		}
	}
	if a, ok := idAliases[family]; ok {
		family = a
	}
	for _, try := range []string{family + variant, family + "-dark", family} {
		if i, ok := r.byID[try]; ok && (variant == "" || try == family+variant) {
			return i, true
		}
	}
	return 0, false
}

func (r *Registry) GetOrDefault(id string) *Theme {
	if t, ok := r.Get(id); ok {
		return t
	}
	t, _ := r.Get(DefaultID)
	return t
}

func (r *Registry) Default(dark bool) *Theme {
	if dark {
		return r.GetOrDefault(DefaultID)
	}
	for _, id := range []string{CounterpartID(DefaultID, false), fallbackLightID} {
		if t, ok := r.Get(id); ok && !t.Dark {
			return t
		}
	}
	return r.GetOrDefault(DefaultID)
}

func (r *Registry) Register(t *Theme) error {
	if t == nil {
		return fmt.Errorf("theme: cannot register nil theme")
	}
	id := NormalizeID(t.ID)
	if id == "" {
		return fmt.Errorf("theme: cannot register a theme without an id")
	}
	if id != t.ID {
		t = t.clone()
		t.ID = id
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if i, ok := r.byID[id]; ok {
		r.themes[i] = t
		return nil
	}
	r.byID[id] = len(r.themes)
	r.themes = append(r.themes, t)
	return nil
}

func (r *Registry) Define(def Definition) (*Theme, error) {
	t, err := r.Resolve(def)
	if err != nil {
		return nil, err
	}
	return t, r.Register(t)
}

func (r *Registry) Resolve(def Definition) (*Theme, error) {
	baseID := def.Base
	if strings.TrimSpace(baseID) == "" {
		baseID = DefinitionBase
	}
	base, ok := r.Get(baseID)
	if !ok {
		return nil, fmt.Errorf("theme %q: unknown base theme %q", def.ID, def.Base)
	}
	return base.Derive(def)
}

func (r *Registry) Next(id string) *Theme { return r.step(id, 1) }

func (r *Registry) Prev(id string) *Theme { return r.step(id, -1) }

func (r *Registry) step(id string, d int) *Theme {
	r.mu.RLock()
	defer r.mu.RUnlock()
	n := len(r.themes)
	if n == 0 {
		return nil
	}
	i, ok := r.index(id)
	if !ok {
		if d > 0 {
			return r.themes[0]
		}
		return r.themes[n-1]
	}
	return r.themes[((i+d)%n+n)%n]
}

func (r *Registry) Counterpart(id string) (*Theme, bool) {
	t, ok := r.Get(id)
	if !ok {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, o := range r.themes {
		if o.Family == t.Family && o.Dark != t.Dark {
			return o, true
		}
	}
	stem := VariantStem(t.ID)
	for _, candidate := range []string{stem + "-light", stem + "-dark", stem} {
		if i, ok := r.byID[candidate]; ok && r.themes[i].Dark != t.Dark {
			return r.themes[i], true
		}
	}
	return nil, false
}

func VariantStem(id string) string {
	id = NormalizeID(id)
	for _, suffix := range []string{"-dark", "-light"} {
		if stem := strings.TrimSuffix(id, suffix); stem != id && stem != "" {
			return stem
		}
	}
	return id
}

func CounterpartID(id string, dark bool) string {
	if dark {
		return VariantStem(id) + "-dark"
	}
	return VariantStem(id) + "-light"
}
