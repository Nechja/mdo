package deck

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

const titleKeyPriority = 60

func (p *Plugin) typeOverTitle(d plugin.Document, e plugin.KeyEvent) bool {
	if e.Text != "" && d.Markdown().IsMarkdown() {
		p.replaceWholeTitle(d, e.Text)
	}
	return false
}

func (p *Plugin) pasteOverTitle(d plugin.Document, text string) bool {
	if !d.Markdown().IsMarkdown() {
		return false
	}
	p.replaceWholeTitle(d, strings.TrimLeft(text, " \t"))
	return false
}

func (p *Plugin) replaceWholeTitle(d plugin.Document, text string) {
	t := p.title
	if !t.set || d == nil {
		return
	}
	p.title = titlePlaceholder{}
	b := d.Buffer()
	if t.doc != d.ID() || t.version != b.Version() || !strings.HasPrefix(text, "#") || t.line >= b.LineCount() {
		return
	}
	line := b.Line(t.line)
	want := buffer.Range{Start: buffer.Pos{Line: t.line, Col: len("## ")}, End: buffer.Pos{Line: t.line, Col: len(line)}}
	if b.Selection().Range() != want {
		return
	}
	b.SetSelection(buffer.Selection{Anchor: buffer.Pos{Line: t.line}, Head: want.End})
}
