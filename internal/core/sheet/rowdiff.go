package sheet

import (
	"slices"
	"strings"
)

type RowEdit struct {
	At, Count int
	Inserted  bool
}

func (s *Sheet) rowKey(row int) string { return strings.Join(s.cells[row], "\x00") }

func RowsAddedOrRemoved(before, after *Sheet) (RowEdit, bool) {
	if before.columns != after.columns || len(before.cells) == len(after.cells) || before.rowKey(0) != after.rowKey(0) {
		return RowEdit{}, false
	}
	prefix := 0
	for prefix < len(before.cells) && prefix < len(after.cells) && before.rowKey(prefix) == after.rowKey(prefix) {
		prefix++
	}
	suffix := 0
	for suffix < len(before.cells)-prefix && suffix < len(after.cells)-prefix &&
		before.rowKey(len(before.cells)-1-suffix) == after.rowKey(len(after.cells)-1-suffix) {
		suffix++
	}
	removed, added := len(before.cells)-prefix-suffix, len(after.cells)-prefix-suffix
	switch {
	case removed == 0 && added > 0:
		return RowEdit{At: prefix, Count: added, Inserted: true}, true
	case added == 0 && removed > 0:
		return RowEdit{At: prefix, Count: removed}, true
	}
	return RowEdit{}, false
}

func (e RowEdit) axis() axisEdit {
	switch {
	case e.Inserted && e.At == 1:
		return topInsertion{insertion{e.At, e.Count}}
	case e.Inserted:
		return insertion{e.At, e.Count}
	}
	return removal{e.At, e.Count}
}

type topInsertion struct{ insertion }

func (e topInsertion) span(low, high int) (int, int, bool) {
	shiftedLow, shiftedHigh, ok := e.insertion.span(low, high)
	if low == e.at {
		shiftedLow = low
	}
	return shiftedLow, shiftedHigh, ok
}

type removal struct{ at, count int }

func (e removal) point(i int) (int, bool) {
	for range e.count {
		var ok bool
		if i, ok = (deletion{e.at}).point(i); !ok {
			return 0, false
		}
	}
	return i, true
}

func (e removal) span(low, high int) (int, int, bool) {
	for range e.count {
		var ok bool
		if low, high, ok = (deletion{e.at}).span(low, high); !ok {
			return 0, 0, false
		}
	}
	return low, high, true
}

func (s *Sheet) followRows(e RowEdit) []Ref {
	transform := structuralTransform(nil, e.axis())
	var changed []Ref
	for row, texts := range s.cells {
		if e.Inserted && row >= e.At && row < e.At+e.Count {
			continue
		}
		for col, text := range texts {
			if next := s.rewrite(text, s.formulas[row*s.columns+col], transform); next != text {
				texts[col] = next
				changed = append(changed, Ref{Col: col, Row: row})
			}
		}
	}
	return changed
}

func (w *Workbook) FollowRows(table int, e RowEdit) []QualifiedRef {
	if table < 0 || table >= len(w.sheets) {
		return nil
	}
	target := w.sheets[table]
	var changed []QualifiedRef
	for _, ref := range target.followRows(e) {
		changed = append(changed, QualifiedRef{Table: table, Ref: ref})
	}
	if target.name != "" {
		transform := structuralTransform(nil, e.axis())
		for i, other := range w.sheets {
			if i == table {
				continue
			}
			before := other.Lines()
			other.rewriteForeign(target.name, transform)
			if !slices.Equal(before, other.Lines()) {
				changed = append(changed, QualifiedRef{Table: i})
			}
		}
	}
	if len(changed) > 0 {
		w.Recalculate()
	}
	return changed
}

type KindChange struct {
	Cell, Ref Ref
	Was, Now  string
}

func (s *Sheet) kindOf(ref Ref) string {
	switch {
	case !s.Contains(ref) || s.Text(ref) == "":
		return ""
	case s.IsFormula(ref):
		return "a formula"
	case s.Value(ref).Kind == KindNumber:
		return "a number"
	}
	return "text"
}

func (s *Sheet) formulaTexts() map[string]bool {
	texts := map[string]bool{}
	for row := 1; row < len(s.cells); row++ {
		for col := 0; col < s.columns; col++ {
			if ref := (Ref{Col: col, Row: row}); s.IsFormula(ref) {
				texts[s.Text(ref)] = true
			}
		}
	}
	return texts
}

func ChangedKinds(before, after *Sheet) []KindChange {
	var out []KindChange
	known := before.formulaTexts()
	for row := 1; row < len(after.cells); row++ {
		for col := 0; col < after.columns; col++ {
			cell := Ref{Col: col, Row: row}
			if !after.IsFormula(cell) || !known[after.Text(cell)] {
				continue
			}
			for _, ref := range after.Precedents(cell) {
				was, now := before.kindOf(ref), after.kindOf(ref)
				if was != "" && now != "" && was != now {
					out = append(out, KindChange{Cell: cell, Ref: ref, Was: was, Now: now})
					break
				}
			}
		}
	}
	return out
}

func (s *Sheet) LiteralRowKey(row int) string {
	if row < 0 || row >= len(s.cells) {
		return ""
	}
	texts := make([]string, s.columns)
	for col, text := range s.cells[row] {
		texts[col] = text
		if s.formulas[row*s.columns+col] != nil {
			texts[col] = "="
		}
	}
	return strings.Join(texts, "\x00")
}

func (s *Sheet) LiteralRows(key string) []int {
	var rows []int
	for row := range s.cells {
		if s.LiteralRowKey(row) == key {
			rows = append(rows, row)
		}
	}
	return rows
}
