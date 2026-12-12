package editor

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	guideScan      = 200
	maxStickyLines = 3
)

func (e *Editor) indentWidth(text string) (width int, blank bool) {
	tab := e.tabWidth()
	for _, r := range text {
		switch r {
		case ' ':
			width++
		case '\t':
			width += tab - width%tab
		default:
			return width, false
		}
	}
	return width, true
}

func (e *Editor) guideDepth(line int) int {
	width, blank := e.indentWidth(e.buf.Line(line))
	if !blank {
		return width
	}
	around := func(step int) int {
		for i, l := 0, line+step; i < guideScan && l >= 0 && l < e.buf.LineCount(); i, l = i+1, l+step {
			if w, b := e.indentWidth(e.buf.Line(l)); !b {
				return w
			}
		}
		return 0
	}
	return min(around(-1), around(1))
}

func (p *painter) drawIndentGuides(y, line int) {
	depth := p.e.guideDepth(line)
	tab := p.e.tabWidth()
	glyph := p.text.Icon(icons.BorderVertical)
	fg := p.pal.role(theme.Whitespace).FG
	for col := 0; col < depth; col += tab {
		x := col - p.e.left
		if x < 0 || x >= p.m.textW {
			continue
		}
		cell := p.text.Get(x, y)
		if strings.TrimSpace(cell.Text) != "" {
			continue
		}
		st := cell.Style
		if fg.Set {
			st.FG = fg
		}
		p.text.Set(x, y, glyph, 1, st)
	}
}

func (e *Editor) stickyHeaders() []int {
	if !e.cfg.StickyScroll || e.height < 4 {
		return nil
	}
	ranges := e.foldRanges()
	limit := min(maxStickyLines, e.height/3)
	var chain []int
	for pass := 0; pass < 2; pass++ {
		target := e.top + len(chain)
		if e.topRow > 0 && len(chain) == 0 {
			target = e.top + 1
		}
		chain = chain[:0]
		for _, f := range ranges {
			if f.Start < target && target <= f.End && !e.isHidden(f.Start) && len(chain) < limit {
				chain = append(chain, f.Start)
			}
		}
	}
	return chain
}

func (p *painter) drawSticky() {
	p.e.sticky = p.e.stickyHeaders()
	last := len(p.e.sticky) - 1
	for y, line := range p.e.sticky {
		dec := p.e.decorate(line)
		lp := p.linePaint(line, plugin.LineDecorations{Spans: dec.Spans, Inline: dec.Inline})
		lp.current = false
		lp.ambient = lp.gap
		lp.selFrom, lp.selTo = 0, 0
		p.c.Fill(draw.Rect{Y: y, W: p.m.gutterW, H: 1}, p.base)
		p.drawGutter(y, line, nil)
		p.drawRow(y, lp, 0)
		if y == last {
			p.underlineStickyRow(y)
		}
	}
}

func (p *painter) underlineStickyRow(y int) {
	for x := 0; x < p.m.textW; x++ {
		cell := p.text.Get(x, y)
		if cell.Width == 0 {
			continue
		}
		st := cell.Style
		st.Underline = draw.UnderlineSingle
		text := cell.Text
		if text == "" {
			text = " "
		}
		p.text.Set(x, y, text, int(cell.Width), st)
	}
}

func (e *Editor) stickyClicked(ev draw.MouseEvent) bool {
	if ev.Action != draw.MousePress || ev.Y < 0 || ev.Y >= len(e.sticky) {
		return false
	}
	line := e.sticky[ev.Y]
	e.buf.MoveTo(buffer.Pos{Line: line}, false)
	e.Reveal(buffer.Pos{Line: line}, false)
	return true
}
