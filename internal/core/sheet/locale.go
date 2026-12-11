package sheet

import (
	"strings"

	"mdoffice/internal/core/locale"
)

func WithDecimalComma(on bool) Option {
	return func(s *Sheet) { s.decimalComma = on }
}

func WithNumbers(n NumberStyle) Option {
	return func(s *Sheet) { s.decimalComma, s.group = n.Comma, n.Group }
}

func (s *Sheet) DecimalComma() bool { return s.decimalComma }

func (s *Sheet) Numbers() NumberStyle { return NumberStyle{Comma: s.decimalComma, Group: s.group} }

var swapSeparators = strings.NewReplacer(".", ",", ",", ".")

func LocalNumber(text string, decimalComma bool) string {
	if !decimalComma {
		return text
	}
	return swapSeparators.Replace(text)
}

func (s *Sheet) Localized(text string) string {
	text = LocalNumber(text, s.decimalComma)
	if s.decimalComma && s.group != "" && s.group != "." {
		text = strings.ReplaceAll(text, ".", s.group)
	}
	return text
}

func localLiteral(text string, decimalComma bool) Value {
	if decimalComma && strings.ContainsAny(text, ".,") {
		if v := ParseLiteral(swapSeparators.Replace(text)); v.Kind == KindNumber && v.Layout != LayoutDate {
			return v
		}
		if spaced := strings.ReplaceAll(text, " ", " "); spaced != text {
			if v := ParseLiteral(swapSeparators.Replace(spaced)); v.Kind == KindNumber && v.Layout != LayoutDate {
				return v
			}
		}
	}
	return ParseLiteral(text)
}

func (s *Sheet) formatted(v Value) string {
	text := FormatValue(v, s.maxDecimals)
	if v.Kind == KindNumber && v.Layout != LayoutDate {
		return s.Localized(text)
	}
	return text
}

type NumberStyle struct {
	Comma bool
	Group string
}

var commaLocales = map[string]bool{
	"de": true, "fr": true, "es": true, "it": true, "nl": true, "pt": true, "ru": true, "pl": true,
	"sv": true, "da": true, "nb": true, "nn": true, "no": true, "fi": true, "cs": true, "sk": true,
	"tr": true, "id": true, "ro": true, "hu": true, "uk": true, "el": true, "hr": true, "sl": true,
	"bg": true, "lt": true, "lv": true, "et": true, "ca": true, "vi": true, "is": true, "sr": true,
}

var periodTerritories = map[string]bool{
	"es_MX": true, "es_US": true, "es_GT": true, "es_HN": true, "es_SV": true, "es_NI": true,
	"es_PA": true, "es_DO": true, "es_PR": true, "es_PE": true, "de_CH": true, "de_LI": true,
	"it_CH": true,
}

var commaTerritories = map[string]bool{"en_ZA": true}

var spaceGroups = map[string]string{
	"fr": " ", "ru": " ", "pl": " ", "sv": " ", "nb": " ", "nn": " ",
	"no": " ", "fi": " ", "cs": " ", "sk": " ", "uk": " ", "hu": " ",
	"bg": " ", "lt": " ", "lv": " ", "et": " ",
}

func LocaleNumbers(l locale.Locale) NumberStyle {
	key := l.Language + "_" + l.Territory
	comma := commaLocales[l.Language] && !periodTerritories[key] || commaTerritories[key]
	if !comma {
		return NumberStyle{}
	}
	group := "."
	if space, ok := spaceGroups[l.Language]; ok {
		group = space
	}
	if key == "pt_PT" {
		group = " "
	}
	return NumberStyle{Comma: true, Group: group}
}

func frontMatterNumbers(lines []string) (NumberStyle, bool) {
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return NumberStyle{}, false
	}
	var style NumberStyle
	found := false
	for _, line := range lines[1:] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "---" || trimmed == "..." {
			return style, found
		}
		key, value, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "decimal", "decimal_separator":
			style.Comma, found = value == ",", true
			if style.Comma && style.Group == "" {
				style.Group = "."
			}
		case "number_locale", "locale":
			style, found = LocaleNumbers(locale.Parse(value)), true
		}
	}
	return NumberStyle{}, false
}

func DocumentDecimalComma(lines []string) bool {
	style, _ := frontMatterNumbers(lines)
	return style.Comma
}

func DocumentNumbers(lines []string, l locale.Locale) NumberStyle {
	if style, ok := frontMatterNumbers(lines); ok {
		return style
	}
	style := LocaleNumbers(l)
	if style.Comma && writtenWithPeriods(lines) {
		return NumberStyle{}
	}
	return style
}

func writtenWithPeriods(lines []string) bool {
	periods, commas := 0, 0
	for _, span := range FindTables(lines) {
		for _, line := range lines[span.First+2 : span.End] {
			for _, cell := range splitRow(tableBody(line)) {
				switch numberEvidence(strings.TrimSpace(cell)) {
				case 1:
					periods++
				case -1:
					commas++
				}
			}
		}
	}
	return periods > 0 && commas == 0
}

func numberEvidence(text string) int {
	if text == "" || strings.HasPrefix(text, "=") || !strings.ContainsAny(text, ".,") {
		return 0
	}
	plain := ParseLiteral(text)
	swapped := ParseLiteral(swapSeparators.Replace(text))
	period := plain.Kind == KindNumber && plain.Layout != LayoutDate
	comma := swapped.Kind == KindNumber && swapped.Layout != LayoutDate
	switch {
	case period && !comma:
		return 1
	case comma && !period:
		return -1
	}
	return 0
}

func looksNumeric(text string) bool {
	digits := false
	for _, r := range text {
		switch {
		case r >= '0' && r <= '9':
			digits = true
		case strings.ContainsRune(".,'   +-−$€£¥%", r):
		default:
			return false
		}
	}
	return digits
}

func (s *Sheet) TextPosingAsNumber(ref Ref) (Ref, string, bool) {
	if !s.IsFormula(ref) {
		return Ref{}, "", false
	}
	for _, input := range s.Precedents(ref) {
		if s.IsFormula(input) || s.Value(input).Kind != KindString {
			continue
		}
		if text := strings.TrimSpace(s.Text(input)); looksNumeric(text) {
			return input, text, true
		}
	}
	return Ref{}, "", false
}
