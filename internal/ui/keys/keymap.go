package keys

import (
	"slices"
	"sort"
	"strings"
)

type Keymap struct {
	order     []string
	defaults  map[string][]string
	preset    map[string][]string
	overrides map[string][]string
	ranks     map[string]int
	index     map[string][]string
	prefixes  map[string][]string
	stale     bool
}

func NewKeymap() *Keymap {
	return &Keymap{
		defaults:  map[string][]string{},
		preset:    map[string][]string{},
		overrides: map[string][]string{},
		ranks:     map[string]int{},
		stale:     true,
	}
}

func (k *Keymap) Bind(command string, bindings ...string) {
	if _, known := k.defaults[command]; !known {
		k.order = append(k.order, command)
	}
	normalized := make([]string, 0, len(bindings))
	for _, b := range bindings {
		if n := Normalize(b); n != "" {
			normalized = append(normalized, n)
		}
	}
	k.defaults[command] = normalized
	k.stale = true
}

func (k *Keymap) SetRank(command string, rank int) {
	k.ranks[command] = rank
	k.stale = true
}

func (k *Keymap) Rank(command string) int { return k.ranks[command] }

func (k *Keymap) weight(command string) int {
	w := k.ranks[command] * 3
	if _, chosen := k.overrides[command]; chosen {
		return w + 2
	}
	if _, fromPreset := k.preset[command]; fromPreset {
		return w + 1
	}
	return w
}

func (k *Keymap) Unbind(command string) {
	delete(k.defaults, command)
	k.order = slices.DeleteFunc(k.order, func(c string) bool { return c == command })
	k.stale = true
}

func (k *Keymap) SetPreset(preset map[string][]string) {
	k.preset = map[string][]string{}
	for command, bindings := range preset {
		normalized := []string{}
		for _, b := range bindings {
			if n := Normalize(b); n != "" {
				normalized = append(normalized, n)
			}
		}
		k.preset[command] = normalized
	}
	k.stale = true
}

func (k *Keymap) SetOverrides(overrides map[string][]string) {
	k.overrides = map[string][]string{}
	for command, bindings := range overrides {
		normalized := []string{}
		for _, b := range bindings {
			if n := Normalize(b); n != "" {
				normalized = append(normalized, n)
			}
		}
		k.overrides[command] = normalized
	}
	k.stale = true
}

func (k *Keymap) Bindings(command string) []string {
	if o, ok := k.overrides[command]; ok {
		return o
	}
	if p, ok := k.preset[command]; ok {
		return p
	}
	return k.defaults[command]
}

func (k *Keymap) DefaultBindings(command string) []string { return k.defaults[command] }

func (k *Keymap) Shown(command string, enhanced bool) string {
	return k.ShownIn(command, enhanced, nil)
}

func (k *Keymap) ShownIn(command string, enhanced bool, inContext func(command string) bool) string {
	if k.stale {
		k.rebuild()
	}
	for _, b := range k.Bindings(command) {
		if k.startsChord(b, inContext) || k.outranked(command, b, inContext) {
			continue
		}
		if enhanced || !RequiresEnhancement(b) {
			return Display(b)
		}
	}
	return ""
}

func (k *Keymap) outranked(command, binding string, inContext func(command string) bool) bool {
	if inContext == nil {
		return false
	}
	for _, other := range k.index[binding] {
		if other != command && k.weight(other) > k.weight(command) && inContext(other) {
			return true
		}
	}
	return false
}

func (k *Keymap) Shadowed(binding string) bool {
	if k.stale {
		k.rebuild()
	}
	return len(k.prefixes[Normalize(binding)]) > 0
}

func (k *Keymap) startsChord(sequence string, active func(command string) bool) bool {
	for _, command := range k.prefixes[sequence] {
		if active == nil || active(command) {
			return true
		}
	}
	return false
}

func (k *Keymap) rebuild() {
	k.index = map[string][]string{}
	k.prefixes = map[string][]string{}
	for _, command := range k.orderedCommands() {
		k.indexCommand(command)
	}
	for _, candidates := range k.index {
		sort.SliceStable(candidates, func(i, j int) bool { return k.weight(candidates[i]) < k.weight(candidates[j]) })
	}
	k.stale = false
}

func (k *Keymap) orderedCommands() []string {
	commands := slices.Clone(k.order)
	seen := make(map[string]bool, len(commands))
	for _, c := range commands {
		seen[c] = true
	}
	var extra []string
	collect := func(src map[string][]string) {
		for command := range src {
			if seen[command] {
				continue
			}
			seen[command] = true
			extra = append(extra, command)
		}
	}
	collect(k.preset)
	collect(k.overrides)
	slices.Sort(extra)
	return append(commands, extra...)
}

func (k *Keymap) indexCommand(command string) {
	for _, b := range k.Bindings(command) {
		k.index[b] = append(k.index[b], command)
		k.indexPrefixes(b, command)
	}
}

func (k *Keymap) indexPrefixes(binding, command string) {
	steps := strings.Fields(binding)
	for i := 1; i < len(steps); i++ {
		prefix := strings.Join(steps[:i], " ")
		if !slices.Contains(k.prefixes[prefix], command) {
			k.prefixes[prefix] = append(k.prefixes[prefix], command)
		}
	}
}

type Resolution struct {
	Command string
	Pending bool
}

func (k *Keymap) Resolve(pending []string, key string, active func(command string) bool) Resolution {
	if k.stale {
		k.rebuild()
	}
	sequence := strings.Join(append(slices.Clone(pending), key), " ")
	if k.startsChord(sequence, active) {
		return Resolution{Pending: true}
	}
	candidates := k.index[sequence]
	for i := len(candidates) - 1; i >= 0; i-- {
		if active == nil || active(candidates[i]) {
			return Resolution{Command: candidates[i]}
		}
	}
	return Resolution{}
}
