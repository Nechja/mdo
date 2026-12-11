package mdedit

import (
	"slices"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/locale"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/sheet"
)

type sheetEdit func(sh *sheet.Sheet, row, col, newRow, newCol int) error

var tableSheetEdits = map[string]sheetEdit{
	"mdedit.table-row-above":         insertRowWithFormulas,
	"mdedit.table-row-below":         insertRowWithFormulas,
	"mdedit.table-delete-row":        func(sh *sheet.Sheet, row, _, _, _ int) error { return sh.DeleteRow(row) },
	"mdedit.table-move-row-up":       func(sh *sheet.Sheet, row, _, to, _ int) error { return sh.MoveRow(row, to) },
	"mdedit.table-move-row-down":     func(sh *sheet.Sheet, row, _, to, _ int) error { return sh.MoveRow(row, to) },
	"mdedit.table-column-left":       func(sh *sheet.Sheet, _, _, _, at int) error { return sh.InsertColumn(at) },
	"mdedit.table-column-right":      func(sh *sheet.Sheet, _, _, _, at int) error { return sh.InsertColumn(at) },
	"mdedit.table-delete-column":     func(sh *sheet.Sheet, _, col, _, _ int) error { return sh.DeleteColumn(col) },
	"mdedit.table-move-column-left":  func(sh *sheet.Sheet, _, col, _, to int) error { return sh.MoveColumn(col, to) },
	"mdedit.table-move-column-right": func(sh *sheet.Sheet, _, col, _, to int) error { return sh.MoveColumn(col, to) },
}

func insertRowWithFormulas(sh *sheet.Sheet, _, _, at, _ int) error {
	if err := sh.InsertRowAbove(at); err != nil {
		return err
	}
	sh.FillFormulasFromAbove(at)
	return nil
}

func cloneRows(rows [][]string) [][]string {
	out := make([][]string, len(rows))
	for i, r := range rows {
		out[i] = slices.Clone(r)
	}
	return out
}

func (p *Plugin) numbers(b *buffer.Buffer) sheet.NumberStyle {
	lines := make([]string, b.LineCount())
	for i := range lines {
		lines[i] = b.Line(i)
	}
	return sheet.DocumentNumbers(lines, locale.FromEnv(p.h.Getenv, "LC_NUMERIC"))
}

func hasFormula(sh *sheet.Sheet) bool {
	for row := 0; row < sh.Rows(); row++ {
		for col := 0; col < sh.Columns(); col++ {
			if sh.IsFormula(sheet.Ref{Col: col, Row: row}) {
				return true
			}
		}
	}
	return false
}

func keepFormulas(t *markdown.Table, before [][]string, numbers sheet.NumberStyle, edit func(sh *sheet.Sheet) error) {
	options := sheet.WithNumbers(numbers)
	rewritten := sheet.FromRows(before, options)
	if !hasFormula(rewritten) || edit(rewritten) != nil {
		return
	}
	moved := sheet.FromRows(t.Rows, options)
	if moved.Rows() != rewritten.Rows() || moved.Columns() != rewritten.Columns() {
		return
	}
	for row := 0; row < rewritten.Rows(); row++ {
		for col := 0; col < rewritten.Columns(); col++ {
			ref := sheet.Ref{Col: col, Row: row}
			if rewritten.IsFormula(ref) && rewritten.Text(ref) != moved.Text(ref) {
				t.Rows[row][col] = rewritten.Text(ref)
			}
		}
	}
}

func sortSheetRows(t *markdown.Table, row, col int, descending bool, numbers sheet.NumberStyle) (int, map[int]int, bool) {
	sh := sheet.FromRows(t.Rows, sheet.WithNumbers(numbers))
	if !hasFormula(sh) {
		return row, nil, false
	}
	moved, err := sh.SortWithin(col, descending, sh.SortBlocks())
	if err != nil || len(moved) == 0 {
		return row, nil, true
	}
	rows := slices.Clone(t.Rows)
	for from, to := range moved {
		t.Rows[to] = rows[from]
	}
	for r, cells := range t.Rows {
		for c := range cells[:min(len(cells), sh.Columns())] {
			if ref := (sheet.Ref{Col: c, Row: r}); sh.IsFormula(ref) {
				cells[c] = sh.Text(ref)
			}
		}
	}
	if to, ok := moved[row]; ok {
		return to, moved, true
	}
	return row, moved, true
}
