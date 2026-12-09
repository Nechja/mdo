package links

import (
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

const trailLimit = 200

type place struct {
	known bool
	docID int
	path  string
	pos   buffer.Pos
}

func (a place) sameDocument(b place) bool {
	if a.path != "" || b.path != "" {
		return a.path == b.path
	}
	return a.docID == b.docID
}

type trail struct {
	back, forward []place
}

func (t *trail) visit(from place) {
	if !from.known {
		return
	}
	t.forward = nil
	t.pushBack(from)
}

func (t *trail) pushBack(from place) {
	if n := len(t.back); n > 0 && t.back[n-1] == from {
		return
	}
	t.back = append(t.back, from)
	if len(t.back) > trailLimit {
		t.back = t.back[len(t.back)-trailLimit:]
	}
}

func (t *trail) pushForward(from place) {
	if from.known {
		t.forward = append(t.forward, from)
	}
}

func pop(stack *[]place) (place, bool) {
	n := len(*stack)
	if n == 0 {
		return place{}, false
	}
	top := (*stack)[n-1]
	*stack = (*stack)[:n-1]
	return top, true
}

func (t *trail) popBack() (place, bool) { return pop(&t.back) }

func (t *trail) popForward() (place, bool) { return pop(&t.forward) }

func (t *trail) renamed(oldPath, newPath string) {
	for _, stack := range [][]place{t.back, t.forward} {
		for i := range stack {
			if stack[i].path == oldPath {
				stack[i].path = newPath
			}
		}
	}
}

type trailState struct {
	here       place
	travelling bool
	paths      map[int]string
}

func (p *Plugin) registerTrail() {
	p.trail = &trail{}
	p.walk.paths = map[int]string{}
	p.h.AddDocumentListener(p.trailDocument)
	p.h.AddCursorListener(func(plugin.Document) { p.trackActive() })
	p.h.AddCommand(plugin.Command{
		ID: ID + ".back", Title: "Go Back", Category: "Links", Keys: []string{"alt+,"},
		Enabled: func() bool { return len(p.trail.back) > 0 },
		Run:     p.goBack,
	})
	p.h.AddCommand(plugin.Command{
		ID: ID + ".forward", Title: "Go Forward", Category: "Links", Keys: []string{"alt+."},
		Enabled: func() bool { return len(p.trail.forward) > 0 },
		Run:     p.goForward,
	})
}

func (p *Plugin) trailDocument(e plugin.DocumentEvent) {
	id := e.Doc.ID()
	switch e.Kind {
	case plugin.DocumentRenamed:
		if old := p.walk.paths[id]; old != "" && old != e.Doc.Path() {
			p.trail.renamed(old, e.Doc.Path())
			if p.walk.here.path == old {
				p.walk.here.path = e.Doc.Path()
			}
		}
		p.walk.paths[id] = e.Doc.Path()
	case plugin.DocumentClosed:
		delete(p.walk.paths, id)
	default:
		p.walk.paths[id] = e.Doc.Path()
	}
	p.trackActive()
}

func placeOf(d plugin.Document) place {
	return place{known: true, docID: d.ID(), path: d.Path(), pos: d.Buffer().Cursor()}
}

func (p *Plugin) trackActive() {
	d := p.h.ActiveDocument()
	if d == nil {
		return
	}
	now := placeOf(d)
	if here := p.walk.here; here.known && !here.sameDocument(now) && !p.walk.travelling {
		p.trail.visit(here)
	}
	p.walk.here = now
}

func (p *Plugin) travel(target place) bool {
	p.walk.travelling = true
	defer func() {
		p.walk.travelling = false
		p.trackActive()
	}()
	if target.path != "" {
		_, err := p.h.OpenDocumentAt(target.path, target.pos)
		return err == nil
	}
	for _, d := range p.h.Documents() {
		if d.ID() == target.docID {
			p.h.ActivateDocument(d)
			p.h.RevealPosition(d, target.pos)
			return true
		}
	}
	return false
}

func (p *Plugin) navigate(file string, pos buffer.Pos) (plugin.Document, error) {
	p.trackActive()
	origin := p.walk.here
	p.walk.travelling = true
	d, err := p.h.OpenDocumentAt(file, pos)
	p.walk.travelling = false
	if err == nil && origin.known {
		p.trail.visit(origin)
	}
	p.trackActive()
	return d, err
}

func (p *Plugin) goBack() {
	p.trackActive()
	origin := p.walk.here
	for {
		target, ok := p.trail.popBack()
		if !ok {
			p.h.SetStatusMessage("No earlier location")
			return
		}
		if p.travel(target) {
			p.trail.pushForward(origin)
			return
		}
	}
}

func (p *Plugin) goForward() {
	p.trackActive()
	origin := p.walk.here
	for {
		target, ok := p.trail.popForward()
		if !ok {
			p.h.SetStatusMessage("No later location")
			return
		}
		if p.travel(target) {
			p.trail.pushBack(origin)
			return
		}
	}
}
