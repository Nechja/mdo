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
	if t.Across {
		if t.From == t.Through {
			return "column " + sheet.ColumnName(t.Through)
		}
		return "columns " + sheet.ColumnName(t.From) + "-" + sheet.ColumnName(t.Through)
	}
	if t.From == t.Through {
		return "row " + strconv.Itoa(t.Through+1)
	}
	return "rows " + strconv.Itoa(t.From+1) + "-" + strconv.Itoa(t.Through+1)
}

func shortTotalText(t sheet.ShortTotal) string {
	return t.Cell.String() + " adds up " + t.Range + " and leaves out " + leftOutRows(t)
}

func extendTitle(t sheet.ShortTotal) string {
	words := leftOutRows(t)
	return "Extend " + t.Cell.String() + " to Include " + strings.ToUpper(words[:1]) + words[1:]
}

func (g *gridView) flaggedShort(ref sheet.Ref) bool {
	_, short := g.sh.ShortTotalAt(ref)
	return short && g.p.shortFlagged[g.doc.ID()][shortKeyOf(g.sh, g.table, ref)]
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
	table, line int
	text        string
}

func shortKeyOf(sh *sheet.Sheet, table int, ref sheet.Ref) shortKey {
	if sh.SumsAcross(ref) {
		return shortKey{table, -1 - ref.Row, sh.Text(ref)}
	}
	return shortKey{table, ref.Col, sh.Text(ref)}
}

func shortTotalsOf(set *tableSet) (formulas map[shortKey]int, short map[shortKey]sheet.ShortTotal) {
	formulas, short = map[shortKey]int{}, map[shortKey]sheet.ShortTotal{}
	for _, table := range set.indexes() {
		sh := set.book.Sheet(table)
		for row := 1; row < sh.Rows(); row++ {
			for col := 0; col < sh.Columns(); col++ {
				ref := sheet.Ref{Col: col, Row: row}
				if !sh.IsFormula(ref) {
					continue
				}
				key := shortKeyOf(sh, table, ref)
				formulas[key] = max(formulas[key], sh.LeftOutNumbers(ref))
				if t, isShort := sh.ShortTotalAt(ref); isShort {
					short[key] = t
				}
			}
		}
	}
	return formulas, short
}

func (p *Plugin) noticeShortTotals(d plugin.Document, set *tableSet) {
	formulas, current := shortTotalsOf(set)
	seen, known := p.shortSeen[d.ID()]
	p.shortSeen[d.ID()] = formulas
	flagged := map[shortKey]bool{}
	var fresh []shortKey
	for key := range current {
		leftOut, existed := seen[key]
		grew := known && existed && formulas[key] > leftOut
		if grew {
			fresh = append(fresh, key)
		}
		if p.shortFlagged[d.ID()][key] || grew {
			flagged[key] = true
		}
	}
	p.shortFlagged[d.ID()] = flagged
	if len(fresh) == 0 {
		return
	}
	slices.SortFunc(fresh, func(a, b shortKey) int {
		return cmp.Or(a.table-b.table, current[a].Cell.Row-current[b].Cell.Row, current[a].Cell.Col-current[b].Cell.Col)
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
		if pick.total.Across != span.Across {
			return "rows and columns"
		}
		span.From, span.Through = min(span.From, pick.total.From), max(span.Through, pick.total.Through)
	}
	return leftOutRows(span)
}

func (p *Plugin) extendTotalsIn(d plugin.Document, picked []shortPick) {
	var fixes []tableFix
	for _, pick := range picked {
		fixes = append(fixes, tableFix{first: pick.first, apply: func(sh *sheet.Sheet) bool {
			current, ok := sh.ShortTotalAt(pick.total.Cell)
			return ok && current == pick.total && p.fail("Extend total", sh.ExtendTotal(pick.total))
		}})
	}
	if g := p.fixTables(d, "Extend total", fixes); g != nil && len(picked) == 1 {
		g.p.h.SetStatusMessage(picked[0].total.Cell.String() + " now adds up " + picked[0].total.Extended())
	}
}

func (g *gridView) offerLeavingOut(ref sheet.Ref) {
	totals := g.sh.TotalsCounting(ref)
	if len(totals) == 0 {
		return
	}
	row := "row " + strconv.Itoa(ref.Row+1)
	text := totals[0].String() + " also adds up the summary in " + row
	if len(totals) > 1 {
		text = strconv.Itoa(len(totals)) + " totals also add up the summary in " + row
	}
	first, mean := g.span().First, ref
	g.p.h.ToastWithAction(plugin.ToastWarn, text, plugin.ToastAction{
		Label: "Leave " + strings.ToUpper(row[:1]) + row[1:] + " Out",
		Run: func() {
			var fixes []tableFix
			for _, total := range totals {
				fixes = append(fixes, tableFix{first: first, apply: func(sh *sheet.Sheet) bool {
					return slices.Contains(sh.TotalsCounting(mean), total) && g.p.fail("Leave out of total", sh.LeaveOutOfTotal(total, mean.Row))
				}})
			}
			g.p.fixTables(g.doc, "Leave out of total", fixes)
		},
	})
}

type tableFix struct {
	first int
	apply func(sh *sheet.Sheet) bool
}

func (p *Plugin) fixTables(d plugin.Document, action string, fixes []tableFix) *gridView {
	g := p.grids[d.ID()]
	inGrid := g != nil && p.h.ActiveViewID(d) == viewID
	set := p.tables(d)
	if inGrid {
		g.commitEdit()
		set = g.set
	}
	changed := map[int]bool{}
	for _, fix := range fixes {
		table := set.addressableAt(fix.first)
		if table >= 0 && fix.apply(set.book.Sheet(table)) {
			changed[table] = true
		}
	}
	if len(changed) == 0 {
		return nil
	}
	if inGrid {
		g.write(action)
		return g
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
	p.fail(action, p.applyOwn(d, edits))
	return nil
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
