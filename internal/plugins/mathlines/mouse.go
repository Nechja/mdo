package mathlines

import (
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type dragKind int

const (
	dragNone dragKind = iota
	dragCells
	dragPoint
	dragColumns
	dragRows
	dragResize
	dragFill
)

type dragState struct {
	kind   dragKind
	col    int
	startX int
	startW int
	source area
	fill   area
	to     sheet.Ref
}

const wheelRows = 3

func (lay gridLayout) columnAt(x int) (col int, ok bool) {
	for _, slot := range lay.slots {
		if x >= slot.x && x <= slot.x+slot.w {
			return slot.col, true
		}
	}
	return 0, false
}

func (lay gridLayout) borderAt(x int) (col int, ok bool) {
	for _, slot := range lay.slots {
		if x == slot.x+slot.w {
			return slot.col, true
		}
	}
	return 0, false
}

func (g *gridView) rowAt(y int) (row int, ok bool) {
	switch {
	case y == frozenRow:
		return 0, true
	case y >= firstBodyRow && y < firstBodyRow+g.lay.bodyRows && g.top+y-firstBodyRow < g.sh.Rows():
		return g.top + y - firstBodyRow, true
	}
	return 0, false
}

func (g *gridView) cellAt(x, y int) (sheet.Ref, bool) {
	row, rowOK := g.rowAt(y)
	col, colOK := g.lay.columnAt(x)
	return sheet.Ref{Col: col, Row: row}, rowOK && colOK && x >= g.lay.gutter
}

func (g *gridView) nearestRow(y int) int {
	switch {
	case y < frozenRow:
		if g.top > 1 {
			g.top--
			return g.top
		}
		return 0
	case y == frozenRow:
		return 0
	case y >= firstBodyRow+g.lay.bodyRows:
		if g.top+g.lay.bodyRows < g.sh.Rows() {
			g.top++
		}
		return min(g.sh.Rows()-1, g.top+g.lay.bodyRows-1)
	}
	return min(g.sh.Rows()-1, g.top+y-firstBodyRow)
}

func (g *gridView) nearestColumn(x int) int {
	if col, ok := g.lay.columnAt(x); ok && x >= g.lay.gutter {
		return col
	}
	if x < g.lay.gutter {
		g.left = max(0, g.left-1)
		return g.left
	}
	if len(g.lay.slots) == 0 {
		return g.cur.Col
	}
	return min(g.sh.Columns()-1, g.lay.slots[len(g.lay.slots)-1].col+1)
}

func (g *gridView) nearestCell(x, y int) sheet.Ref {
	return sheet.Ref{Col: g.nearestColumn(x), Row: g.nearestRow(y)}
}

func (g *gridView) HandleMouse(e plugin.MouseEvent) bool {
	handled := g.handleMouse(e)
	if e.Action != draw.MouseHover && e.Action != draw.MouseDrag {
		g.intro = false
		g.dropUnusedGrowth(false)
	}
	return handled
}

func (g *gridView) handleMouse(e plugin.MouseEvent) bool {
	switch e.Action {
	case draw.MouseWheel:
		g.wheel(e)
	case draw.MousePress:
		g.press(e)
	case draw.MouseDrag:
		g.dragTo(e)
	case draw.MouseRelease:
		drag := g.drag
		g.drag = dragState{}
		if drag.kind == dragFill && drag.fill != drag.source {
			g.fillFrom(drag.source, drag.fill)
		}
	default:
		return false
	}
	return true
}

func (g *gridView) wheel(e plugin.MouseEvent) {
	switch {
	case e.Y == g.lay.tabsRow:
		g.tabScroll += e.WheelY + e.WheelX
	case e.WheelX != 0:
		g.left += e.WheelX
	case e.Shift:
		g.left += e.WheelY
	default:
		g.top += wheelRows * e.WheelY
	}
}

func (g *gridView) press(e plugin.MouseEvent) {
	g.drag = dragState{}
	g.tabStart = -1
	lay := g.lay
	if e.Y != barRow && g.nameBox != nil {
		g.nameBox = nil
	}
	g.finder = nil
	switch {
	case e.Y == barRow:
		g.pressBar(e)
	case e.Y == lay.tabsRow:
		g.pressTabs(e)
	case e.Y == lettersRow:
		g.pressLetters(e)
	case e.X < lay.gutter:
		g.pressGutter(e)
	default:
		g.pressCell(e)
	}
}

func (g *gridView) pressBar(e plugin.MouseEvent) {
	lay := g.lay
	if e.Button != draw.ButtonLeft {
		return
	}
	switch {
	case lay.back.Contains(e.X, e.Y):
		g.commitEdit()
		g.p.h.CloseView(g.doc)
	case lay.nameBox.Contains(e.X, e.Y):
		if g.nameBox == nil {
			g.focusNameBox()
		}
	case lay.formula.Contains(e.X, e.Y):
		g.nameBox = nil
		if g.edit == nil {
			g.editCurrent()
		}
		g.edit.inBar = true
		g.setCaretFromCell(e.X - lay.formulaTextX + g.edit.barScroll)
	}
}

func (g *gridView) pressTabs(e plugin.MouseEvent) {
	if e.Button != draw.ButtonLeft {
		return
	}
	switch {
	case e.X < 2 && g.tabScroll > 0:
		g.tabScroll--
		return
	case e.X >= g.lay.width-1:
		g.tabScroll++
		return
	}
	for _, tab := range g.lay.tabs {
		if e.X >= tab.x && e.X < tab.x+tab.w {
			g.switchTo(tab.table)
			return
		}
	}
}

func (g *gridView) wholeColumnsSelected() bool {
	sel := g.selection()
	return sel.row0 == 0 && sel.row1 == g.sh.Rows()-1
}

func (g *gridView) wholeRowsSelected() bool {
	sel := g.selection()
	return sel.col0 == 0 && sel.col1 == g.sh.Columns()-1
}

func (g *gridView) selectColumns(from, to int) {
	g.anchor = sheet.Ref{Col: from, Row: g.sh.Rows() - 1}
	g.cur = sheet.Ref{Col: to, Row: 0}
	g.statsValid = false
}

func (g *gridView) selectRows(from, to int) {
	g.anchor = sheet.Ref{Col: g.sh.Columns() - 1, Row: from}
	g.cur = sheet.Ref{Col: 0, Row: to}
	g.statsValid = false
}

func (g *gridView) selectAll() {
	g.anchor = sheet.Ref{Col: g.sh.Columns() - 1, Row: g.sh.Rows() - 1}
	g.cur = sheet.Ref{}
	g.statsValid = false
}

func (g *gridView) pressLetters(e plugin.MouseEvent) {
	lay := g.lay
	g.commitEdit()
	if e.X < lay.gutter {
		g.selectAll()
		return
	}
	if col, ok := lay.borderAt(e.X); ok && e.Button == draw.ButtonLeft {
		if e.Clicks == 2 {
			g.autoFit(col)
			return
		}
		g.drag = dragState{kind: dragResize, col: col, startX: e.X, startW: g.columnWidth(col)}
		return
	}
	col, ok := lay.columnAt(e.X)
	if !ok {
		return
	}
	switch {
	case e.Button == draw.ButtonRight:
		if sel := g.selection(); !g.wholeColumnsSelected() || col < sel.col0 || col > sel.col1 {
			g.selectColumns(col, col)
		}
		g.p.h.PopupMenu(e.ScreenX, e.ScreenY, g.columnMenu())
	case e.Button == draw.ButtonLeft && e.Shift:
		g.selectColumns(g.anchor.Col, col)
	case e.Button == draw.ButtonLeft:
		g.selectColumns(col, col)
		g.drag = dragState{kind: dragColumns}
	}
}

func (g *gridView) pressGutter(e plugin.MouseEvent) {
	g.commitEdit()
	row, ok := g.rowAt(e.Y)
	if !ok {
		return
	}
	switch {
	case e.Button == draw.ButtonRight:
		if sel := g.selection(); !g.wholeRowsSelected() || row < sel.row0 || row > sel.row1 {
			g.selectRows(row, row)
		}
		g.p.h.PopupMenu(e.ScreenX, e.ScreenY, g.rowMenu())
	case e.Button == draw.ButtonLeft && e.Shift:
		g.selectRows(g.anchor.Row, row)
	case e.Button == draw.ButtonLeft:
		g.selectRows(row, row)
		g.drag = dragState{kind: dragRows}
	}
}

func (g *gridView) pressEditing(e plugin.MouseEvent, ref sheet.Ref) bool {
	ed := g.edit
	if ed == nil || e.Button != draw.ButtonLeft {
		return false
	}
	if rect, ok := g.editorRect(g.lay); ok && rect.Contains(e.X, e.Y) {
		ed.inBar = false
		g.setCaretFromCell(e.X - rect.X - cellPadding + ed.scroll)
		return true
	}
	if !g.away() && ref == ed.ref || !g.canPoint() {
		if g.away() {
			g.commitEdit()
			return true
		}
		return false
	}
	g.pointAt(ref, e.Shift)
	g.drag = dragState{kind: dragPoint}
	return true
}

func (g *gridView) handlePosition() (x, y int, ok bool) {
	if g.edit != nil || g.nameBox != nil {
		return 0, 0, false
	}
	sel := g.selection()
	slot, shown := g.lay.slotOf(sel.col1)
	y, visible := g.rowY(sel.row1)
	x = slot.x + slot.w
	return x, y, shown && visible && x < g.lay.gridRight
}

func (g *gridView) pressHandle(e plugin.MouseEvent) bool {
	x, y, ok := g.handlePosition()
	armed := g.armed
	g.armed = nil
	if !ok || e.X != x || e.Y != y || e.Button != draw.ButtonLeft || e.Shift {
		return false
	}
	sel := g.selection()
	switch {
	case e.Clicks == 1:
		g.armed = &sel
		g.drag = dragState{kind: dragFill, source: sel, fill: sel, to: sel.last()}
	case e.Clicks == 2 && armed != nil && *armed == sel:
		g.fillToNeighbour(sel)
	default:
		return false
	}
	return true
}

func fillTarget(source area, to sheet.Ref) area {
	down, right := to.Row-source.row1, to.Col-source.col1
	fill := source
	switch {
	case down > 0 && down >= right:
		fill.row1 = to.Row
	case right > 0:
		fill.col1 = to.Col
	}
	return fill
}

func (g *gridView) pressCell(e plugin.MouseEvent) {
	if g.pressHandle(e) {
		return
	}
	ref, ok := g.cellAt(e.X, e.Y)
	if g.edit != nil {
		if rect, inside := g.editorRect(g.lay); inside && rect.Contains(e.X, e.Y) {
			ref, ok = g.edit.ref, true
		}
	}
	if !ok {
		return
	}
	if g.pressEditing(e, ref) {
		return
	}
	g.commitEdit()
	ref = g.clampRef(ref)
	switch e.Button {
	case draw.ButtonRight:
		if !g.selection().contains(ref) {
			g.moveTo(ref, false)
		}
		g.p.h.PopupMenu(e.ScreenX, e.ScreenY, g.cellMenu())
	case draw.ButtonLeft:
		g.moveTo(ref, e.Shift)
		if e.Clicks == 2 {
			g.editCurrent()
			return
		}
		g.drag = dragState{kind: dragCells}
	}
}

func (g *gridView) dragTo(e plugin.MouseEvent) {
	switch g.drag.kind {
	case dragCells:
		g.moveTo(g.nearestCell(e.X, e.Y), true)
	case dragPoint:
		if g.edit != nil {
			g.pointAt(g.nearestCell(e.X, e.Y), true)
		}
	case dragColumns:
		g.selectColumns(g.anchor.Col, g.nearestColumn(e.X))
	case dragRows:
		g.selectRows(g.anchor.Row, g.nearestRow(e.Y))
	case dragResize:
		g.setColumnWidth(g.drag.col, g.drag.startW+e.X-g.drag.startX)
	case dragFill:
		to := g.nearestCell(e.X, e.Y)
		g.drag.fill = fillTarget(g.drag.source, to)
		g.drag.to, g.reveal = to, true
	}
}
