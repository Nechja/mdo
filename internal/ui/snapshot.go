package ui

import (
	"unicode/utf8"

	"mdoffice/internal/core/voice"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func (h *host) ScreenSnapshot() voice.ScreenSnapshot {
	m := h.m
	frame := m.output.frames.current()
	if frame == nil && m.width > 0 && m.height > 0 {
		frame = m.render()
	}

	snap := voice.ScreenSnapshot{
		Focus:      m.snapshotFocus(),
		ActiveNote: m.snapshotActiveNote(),
		ActiveTab:  m.active,
		Toasts:     m.snapshotToasts(),
	}
	for _, t := range m.tabs {
		_, name := m.tabLabel(t)
		snap.Tabs = append(snap.Tabs, name)
	}
	if frame == nil {
		return snap
	}

	l := m.layout
	if l.screen.Empty() {
		l = m.computeLayout()
	}
	snap.Dialogs = m.snapshotDialogs(frame, l.screen)
	snap.Regions = m.snapshotRegions(frame, l)
	if !l.statusBar.Empty() {
		snap.Status = frame.PlainTextRect(l.statusBar)
	} else if !l.zenFooter.Empty() {
		snap.Status = frame.PlainTextRect(l.zenFooter)
	}
	return snap
}

func (m *Model) snapshotFocus() voice.FocusInfo {
	if top := m.topOverlay(); top != nil && top.spec.Modal {
		return voice.FocusInfo{Kind: "dialog", Label: top.spec.Title}
	}
	if m.menuBar != nil && m.menuBar.IsOpen() {
		return voice.FocusInfo{Kind: "menu"}
	}
	if m.focus.kind == focusPanel {
		if panel, ok := m.focusedPanel(); ok {
			return voice.FocusInfo{Kind: "panel", Label: panel.Title}
		}
		return voice.FocusInfo{Kind: "panel", Label: m.focus.panel}
	}
	if t := m.currentTab(); t != nil {
		if t.welcome {
			return voice.FocusInfo{Kind: "welcome", Label: "Welcome"}
		}
		if t.doc != nil {
			return voice.FocusInfo{Kind: "editor", Label: t.doc.Name()}
		}
	}
	return voice.FocusInfo{Kind: "editor"}
}

func (m *Model) snapshotActiveNote() *voice.NoteLocation {
	t := m.currentTab()
	if t == nil || t.welcome || t.doc == nil {
		return nil
	}
	b := t.doc.Buffer()
	loc := &voice.NoteLocation{
		Name:      t.doc.Name(),
		Modified:  t.doc.Modified(),
		LineCount: b.LineCount(),
	}
	if b.LineCount() > 0 {
		pos := b.Cursor()
		loc.Line = pos.Line + 1
		loc.Column = pos.Col + 1
		loc.Heading = voice.HeadingAt(b.LineCount(), b.Line, pos.Line)
	}
	if sel := b.Selection(); !sel.Empty() {
		loc.SelectionChars = utf8.RuneCountInString(b.SelectedText())
	}
	return loc
}

func (m *Model) snapshotDialogs(frame *draw.Frame, screen draw.Rect) []voice.DialogInfo {
	var out []voice.DialogInfo
	for _, o := range m.overlays {
		if o == nil || o.closed {
			continue
		}
		outer, inner := m.overlayRect(o, screen)
		rect := inner
		if rect.Empty() {
			rect = outer
		}
		out = append(out, voice.DialogInfo{
			Title: o.spec.Title,
			Modal: o.spec.Modal,
			Body:  frame.PlainTextRect(rect),
		})
	}
	return out
}

func (m *Model) snapshotRegions(frame *draw.Frame, l frameLayout) []voice.ScreenRegion {
	var out []voice.ScreenRegion
	editorRect := l.document
	if editorRect.Empty() {
		editorRect = l.editor
	}
	if !editorRect.Empty() {
		name := "Editor"
		if t := m.currentTab(); t != nil {
			if t.welcome {
				name = "Welcome"
			} else if t.doc != nil && t.doc.Name() != "" {
				name = t.doc.Name()
			}
		}
		out = append(out, voice.ScreenRegion{
			Kind: "editor",
			Name: name,
			Text: frame.PlainTextRect(editorRect),
		})
	}
	docks := []struct {
		dock plugin.Dock
		kind string
		rect draw.Rect
	}{
		{plugin.DockLeft, "left", l.left},
		{plugin.DockRight, "right", l.right},
		{plugin.DockBottom, "bottom", l.bottom},
	}
	for _, d := range docks {
		rect := m.panelRects[d.dock]
		if rect.Empty() {
			rect = d.rect
		}
		if d.rect.Empty() || rect.Empty() {
			continue
		}
		title := d.kind
		if panel, ok := m.dockPanel(d.dock); ok && panel.Title != "" {
			title = panel.Title
		}
		out = append(out, voice.ScreenRegion{
			Kind: d.kind,
			Name: title,
			Text: frame.PlainTextRect(rect),
		})
	}
	return out
}

func (m *Model) snapshotToasts() []voice.ToastInfo {
	if m.toasts == nil {
		return nil
	}
	var out []voice.ToastInfo
	for _, item := range m.toasts.Active(m.now()) {
		out = append(out, voice.ToastInfo{
			Level: toastLevelName(item.Level),
			Text:  item.Text,
		})
	}
	return out
}

func toastLevelName(level plugin.ToastLevel) string {
	switch level {
	case plugin.ToastError:
		return "error"
	case plugin.ToastWarn:
		return "warn"
	case plugin.ToastSuccess:
		return "success"
	default:
		return "info"
	}
}
