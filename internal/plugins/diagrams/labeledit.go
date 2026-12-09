package diagrams

import (
	"strings"

	"github.com/rivo/uniseg"

	"mdoffice/internal/core/diagram/edit"
	"mdoffice/internal/plugin"
)

type labelEditor struct {
	target   item
	text     []string
	cursor   int
	replace  bool
	recreate func(label string) func(body []string) []string
}

func graphemes(s string) []string {
	var out []string
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		out = append(out, g.Str())
	}
	return out
}

func (e *labelEditor) value() string { return strings.Join(e.text, "") }

func (v *diagramView) currentLabel(it item) string {
	switch it.kind {
	case itemNode:
		if n := v.diagram().Node(it.id); n != nil {
			return strings.ReplaceAll(n.Label, "\n", " ")
		}
	case itemEdge:
		if it.edge < len(v.diagram().Edges) {
			return strings.ReplaceAll(v.diagram().Edges[it.edge].Label, "\n", " ")
		}
	}
	return ""
}

func (v *diagramView) startEditor(it item, replace bool) {
	if it.kind == itemNone {
		v.say("Select a node or a connection to edit its label")
		return
	}
	if !v.editable() {
		v.change("", func(b []string) []string { return b })
		return
	}
	text := graphemes(v.currentLabel(it))
	v.editor = &labelEditor{target: it, text: text, cursor: len(text), replace: replace}
	v.reveal(it)
	v.say("Type the label: Enter keeps it, Esc cancels")
}

func (v *diagramView) startEditingFocus() { v.startEditor(v.focus, true) }

func (v *diagramView) commitEditor() {
	e := v.editor
	if e == nil {
		return
	}
	v.editor = nil
	label := strings.TrimSpace(e.value())
	if label == v.currentLabel(e.target) {
		return
	}
	if e.recreate != nil && label != "" && v.doc.Buffer().Undo() {
		if v.change("Added "+label, e.recreate(label)) {
			v.selectOnly(e.target)
		}
		return
	}
	switch e.target.kind {
	case itemNode:
		if label == "" {
			label = e.target.id
		}
		v.change("Renamed to "+label, func(body []string) []string { return edit.SetLabel(body, e.target.id, label) })
	case itemEdge:
		index := e.target.edge
		v.change("Labelled the connection", func(body []string) []string { return edit.SetEdgeLabel(body, index, label) })
	}
}

func (e *labelEditor) insert(text string) {
	if e.replace {
		e.text, e.cursor, e.replace = nil, 0, false
	}
	parts := graphemes(text)
	e.text = append(e.text[:e.cursor], append(parts, e.text[e.cursor:]...)...)
	e.cursor += len(parts)
}

func (v *diagramView) editorKey(ev plugin.KeyEvent) bool {
	e := v.editor
	switch ev.Key {
	case "enter":
		v.commitEditor()
	case "esc":
		v.escape()
	case "left":
		e.replace = false
		e.cursor = max(0, e.cursor-1)
	case "right":
		e.replace = false
		e.cursor = min(len(e.text), e.cursor+1)
	case "ctrl+a":
		e.replace = true
		e.cursor = len(e.text)
	case "home":
		e.replace = false
		e.cursor = 0
	case "end", "ctrl+e":
		e.replace = false
		e.cursor = len(e.text)
	case "backspace":
		if e.replace {
			e.text, e.cursor, e.replace = nil, 0, false
			break
		}
		if e.cursor > 0 {
			e.text = append(e.text[:e.cursor-1], e.text[e.cursor:]...)
			e.cursor--
		}
	case "delete":
		if e.replace {
			e.text, e.cursor, e.replace = nil, 0, false
			break
		}
		if e.cursor < len(e.text) {
			e.text = append(e.text[:e.cursor], e.text[e.cursor+1:]...)
		}
	case "ctrl+u":
		e.text, e.cursor, e.replace = nil, 0, false
	case "tab":
		v.commitEditor()
	default:
		if ev.Text != "" && !strings.ContainsAny(ev.Text, "\n\r\t") {
			e.insert(ev.Text)
			return true
		}
		if strings.HasPrefix(ev.Key, "ctrl+") || strings.HasPrefix(ev.Key, "alt+") || strings.HasPrefix(ev.Key, "f") && len(ev.Key) > 1 {
			v.commitEditor()
			return false
		}
	}
	return true
}

func (v *diagramView) HandlePaste(text string) bool {
	if v.editor != nil {
		v.editor.insert(strings.Join(strings.Fields(text), " "))
		return true
	}
	return true
}
