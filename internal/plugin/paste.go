package plugin

import "slices"

type PasteInterceptor func(d Document, text string) bool

type PasteRegistrar interface {
	AddPasteInterceptor(p PasteInterceptor)
}

type PlainClickTag interface {
	PlainClick() bool
}

func (r *Registry) AddPasteInterceptor(owner string, p PasteInterceptor) {
	add(r, &r.pastes, owner, 0, p)
}

func (r *Registry) InterceptPaste(d Document, text string) bool {
	for _, p := range slices.Clone(r.pastes) {
		consumed := false
		r.Guard(p.owner, func() { consumed = p.value(d, text) })
		if consumed {
			return true
		}
	}
	return false
}

func (b Registration) AddPasteInterceptor(p PasteInterceptor) {
	b.Registry.AddPasteInterceptor(b.Owner, p)
}
