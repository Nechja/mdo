package editor

import (
	"slices"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/layout"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
)

const maxCachedViews = 2048

type insert struct {
	col  int
	at   int
	size int
	role theme.Role
}

type lineView struct {
	text    string
	display string
	opts    layout.Options
	inline  []plugin.InlineText
	inserts []insert
	layout  layout.Line
}

func newLineView(text string, inline []plugin.InlineText, o layout.Options) *lineView {
	v := &lineView{text: text, display: text, opts: o}
	if len(inline) > 0 {
		v.inline = slices.Clone(inline)
		v.display, v.inserts = augment(text, v.inline)
	}
	v.layout = layout.New(v.display, o)
	return v
}

func augment(text string, inline []plugin.InlineText) (string, []insert) {
	ordered := slices.Clone(inline)
	for i := range ordered {
		ordered[i].Col = buffer.SnapCol(text, ordered[i].Col)
	}
	slices.SortStableFunc(ordered, func(a, b plugin.InlineText) int { return a.Col - b.Col })
	var sb strings.Builder
	var inserts []insert
	done := 0
	for _, in := range ordered {
		virtual := virtualText(in.Text)
		if virtual == "" {
			continue
		}
		sb.WriteString(text[done:in.Col])
		done = in.Col
		inserts = append(inserts, insert{col: in.Col, at: sb.Len(), size: len(virtual), role: in.Role})
		sb.WriteString(virtual)
	}
	if inserts == nil {
		return text, nil
	}
	sb.WriteString(text[done:])
	return sb.String(), inserts
}

func virtualText(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, "�"))
}

func (v *lineView) matches(text string, o layout.Options) bool {
	return v.text == text && v.opts == o
}

func (v *lineView) displayCol(col int) int {
	d := col
	for _, in := range v.inserts {
		if in.col >= col {
			break
		}
		d += in.size
	}
	return d
}

func (v *lineView) bufferCol(d int) (col int, virtual *insert) {
	shift := 0
	for i := range v.inserts {
		in := &v.inserts[i]
		if d < in.at {
			break
		}
		if d < in.at+in.size {
			return in.col, in
		}
		shift += in.size
	}
	return min(max(d-shift, 0), len(v.text)), nil
}

func (v *lineView) locate(col int) (row, x int) {
	return v.layout.Locate(v.displayCol(col))
}

func (v *lineView) colAt(row, x int) (col int, onText bool) {
	r := v.layout.Row(row)
	col, _ = v.bufferCol(v.layout.Col(row, x))
	return col, x >= r.Indent && x < r.Indent+r.Width
}

func (v *lineView) caretAt(row, x int) (col int, trailing bool) {
	display, trailing := v.layout.Caret(row, x)
	col, _ = v.bufferCol(display)
	return col, trailing
}

func (v *lineView) softEnd(row int) (col int, ok bool) {
	display, ok := v.layout.SoftEnd(row)
	if !ok {
		return 0, false
	}
	col, _ = v.bufferCol(display)
	return col, true
}

func (v *lineView) rowStart(row int) int {
	col, _ := v.bufferCol(v.layout.RowStart(row))
	return col
}

func (v *lineView) rowEnd(row int) int {
	col, _ := v.bufferCol(v.layout.RowEnd(row))
	return col
}

func (v *lineView) width() int {
	last := v.layout.Row(v.layout.RowCount() - 1)
	return last.Indent + last.Width
}

func (e *Editor) layoutOptions() layout.Options {
	o := layout.Options{TabWidth: e.tabWidth()}
	if e.wrapping() {
		o.Wrap, o.HangingIndent, o.Width = true, true, e.wrapWidth()
	}
	return o
}

func (e *Editor) tabWidth() int {
	if e.cfg.TabWidth > 0 {
		return e.cfg.TabWidth
	}
	return e.buf.Options().TabWidth
}

func (e *Editor) wrapping() bool { return e.cfg.Wrap && e.width > 0 }

func (e *Editor) wrapWidth() int {
	w := max(e.metrics().textW-1, 1)
	if e.cfg.WrapColumn > 0 && e.cfg.WrapColumn < w {
		return e.cfg.WrapColumn
	}
	return w
}

func (e *Editor) decorate(line int) plugin.LineDecorations {
	if e.hooks.Decorate == nil || e.decorating {
		return plugin.LineDecorations{}
	}
	if d, ok := e.decos[line]; ok {
		return d
	}
	e.decorating = true
	defer func() { e.decorating = false }()
	d := e.hooks.Decorate(line)
	e.decos[line] = d
	if len(d.Blocks) > 0 {
		e.hasBlocks = true
	}
	return d
}

func (e *Editor) blockRows(line int) int {
	rows := 0
	for _, b := range e.decorate(line).Blocks {
		rows += e.blockHeight(b)
	}
	return rows
}

func (e *Editor) textRows(line int) int {
	if !e.wrapping() {
		return 1
	}
	return e.view(line).layout.RowCount()
}

func (e *Editor) view(line int) *lineView {
	text, o := e.buf.Line(line), e.layoutOptions()
	if v, ok := e.views[line]; ok && v.matches(text, o) {
		return v
	}
	if e.decorating {
		return newLineView(text, nil, o)
	}
	return e.store(line, newLineView(text, e.decorate(line).Inline, o))
}

func (e *Editor) viewWith(line int, inline []plugin.InlineText) *lineView {
	text, o := e.buf.Line(line), e.layoutOptions()
	if v, ok := e.views[line]; ok && v.matches(text, o) && slices.Equal(v.inline, inline) {
		return v
	}
	return e.store(line, newLineView(text, inline, o))
}

func (e *Editor) store(line int, v *lineView) *lineView {
	if len(e.views) >= maxCachedViews {
		clear(e.views)
	}
	e.views[line] = v
	return v
}

func (e *Editor) dropViews(ch buffer.Change) {
	clear(e.decos)
	e.shiftFolds(ch)
	shifted := ch.OldLastLine != ch.NewLastLine
	for line := range e.views {
		if line >= ch.FirstLine && (shifted || line <= ch.NewLastLine) {
			delete(e.views, line)
		}
	}
}

type displaySource struct{ e *Editor }

func (s displaySource) LineCount() int { return s.e.buf.LineCount() }

func (s displaySource) Line(i int) string {
	if s.e.hooks.Decorate == nil {
		return s.e.buf.Line(i)
	}
	return s.e.view(i).display
}

func (e *Editor) blockHeight(b plugin.Block) int {
	if b.Rows != nil {
		return max(b.Rows(e.metrics().textW), 0)
	}
	return max(b.Height, 0)
}
