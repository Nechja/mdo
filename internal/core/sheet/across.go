package sheet

import (
	"errors"
	"strings"
)

var ErrUnnamedSheet = errors.New("sheet: name both sheets to move formulas between them")

type crossMove struct {
	source, destination rectangle
	deltaCol, deltaRow  int
	from, to            *Sheet
	missingName         bool
}

func cellBox(ref refNode) (rectangle, bool) {
	switch ref.kind {
	case areaCell:
		return rectangleOf(Ref{Col: ref.from.col, Row: ref.from.row}, Ref{Col: ref.from.col, Row: ref.from.row}), true
	case areaCells:
		return rectangleOf(Ref{Col: ref.from.col, Row: ref.from.row}, Ref{Col: ref.to.col, Row: ref.to.row}), true
	}
	return rectangle{}, false
}

func qualifiedStart(ref refNode) int {
	if ref.sheet != "" {
		return ref.nameStart
	}
	return ref.start
}

func (m *crossMove) shifted(ref refNode) string {
	ref.from.col, ref.from.row = ref.from.col+m.deltaCol, ref.from.row+m.deltaRow
	ref.to.col, ref.to.row = ref.to.col+m.deltaCol, ref.to.row+m.deltaRow
	return ref.text()
}

func (m *crossMove) named(s *Sheet) string {
	if s.name == "" {
		m.missingName = true
	}
	return s.name + "!"
}

func (m *crossMove) movedFormula(ref refNode) (refEdit, bool) {
	if !m.from.isOwnName(ref.sheet) {
		return refEdit{}, false
	}
	if box, ok := cellBox(ref); ok && m.source.covers(box) {
		return refEdit{qualifiedStart(ref), ref.end, m.shifted(ref)}, true
	}
	if ref.sheet != "" {
		return refEdit{}, false
	}
	return refEdit{ref.start, ref.end, m.named(m.from) + ref.text()}, true
}

func (m *crossMove) intoSource(ref refNode) (refEdit, bool) {
	if !m.from.isOwnName(ref.sheet) {
		return refEdit{}, false
	}
	if box, ok := cellBox(ref); ok && m.source.covers(box) {
		return refEdit{qualifiedStart(ref), ref.end, m.named(m.to) + m.shifted(ref)}, true
	}
	return refEdit{}, false
}

func (m *crossMove) overwritten(ref refNode) (refEdit, bool) {
	if box, ok := cellBox(ref); ok && m.destination.covers(box) {
		return refEdit{qualifiedStart(ref), ref.end, string(ErrorReference)}, true
	}
	return refEdit{}, false
}

func (m *crossMove) inDestination(ref refNode) (refEdit, bool) {
	if m.to.isOwnName(ref.sheet) {
		return m.overwritten(ref)
	}
	if m.from.name == "" || !strings.EqualFold(ref.sheet, m.from.name) {
		return refEdit{}, false
	}
	if box, ok := cellBox(ref); ok && m.source.covers(box) {
		return refEdit{qualifiedStart(ref), ref.end, m.shifted(ref)}, true
	}
	return refEdit{}, false
}

func (m *crossMove) elsewhere(ref refNode) (refEdit, bool) {
	switch {
	case ref.sheet == "":
		return refEdit{}, false
	case m.to.name != "" && strings.EqualFold(ref.sheet, m.to.name):
		return m.overwritten(ref)
	case m.from.name != "" && strings.EqualFold(ref.sheet, m.from.name):
		if box, ok := cellBox(ref); ok && m.source.covers(box) {
			return refEdit{qualifiedStart(ref), ref.end, m.named(m.to) + m.shifted(ref)}, true
		}
	}
	return refEdit{}, false
}

func planTexts(s *Sheet, skip *rectangle, edit func(ref refNode) (refEdit, bool)) [][]string {
	out := make([][]string, len(s.cells))
	for row, texts := range s.cells {
		out[row] = make([]string, len(texts))
		for col, text := range texts {
			if skip != nil && skip.covers(rectangle{col, row, col, row}) {
				out[row][col] = ""
				continue
			}
			out[row][col] = rewriteRefs(text, s.formulas[row*s.columns+col], edit)
		}
	}
	return out
}

func (w *Workbook) MoveRangeAcross(from int, first, last Ref, to int, at Ref) error {
	if from == to {
		return w.MoveRange(from, first, last, at)
	}
	if from < 0 || from >= len(w.sheets) || to < 0 || to >= len(w.sheets) {
		return ErrOutOfRange
	}
	m := &crossMove{from: w.sheets[from], to: w.sheets[to], source: rectangleOf(first, last)}
	end := Ref{Col: at.Col + m.source.lastCol - m.source.firstCol, Row: at.Row + m.source.lastRow - m.source.firstRow}
	if !m.from.Contains(first) || !m.from.Contains(last) || !m.to.Contains(at) || !m.to.Contains(end) {
		return ErrOutOfRange
	}
	m.destination = rectangleOf(at, end)
	m.deltaCol, m.deltaRow = at.Col-m.source.firstCol, at.Row-m.source.firstRow

	block := make([][]string, m.source.lastRow-m.source.firstRow+1)
	for r := range block {
		row := m.source.firstRow + r
		for col := m.source.firstCol; col <= m.source.lastCol; col++ {
			block[r] = append(block[r], rewriteRefs(m.from.cells[row][col], m.from.formulas[row*m.from.columns+col], m.movedFormula))
		}
	}
	plans := map[int][][]string{
		from: planTexts(m.from, &m.source, m.intoSource),
		to:   planTexts(m.to, &m.destination, m.inDestination),
	}
	for i, other := range w.sheets {
		if i != from && i != to {
			plans[i] = planTexts(other, nil, m.elsewhere)
		}
	}
	if m.missingName {
		return ErrUnnamedSheet
	}
	for i, texts := range plans {
		w.sheets[i].cells = texts
	}
	for r, texts := range block {
		copy(m.to.cells[at.Row+r][at.Col:], texts)
	}
	w.Recalculate()
	return nil
}
