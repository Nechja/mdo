package sheet

import (
	"regexp"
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

var aggregateRange = regexp.MustCompile(`(?i)\b(?:SUM|AVERAGE)\(\s*([A-Z]{1,3})(\d+)\s*:\s*([A-Z]{1,3})(\d+)\s*\)`)

func (s *Sheet) ShortTotals() []ShortTotal {
	var out []ShortTotal
	for row := 2; row < len(s.cells); row++ {
		for col := 0; col < s.columns; col++ {
			if t, ok := s.shortTotalAt(Ref{Col: col, Row: row}); ok {
				out = append(out, t)
			}
		}
	}
	return out
}

func (s *Sheet) ShortTotalAt(ref Ref) (ShortTotal, bool) {
	if !s.Contains(ref) {
		return ShortTotal{}, false
	}
	return s.shortTotalAt(ref)
}

func (s *Sheet) shortTotalAt(ref Ref) (ShortTotal, bool) {
	if !s.IsFormula(ref) {
		return ShortTotal{}, false
	}
	for _, m := range aggregateRange.FindAllStringSubmatchIndex(s.Text(ref), -1) {
		if t, ok := s.shortRange(ref, s.Text(ref), m); ok {
			return t, true
		}
	}
	return ShortTotal{}, false
}

func (s *Sheet) shortRange(ref Ref, text string, m []int) (ShortTotal, bool) {
	firstCol, okFirst := ColumnIndex(text[m[2]:m[3]])
	lastCol, okLast := ColumnIndex(text[m[6]:m[7]])
	first, errFirst := strconv.Atoi(text[m[4]:m[5]])
	last, errLast := strconv.Atoi(text[m[8]:m[9]])
	if !okFirst || !okLast || errFirst != nil || errLast != nil || firstCol != lastCol || firstCol != ref.Col {
		return ShortTotal{}, false
	}
	first, last = first-1, last-1
	if first < 1 || last < first || last >= ref.Row-1 {
		return ShortTotal{}, false
	}
	for row := last + 1; row < ref.Row; row++ {
		at := Ref{Col: ref.Col, Row: row}
		if s.IsFormula(at) || s.Value(at).Kind != KindNumber {
			return ShortTotal{}, false
		}
	}
	name := ColumnName(firstCol)
	return ShortTotal{Cell: ref, Range: name + strconv.Itoa(first+1) + ":" + name + strconv.Itoa(last+1), From: last + 1, Through: ref.Row - 1}, true
}

func (s *Sheet) ExtendTotal(t ShortTotal) error {
	if !s.Contains(t.Cell) {
		return ErrOutOfRange
	}
	text := s.Text(t.Cell)
	for _, m := range aggregateRange.FindAllStringSubmatchIndex(text, -1) {
		found, ok := s.shortRange(t.Cell, text, m)
		if !ok || found != t {
			continue
		}
		_, err := s.SetCell(t.Cell, text[:m[8]]+strconv.Itoa(t.Through+1)+text[m[9]:])
		return err
	}
	return ErrOutOfRange
}
