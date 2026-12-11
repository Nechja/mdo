package sheet

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type ShortTotal struct {
	Cell    Ref
	Range   string
	From    int
	Through int
	Across  bool
}

func (t ShortTotal) Extended() string {
	first, _, _ := strings.Cut(t.Range, ":")
	if t.Across {
		return first + ":" + ColumnName(t.Through) + strconv.Itoa(t.Cell.Row+1)
	}
	return first + ":" + ColumnName(t.Cell.Col) + strconv.Itoa(t.Through+1)
}

var columnSummaryFormula = regexp.MustCompile(`(?i)^\s*=\s*(?:SUM|AVERAGE|AVG|MEDIAN|MIN|MAX|COUNT)\(\s*([A-Z]{1,3})(\d+)\s*:\s*([A-Z]{1,3})(\d+)\s*\)\s*$`)

type columnSummary struct {
	first, last int
	lastAt      [2]int
	across      bool
}

func (s *Sheet) summaryAt(ref Ref) (columnSummary, bool) {
	if !s.Contains(ref) || !s.IsFormula(ref) {
		return columnSummary{}, false
	}
	text := s.Text(ref)
	m := columnSummaryFormula.FindStringSubmatchIndex(text)
	if m == nil {
		return columnSummary{}, false
	}
	firstCol, okFirst := ColumnIndex(text[m[2]:m[3]])
	lastCol, okLast := ColumnIndex(text[m[6]:m[7]])
	firstRow, errFirst := strconv.Atoi(text[m[4]:m[5]])
	lastRow, errLast := strconv.Atoi(text[m[8]:m[9]])
	if !okFirst || !okLast || errFirst != nil || errLast != nil {
		return columnSummary{}, false
	}
	firstRow, lastRow = firstRow-1, lastRow-1
	switch {
	case firstCol == ref.Col && lastCol == ref.Col && firstRow >= 1 && firstRow <= lastRow && lastRow < ref.Row:
		return columnSummary{first: firstRow, last: lastRow, lastAt: [2]int{m[8], m[9]}}, true
	case firstRow == ref.Row && lastRow == ref.Row && firstCol < lastCol && lastCol < ref.Col:
		return columnSummary{first: firstCol, last: lastCol, lastAt: [2]int{m[6], m[7]}, across: true}, true
	}
	return columnSummary{}, false
}

func (s *Sheet) columnSummaryAt(ref Ref) (columnSummary, bool) {
	summary, ok := s.summaryAt(ref)
	return summary, ok && !summary.across
}

func (s *Sheet) endSummaryAt(ref Ref, summary columnSummary, last int) error {
	text := s.Text(ref)
	end := strconv.Itoa(last + 1)
	if summary.across {
		end = ColumnName(last)
	}
	_, err := s.SetCell(ref, text[:summary.lastAt[0]]+end+text[summary.lastAt[1]:])
	return err
}

func (s *Sheet) ShortTotals() []ShortTotal {
	var out []ShortTotal
	for row := 1; row < len(s.cells); row++ {
		for col := 0; col < s.columns; col++ {
			if t, ok := s.ShortTotalAt(Ref{Col: col, Row: row}); ok {
				out = append(out, t)
			}
		}
	}
	return out
}

func (s *Sheet) ShortTotalAt(ref Ref) (ShortTotal, bool) {
	summary, ok := s.summaryAt(ref)
	if !ok {
		return ShortTotal{}, false
	}
	end, gap, summarises := s.gapOf(ref, summary)
	if !summary.across {
		end = s.sameKindUntil(ref, summary, end)
	}
	if summary.last >= end-1 {
		return ShortTotal{}, false
	}
	for i := summary.last + 1; i < end; i++ {
		at := gap(i)
		if s.Value(at).Kind != KindNumber || summarises(at) {
			return ShortTotal{}, false
		}
	}
	first, last := Ref{Col: ref.Col, Row: summary.first}, Ref{Col: ref.Col, Row: summary.last}
	if summary.across {
		first, last = Ref{Col: summary.first, Row: ref.Row}, Ref{Col: summary.last, Row: ref.Row}
	}
	return ShortTotal{Cell: ref, Range: first.String() + ":" + last.String(), From: summary.last + 1, Through: end - 1, Across: summary.across}, true
}

func (s *Sheet) gapOf(ref Ref, summary columnSummary) (int, func(i int) Ref, func(Ref) bool) {
	if summary.across {
		return ref.Col, func(i int) Ref { return Ref{Col: i, Row: ref.Row} }, s.summarisesColumnsLeft
	}
	return ref.Row, func(i int) Ref { return Ref{Col: ref.Col, Row: i} }, s.summarisesRowsAbove
}

func (s *Sheet) sameKindUntil(total Ref, summary columnSummary, end int) int {
	var itemColumns []int
	for col := 0; col < s.columns; col++ {
		if col == total.Col || s.Text(Ref{Col: col, Row: total.Row}) != "" {
			continue
		}
		filled := true
		for row := summary.first; row <= summary.last && filled; row++ {
			filled = s.Text(Ref{Col: col, Row: row}) != ""
		}
		if filled {
			itemColumns = append(itemColumns, col)
		}
	}
	if len(itemColumns) == 0 {
		return end
	}
	for row := summary.last + 1; row < end; row++ {
		if !slices.ContainsFunc(itemColumns, func(col int) bool { return s.Text(Ref{Col: col, Row: row}) != "" }) {
			return row
		}
	}
	return end
}

func (s *Sheet) LeftOutNumbers(ref Ref) int {
	summary, ok := s.summaryAt(ref)
	if !ok {
		return 0
	}
	end, gap, summarises := s.gapOf(ref, summary)
	count := 0
	for i := summary.last + 1; i < end; i++ {
		if at := gap(i); s.Value(at).Kind == KindNumber && !summarises(at) {
			count++
		}
	}
	return count
}

func (s *Sheet) ExtendTotal(t ShortTotal) error {
	found, ok := s.ShortTotalAt(t.Cell)
	if !ok || found != t {
		return ErrOutOfRange
	}
	summary, _ := s.summaryAt(t.Cell)
	return s.endSummaryAt(t.Cell, summary, t.Through)
}

func (s *Sheet) TotalsCounting(ref Ref) []Ref {
	summary, ok := s.columnSummaryAt(ref)
	if !ok || summary.last != ref.Row-1 {
		return nil
	}
	var out []Ref
	for row := ref.Row + 1; row < len(s.cells); row++ {
		total := Ref{Col: ref.Col, Row: row}
		if t, ok := s.columnSummaryAt(total); ok && t.last == ref.Row && t.first < ref.Row {
			out = append(out, total)
		}
	}
	return out
}

func (s *Sheet) LeaveOutOfTotal(total Ref, row int) error {
	summary, ok := s.columnSummaryAt(total)
	if !ok || summary.last != row || summary.first >= row || !slices.Contains(s.TotalsCounting(Ref{Col: total.Col, Row: row}), total) {
		return ErrOutOfRange
	}
	return s.endSummaryAt(total, summary, row-1)
}

func (s *Sheet) SumsAcross(ref Ref) bool {
	summary, ok := s.summaryAt(ref)
	return ok && summary.across
}
