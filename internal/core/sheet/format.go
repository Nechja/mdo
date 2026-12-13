package sheet

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const significantDigits = 15

func roundSignificant(f float64) float64 {
	if f == 0 || math.IsNaN(f) || math.IsInf(f, 0) {
		return f
	}
	rounded, err := strconv.ParseFloat(strconv.FormatFloat(f, 'g', significantDigits, 64), 64)
	if err != nil {
		return f
	}
	return rounded
}

func formatGeneral(f float64) string {
	f = roundSignificant(f)
	magnitude := math.Abs(f)
	if f == 0 {
		return "0"
	}
	if magnitude >= 1e15 || magnitude < 1e-9 {
		return strconv.FormatFloat(f, 'g', significantDigits, 64)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func trimFraction(text string) string {
	if !strings.Contains(text, ".") {
		return text
	}
	text = strings.TrimRight(text, "0")
	return strings.TrimSuffix(text, ".")
}

func formatDecimal(f float64, maxDecimals int) string {
	f = roundSignificant(f)
	if f == 0 {
		return "0"
	}
	if maxDecimals < 0 || maxDecimals >= significantDigits || math.Abs(f) >= 1e15 {
		return formatGeneral(f)
	}
	text := trimFraction(strconv.FormatFloat(roundHalfAway(f, maxDecimals), 'f', maxDecimals, 64))
	if text == "0" || text == "-0" {
		return strconv.FormatFloat(f, 'g', max(maxDecimals, 1), 64)
	}
	return text
}

func roundHalfAway(f float64, places int) float64 {
	if places > significantDigits {
		return f
	}
	scale := math.Pow(10, float64(places))
	scaled := roundSignificant(f * scale)
	if math.IsInf(scaled, 0) || math.IsNaN(scaled) {
		return f
	}
	return math.Round(scaled) / scale
}

func formatDate(serial float64) string {
	t, ok := serialToTime(serial)
	if !ok {
		return formatGeneral(serial)
	}
	switch {
	case t.Second() != 0:
		return t.Format("2006-01-02 15:04:05")
	case t.Hour() != 0 || t.Minute() != 0:
		return t.Format("2006-01-02 15:04")
	}
	return t.Format("2006-01-02")
}

func FormatValue(v Value, maxDecimals int) string {
	if v.Kind != KindNumber {
		return v.ToText()
	}
	switch v.Layout {
	case LayoutDate:
		return formatDate(v.Num)
	case LayoutPlaces:
		return formatDecimal(v.Num, min(max(v.Places, 0), significantDigits))
	case LayoutCurrency:
		return formatMoney(v.Num, v.Unit, v.Places)
	case LayoutGrouped:
		return formatGrouped(v.Num, v.Places)
	case LayoutPercent:
		return formatDecimal(roundSignificant(v.Num*100), maxDecimals) + "%"
	}
	return formatDecimal(v.Num, maxDecimals)
}

func formatGrouped(f float64, places int) string {
	f = roundSignificant(f)
	if math.Abs(f) >= 1e15 {
		return formatGeneral(f)
	}
	rounded := roundHalfAway(f, places)
	integer, fraction, _ := strings.Cut(strconv.FormatFloat(math.Abs(rounded), 'f', places, 64), ".")
	text := groupThousands(integer)
	if fraction != "" {
		text += "." + fraction
	}
	if rounded < 0 {
		return "-" + text
	}
	return text
}

func formatMoney(f float64, unit string, places int) string {
	f = roundSignificant(f)
	if math.Abs(f) >= 1e15 {
		return formatGeneral(f)
	}
	places = min(max(places, 2), 6)
	if strings.Contains(unit, "¥") {
		places = 0
	}
	rounded := roundHalfAway(f, places)
	text := strconv.FormatFloat(math.Abs(rounded), 'f', places, 64)
	integer, fraction, _ := strings.Cut(text, ".")
	money := groupThousands(integer)
	if fraction != "" {
		money += "." + fraction
	}
	if strings.HasPrefix(unit, " ") {
		money += unit
	} else {
		money = unit + money
	}
	if rounded < 0 {
		return "-" + money
	}
	return money
}

func isDatePattern(pattern string) bool {
	lower := strings.ToLower(pattern)
	return !strings.ContainsAny(lower, "0#") && strings.ContainsAny(lower, "ydmhs")
}

func FormatPattern(v Value, pattern string) string {
	number, numeric := v.ToNumber()
	if v.Kind == KindString && !numeric || v.Kind == KindError {
		return v.Str
	}
	if isDatePattern(pattern) {
		if t, ok := serialToTime(number); ok {
			return formatDatePattern(t, pattern)
		}
		return formatGeneral(number)
	}
	return formatNumberPattern(number, pattern)
}

func formatNumberPattern(f float64, pattern string) string {
	first := strings.IndexAny(pattern, "0#")
	if first < 0 {
		return pattern
	}
	last := strings.LastIndexAny(pattern, "0#")
	prefix, body, suffix := pattern[:first], pattern[first:last+1], pattern[last+1:]
	for range strings.Count(pattern, "%") {
		f *= 100
	}
	integerPattern, fractionPattern, _ := strings.Cut(body, ".")
	decimals := min(strings.Count(fractionPattern, "0")+strings.Count(fractionPattern, "#"), significantDigits)
	requiredDecimals := strings.Count(fractionPattern, "0")
	requiredIntegers := strings.Count(integerPattern, "0")

	rounded := roundHalfAway(roundSignificant(f), decimals)
	text := strconv.FormatFloat(math.Abs(rounded), 'f', decimals, 64)
	integer, fraction, _ := strings.Cut(text, ".")
	for len(fraction) > requiredDecimals && strings.HasSuffix(fraction, "0") {
		fraction = fraction[:len(fraction)-1]
	}
	if integer == "0" && requiredIntegers == 0 {
		integer = ""
	}
	for len(integer) < requiredIntegers {
		integer = "0" + integer
	}
	if strings.Contains(integerPattern, ",") {
		integer = groupThousands(integer)
	}
	var b strings.Builder
	if rounded < 0 {
		b.WriteByte('-')
	}
	b.WriteString(prefix)
	b.WriteString(integer)
	if fraction != "" {
		b.WriteByte('.')
		b.WriteString(fraction)
	}
	b.WriteString(suffix)
	return b.String()
}

func groupThousands(digits string) string {
	if len(digits) <= 3 {
		return digits
	}
	var b strings.Builder
	lead := len(digits) % 3
	if lead > 0 {
		b.WriteString(digits[:lead])
	}
	for i := lead; i < len(digits); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(digits[i : i+3])
	}
	return b.String()
}

type patternRun struct {
	letter byte
	text   string
}

func patternRuns(pattern string) []patternRun {
	var runs []patternRun
	for i := 0; i < len(pattern); {
		c := pattern[i]
		lower := c | 0x20
		if strings.IndexByte("ymdhs", lower) < 0 || c >= 0x80 {
			j := i + 1
			for j < len(pattern) && (pattern[j] >= 0x80 || strings.IndexByte("ymdhs", pattern[j]|0x20) < 0) {
				j++
			}
			runs = append(runs, patternRun{0, pattern[i:j]})
			i = j
			continue
		}
		j := i
		for j < len(pattern) && pattern[j]|0x20 == lower {
			j++
		}
		runs = append(runs, patternRun{lower, pattern[i:j]})
		i = j
	}
	return runs
}

func neighbourLetter(runs []patternRun, from, step int) byte {
	for i := from + step; i >= 0 && i < len(runs); i += step {
		if runs[i].letter != 0 {
			return runs[i].letter
		}
	}
	return 0
}

func formatDatePattern(t time.Time, pattern string) string {
	runs := patternRuns(pattern)
	var b strings.Builder
	for i, run := range runs {
		width := len(run.text)
		switch run.letter {
		case 'y':
			if width <= 2 {
				fmt.Fprintf(&b, "%02d", t.Year()%100)
			} else {
				fmt.Fprintf(&b, "%04d", t.Year())
			}
		case 'm':
			if neighbourLetter(runs, i, -1) == 'h' || neighbourLetter(runs, i, 1) == 's' {
				writePadded(&b, t.Minute(), width)
				break
			}
			switch {
			case width >= 4:
				b.WriteString(t.Month().String())
			case width == 3:
				b.WriteString(t.Month().String()[:3])
			default:
				writePadded(&b, int(t.Month()), width)
			}
		case 'd':
			switch {
			case width >= 4:
				b.WriteString(t.Weekday().String())
			case width == 3:
				b.WriteString(t.Weekday().String()[:3])
			default:
				writePadded(&b, t.Day(), width)
			}
		case 'h':
			writePadded(&b, t.Hour(), width)
		case 's':
			writePadded(&b, t.Second(), width)
		default:
			b.WriteString(run.text)
		}
	}
	return b.String()
}

func writePadded(b *strings.Builder, n, width int) {
	if width >= 2 {
		fmt.Fprintf(b, "%02d", n)
		return
	}
	b.WriteString(strconv.Itoa(n))
}
