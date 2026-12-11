package mathlines

import (
	"strconv"
	"strings"

	"mdoffice/internal/core/sheet"
	"mdoffice/internal/plugin"
)

const commandScale = ID + ".scale-column"

type scaleTarget struct {
	doc   plugin.Document
	first int
	cells []sheet.Ref
	what  string
	sh    *sheet.Sheet
}

func (p *Plugin) registerScale() {
	p.h.AddCommand(plugin.Command{
		ID: commandScale, Title: "Multiply Column…", Category: category,
		Keywords: []string{"scale", "double", "triple", "halve", "multiply", "times", "recipe", "escalar", "multiplicar", "duplicar", "receta", "skalieren", "multiplizieren", "verdoppeln", "multiplier", "doubler"},
		Enabled:  func() bool { _, ok := p.scaleTarget(); return ok },
		Run:      p.promptScale,
	})
}

func (p *Plugin) scaleTarget() (scaleTarget, bool) {
	if g := p.activeGrid(); g != nil {
		if g.edit != nil {
			return scaleTarget{}, false
		}
		target := scaleTarget{doc: g.doc, first: g.span().First, sh: g.sh}
		if sel := g.selection(); !sel.single() {
			g.eachSelected(func(ref sheet.Ref) {
				if ref.Row >= 1 {
					target.cells = append(target.cells, ref)
				}
			})
			target.what = sel.text()
			return target, len(target.cells) > 0
		}
		target.cells, target.what = columnCells(g.sh, g.cur.Col), "column "+sheet.ColumnName(g.cur.Col)
		return target, len(target.cells) > 0
	}
	d := p.h.ActiveDocument()
	if d == nil || p.h.ActiveViewID(d) != "" {
		return scaleTarget{}, false
	}
	cursor := d.Buffer().Cursor()
	set := p.tables(d)
	table := set.addressableAt(cursor.Line)
	if table < 0 {
		return scaleTarget{}, false
	}
	sh, span := set.book.Sheet(table), set.book.Span(table)
	row, ok := sheetRowOfLine(span, cursor.Line)
	if !ok {
		row = 0
	}
	text := d.Buffer().Line(cursor.Line)
	col := min(columnAtByte(text, prefixLength(sh, row, text), cursor.Col), sh.Columns()-1)
	target := scaleTarget{doc: d, first: span.First, sh: sh, cells: columnCells(sh, col), what: "column " + sheet.ColumnName(col)}
	return target, len(target.cells) > 0
}

func columnCells(sh *sheet.Sheet, col int) []sheet.Ref {
	var cells []sheet.Ref
	for row := 1; row < sh.Rows(); row++ {
		if !sh.FixedRow(row) {
			cells = append(cells, sheet.Ref{Col: col, Row: row})
		}
	}
	return cells
}

func (p *Plugin) promptScale() {
	if g := p.activeGrid(); g != nil {
		g.commitEdit()
	}
	target, ok := p.scaleTarget()
	if !ok {
		return
	}
	p.h.Prompt(plugin.PromptOptions{
		Title: "Multiply " + capitalised(target.what), Label: "Multiply by", Placeholder: "2, 0.5 or 150%",
		Validate: func(value string) string {
			if _, ok := target.sh.ParseFactor(value); !ok {
				return "Type a number such as 2 or 0.5"
			}
			return ""
		},
		OnAccept: func(value string) {
			factor, _ := target.sh.ParseFactor(value)
			p.scale(target, strings.TrimSpace(value), factor)
		},
	})
}

func (p *Plugin) scale(target scaleTarget, factorText string, factor float64) {
	scaled, skipped := 0, 0
	fix := tableFix{first: target.first, apply: func(sh *sheet.Sheet) bool {
		for _, ref := range target.cells {
			switch {
			case sh.ScaleCell(ref, factor):
				scaled++
			case sh.Text(ref) != "":
				skipped++
			}
		}
		return scaled > 0
	}}
	p.fixTables(target.doc, "Multiply", []tableFix{fix})
	message := "Multiplied " + cellCount(scaled) + " in " + target.what + " by " + factorText
	if scaled == 0 {
		message = "Nothing to multiply in " + target.what
	}
	if skipped > 0 {
		message += " · " + cellCount(skipped) + " left alone (text, dates or formulas)"
	}
	p.h.SetStatusMessage(message)
}

func cellCount(n int) string {
	if n == 1 {
		return "1 cell"
	}
	return strconv.Itoa(n) + " cells"
}
