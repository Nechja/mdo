package deck

import (
	"slices"
	"strconv"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

func (p *Plugin) themeNames() []string {
	var out []string
	for _, t := range p.h.Themes().List() {
		id := strings.ToLower(t.ID)
		out = append(out, id)
		for _, suffix := range []string{"-dark", "-light"} {
			if stem, ok := strings.CutSuffix(id, suffix); ok && !slices.Contains(out, stem) {
				out = append(out, stem)
			}
		}
	}
	return out
}

func (p *Plugin) directiveFix(d plugin.Document, line int) (lineFix, bool) {
	st := p.fresh(d)
	if line < 0 || line >= len(st.lines) || p.directiveProblem(d, st, line) == "" {
		return lineFix{}, false
	}
	text := st.lines[line]
	if len(st.slides) > 0 && line < st.slides[0].First {
		return fixMetaLine(text, p.themeNames())
	}
	return fixSlideDirective(text)
}

func (f lineFix) title() string {
	return "Change " + strconv.Quote(f.from) + " to " + strconv.Quote(f.to)
}

func (p *Plugin) applyDirectiveFix(d plugin.Document, line int) {
	fix, ok := p.directiveFix(d, line)
	if !ok {
		p.h.SetStatusMessage("No slide directive to fix on this line")
		return
	}
	b := d.Buffer()
	cur := b.Cursor()
	old := b.Line(line)
	b.BreakUndo()
	edit := buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: line}, End: buffer.Pos{Line: line, Col: len(old)}}, Text: fix.text}
	if err := d.Apply([]buffer.Edit{edit}); err != nil {
		p.report("Deck", err)
		return
	}
	if cur.Line == line {
		cur.Col = min(cur.Col, len(fix.text))
	}
	b.MoveTo(cur, false)
	b.BreakUndo()
	p.h.FocusEditor()
	p.say(d, "Changed "+strconv.Quote(fix.from)+" to "+strconv.Quote(fix.to))
}

func (p *Plugin) fixableAtCursor() bool {
	d := p.h.ActiveDocument()
	if d == nil || !p.writing() {
		return false
	}
	_, ok := p.directiveFix(d, d.Buffer().Cursor().Line)
	return ok
}

func (p *Plugin) fixMenu(ctx plugin.ContextInfo) []plugin.MenuItem {
	if ctx.Doc == nil || !ctx.Doc.Markdown().IsMarkdown() {
		return nil
	}
	fix, ok := p.directiveFix(ctx.Doc, ctx.Pos.Line)
	if !ok {
		return nil
	}
	line := ctx.Pos.Line
	return []plugin.MenuItem{plugin.ActionItem(fix.title(), func() { p.applyDirectiveFix(ctx.Doc, line) })}
}
