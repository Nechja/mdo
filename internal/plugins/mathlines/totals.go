package mathlines

import (
	"strconv"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/plugin"
)

func leftOutRows(t sheet.ShortTotal) string {
	if t.From == t.Through {
		return "row " + strconv.Itoa(t.Through+1)
	}
	return "rows " + strconv.Itoa(t.From+1) + "-" + strconv.Itoa(t.Through+1)
}

func shortTotalText(t sheet.ShortTotal) string {
	return t.Cell.String() + " adds up " + t.Range + " and leaves out " + leftOutRows(t)
}

func extendTitle(t sheet.ShortTotal) string {
	return "Extend " + t.Cell.String() + " to Include " + strings.Replace(leftOutRows(t), "r", "R", 1)
}

func (g *gridView) shortTotalHere() (sheet.ShortTotal, bool) {
	return g.sh.ShortTotalAt(g.cur)
}

func (g *gridView) extendTotal() {
	t, ok := g.shortTotalHere()
	if !ok {
		g.p.h.SetStatusMessage("This cell's total already covers the rows above")
		return
	}
	if g.report("Extend total", g.sh.ExtendTotal(t)) {
		g.write("Extend total")
		g.p.h.SetStatusMessage(t.Cell.String() + " now adds up " + t.Extended())
	}
}

func (g *gridView) extendTotalItems() []plugin.MenuItem {
	t, ok := g.shortTotalHere()
	if !ok {
		return nil
	}
	return []plugin.MenuItem{{Title: extendTitle(t), Run: g.extendTotal}, plugin.Separator()}
}

type shortKey struct {
	table int
	cell  sheet.Ref
	rng   string
}

func shortTotalsOf(set *tableSet) map[shortKey]sheet.ShortTotal {
	out := map[shortKey]sheet.ShortTotal{}
	for _, table := range set.indexes() {
		for _, t := range set.book.Sheet(table).ShortTotals() {
			out[shortKey{table, t.Cell, t.Range}] = t
		}
	}
	return out
}

func (p *Plugin) noticeShortTotals(d plugin.Document, set *tableSet) {
	current := shortTotalsOf(set)
	seen, known := p.shortSeen[d.ID()]
	p.shortSeen[d.ID()] = current
	if !known {
		return
	}
	for key, t := range current {
		if _, old := seen[key]; old {
			continue
		}
		first := set.book.Span(key.table).First
		p.h.ToastWithAction(plugin.ToastWarn, shortTotalText(t), plugin.ToastAction{
			Label: "Extend to include " + leftOutRows(t),
			Run:   func() { p.extendTotalIn(d, first, t) },
		})
		return
	}
}

func (p *Plugin) extendTotalIn(d plugin.Document, first int, t sheet.ShortTotal) {
	if g := p.grids[d.ID()]; g != nil && p.h.ActiveViewID(d) == viewID {
		if table := g.set.addressableAt(first); table >= 0 {
			g.switchTo(table)
			g.moveTo(t.Cell, false)
			g.extendTotal()
		}
		return
	}
	set := p.tables(d)
	table := set.addressableAt(first)
	if table < 0 {
		return
	}
	sh := set.book.Sheet(table)
	if current, ok := sh.ShortTotalAt(t.Cell); !ok || current != t || !p.fail("Extend total", sh.ExtendTotal(t)) {
		return
	}
	span := set.book.Span(table)
	b := d.Buffer()
	p.fail("Extend total", d.Apply([]buffer.Edit{{
		Range: buffer.Range{Start: buffer.Pos{Line: span.First}, End: buffer.Pos{Line: span.End - 1, Col: len(b.Line(span.End - 1))}},
		Text:  strings.Join(sh.Lines(), "\n"),
	}}))
}

func (g *gridView) numberColumns(last int) []int {
	var out []int
	for col := 0; col < g.sh.Columns(); col++ {
		if last >= 1 && statsOf(g.sh, area{col, 1, col, last}).numbers > 0 {
			out = append(out, col)
		}
	}
	return out
}

func (g *gridView) insertTotalRow() {
	last := g.sh.Rows() - 1
	if last >= 2 && g.sh.AggregatesRowsAbove(last) {
		g.moveTo(sheet.Ref{Col: g.cur.Col, Row: last}, false)
		g.p.h.SetStatusMessage("Row " + strconv.Itoa(last+1) + " already adds up the rows above")
		return
	}
	columns := g.numberColumns(last)
	if len(columns) == 0 {
		g.p.h.SetStatusMessage("No numbers to add up yet")
		return
	}
	at := last + 1
	err := g.set.book.InsertRow(g.table, at)
	for _, col := range columns {
		if err == nil {
			name := sheet.ColumnName(col)
			_, err = g.sh.SetCell(sheet.Ref{Col: col, Row: at}, "=SUM("+name+"2:"+name+strconv.Itoa(at)+")")
		}
	}
	if err == nil && columns[0] > 0 {
		_, err = g.sh.SetCell(sheet.Ref{Row: at}, "Total")
	}
	if g.structural("Insert total row", err) {
		g.moveTo(sheet.Ref{Col: columns[0], Row: at}, false)
	}
}
