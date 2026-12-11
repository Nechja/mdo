package code

import (
	cc "mdoffice/internal/core/code"
	"mdoffice/internal/plugin"
)

const maxFoldLines = 200_000

type foldCache struct {
	docID   int
	version uint64
	folds   []plugin.FoldRange
	refresh func()
}

func (p *Plugin) registerDisplay() {
	p.foldState.refresh = p.h.Throttle(breadcrumbDelay, func() {
		if d := p.activeCode(); d != nil {
			p.computeFolds(d)
			p.h.Redraw()
		}
	})
	p.h.AddFoldProvider(p.folds)
	p.h.AddDocumentListener(func(e plugin.DocumentEvent) {
		if e.Kind == plugin.DocumentChanged && e.Doc == p.h.ActiveDocument() && isCode(e.Doc) {
			if e.Doc.Buffer().LineCount() > syncOutlineLines {
				p.foldState.refresh()
				p.syms.refresh()
			}
		}
	})
	p.h.AddDocumentOptions(func(d plugin.Document) (plugin.DocumentOptions, bool) {
		if !isCode(d) {
			return plugin.DocumentOptions{}, false
		}
		return plugin.DocumentOptions{NoWrap: true, IndentGuides: true, StickyScroll: true}, true
	})
}

func (p *Plugin) folds(d plugin.Document) []plugin.FoldRange {
	if !isCode(d) || d.Buffer().LineCount() > maxFoldLines {
		return nil
	}
	c := &p.foldState
	if c.docID == d.ID() && c.version == d.Buffer().Version() {
		return c.folds
	}
	if c.docID == d.ID() && d.Buffer().LineCount() > syncOutlineLines {
		return c.folds
	}
	return p.computeFolds(d)
}

func (p *Plugin) computeFolds(d plugin.Document) []plugin.FoldRange {
	folds := cc.IndentFolds(d.Buffer().Lines(), 4)
	out := make([]plugin.FoldRange, len(folds))
	for i, f := range folds {
		out[i] = plugin.FoldRange{Start: f.Start, End: f.End}
	}
	p.foldState = foldCache{docID: d.ID(), version: d.Buffer().Version(), folds: out, refresh: p.foldState.refresh}
	return out
}
