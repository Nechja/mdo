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
			for _, spec := range options {
				replaced := false
				for j := range r.options[i].Options {
					if r.options[i].Options[j].Key == spec.Key {
						r.options[i].Options[j] = spec
						replaced = true
						break
					}
				}
				if !replaced {
					r.options[i].Options = append(r.options[i].Options, spec)
				}
			}
			return
		}
	}
	r.options = append(r.options, PluginOptions{Plugin: owner, Options: slices.Clone(options)})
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
