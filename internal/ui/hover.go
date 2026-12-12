package ui

import (
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

type hoverState struct {
	docID  int
	pos    buffer.Pos
	hover  plugin.Hover
	x, y   int
	shown  bool
	seq    int
	scroll [3]int
	offset int
	rows   int
	page   int
	rect   draw.Rect
}

func (h *hoverState) scrollBy(rows int) bool {
	limit := max(0, h.rows-h.page)
	next := min(max(h.offset+rows, 0), limit)
	if limit == 0 {
		return false
	}
	h.offset = next
	return true
}

func (m *Model) editorScroll() [3]int {
	if ed := m.activeEditor(); ed != nil {
		return ed.ScrollOffset()
	}
	return [3]int{}
}

func (m *Model) dropStaleHover() {
	if m.hover != nil && (m.completion != nil || m.hover.scroll != m.editorScroll()) {
		m.hover = nil
	}
}

const hoverDwell = 450 * time.Millisecond

func (m *Model) editorHovered(doc plugin.Document, pos buffer.Pos, onText bool, x, y int) {
	if !onText {
		if m.hover != nil && !m.hover.shown {
			m.hover = nil
		}
		if m.hover != nil && m.hover.shown && !m.hover.hover.Range.Contains(pos) {
			m.hover = nil
		}
		return
	}
	if h := m.hover; h != nil && h.docID == doc.ID() {
		if h.shown && (h.hover.Range.Contains(pos) || h.pos == pos) {
			return
		}
		if !h.shown && h.pos == pos {
			return
		}
	}
	m.overlaySeq++
	state := &hoverState{docID: doc.ID(), pos: pos, x: x, y: y, seq: m.overlaySeq, scroll: m.editorScroll()}
	m.hover = state
	m.scheduler.after(m, shellOwner, hoverDwell, func() {
		if m.hover != state || m.popoverOpen() || m.menusOpen() || m.completion != nil {
			if m.hover == state {
				m.hover = nil
			}
			return
		}
		hover, ok := m.registry.Hover(doc, pos)
		if !ok {
			m.hover = nil
			return
		}
		state.hover, state.shown = hover, true
	})
}

func (m *Model) showHover(doc plugin.Document, pos buffer.Pos, hover plugin.Hover) {
	t := m.tabOf(doc)
	if t == nil || t != m.currentTab() || t.view != nil || m.completion != nil {
		return
	}
	x, y, ok := t.ed.ScreenPos(pos)
	if !ok {
		return
	}
	m.hover = &hoverState{docID: doc.ID(), pos: pos, hover: hover, x: x, y: y, shown: true, scroll: t.ed.ScrollOffset()}
}

func (m *Model) showHoverAtCursor() bool {
	doc := m.activeDoc()
	if doc == nil || m.activeEditor() == nil {
		return false
	}
	pos := doc.Buffer().Cursor()
	hover, ok := m.registry.Hover(doc, pos)
	if !ok {
		return false
	}
	m.showHover(doc, pos, hover)
	return true
}

func (m *Model) drawHover(c draw.Canvas) {
	h := m.hover
	if h == nil || !h.shown || m.popoverOpen() {
		return
	}
	area := m.layout.editor
	if area.Empty() {
		area = m.layout.screen
	}
	w, height := widget.MeasureTooltip(h.hover, min(64, area.W-2), max(3, area.H*2/3))
	below, above := area.Bottom()-(h.y+1), h.y-area.Y
	r := draw.Rect{X: h.x, Y: h.y + 1, W: w, H: min(height, max(below, 1))}
	if height > below && above > below {
		r.H = min(height, above)
		r.Y = h.y - r.H
	}
	r = r.ClampInto(area)
	if r.Empty() {
		return
	}
	c.Shadow(r, c.Style(theme.DialogShadow))
	h.rows, h.page, h.rect = widget.TooltipRows(h.hover, r.W), r.H, r
	h.offset = min(h.offset, max(0, h.rows-h.page))
	c.OnMouse(r, func(e draw.MouseEvent) {
		if e.Action == draw.MouseWheel {
			h.scrollBy(e.WheelY * 3)
		}
	})
	widget.DrawScrollingTooltip(c.Sub(r), h.hover, h.offset, func(offset int) { h.offset = offset })
}
