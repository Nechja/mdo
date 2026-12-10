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
