package mdedit

import (
	"slices"
	"strings"

	"mdoffice/internal/core/buffer"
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

func decimalComma(b *buffer.Buffer) bool {
	if strings.TrimSpace(b.Line(0)) != "---" {
		return false
	}
	front := []string{"---"}
	for i := 1; i < b.LineCount(); i++ {
		front = append(front, b.Line(i))
		if line := strings.TrimSpace(b.Line(i)); line == "---" || line == "..." {
			break
		}
	}
	return sheet.DocumentDecimalComma(front)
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

func keepFormulas(t *markdown.Table, before [][]string, comma bool, edit func(sh *sheet.Sheet) error) {
	options := sheet.WithDecimalComma(comma)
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

func sortSheetRows(t *markdown.Table, row, col int, descending bool) (int, bool) {
	sh := sheet.FromRows(t.Rows)
	if !hasFormula(sh) {
		return row, false
	}
	first, last := sh.SortableRows()
	if last <= first {
		return row, true
	}
	sorted := make([][]string, 0, last-first+1)
	moved := row
	for _, source := range sh.SortOrder(col, descending, first, last) {
		destination := first + len(sorted)
		cells := slices.Clone(t.Rows[source])
		for c := range cells {
			if destination != source && sh.IsFormula(sheet.Ref{Col: c, Row: source}) {
				cells[c] = sheet.ShiftFormula(cells[c], 0, destination-source)
			}
		}
		sorted = append(sorted, cells)
		if source == row {
			moved = destination
		}
	}
	copy(t.Rows[first:], sorted)
	return moved, true
}
