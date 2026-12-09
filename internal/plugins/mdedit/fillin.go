package mdedit

import (
	"regexp"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

type fillIn struct {
	docID int
	line  int
}

var linkOrImage = regexp.MustCompile(`!?\[[^\]\n]*\]\([^)\n]*\)`)

func (p *Plugin) startFillIn(d plugin.Document, line int) {
	p.filling = &fillIn{docID: d.ID(), line: line}
}

func (p *Plugin) fillInEnd(d plugin.Document) (buffer.Pos, bool) {
	f := p.filling
	if f == nil || f.docID != d.ID() {
		return buffer.Pos{}, false
	}
	r := d.Buffer().Selection().Range()
	if r.Start.Line != f.line || r.End.Line != f.line {
		return buffer.Pos{}, false
	}
	for _, m := range linkOrImage.FindAllStringIndex(d.Buffer().Line(f.line), -1) {
		if r.Start.Col > m[0] && r.End.Col < m[1] {
			return buffer.Pos{Line: f.line, Col: m[1]}, true
		}
	}
	return buffer.Pos{}, false
}

func (p *Plugin) finishFillIn(d plugin.Document) bool {
	end, ok := p.fillInEnd(d)
	p.filling = nil
	if !ok {
		return false
	}
	d.Buffer().SetSelection(caret(end))
	p.reveal(d)
	return true
}

func (p *Plugin) fillInMoved(d plugin.Document) {
	if p.filling == nil || p.filling.docID != d.ID() {
		return
	}
	if _, ok := p.fillInEnd(d); !ok {
		p.filling = nil
	}
}
