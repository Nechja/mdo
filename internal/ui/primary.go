package ui

import (
	"mdoffice/internal/app"
	"mdoffice/internal/core/buffer"
)

type primarySelection struct {
	docID int
	r     buffer.Range
}

type primaryReader interface {
	ReadPrimary() (string, error)
}

func (m *Model) notePrimary(doc *app.Document, sel buffer.Selection) {
	if !sel.Empty() {
		m.primary = primarySelection{docID: doc.ID(), r: sel.Range()}
	}
}

func (m *Model) primaryText() string {
	if reader, ok := m.opts.Clipboard.(primaryReader); ok {
		if text, err := reader.ReadPrimary(); err == nil && text != "" {
			return text
		}
	}
	doc := m.workspace.Document(m.primary.docID)
	if doc == nil || m.primary.r.Empty() {
		return ""
	}
	buf := doc.Buffer()
	return buf.TextRange(buffer.Range{Start: buf.Clamp(m.primary.r.Start), End: buf.Clamp(m.primary.r.End)})
}

func (m *Model) pastePrimaryAt(doc *app.Document, pos buffer.Pos) {
	text := m.primaryText()
	t := m.tabOf(doc)
	if text == "" || t == nil || t.view != nil {
		return
	}
	buf := doc.Buffer()
	buf.MoveTo(buf.Clamp(pos), false)
	if m.registry.InterceptPaste(doc, text) {
		return
	}
	t.ed.Paste(text)
}
