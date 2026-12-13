package ui

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

type completionState struct {
	owner string
	spec  plugin.Completion
	list  *widget.CompletionList
	query string
	fresh bool
}

func (m *Model) showCompletion(owner string, spec plugin.Completion) {
	if spec.Doc == nil || spec.Items == nil {
		return
	}
	state := &completionState{owner: owner, spec: spec, list: widget.NewCompletionList(), fresh: true}
	state.list.OnAccept = func(item plugin.CompletionItem) { m.acceptCompletion(item) }
	m.completion = state
	m.refreshCompletion()
}

func (m *Model) hideCompletion(cancelled bool) {
	state := m.completion
	if state == nil {
		return
	}
	m.completion = nil
	if cancelled && state.spec.Cancel != nil {
		m.registry.Guard(state.owner, state.spec.Cancel)
	}
}

func (m *Model) completionQuery() (string, bool) {
	state := m.completion
	doc := m.activeDoc()
	if state == nil || doc == nil || doc.ID() != state.spec.Doc.ID() || !m.textEditorFocused() {
		return "", false
	}
	buf := doc.Buffer()
	cur, start := buf.Cursor(), state.spec.Start
	if buf.HasSelection() || cur.Line != start.Line || cur.Col < start.Col || start.Col > len(buf.Line(cur.Line)) {
		return "", false
	}
	return buf.Line(cur.Line)[start.Col:cur.Col], true
}

func (m *Model) refreshCompletion() {
	state := m.completion
	if state == nil {
		return
	}
	query, ok := m.completionQuery()
	if !ok {
		m.hideCompletion(true)
		return
	}
	if query == state.query && !state.fresh {
		return
	}
	state.query, state.fresh = query, false
	var items []plugin.CompletionItem
	m.registry.Guard(state.owner, func() { items = state.spec.Items(query) })
	if m.completion != state {
		return
	}
	if len(items) == 0 {
		m.hideCompletion(true)
		return
	}
	state.list.SetItems(items)
}

func (m *Model) requeryCompletion(owner string) {
	state := m.completion
	if state == nil || state.owner != owner {
		return
	}
	previous, hadSelection := state.list.Selected()
	state.fresh = true
	m.refreshCompletion()
	if m.completion != state || !hadSelection {
		return
	}
	for i, item := range state.list.Items() {
		if item.Label == previous.Label {
			state.list.Move(i - state.list.SelectedIndex())
			return
		}
	}
}

func (m *Model) completionKey(e plugin.KeyEvent) bool {
	state := m.completion
	if state == nil {
		return false
	}
	switch e.Key {
	case "up":
		state.list.Move(-1)
		return true
	case "down":
		state.list.Move(1)
		return true
	case "pgup":
		state.list.Move(-8)
		return true
	case "pgdown":
		state.list.Move(8)
		return true
	case "enter", "tab":
		if item, ok := state.list.Selected(); ok {
			m.acceptCompletion(item)
		} else {
			m.hideCompletion(true)
		}
		return true
	case "esc":
		m.hideCompletion(true)
		return true
	}
	switch m.widgetNavKeys().Action(e.Key) {
	case widget.NavUp:
		state.list.Move(-1)
		return true
	case widget.NavDown:
		state.list.Move(1)
		return true
	case widget.NavPageUp:
		state.list.Move(-8)
		return true
	case widget.NavPageDown:
		state.list.Move(8)
		return true
	}
	return false
}

func (m *Model) acceptCompletion(item plugin.CompletionItem) {
	state := m.completion
	if state == nil {
		return
	}
	query, ok := m.completionQuery()
	m.completion = nil
	if !ok {
		return
	}
	if state.spec.Accept != nil {
		m.registry.Guard(state.owner, func() { state.spec.Accept(item, query) })
		return
	}
	insert := item.Insert
	if insert == "" {
		insert = item.Label
	}
	buf := state.spec.Doc.Buffer()
	buf.BreakUndo()
	if buf.ReplaceRange(state.spec.Start, buf.Cursor(), insert) == nil {
		buf.MoveTo(endOfInserted(state.spec.Start, insert), false)
	}
	buf.BreakUndo()
	if ed := m.activeEditor(); ed != nil {
		ed.RevealCursor()
	}
}

func endOfInserted(start buffer.Pos, text string) buffer.Pos {
	last := strings.LastIndexByte(text, '\n')
	if last < 0 {
		return buffer.Pos{Line: start.Line, Col: start.Col + len(text)}
	}
	return buffer.Pos{Line: start.Line + strings.Count(text, "\n"), Col: len(text) - last - 1}
}

func (m *Model) drawCompletion(c draw.Canvas) {
	state := m.completion
	ed := m.activeEditor()
	if state == nil || ed == nil || m.popoverOpen() {
		return
	}
	x, y, ok := ed.ScreenPos(state.spec.Start)
	if !ok {
		return
	}
	screen := m.layout.screen
	w, h := state.list.Measure(screen.W, max(3, screen.H/2))
	r := draw.Rect{X: x - 1, Y: y + 1, W: w, H: h}
	if r.Bottom() > screen.Bottom()-1 && y-h >= 0 {
		r.Y = y - h
	}
	r = r.ClampInto(screen)
	c.Shadow(r, c.Style(theme.DialogShadow))
	c.BlockMouse(r)
	state.list.Draw(c.Sub(r))
}
