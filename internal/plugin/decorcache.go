package plugin

import (
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/ui/draw"
)

type decorationKey struct {
	buf     *buffer.Buffer
	md      *markdown.Cache
	version uint64
	sel     buffer.Selection
	path    string
}

type docDecorations struct {
	key   decorationKey
	lines map[int]LineDecorations
}

const maxDecoratedDocs = 16

func (r *Registry) AddDecorator(owner string, d Decorator) { add(r, &r.decorators, owner, 0, d) }

func (r *Registry) HasDecorators() bool { return len(r.decorators) > 0 }

func (r *Registry) Decorate(d Document, line int) LineDecorations {
	if d == nil || d.Buffer() == nil {
		return r.decorate(d, line)
	}
	lines := r.decoratedLines(d)
	if got, ok := lines[line]; ok {
		return got
	}
	epoch := r.decorationEpoch
	all := r.decorate(d, line)
	if r.decorationEpoch == epoch {
		lines[line] = all
	}
	return all
}

func (r *Registry) decoratedLines(d Document) map[int]LineDecorations {
	if r.decorations == nil || r.decoratedEpoch != r.decorationEpoch || len(r.decorations) > maxDecoratedDocs {
		r.decorations = map[int]*docDecorations{}
		r.decoratedEpoch = r.decorationEpoch
	}
	buf := d.Buffer()
	key := decorationKey{buf: buf, md: d.Markdown(), version: buf.Version(), sel: buf.Selection(), path: d.Path()}
	cached := r.decorations[d.ID()]
	if cached == nil || cached.key != key {
		cached = &docDecorations{key: key, lines: map[int]LineDecorations{}}
		r.decorations[d.ID()] = cached
	}
	return cached.lines
}

func (r *Registry) decorate(d Document, line int) LineDecorations {
	var all LineDecorations
	for _, dec := range r.decorators {
		r.guard(dec.owner, func() {
			got := dec.value(d, line)
			for i := range got.Blocks {
				got.Blocks[i] = r.guardBlock(dec.owner, got.Blocks[i])
			}
			all.Merge(got)
		})
	}
	return all
}

func (r *Registry) guardBlock(owner string, b Block) Block {
	if rows := b.Rows; rows != nil {
		b.Rows = func(width int) int {
			n := b.Height
			r.guard(owner, func() { n = rows(width) })
			return n
		}
	}
	if paint := b.Draw; paint != nil {
		b.Draw = func(c draw.Canvas, firstRow int) { r.guard(owner, func() { paint(c, firstRow) }) }
	}
	if mouse := b.Mouse; mouse != nil {
		b.Mouse = func(e MouseEvent, row int) bool {
			handled := false
			r.Guard(owner, func() { handled = mouse(e, row) })
			return handled
		}
	}
	return b
}
