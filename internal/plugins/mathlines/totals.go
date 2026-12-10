package mathlines

import (
	"cmp"
	"slices"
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
	var fresh []shortKey
	for key := range current {
		if _, old := seen[key]; !old {
			fresh = append(fresh, key)
		}
	}
	if len(fresh) == 0 {
		return
	}
	slices.SortFunc(fresh, func(a, b shortKey) int {
		return cmp.Or(a.table-b.table, a.cell.Row-b.cell.Row, a.cell.Col-b.cell.Col)
	})
	var picked []shortPick
	for _, key := range fresh {
		picked = append(picked, shortPick{first: set.book.Span(key.table).First, total: current[key]})
	}
	text, label := shortTotalText(picked[0].total), "Extend to include "+leftOutRows(picked[0].total)
	if len(picked) > 1 {
		text, label = strconv.Itoa(len(picked))+" totals leave out "+leftOutRowsOf(picked), "Extend all"
	}
	p.h.ToastWithAction(plugin.ToastWarn, text, plugin.ToastAction{
		Label: label,
		Run:   func() { p.extendTotalsIn(d, picked) },
	})
}

type shortPick struct {
	first int
	total sheet.ShortTotal
}

func leftOutRowsOf(picked []shortPick) string {
	span := picked[0].total
	for _, pick := range picked[1:] {
		span.From, span.Through = min(span.From, pick.total.From), max(span.Through, pick.total.Through)
	}
	return leftOutRows(span)
}

func (p *Plugin) extendTotalsIn(d plugin.Document, picked []shortPick) {
	g := p.grids[d.ID()]
	inGrid := g != nil && p.h.ActiveViewID(d) == viewID
	set := p.tables(d)
	if inGrid {
		g.commitEdit()
		set = g.set
	}
	changed := map[int]bool{}
	for _, pick := range picked {
		table := set.addressableAt(pick.first)
		if table < 0 {
			continue
		}
		sh := set.book.Sheet(table)
		if current, ok := sh.ShortTotalAt(pick.total.Cell); ok && current == pick.total && p.fail("Extend total", sh.ExtendTotal(pick.total)) {
			changed[table] = true
		}
	}
	if len(changed) == 0 {
		return
	}
	if inGrid {
		g.write("Extend total")
		if len(picked) == 1 {
			g.p.h.SetStatusMessage(picked[0].total.Cell.String() + " now adds up " + picked[0].total.Extended())
		}
		return
	}
	b := d.Buffer()
	var edits []buffer.Edit
	for table := range set.book.Tables() {
		if !changed[table] {
			continue
		}
		span := set.book.Span(table)
		edits = append(edits, buffer.Edit{
			Range: buffer.Range{Start: buffer.Pos{Line: span.First}, End: buffer.Pos{Line: span.End - 1, Col: len(b.Line(span.End - 1))}},
			Text:  strings.Join(set.book.Sheet(table).Lines(), "\n"),
		})
	}
	p.fail("Extend total", d.Apply(edits))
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
