package plugin

import "slices"

type OptionKind int

const (
	OptionBool OptionKind = iota
	OptionInt
	OptionText
	OptionChoice
	OptionList
)

type OptionSpec struct {
	Key         string
	Label       string
	Description string
	Kind        OptionKind
	Default     any
	Min, Max    int
	Choices     []string
	Preview     func(value string) (text string, valid bool)
	Hidden      func() bool
}

type PluginOptions struct {
	Plugin  string
	Options []OptionSpec
}

func (r *Registry) DeclaredDefault(owner, key string) (any, bool) {
	for _, declared := range r.options {
		if declared.Plugin != owner {
			continue
		}
		for _, o := range declared.Options {
			if o.Key == key {
				return o.Default, true
			}
		}
	}
	return nil, false
}

func (r *Registry) DeclareOptions(owner string, options ...OptionSpec) {
	for i := range r.options {
		if r.options[i].Plugin == owner {
			r.options[i].Options = mergeOptions(r.options[i].Options, options)
			return
		}
	}
	r.options = append(r.options, PluginOptions{Plugin: owner, Options: slices.Clone(options)})
}

func mergeOptions(existing, incoming []OptionSpec) []OptionSpec {
	for _, spec := range incoming {
		if idx := slices.IndexFunc(existing, func(o OptionSpec) bool { return o.Key == spec.Key }); idx >= 0 {
			existing[idx] = spec
			continue
		}
		existing = append(existing, spec)
	}
	return existing
}

func (r *Registry) DeclaredOptions() []PluginOptions {
	out := make([]PluginOptions, 0, len(r.options))
	for _, declared := range r.options {
		if !r.disabled[declared.Plugin] {
			out = append(out, PluginOptions{Plugin: declared.Plugin, Options: slices.Clone(declared.Options)})
		}
	}
	return out
}

func (b Registration) DeclareOptions(options ...OptionSpec) {
	b.Registry.DeclareOptions(b.Owner, options...)
}

func (b Registration) DeclaredOptions() []PluginOptions { return b.Registry.DeclaredOptions() }
