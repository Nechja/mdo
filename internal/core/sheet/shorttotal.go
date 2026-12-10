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
}

func (t ShortTotal) Extended() string {
	first, _, _ := strings.Cut(t.Range, ":")
	return first + ":" + ColumnName(t.Cell.Col) + strconv.Itoa(t.Through+1)
}

var columnSummaryFormula = regexp.MustCompile(`(?i)^\s*=\s*(?:SUM|AVERAGE|AVG|MEDIAN|MIN|MAX|COUNT)\(\s*([A-Z]{1,3})(\d+)\s*:\s*([A-Z]{1,3})(\d+)\s*\)\s*$`)

type columnSummary struct {
	first, last int
	lastAt      [2]int
}

func (s *Sheet) columnSummaryAt(ref Ref) (columnSummary, bool) {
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
	first, errFirst := strconv.Atoi(text[m[4]:m[5]])
	last, errLast := strconv.Atoi(text[m[8]:m[9]])
	if !okFirst || !okLast || errFirst != nil || errLast != nil || firstCol != ref.Col || lastCol != ref.Col {
		return columnSummary{}, false
	}
	first, last = first-1, last-1
	if first < 1 || last < first || last >= ref.Row {
		return columnSummary{}, false
	}
	return columnSummary{first: first, last: last, lastAt: [2]int{m[8], m[9]}}, true
}

func (s *Sheet) endSummaryAt(ref Ref, summary columnSummary, last int) error {
	text := s.Text(ref)
	_, err := s.SetCell(ref, text[:summary.lastAt[0]]+strconv.Itoa(last+1)+text[summary.lastAt[1]:])
	return err
}

func (s *Sheet) ShortTotals() []ShortTotal {
	var out []ShortTotal
	for row := 2; row < len(s.cells); row++ {
		for col := 0; col < s.columns; col++ {
			if t, ok := s.ShortTotalAt(Ref{Col: col, Row: row}); ok {
				out = append(out, t)
			}
		}
	}
	return out
}

func (s *Sheet) ShortTotalAt(ref Ref) (ShortTotal, bool) {
	summary, ok := s.columnSummaryAt(ref)
	if !ok || summary.last >= ref.Row-1 {
		return ShortTotal{}, false
	}
	for row := summary.last + 1; row < ref.Row; row++ {
		at := Ref{Col: ref.Col, Row: row}
		if s.Value(at).Kind != KindNumber || s.summarisesRowsAbove(at) {
			return ShortTotal{}, false
		}
	}
	name := ColumnName(ref.Col)
	return ShortTotal{Cell: ref, Range: name + strconv.Itoa(summary.first+1) + ":" + name + strconv.Itoa(summary.last+1), From: summary.last + 1, Through: ref.Row - 1}, true
}

func (s *Sheet) ExtendTotal(t ShortTotal) error {
	found, ok := s.ShortTotalAt(t.Cell)
	if !ok || found != t {
		return ErrOutOfRange
	}
	summary, _ := s.columnSummaryAt(t.Cell)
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
