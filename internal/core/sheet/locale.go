package sheet

import "strings"

func WithDecimalComma(on bool) Option {
	return func(s *Sheet) { s.decimalComma = on }
}

func (s *Sheet) DecimalComma() bool { return s.decimalComma }

var swapSeparators = strings.NewReplacer(".", ",", ",", ".")

func LocalNumber(text string, decimalComma bool) string {
	if !decimalComma {
		return text
	}
	return swapSeparators.Replace(text)
}

func localLiteral(text string, decimalComma bool) Value {
	if decimalComma && strings.ContainsAny(text, ".,") {
		if v := ParseLiteral(swapSeparators.Replace(text)); v.Kind == KindNumber && v.Layout != LayoutDate {
			return v
		}
	}
	return ParseLiteral(text)
}

func (s *Sheet) formatted(v Value) string {
	text := FormatValue(v, s.maxDecimals)
	if v.Kind == KindNumber && v.Layout != LayoutDate {
		return LocalNumber(text, s.decimalComma)
	}
	return text
}

var commaLocales = map[string]bool{
	"de": true, "fr": true, "es": true, "it": true, "nl": true, "pt": true, "ru": true, "pl": true,
	"sv": true, "da": true, "nb": true, "nn": true, "no": true, "fi": true, "cs": true, "sk": true,
	"tr": true, "id": true, "ro": true, "hu": true, "uk": true, "el": true, "hr": true, "sl": true,
	"bg": true, "lt": true, "lv": true, "et": true, "ca": true, "vi": true, "is": true, "sr": true,
}

func DocumentDecimalComma(lines []string) bool {
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return false
	}
	comma := false
	for _, line := range lines[1:] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "---" || trimmed == "..." {
			return comma
		}
		key, value, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "decimal", "decimal_separator":
			comma = value == ","
		case "number_locale", "locale":
			language, _, _ := strings.Cut(strings.ToLower(value), "-")
			language, _, _ = strings.Cut(language, "_")
			comma = commaLocales[language]
		}
	}
	return false
}
