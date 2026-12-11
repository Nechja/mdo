package sheet

import (
	"regexp"
	"strings"
)

const scaledDecimals = 4

func placesFor(f float64, least int) int {
	places := least
	for places < scaledDecimals && roundHalfAway(f, places) != roundHalfAway(f, scaledDecimals) {
		places++
	}
	return places
}

var measured = regexp.MustCompile(`^([+-]?[0-9][0-9.,\x{00a0}\x{202f}]*)(\s*)(\pL[\pL.]*)$`)

func (s *Sheet) scaledNumber(text string, factor float64) (string, bool) {
	value := localLiteral(text, s.decimalComma)
	if value.Kind != KindNumber || value.Layout == LayoutDate {
		return "", false
	}
	value.Num *= factor
	if strings.HasSuffix(text, "%") {
		return LocalNumber(FormatValue(Number(value.Num*100), scaledDecimals), s.decimalComma) + "%", true
	}
	if value.Layout == LayoutGrouped || value.Layout == LayoutPlaces {
		value.Places = placesFor(value.Num, value.Places)
	}
	return LocalNumber(FormatValue(value, scaledDecimals), s.decimalComma), true
}

func (s *Sheet) ScaleCell(ref Ref, factor float64) bool {
	if !s.Contains(ref) || s.IsFormula(ref) {
		return false
	}
	scaled, ok := s.scaledText(literalText(s.Text(ref)), factor)
	if !ok {
		return false
	}
	_, err := s.SetCell(ref, scaled)
	return err == nil
}

func (s *Sheet) scaledText(text string, factor float64) (string, bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", false
	}
	if scaled, ok := s.scaledNumber(trimmed, factor); ok {
		return scaled, true
	}
	m := measured.FindStringSubmatch(trimmed)
	if m == nil {
		return "", false
	}
	amount := localLiteral(m[1], s.decimalComma)
	if amount.Kind != KindNumber || amount.Layout == LayoutDate || amount.Layout == LayoutCurrency {
		return "", false
	}
	return LocalNumber(FormatValue(Number(amount.Num*factor), scaledDecimals), s.decimalComma) + m[2] + m[3], true
}

func (s *Sheet) ParseFactor(text string) (float64, bool) {
	trimmed := strings.TrimSpace(text)
	for _, sign := range []string{"×", "x", "X", "*"} {
		trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, sign))
	}
	value := localLiteral(trimmed, s.decimalComma)
	if value.Kind != KindNumber || value.Layout == LayoutDate || value.Layout == LayoutCurrency {
		return 0, false
	}
	return value.Num, true
}
