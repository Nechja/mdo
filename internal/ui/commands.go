package ui

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/diffview"
	"mdoffice/internal/ui/editor"
)

type editorBinding struct {
	action editor.Action
	title  string
	keys   []string
}

var editorBindings = []editorBinding{
	{editor.CursorLeft, "Cursor Left", []string{"left"}},
	{editor.CursorRight, "Cursor Right", []string{"right"}},
	{editor.CursorUp, "Cursor Up", []string{"up"}},
	{editor.CursorDown, "Cursor Down", []string{"down"}},
	{editor.CursorWordLeft, "Cursor Word Left", []string{"ctrl+left", "alt+left"}},
	{editor.CursorWordRight, "Cursor Word Right", []string{"ctrl+right", "alt+right"}},
	{editor.CursorLineStart, "Cursor to Line Start", []string{"home"}},
	{editor.CursorLineEnd, "Cursor to Line End", []string{"end"}},
	{editor.CursorDocStart, "Cursor to Document Start", []string{"ctrl+home"}},
	{editor.CursorDocEnd, "Cursor to Document End", []string{"ctrl+end"}},
	{editor.CursorPageUp, "Page Up", []string{"pgup"}},
	{editor.CursorPageDown, "Page Down", []string{"pgdown"}},
	{editor.SelectLeft, "Select Left", []string{"shift+left"}},
	{editor.SelectRight, "Select Right", []string{"shift+right"}},
	{editor.SelectUp, "Select Up", []string{"shift+up"}},
	{editor.SelectDown, "Select Down", []string{"shift+down"}},
	{editor.SelectWordLeft, "Select Word Left", []string{"ctrl+shift+left", "alt+shift+left"}},
	{editor.SelectWordRight, "Select Word Right", []string{"ctrl+shift+right", "alt+shift+right"}},
	{editor.SelectLineStart, "Select to Line Start", []string{"shift+home"}},
	{editor.SelectLineEnd, "Select to Line End", []string{"shift+end"}},
	{editor.SelectDocStart, "Select to Document Start", []string{"ctrl+shift+home"}},
	{editor.SelectDocEnd, "Select to Document End", []string{"ctrl+shift+end"}},
	{editor.SelectPageUp, "Select Page Up", []string{"shift+pgup"}},
	{editor.SelectPageDown, "Select Page Down", []string{"shift+pgdown"}},
	{editor.SelectAll, "Select All", []string{"ctrl+a"}},
	{editor.SelectLine, "Select Line", []string{"ctrl+l"}},
	{editor.SelectWord, "Select Word", nil},
	{editor.ClearSelection, "Clear Selection", []string{"esc"}},
	{editor.Backspace, "Delete Left", []string{"backspace", "shift+backspace"}},
	{editor.Delete, "Delete Right", []string{"delete"}},
	{editor.DeleteWordLeft, "Delete Word Left", []string{"ctrl+backspace", "ctrl+h", "alt+backspace"}},
	{editor.DeleteWordRight, "Delete Word Right", []string{"ctrl+delete", "alt+delete"}},
	{editor.DeleteLine, "Delete Line", []string{"ctrl+shift+k"}},
	{editor.Newline, "Insert Line Break", []string{"enter", "shift+enter"}},
	{editor.Indent, "Indent", []string{"tab"}},
	{editor.Outdent, "Outdent", []string{"shift+tab"}},
	{editor.MoveLineUp, "Move Line Up", []string{"alt+up"}},
	{editor.MoveLineDown, "Move Line Down", []string{"alt+down"}},
	{editor.DuplicateLine, "Duplicate Line", []string{"ctrl+d", "alt+shift+down"}},
	{editor.Undo, "Undo", []string{"ctrl+z"}},
	{editor.Redo, "Redo", []string{"ctrl+y", "ctrl+shift+z"}},
	{editor.ScrollLineUp, "Scroll Line Up", []string{"ctrl+up"}},
	{editor.ScrollLineDown, "Scroll Line Down", []string{"ctrl+down"}},
	{editor.ToggleComment, "Toggle Comment", []string{"ctrl+/"}},
	{editor.Fold, "Fold", []string{"ctrl+shift+[", "ctrl+{", "alt+{"}},
	{editor.Unfold, "Unfold", []string{"ctrl+shift+]", "ctrl+}", "alt+}"}},
	{editor.FoldAll, "Fold All", nil},
	{editor.UnfoldAll, "Unfold All", nil},
}

func editorCommandID(a editor.Action) string { return "editor." + a.String() }

const (
	toastActionCommand = "view.notification-action"
	diffBackPriority   = 1000
)

func (m *Model) registerEditorCommands() {
	h := m.hostFor(shellOwner)
	h.AddKeyInterceptor(diffBackPriority, diffview.BackFrom(h).Intercept)
	h.AddCommand(plugin.Command{
		ID: toastActionCommand, Title: "Run Last Notification Action", Category: "View", Keys: []string{"alt+shift+a"},
		Enabled: func() bool { return m.toasts.HasAction(m.now()) },
		Run:     func() { m.runToastAction() },
	})
	for _, b := range editorBindings {
		action := b.action
		cmd := plugin.Command{
			ID: editorCommandID(action), Title: b.title, Category: "Editor", Keys: b.keys, Scope: plugin.ScopeEditor,
			Run: func() { m.execEditor(action) },
		}
		switch action {
		case editor.Undo:
			cmd.Enabled = func() bool { return m.activeDoc() != nil && m.activeDoc().Buffer().CanUndo() }
			cmd.Reason = func() string { return m.historyReason("Nothing to undo") }
		case editor.Redo:
			cmd.Enabled = func() bool { return m.activeDoc() != nil && m.activeDoc().Buffer().CanRedo() }
			cmd.Reason = func() string { return m.historyReason("Nothing to redo") }
		case editor.Fold, editor.Unfold, editor.FoldAll, editor.UnfoldAll:
			cmd.Enabled = func() bool { return m.activeDoc() != nil && m.registry.HasFoldProviders() }
		case editor.ClearSelection:
			cmd.Hidden = true
			cmd.Enabled = func() bool { return m.activeDoc() != nil && m.activeDoc().Buffer().HasSelection() }
		}
		h.AddCommand(cmd)
	}
	h.AddCommand(plugin.Command{
		ID: "editor.cut", Title: "Cut", Category: "Editor", Keys: []string{"ctrl+x", "shift+delete"}, Keywords: []string{"cut to clipboard"}, Scope: plugin.ScopeEditor,
		Run: func() { m.copyText(m.activeEditor().CutText()) },
	})
	h.AddCommand(plugin.Command{
		ID: "editor.copy", Title: "Copy", Category: "Editor", Keys: []string{"ctrl+c", "ctrl+insert"}, Keywords: []string{"clipboard", "copy to clipboard"}, Scope: plugin.ScopeEditor,
		Run: func() { m.copyText(m.activeEditor().CopyText()) },
	})
	h.AddCommand(plugin.Command{
		ID: "editor.paste", Title: "Paste", Category: "Editor", Keys: []string{"ctrl+v", "shift+insert"}, Keywords: []string{"paste from clipboard"}, Scope: plugin.ScopeEditor,
		Run: func() {
			if text := m.clipboardText(); text != "" && !m.registry.InterceptPaste(m.activeDoc(), text) {
				m.activeEditor().Paste(text)
			}
		},
	})
	h.AddCommand(plugin.Command{
		ID: "view.widen-sidebar", Title: "Widen Side Bar", Category: "View", Keywords: []string{"sidebar", "wider", "width", "resize"},
		Enabled: m.sideBarShown, Run: func() { m.resizeSideBar(sideBarStep) },
	})
	h.AddCommand(plugin.Command{
		ID: "view.narrow-sidebar", Title: "Narrow Side Bar", Category: "View", Keywords: []string{"sidebar", "narrower", "width", "resize"},
		Enabled: m.sideBarShown, Run: func() { m.resizeSideBar(-sideBarStep) },
	})
	h.AddCommand(plugin.Command{
		ID: "view.zen-wider", Title: "Widen Zen Mode", Category: "View", Keys: []string{"ctrl+alt+right"},
		Enabled: func() bool { return m.zen }, Run: func() { m.resizeZen(zenStep) },
	})
	h.AddCommand(plugin.Command{
		ID: "view.zen-narrower", Title: "Narrow Zen Mode", Category: "View", Keys: []string{"ctrl+alt+left"},
		Enabled: func() bool { return m.zen }, Run: func() { m.resizeZen(-zenStep) },
	})
	h.AddCommand(plugin.Command{
		ID: "editor.show-hover", Title: "Show Hover Information", Category: "Editor", Keys: []string{"alt+k"}, Scope: plugin.ScopeEditor,
		Run: func() { m.showHoverAtCursor() },
	})
	h.AddCommand(plugin.Command{
		ID: "editor.context-menu", Title: "Show Context Menu", Category: "Editor", Keys: []string{"shift+f10", "menu", "f16"},
		Enabled: m.keyMenuAvailable, Run: m.openKeyMenu,
	})
	if m.opts.DebugCommands {
		h.AddCommand(plugin.Command{ID: "debug.panic", Title: "Crash the Shell", Category: "Debug", Run: func() { panic("debug.panic") }})
	}
	if m.opts.DebugFaultIn != "" {
		h.AddCommand(plugin.Command{
			ID: "debug.crash-plugin", Title: "Crash Plugin " + m.opts.DebugFaultIn, Category: "Debug",
			Run: m.injectDebugFault,
		})
	}
}

const debugFaultKey = "ctrl+f12"

func (m *Model) injectDebugFault() {
	if !m.registry.InjectFault(m.opts.DebugFaultIn) {
		m.setStatus("Debug: plugin " + m.opts.DebugFaultIn + " is not running")
	}
}

func (m *Model) historyReason(empty string) string {
	if m.activeEditor() == nil {
		return "Open a file first"
	}
	return empty
}

func (m *Model) editorCommandBehindPanel(id string) bool {
	cmd, ok := m.registry.Command(id)
	return ok && cmd.Scope == plugin.ScopeEditor && m.focus.kind != focusEditor && m.activeEditor() != nil && m.registry.CommandEnabled(id)
}

func (m *Model) execEditor(a editor.Action) {
	if ed := m.activeEditor(); ed != nil {
		ed.Exec(a)
	}
}

func (m *Model) editorAction(name string) bool {
	ed := m.activeEditor()
	if ed == nil {
		return false
	}
	name = strings.TrimPrefix(name, "editor.")
	for _, a := range editor.Actions() {
		if a.String() == name {
			return ed.Exec(a)
		}
	}
	return false
}

func (m *Model) openContextMenuAtCursor() {
	doc := m.activeDoc()
	x, y, ok := m.cursorScreen()
	if doc == nil || !ok {
		return
	}
	pos := doc.Buffer().Cursor()
	m.openContextMenu(plugin.ContextInfo{Target: plugin.ContextEditor, Doc: doc, Pos: pos, Path: doc.Path(), Tags: m.tagsAt(doc, pos)}, x, y+1)
}

func (m *Model) tagsAt(doc plugin.Document, pos buffer.Pos) []any {
	var tags []any
	for _, span := range m.registry.Decorate(doc, pos.Line).Spans {
		if span.Tag != nil && pos.Col >= span.Start && pos.Col < span.End {
			tags = append(tags, span.Tag)
		}
	}
	return tags
}
