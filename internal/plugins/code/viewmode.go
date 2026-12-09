package code

import (
	"path"
	"strings"

	"mdoffice/internal/plugin"
)

const viewModePriority = 800

var editingCommands = []string{
	"editor.backspace", "editor.delete", "editor.newline", "editor.paste", "editor.cut", "editor.indent", "editor.outdent",
	"editor.delete-line", "editor.duplicate-line", "editor.move-line-up", "editor.move-line-down",
	"editor.delete-word-left", "editor.delete-word-right", "editor.undo", "editor.redo", "editor.toggle-comment",
	"edit.insert-date", "find.replace", "find.replace-enhanced",
}

type viewMode struct {
	p       *Plugin
	on      map[int]bool
	decided map[int]bool
}

func (p *Plugin) registerViewMode() {
	v := &viewMode{p: p, on: map[int]bool{}, decided: map[int]bool{}}
	p.view = v
	p.h.AddDocumentListener(v.documentEvent)
	p.h.AddKeyInterceptor(viewModePriority, v.key)
	if r, ok := p.h.(plugin.PasteRegistrar); ok {
		r.AddPasteInterceptor(func(d plugin.Document, _ string) bool { return v.refuse(d) })
	}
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
			v.on[id] = true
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
	v.on[d.ID()] = !v.on[d.ID()]
	if v.on[d.ID()] {
		v.p.h.SetStatusMessage("View mode: " + d.Name() + " is read-only")
	} else {
		v.p.h.SetStatusMessage("Editing " + d.Name())
	}
}

func (v *viewMode) key(d plugin.Document, e plugin.KeyEvent) bool {
	if d == nil || !v.on[d.ID()] {
		return false
	}
	if e.Text != "" && !strings.Contains(e.Key, "ctrl+") && !strings.Contains(e.Key, "alt+") || v.editingKey(e.Key) {
		return v.refuse(d)
	}
	return false
}

func (v *viewMode) editingKey(key string) bool {
	for _, id := range editingCommands {
		for _, k := range v.p.h.AllCommandKeys(id) {
			if k == key {
				return true
			}
		}
	}
	for _, c := range v.p.h.Commands() {
		if c.Scope == plugin.ScopeEditor && strings.HasPrefix(c.ID, "mdedit.") {
			for _, k := range v.p.h.AllCommandKeys(c.ID) {
				if k == key {
					return true
				}
			}
		}
	}
	return false
}

func (v *viewMode) refuse(d plugin.Document) bool {
	if d == nil || !v.on[d.ID()] {
		return false
	}
	v.p.h.SetStatusMessage("View mode: " + d.Name() + " is read-only · click “View mode” in the status bar to edit")
	return true
}
