package sheet

import "strings"

func shownDigits(text string, comma bool) (int, bool) {
	separator := "."
	if comma {
		separator = ","
	}
	if strings.ContainsAny(text, "eE") {
		return 0, false
	}
	_, fraction, found := strings.Cut(text, separator)
	if !found {
		return 0, true
	}
	return len(fraction), true
}

func padDecimals(text string, places int, comma bool) string {
	digits, ok := shownDigits(text, comma)
	if !ok || digits >= places {
		return text
	}
	if digits == 0 {
		if comma {
			text += ","
		} else {
			text += "."
		}
	}
	return text + strings.Repeat("0", places-digits)
}

func (s *Sheet) paddable(ref Ref) bool {
	value := s.Value(ref)
	return ref.Row > 0 && s.IsFormula(ref) && value.Kind == KindNumber && value.Layout == LayoutGeneral
}

func (s *Sheet) ColumnPlaces(col int) int {
	places := 0
	for row := 1; row < len(s.cells); row++ {
		ref := Ref{Col: col, Row: row}
		if value := s.Value(ref); value.Kind != KindNumber || value.Layout != LayoutGeneral {
			continue
		}
		if digits, ok := shownDigits(s.Display(ref), s.decimalComma); ok {
			places = max(places, digits)
		}
		if s.paddable(ref) {
			places = max(places, s.inputPlaces(ref))
		}
	}
	return min(places, s.maxDecimals)
}

func (s *Sheet) inputPlaces(ref Ref) int {
	places := 0
	for _, input := range s.Precedents(ref) {
		value := s.Value(input)
		if s.IsFormula(input) || value.Kind != KindNumber || value.Layout != LayoutGeneral {
			continue
		}
		if digits, ok := shownDigits(s.Display(input), s.decimalComma); ok {
			places = max(places, digits)
		}
	}
	return places
}

func (s *Sheet) ShownWith(ref Ref, places int) string {
	text := s.Display(ref)
	if places > 0 && s.paddable(ref) {
		return padDecimals(text, places, s.decimalComma)
	}
	return text
}

func (s *Sheet) Shown(ref Ref) string { return s.ShownWith(ref, s.ColumnPlaces(ref.Col)) }

func (s *Sheet) AdoptColumnFormat(ref Ref) bool {
	text, value := s.Text(ref), s.Value(ref)
	if ref.Row < 1 || s.IsFormula(ref) || value.Kind != KindNumber || strings.ContainsAny(text, "%eE") {
		return false
	}
	if value.Layout != LayoutGeneral && value.Layout != LayoutGrouped {
		return false
	}
	unit, places, ok := s.columnCurrency(ref)
	if !ok {
		return false
	}
	typed, _ := shownDigits(text, s.decimalComma)
	adopted := LocalNumber(FormatValue(Currency(value.Num, unit, max(places, typed)), s.maxDecimals), s.decimalComma)
	_, err := s.SetCell(ref, adopted)
	return err == nil
}

func (s *Sheet) columnCurrency(except Ref) (unit string, places int, ok bool) {
	count := 0
	for row := 1; row < len(s.cells); row++ {
		ref := Ref{Col: except.Col, Row: row}
		if row == except.Row || s.Text(ref) == "" || s.IsFormula(ref) {
			continue
		}
		value := s.Value(ref)
		if value.Kind != KindNumber {
			continue
		}
		if value.Layout != LayoutCurrency || unit != "" && value.Unit != unit {
			return "", 0, false
		}
		unit, places, count = value.Unit, max(places, value.Places), count+1
	}
	return unit, places, count >= 2
}
