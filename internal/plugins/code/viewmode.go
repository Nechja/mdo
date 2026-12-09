package code

import (
	"path"
	"strings"

	"mdoffice/internal/plugin"
)

type viewMode struct {
	p       *Plugin
	on      map[int]bool
	decided map[int]bool
}

func (p *Plugin) registerViewMode() {
	v := &viewMode{p: p, on: map[int]bool{}, decided: map[int]bool{}}
	p.view = v
	p.h.AddDocumentListener(v.documentEvent)
	p.h.AddCommand(plugin.Command{
		ID: "code.toggle-view-mode", Title: "View Mode (Read-Only)", Category: "View",
		Enabled: func() bool { return p.h.ActiveDocument() != nil },
		Checked: func() bool { d := p.h.ActiveDocument(); return d != nil && v.on[d.ID()] },
		Run:     v.toggleActive,
	})
	p.h.AddStatusSegment(plugin.StatusSegment{
		ID: "code.view-mode", Side: plugin.SideRight, Priority: plugin.StatusPriorityInactiveFeature,
		Text: func() string {
			if d := p.h.ActiveDocument(); d != nil && v.on[d.ID()] {
				return "View mode"
			}
			return ""
		},
		OnClick: v.toggleActive,
	})
}

func (v *viewMode) documentEvent(e plugin.DocumentEvent) {
	id := e.Doc.ID()
	switch e.Kind {
	case plugin.DocumentOpened, plugin.DocumentActivated:
		if v.decided[id] || e.Doc.Path() == "" {
			return
		}
		v.decided[id] = true
		if v.matches(v.p.rel(e.Doc.Path())) {
			v.set(e.Doc, true)
		}
	case plugin.DocumentClosed:
		delete(v.on, id)
		delete(v.decided, id)
	}
}

func (v *viewMode) matches(rel string) bool {
	return matchesGlobs(rel, v.p.listOption(optionViewGlobs, defaultViewGlobs))
}

func matchesGlobs(rel string, globs []string) bool {
	segments := strings.Split(rel, "/")
	for _, glob := range globs {
		glob = strings.Trim(strings.TrimSpace(glob), "/")
		if glob == "" {
			continue
		}
		if strings.HasSuffix(glob, "/**") {
			dir := strings.TrimSuffix(glob, "/**")
			for _, s := range segments[:len(segments)-1] {
				if ok, _ := path.Match(dir, s); ok {
					return true
				}
			}
			continue
		}
		if ok, _ := path.Match(glob, path.Base(rel)); ok {
			return true
		}
		if ok, _ := path.Match(glob, rel); ok {
			return true
		}
	}
	return false
}

func (v *viewMode) toggleActive() {
	d := v.p.h.ActiveDocument()
	if d == nil {
		return
	}
	v.decided[d.ID()] = true
	v.set(d, !v.on[d.ID()])
	if v.on[d.ID()] {
		v.p.h.SetStatusMessage("View mode: " + d.Name() + " is read-only")
	} else {
		v.p.h.SetStatusMessage("Editing " + d.Name())
	}
}

func (v *viewMode) set(d plugin.Document, on bool) {
	v.on[d.ID()] = on
	d.Buffer().SetReadOnly(on)
}
