package sheet

import (
	"strconv"
	"strings"
	"time"
)

var emphasisMarkers = []string{"**", "__", "~~", "*", "_"}

func unwrapEmphasis(text string) (prefix, inner, suffix string) {
	inner = text
	for {
		stripped := false
		for _, marker := range emphasisMarkers {
			if len(inner) > 2*len(marker) && strings.HasPrefix(inner, marker) && strings.HasSuffix(inner, marker) {
				prefix += marker
				suffix = marker + suffix
				inner = inner[len(marker) : len(inner)-len(marker)]
				stripped = true
				break
			}
		}
		if !stripped {
			return prefix, inner, suffix
		}
	}
}

func ParseLiteral(text string) Value {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return Empty()
	}
	_, plain, _ := unwrapEmphasis(trimmed)
	plain = strings.TrimSpace(plain)
	switch strings.ToLower(plain) {
	case "true":
		return Boolean(true)
	case "false":
		return Boolean(false)
	}
	if serial, ok := parseISODate(plain); ok {
		return Date(serial)
	}
	if amount, ok := parseAmount(plain); ok {
		switch {
		case amount.unit != "":
			return Currency(amount.number, amount.unit, amount.places)
		case amount.grouped:
			return Grouped(amount.number, amount.places)
		}
		return Number(amount.number)
	}
	return String(trimmed)
}

func cutSign(s string) (string, bool, bool) {
	switch {
	case strings.HasPrefix(s, "-"):
		return strings.TrimSpace(s[1:]), true, true
	case strings.HasPrefix(s, "−"):
		return strings.TrimSpace(s[len("−"):]), true, true
	case strings.HasPrefix(s, "+"):
		return strings.TrimSpace(s[1:]), false, true
	}
	return s, false, false
}

var currencySymbols = []string{"$", "€", "£", "¥"}

func cutCurrencyPrefix(s string) (string, string) {
	for _, symbol := range currencySymbols {
		if strings.HasPrefix(s, symbol) {
			return strings.TrimSpace(s[len(symbol):]), symbol
		}
	}
	return s, ""
}

func cutCurrencySuffix(s string) (string, string) {
	for _, symbol := range currencySymbols {
		if strings.HasSuffix(s, symbol) {
			return strings.TrimSpace(s[:len(s)-len(symbol)]), symbol
		}
	}
	return s, ""
}

type amount struct {
	number  float64
	unit    string
	places  int
	grouped bool
}

func fractionDigits(digits string) int {
	_, fraction, found := strings.Cut(digits, ".")
	if !found || strings.ContainsAny(fraction, "eE") {
		return 0
	}
	return len(fraction)
}

func cutAccounting(s string) (string, bool) {
	if len(s) > 2 && strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		return strings.TrimSpace(s[1 : len(s)-1]), true
	}
	return s, false
}

var groupSpaces = strings.NewReplacer("\u00a0", ",", "\u2009", ",", "\u202f", ",")

func groupedByCommas(s string) string {
	if strings.Contains(s, ",") {
		return s
	}
	return groupSpaces.Replace(s)
}

func parseNumber(s string) (float64, bool) {
	a, ok := parseAmount(s)
	return a.number, ok
}

func parseAmount(s string) (amount, bool) {
	s, accounting := cutAccounting(s)
	s, negative, signed := cutSign(s)
	s, unit := cutCurrencyPrefix(s)
	if !accounting {
		s, accounting = cutAccounting(s)
	}
	if unit != "" && !signed {
		s, negative, signed = cutSign(s)
	}
	if accounting && signed {
		return amount{}, false
	}
	percent := false
	if strings.HasSuffix(s, "%") {
		percent = true
		unit = ""
		s = strings.TrimSpace(s[:len(s)-1])
	} else if unit == "" {
		if s, unit = cutCurrencySuffix(s); unit != "" {
			unit = " " + unit
		}
	}
	grouped := !percent && strings.Contains(groupedByCommas(s), ",")
	digits, ok := canonicalNumber(groupedByCommas(s))
	if !ok {
		return amount{}, false
	}
	number, err := strconv.ParseFloat(digits, 64)
	if err != nil {
		return amount{}, false
	}
	if percent {
		number = roundSignificant(number / 100)
	}
	if negative || accounting {
		number = -number
	}
	return amount{number: number, unit: unit, places: fractionDigits(digits), grouped: grouped}, true
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return true
}

func canonicalNumber(s string) (string, bool) {
	var b strings.Builder
	i := 0
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	integerDigits := i
	b.WriteString(s[:i])
	if i < len(s) && s[i] == ',' && (integerDigits == 0 || integerDigits > 3) {
		return "", false
	}
	for i < len(s) && s[i] == ',' {
		if i+4 > len(s) || !allDigits(s[i+1:i+4]) {
			return "", false
		}
		if i+4 < len(s) && isDigit(s[i+4]) {
			return "", false
		}
		b.WriteString(s[i+1 : i+4])
		i += 4
	}
	fractionDigits := 0
	if i < len(s) && s[i] == '.' {
		b.WriteByte('.')
		i++
		start := i
		for i < len(s) && isDigit(s[i]) {
			i++
		}
		fractionDigits = i - start
		b.WriteString(s[start:i])
	}
	if integerDigits == 0 && fractionDigits == 0 {
		return "", false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		b.WriteByte('e')
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			b.WriteByte(s[i])
			i++
		}
		start := i
		for i < len(s) && isDigit(s[i]) {
			i++
		}
		if i == start {
			return "", false
		}
		b.WriteString(s[start:i])
	}
	if i != len(s) {
		return "", false
	}
	return b.String(), true
}

const secondsPerDay = 86400

var serialEpoch = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)

var dateLayouts = []string{
	"2006-01-02",
	"2006-01-02 15:04",
	"2006-01-02T15:04",
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05",
}

func parseISODate(s string) (float64, bool) {
	if len(s) < 10 || len(s) > 19 || s[4] != '-' || s[7] != '-' {
		return 0, false
	}
	for _, layout := range dateLayouts {
		if len(layout) != len(s) {
			continue
		}
		if t, err := time.Parse(layout, s); err == nil {
			return timeToSerial(t), true
		}
	}
	return 0, false
}

func timeToSerial(t time.Time) float64 {
	_, offset := t.Zone()
	seconds := t.Unix() + int64(offset) - serialEpoch.Unix()
	return float64(seconds) / secondsPerDay
}

const (
	minDateSerial = -693593
	maxDateSerial = 2958465
)

func serialToTime(serial float64) (time.Time, bool) {
	if !(serial >= minDateSerial && serial <= maxDateSerial+1) {
		return time.Time{}, false
	}
	seconds := int64(serial*secondsPerDay + 0.5)
	if serial < 0 {
		seconds = int64(serial*secondsPerDay - 0.5)
	}
	return time.Unix(serialEpoch.Unix()+seconds, 0).UTC(), true
}
