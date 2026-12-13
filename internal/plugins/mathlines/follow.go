package mathlines

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
)

const (
	commandFixFormulas  = ID + ".fix-formulas"
	commandKeepFormulas = ID + ".keep-formulas"
)

type staleCell struct {
	row string
	col int
}

type followOffer struct {
	table   int
	edit    sheet.RowEdit
	block   []string
	anchor  string
	stale   map[staleCell]bool
	foreign bool
}

func (o followOffer) locate(sh *sheet.Sheet) (sheet.RowEdit, bool) {
	edit := o.edit
	if !edit.Inserted {
		rows := sh.LiteralRows(o.anchor)
		if len(rows) != 1 {
			return edit, false
		}
		edit.At = rows[0] + 1
		return edit, true
	}
	var found []int
	for at := 1; at+len(o.block) <= sh.Rows(); at++ {
		if o.blockAt(sh, at) {
			found = append(found, at)
		}
	}
	if len(found) != 1 {
		return edit, false
	}
	edit.At = found[0]
	return edit, true
}

func (o followOffer) blockAt(sh *sheet.Sheet, at int) bool {
	for i, key := range o.block {
		if sh.LiteralRowKey(at+i) != key {
			return false
		}
	}
	return true
}

func formulaWords(n int) string {
	if n == 1 {
		return "1 formula points"
	}
	return strconv.Itoa(n) + " formulas point"
}

func (p *Plugin) registerFollow() {
	pending := func() bool { d := p.h.ActiveDocument(); return d != nil && len(p.follow[d.ID()]) > 0 }
	p.h.AddCommand(plugin.Command{
		ID: commandFixFormulas, Title: "Fix Formulas That Point at Old Rows", Category: category,
		Keywords: []string{"fix formulas", "old rows", "follow rows"},
		Enabled:  pending,
		Run:      func() { p.fixFollowRows(p.h.ActiveDocument()) },
	})
	p.h.AddCommand(plugin.Command{
		ID: commandKeepFormulas, Title: "Keep Formulas As They Are", Category: category,
		Keywords: []string{"dismiss", "ignore old rows"},
		Enabled:  pending,
		Run: func() {
			d := p.h.ActiveDocument()
			delete(p.follow, d.ID())
			p.h.SetStatusMessage("Formulas left as they are")
		},
	})
	p.h.AddStatusSegment(plugin.StatusSegment{
		ID: ID + ".old-rows", Side: plugin.SideLeft, Priority: plugin.StatusPriorityAnomaly, Role: theme.GutterWarning, HasRole: true,
		Text: func() string {
			d := p.h.ActiveDocument()
			if d == nil || len(p.follow[d.ID()]) == 0 {
				return ""
			}
			return formulaWords(p.staleCount(d)) + " at old rows · Fix"
		},
		OnClick: func() { p.fixFollowRows(p.h.ActiveDocument()) },
	})
}

func (p *Plugin) staleCount(d plugin.Document) int {
	n := 0
	for _, offer := range p.follow[d.ID()] {
		n += len(offer.stale)
		if offer.foreign {
			n++
		}
	}
	return n
}

func (p *Plugin) offerFollowRows(d plugin.Document, table int, edit sheet.RowEdit) {
	set := p.tables(d)
	if set.book.Tables() <= table {
		return
	}
	sh := set.book.Sheet(table)
	changed := p.tables(d).book.FollowRows(table, edit)
	if len(changed) == 0 {
		return
	}
	offer := followOffer{table: table, edit: edit, anchor: sh.LiteralRowKey(edit.At - 1), stale: map[staleCell]bool{}}
	for i := 0; edit.Inserted && i < edit.Count; i++ {
		offer.block = append(offer.block, sh.LiteralRowKey(edit.At+i))
	}
	for _, q := range changed {
		if q.Table == table {
			offer.stale[staleCell{sh.LiteralRowKey(q.Ref.Row), q.Ref.Col}] = true
		} else {
			offer.foreign = true
		}
	}
	p.follow[d.ID()] = append(p.follow[d.ID()], offer)
	where := ""
	if set.book.Tables() > 1 {
		where = " in " + set.label(table)
	}
	fix := "Fix Formulas"
	if len(changed) == 1 {
		fix = "Fix Formula"
	}
	p.h.ToastWithAction(plugin.ToastWarn, rowWords(edit)+" outside MDO"+where+" · "+strings.Replace(formulaWords(len(changed)), " point", " still point", 1)+" at the old rows", plugin.ToastAction{
		Label: fix,
		Run:   func() { p.fixFollowRows(d) },
	})
}

func (p *Plugin) forgetRetyped(d plugin.Document, before, after *tableSet) {
	offers := p.follow[d.ID()]
	if len(offers) == 0 || before == nil {
		return
	}
	for i := range offers {
		o := &offers[i]
		if o.table >= before.book.Tables() || o.table >= after.book.Tables() {
			continue
		}
		was, now := before.book.Sheet(o.table), after.book.Sheet(o.table)
		if ref, ok := onlyChangedCell(was, now); ok {
			o.rekey(was.LiteralRowKey(ref.Row), now.LiteralRowKey(ref.Row))
			if now.IsFormula(ref) {
				delete(o.stale, staleCell{now.LiteralRowKey(ref.Row), ref.Col})
			}
		}
	}
	p.follow[d.ID()] = slices.DeleteFunc(offers, func(o followOffer) bool { return len(o.stale) == 0 && !o.foreign })
	if len(p.follow[d.ID()]) == 0 {
		delete(p.follow, d.ID())
	}
}

func (o *followOffer) rekey(was, now string) {
	if was == now {
		return
	}
	for cell := range o.stale {
		if cell.row == was {
			delete(o.stale, cell)
			o.stale[staleCell{now, cell.col}] = true
		}
	}
	for i, key := range o.block {
		if key == was {
			o.block[i] = now
		}
	}
	if o.anchor == was {
		o.anchor = now
	}
}

func onlyChangedCell(before, after *sheet.Sheet) (sheet.Ref, bool) {
	if before.Rows() != after.Rows() || before.Columns() != after.Columns() {
		return sheet.Ref{}, false
	}
	var found []sheet.Ref
	for row := 0; row < after.Rows() && len(found) < 2; row++ {
		for col := 0; col < after.Columns(); col++ {
			if ref := (sheet.Ref{Col: col, Row: row}); before.Text(ref) != after.Text(ref) {
				found = append(found, ref)
			}
		}
	}
	if len(found) != 1 {
		return sheet.Ref{}, false
	}
	return found[0], true
}

type locatedFollow struct {
	offer followOffer
	edit  sheet.RowEdit
}

func (p *Plugin) fixFollowRows(d plugin.Document) {
	if d == nil || len(p.follow[d.ID()]) == 0 {
		return
	}
	offers := p.follow[d.ID()]
	delete(p.follow, d.ID())
	g := p.grids[d.ID()]
	inGrid := g != nil && p.h.ActiveViewID(d) == viewID
	set := p.tables(d)
	if inGrid {
		g.commitEdit()
		set = g.set
	}
	disk := snapshotTableLines(set)
	plan, outdated := planFollowOffers(set, offers)
	for _, step := range plan {
		applyFollowStep(set, step)
	}
	set.book.Recalculate()
	fixed := countDifferingTableLines(disk, set)
	switch {
	case fixed == 0 && outdated > 0:
		p.h.Toast(plugin.ToastWarn, "The table changed since the rows were added, so the formulas were left as they are")
		return
	case fixed == 0:
		p.h.SetStatusMessage("The formulas already point at the right rows")
		return
	}
	if inGrid {
		g.write("Fix formulas")
	} else if !p.fail("Fix formulas", p.applyOwn(d, buildFollowEdits(d.Buffer(), set, disk))) {
		return
	}
	if outdated > 0 {
		p.h.Toast(plugin.ToastWarn, "Fixed what still matched · some rows changed since, so their formulas were left as they are")
		return
	}
	p.h.SetStatusMessage("Formulas now point at the moved rows")
}

func snapshotTableLines(set *tableSet) [][]string {
	disk := make([][]string, set.book.Tables())
	for i := range disk {
		disk[i] = set.book.Sheet(i).Lines()
	}
	return disk
}

func planFollowOffers(set *tableSet, offers []followOffer) ([]locatedFollow, int) {
	var plan []locatedFollow
	outdated := 0
	for _, offer := range offers {
		if offer.table >= set.book.Tables() {
			outdated++
			continue
		}
		edit, ok := offer.locate(set.book.Sheet(offer.table))
		if !ok {
			outdated++
			continue
		}
		plan = append(plan, locatedFollow{offer, edit})
	}
	slices.SortStableFunc(plan, func(a, b locatedFollow) int { return cmp.Compare(a.edit.At, b.edit.At) })
	return plan, outdated
}

func applyFollowStep(set *tableSet, step locatedFollow) {
	sh := set.book.Sheet(step.offer.table)
	kept := map[sheet.Ref]string{}
	for row := 0; row < sh.Rows(); row++ {
		for col := 0; col < sh.Columns(); col++ {
			ref := sheet.Ref{Col: col, Row: row}
			if sh.IsFormula(ref) && !step.offer.stale[staleCell{sh.LiteralRowKey(row), col}] {
				kept[ref] = sh.Text(ref)
			}
		}
	}
	set.book.FollowRows(step.offer.table, step.edit)
	for ref, text := range kept {
		if sh.Text(ref) != text {
			_, _ = sh.SetCell(ref, text)
		}
	}
}

func countDifferingTableLines(disk [][]string, set *tableSet) int {
	fixed := 0
	for i := range disk {
		fixed += differingLines(disk[i], set.book.Sheet(i).Lines())
	}
	return fixed
}

func buildFollowEdits(b *buffer.Buffer, set *tableSet, disk [][]string) []buffer.Edit {
	var edits []buffer.Edit
	for i := range disk {
		lines := set.book.Sheet(i).Lines()
		if slices.Equal(lines, disk[i]) {
			continue
		}
		span := set.book.Span(i)
		edits = append(edits, buffer.Edit{
			Range: buffer.Range{Start: buffer.Pos{Line: span.First}, End: buffer.Pos{Line: span.End - 1, Col: len(b.Line(span.End - 1))}},
			Text:  strings.Join(lines, "\n"),
		})
	}
	return edits
}

func differingLines(before, after []string) int {
	n := 0
	for i := range min(len(before), len(after)) {
		if before[i] != after[i] {
			n++
		}
	}
	return n
}
