package mathlines

import (
	"slices"
	"strconv"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/plugin"
)

func (p *Plugin) applyOwn(d plugin.Document, edits []buffer.Edit) error {
	p.own++
	defer func() { p.own-- }()
	return d.Apply(edits)
}

func wholeDocument(d plugin.Document, change buffer.Change) bool {
	return change.FirstLine == 0 && change.NewLastLine >= d.Buffer().LineCount()-1
}

func sameTables(before, after *tableSet, except int) bool {
	for table := range after.book.Tables() {
		if table != except && !slices.Equal(before.book.Sheet(table).Lines(), after.book.Sheet(table).Lines()) {
			return false
		}
	}
	return true
}

func (p *Plugin) reconcileOutside(d plugin.Document, before, after *tableSet, change buffer.Change) {
	if p.own > 0 || before == nil || before.book.Tables() != after.book.Tables() || !wholeDocument(d, change) {
		return
	}
	var kinds []string
	for table := range after.book.Tables() {
		old, now := before.book.Sheet(table), after.book.Sheet(table)
		if edit, ok := sheet.RowsAddedOrRemoved(old, now); ok {
			if sameTables(before, after, table) {
				version := d.Buffer().Version()
				p.h.Post(func() {
					if d.Buffer().Version() == version && !d.Modified() {
						p.offerFollowRows(d, table, edit)
					}
				})
			}
			return
		}
		for _, k := range sheet.ChangedKinds(old, now) {
			kinds = append(kinds, after.label(table)+" "+k.Cell.String()+" refers to "+k.Ref.String()+", which was "+k.Was+" and is now "+k.Now)
		}
	}
	switch len(kinds) {
	case 0:
	case 1:
		p.h.Toast(plugin.ToastWarn, kinds[0])
	default:
		p.h.Toast(plugin.ToastWarn, strconv.Itoa(len(kinds))+" formulas refer to cells that changed kind · "+kinds[0])
	}
}

func rowWords(edit sheet.RowEdit) string {
	rows := "Row " + strconv.Itoa(edit.At+1)
	if edit.Count > 1 {
		rows = "Rows " + strconv.Itoa(edit.At+1) + "-" + strconv.Itoa(edit.At+edit.Count)
	}
	verb := " was added"
	if edit.Count > 1 {
		verb = " were added"
	}
	if !edit.Inserted {
		verb = strings.Replace(verb, "added", "removed", 1)
	}
	return rows + verb
}

func (p *Plugin) offerFollowRows(d plugin.Document, table int, edit sheet.RowEdit) {
	set := p.tables(d)
	if set.book.Tables() <= table {
		return
	}
	changed := len(set.book.FollowRows(table, edit))
	if changed == 0 {
		return
	}
	where := ""
	if set.book.Tables() > 1 {
		where = " in " + set.label(table)
	}
	formulas, fix := strconv.Itoa(changed)+" formulas still point at the old rows", "Fix Formulas"
	if changed == 1 {
		formulas, fix = "1 formula still points at the old rows", "Fix Formula"
	}
	version := d.Buffer().Version()
	p.h.ToastWithAction(plugin.ToastInfo, rowWords(edit)+" outside MDO"+where+" · "+formulas, plugin.ToastAction{
		Label: fix,
		Run: func() {
			if d.Buffer().Version() == version {
				p.followRows(d, table, edit)
			}
		},
	})
}

func (p *Plugin) followRows(d plugin.Document, table int, edit sheet.RowEdit) {
	set := p.tables(d)
	if set.book.Tables() <= table {
		return
	}
	disk := make([][]string, set.book.Tables())
	for i := range disk {
		disk[i] = set.book.Sheet(i).Lines()
	}
	if len(set.book.FollowRows(table, edit)) == 0 {
		return
	}
	b := d.Buffer()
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
	p.fail("Fix formulas", p.applyOwn(d, edits))
}
