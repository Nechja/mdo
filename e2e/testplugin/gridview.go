package testplugin

import (
	"fmt"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

const (
	gridViewID       = ID + ".grid"
	gridViewName     = "Test Grid"
	gridRowHeader    = 4
	gridFirstCellRow = 2
	gridMinColumn    = 6
)

func (p *Plugin) registerGridView() {
	p.h.AddView(plugin.ViewSpec{
		ID: gridViewID, Name: gridViewName, Description: "Grid view of the table under the cursor", Icon: icons.Sheet,
		Available: func(d plugin.Document, line int) bool {
			_, ok := markdown.TableAt(linesOf(d), line)
			return ok
		},
		Open: func(d plugin.Document, line int) plugin.DocumentView { return p.openGrid(d, line) },
	})
	p.h.AddView(plugin.ViewSpec{
		ID: gridViewID + "-hidden", Name: "Hidden Grid", Description: "A view only commands open", Icon: icons.Sheet, Hidden: true,
		Open: func(d plugin.Document, line int) plugin.DocumentView { return p.openGrid(d, line) },
	})
	p.documentCommand("open-hidden-grid", "Open the Table as a Hidden Grid", func(d plugin.Document) {
		p.report("Hidden Grid", p.h.OpenView(d, gridViewID+"-hidden", d.Buffer().Cursor().Line))
	})
	p.documentCommand("open-grid", "Open the Table as a Grid", func(d plugin.Document) {
		p.report(gridViewName, p.h.OpenView(d, gridViewID, d.Buffer().Cursor().Line))
	}, "f7")
	p.documentCommand("undo-active", "Undo in the Active Document", func(d plugin.Document) { d.Buffer().Undo() }, "f4")
	p.documentCommand("close-view", "Close the Document View", func(d plugin.Document) { p.h.CloseView(d) })
	p.documentCommand("view-state", "Log the Active View", func(d plugin.Document) {
		p.events.add("active view %q of %d registered", p.h.ActiveViewID(d), len(p.h.Views()))
	})
}

type gridView struct {
	p        *Plugin
	doc      plugin.Document
	table    *markdown.Table
	row, col int
	top      int
	editing  bool
	input    *widget.Input
	columns  []draw.Rect
	rows     int
}

func (p *Plugin) openGrid(d plugin.Document, line int) plugin.DocumentView {
	table, ok := markdown.TableAt(linesOf(d), line)
	if !ok {
		return nil
	}
	g := &gridView{p: p, doc: d, table: table, input: widget.NewInput()}
	col := 0
	if cur := d.Buffer().Cursor(); cur.Line == line {
		col = cur.Col
	}
	g.row, g.col = table.Locate(line, col)
	g.clampCell()
	p.events.add("grid opened at %s", g.cellName())
	return g
}

func (g *gridView) clampCell() {
	g.row = min(max(0, g.row), len(g.table.Rows)-1)
	g.col = min(max(0, g.col), g.table.Columns()-1)
}

func columnLetter(col int) string { return string(rune('A' + col%26)) }

func (g *gridView) cellName() string { return fmt.Sprintf("%s%d", columnLetter(g.col), g.row+1) }

func (g *gridView) value() string { return g.table.Rows[g.row][g.col] }

func (g *gridView) setCell(value string) {
	g.table.Rows[g.row][g.col] = value
	g.writeTable()
}

func (g *gridView) writeTable() {
	e := g.table.Edit()
	g.p.report(gridViewName, g.doc.ReplaceLines(e.First, e.Last, e.Lines))
}

func (g *gridView) DocumentChanged(change buffer.Change) {
	anchor := g.table.First
	if change.OldLastLine < anchor {
		anchor += change.NewLastLine - change.OldLastLine
	}
	table, ok := markdown.TableAt(linesOf(g.doc), anchor)
	if !ok {
		g.p.h.Toast(plugin.ToastWarn, "The table is gone, back to Write")
		g.p.h.CloseView(g.doc)
		return
	}
	g.table = table
	g.clampCell()
}

func (g *gridView) Close() { g.p.events.add("grid closed at %s", g.cellName()) }

func (g *gridView) columnWidths() []int {
	widths := make([]int, g.table.Columns())
	for c := range widths {
		widths[c] = gridMinColumn
		for _, row := range g.table.Rows {
			widths[c] = max(widths[c], draw.TextWidth(row[c])+2)
		}
	}
	return widths
}

func (g *gridView) Draw(c draw.Canvas, focused bool) {
	text := c.StyleOn(theme.Text, theme.EditorBG)
	muted := c.StyleOn(theme.LineNumber, theme.EditorBG)
	header := c.StyleOn(theme.MDTableHeader, theme.EditorBG).With(draw.Bold)
	selected := c.Style(theme.Selection).Over(text)
	g.drawFormulaBar(c, focused)
	g.columns = g.columns[:0]
	x := gridRowHeader
	for col, width := range g.columnWidths() {
		g.columns = append(g.columns, draw.Rect{X: x, W: width})
		c.TextTruncated(x+1, 1, width-1, columnLetter(col), muted)
		x += width
	}
	g.rows = max(1, c.Height()-gridFirstCellRow)
	g.top = min(max(g.top, g.row-g.rows+1), g.row)
	for y := 0; y < g.rows && g.top+y < len(g.table.Rows); y++ {
		row := g.top + y
		c.TextRight(gridRowHeader-1, gridFirstCellRow+y, fmt.Sprint(row+1), muted)
		for col, r := range g.columns {
			st := text
			if row == 0 {
				st = header
			}
			if row == g.row && col == g.col {
				st = selected
				c.Fill(draw.Rect{X: r.X, Y: gridFirstCellRow + y, W: r.W, H: 1}, st)
			}
			c.TextTruncated(r.X+1, gridFirstCellRow+y, r.W-2, g.table.Rows[row][col], st)
		}
	}
}

func (g *gridView) drawFormulaBar(c draw.Canvas, focused bool) {
	name := c.StyleOn(theme.LineNumberActive, theme.EditorBG).With(draw.Bold)
	x := 1 + c.Text(1, 0, g.cellName(), name)
	x += c.Text(x, 0, " │ ", c.StyleOn(theme.Border, theme.EditorBG))
	area := c.Sub(draw.Rect{X: x, W: c.Width() - x - 1, H: 1})
	if g.editing {
		g.input.Draw(area, focused)
		return
	}
	area.TextTruncated(0, 0, area.Width(), g.value(), c.StyleOn(theme.Text, theme.EditorBG))
}

func (g *gridView) move(rows, cols int) {
	g.row += rows
	g.col += cols
	g.clampCell()
}

func (g *gridView) beginEdit(initial string) {
	g.editing = true
	g.input.SetValue(initial)
}

func (g *gridView) commitEdit() {
	g.editing = false
	g.setCell(g.input.Value())
}

func (g *gridView) HandleKey(e plugin.KeyEvent) bool {
	if g.editing {
		return g.editingKey(e)
	}
	switch e.Key {
	case "left":
		g.move(0, -1)
	case "right", "tab":
		g.move(0, 1)
	case "up":
		g.move(-1, 0)
	case "down":
		g.move(1, 0)
	case "home":
		g.col = 0
	case "end":
		g.col = g.table.Columns() - 1
	case "enter":
		g.beginEdit(g.value())
	case "delete", "backspace":
		g.setCell("")
	case "esc":
		g.p.h.CloseView(g.doc)
	default:
		if e.Text == "" || strings.TrimSpace(e.Text) == "" {
			return false
		}
		g.beginEdit(e.Text)
	}
	return true
}

func (g *gridView) editingKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "enter":
		g.commitEdit()
		g.move(1, 0)
	case "tab":
		g.commitEdit()
		g.move(0, 1)
	case "esc":
		g.editing = false
	default:
		return g.input.HandleKey(e)
	}
	return true
}

func (g *gridView) cellAt(x, y int) (row, col int, ok bool) {
	row = g.top + y - gridFirstCellRow
	if y < gridFirstCellRow || row >= len(g.table.Rows) {
		return 0, 0, false
	}
	for col, r := range g.columns {
		if x >= r.X && x < r.X+r.W {
			return row, col, true
		}
	}
	return 0, 0, false
}

func (g *gridView) HandleMouse(e plugin.MouseEvent) bool {
	switch e.Action {
	case draw.MousePress:
		row, col, ok := g.cellAt(e.X, e.Y)
		if !ok || e.Button != draw.ButtonLeft {
			return false
		}
		if g.editing {
			g.commitEdit()
		}
		g.row, g.col = row, col
		if e.Clicks == 2 {
			g.beginEdit(g.value())
		}
	case draw.MouseWheel:
		g.move(e.WheelY, 0)
	default:
		return false
	}
	return true
}

func (g *gridView) HandlePaste(text string) bool {
	if g.editing {
		return g.input.HandlePaste(text)
	}
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	g.setCell(first)
	return true
}

func (g *gridView) StatusSegments() []plugin.StatusSegment {
	return []plugin.StatusSegment{
		{
			ID: gridViewID + ".cell", Side: plugin.SideLeft, Priority: 90, Role: theme.StatusAccent, HasRole: true,
			Text:    func() string { return "Cell " + g.cellName() },
			OnClick: func() { g.row, g.col = 0, 0 },
		},
		{
			ID: gridViewID + ".size", Side: plugin.SideRight, Priority: 65,
			Text: func() string { return fmt.Sprintf("%d rows × %d columns", len(g.table.Rows), g.table.Columns()) },
		},
	}
}

func (g *gridView) Menu() (string, []plugin.MenuItem) {
	return "Grid", []plugin.MenuItem{
		plugin.ActionItem("Clear Cell", func() { g.setCell("") }),
		plugin.ActionItem("Insert Row Below", g.insertRowBelow),
		plugin.Separator(),
		plugin.CommandItem("view.write"),
	}
}

func (g *gridView) insertRowBelow() {
	g.row = g.table.InsertRow(g.row + 1)
	g.writeTable()
}
