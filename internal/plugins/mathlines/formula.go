package mathlines

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/sheet"
)

type area struct {
	col0, row0, col1, row1 int
}

func areaOf(a, b sheet.Ref) area {
	return area{min(a.Col, b.Col), min(a.Row, b.Row), max(a.Col, b.Col), max(a.Row, b.Row)}
}

func singleCell(ref sheet.Ref) area { return areaOf(ref, ref) }

func (a area) contains(ref sheet.Ref) bool {
	return ref.Col >= a.col0 && ref.Col <= a.col1 && ref.Row >= a.row0 && ref.Row <= a.row1
}

func (a area) single() bool { return a.col0 == a.col1 && a.row0 == a.row1 }

func (a area) columns() int { return a.col1 - a.col0 + 1 }

func (a area) rows() int { return a.row1 - a.row0 + 1 }

func (a area) first() sheet.Ref { return sheet.Ref{Col: a.col0, Row: a.row0} }

func (a area) last() sheet.Ref { return sheet.Ref{Col: a.col1, Row: a.row1} }

func (a area) text() string {
	if a.single() {
		return a.first().String()
	}
	return a.first().String() + ":" + a.last().String()
}

func (a area) clamp(columns, rows int) area {
	return area{
		min(max(a.col0, 0), columns-1), min(max(a.row0, 0), rows-1),
		min(max(a.col1, 0), columns-1), min(max(a.row1, 0), rows-1),
	}
}

func parseArea(text string) (area, bool) {
	from, to, ranged := strings.Cut(strings.TrimSpace(text), ":")
	first, ok := sheet.ParseRef(strings.ReplaceAll(from, "$", ""))
	if !ok {
		return area{}, false
	}
	if !ranged {
		return singleCell(first), true
	}
	second, ok := sheet.ParseRef(strings.ReplaceAll(to, "$", ""))
	if !ok {
		return area{}, false
	}
	return areaOf(first, second), true
}

type refToken struct {
	start, end int
	area       area
	sheet      string
}

func formulaStart(text string) int {
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '=':
			return i
		case '*', '_', '~', ' ':
		default:
			return -1
		}
	}
	return -1
}

func isFormulaText(text string) bool { return formulaStart(text) >= 0 }

func isWordByte(c byte) bool {
	return c == '_' || c == '$' || c == '.' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= utf8.RuneSelf
}

func isWordStartByte(c byte) bool {
	return isWordByte(c) && c != '.' && !(c >= '0' && c <= '9')
}

func skipString(text string, i int) int {
	for i++; i < len(text); i++ {
		if text[i] != '"' {
			continue
		}
		if i+1 < len(text) && text[i+1] == '"' {
			i++
			continue
		}
		return i + 1
	}
	return len(text)
}

func wordEnd(text string, i int) int {
	for i < len(text) && isWordByte(text[i]) {
		i++
	}
	return i
}

func columnOnly(word string) (int, bool) {
	return sheet.ColumnIndex(strings.ReplaceAll(word, "$", ""))
}

func cellAddress(word string) (sheet.Ref, bool) {
	return sheet.ParseRef(strings.ReplaceAll(word, "$", ""))
}

func scanRefs(text string, rows int) []refToken {
	start := formulaStart(text)
	if start < 0 {
		return nil
	}
	var tokens []refToken
	qualifier := ""
	for i := start + 1; i < len(text); {
		c := text[i]
		switch {
		case c == '"':
			i = skipString(text, i)
		case isWordStartByte(c):
			end := wordEnd(text, i)
			word := text[i:end]
			switch {
			case end < len(text) && text[end] == '!':
				qualifier = word
				i = end + 1
				continue
			case end < len(text) && text[end] == '(':
			default:
				if token, ok := refTokenAt(text, i, end, word, rows); ok {
					token.sheet = qualifier
					tokens = append(tokens, token)
					end = token.end
				}
			}
			qualifier = ""
			i = end
		default:
			i++
		}
	}
	return tokens
}

func refTokenAt(text string, start, end int, word string, rows int) (refToken, bool) {
	rangeEnd := end
	second := ""
	if end+1 < len(text) && text[end] == ':' && isWordStartByte(text[end+1]) {
		rangeEnd = wordEnd(text, end+1)
		second = text[end+1 : rangeEnd]
	}
	if first, ok := cellAddress(word); ok {
		if last, ok := cellAddress(second); ok {
			return refToken{start: start, end: rangeEnd, area: areaOf(first, last)}, true
		}
		return refToken{start: start, end: end, area: singleCell(first)}, true
	}
	firstCol, ok := columnOnly(word)
	if !ok || second == "" {
		return refToken{}, false
	}
	lastCol, ok := columnOnly(second)
	if !ok {
		return refToken{}, false
	}
	return refToken{start: start, end: rangeEnd, area: area{min(firstCol, lastCol), 0, max(firstCol, lastCol), max(0, rows-1)}}, true
}

func cycledAddress(word string) string {
	bare := strings.ReplaceAll(word, "$", "")
	letters := 0
	for letters < len(bare) && !(bare[letters] >= '0' && bare[letters] <= '9') {
		letters++
	}
	column, row := bare[:letters], bare[letters:]
	absColumn := strings.HasPrefix(word, "$")
	absRow := strings.Contains(strings.TrimPrefix(word, "$"), "$")
	if column == "" || row == "" {
		if absColumn || absRow {
			return bare
		}
		return "$" + bare
	}
	switch {
	case !absColumn && !absRow:
		return "$" + column + "$" + row
	case absColumn && absRow:
		return column + "$" + row
	case absRow:
		return "$" + column + row
	}
	return column + row
}

func cycleReference(text string, caret, rows int) (string, int, bool) {
	for _, token := range scanRefs(text, rows) {
		if caret < token.start || caret > token.end {
			continue
		}
		parts := strings.Split(text[token.start:token.end], ":")
		for i, part := range parts {
			parts[i] = cycledAddress(part)
		}
		cycled := strings.Join(parts, ":")
		return text[:token.start] + cycled + text[token.end:], token.start + len(cycled), true
	}
	return text, caret, false
}

func insideString(text string, caret int) bool {
	quotes := 0
	for i := max(0, formulaStart(text)); i < caret && i < len(text); i++ {
		if text[i] == '"' {
			quotes++
		}
	}
	return quotes%2 == 1
}

func acceptsReference(text string, caret int) bool {
	start := formulaStart(text)
	if start < 0 || caret <= start || caret > len(text) || insideString(text, caret) {
		return false
	}
	if caret < len(text) && isWordByte(text[caret]) {
		return false
	}
	before := strings.TrimRight(text[:caret], " ")
	if before == "" {
		return false
	}
	return strings.IndexByte("=(,;+-*/^&<>:", before[len(before)-1]) >= 0
}

func functionPrefix(text string, caret int) (start int, prefix string, ok bool) {
	begin := formulaStart(text)
	if begin < 0 || caret <= begin || caret > len(text) || insideString(text, caret) {
		return 0, "", false
	}
	if caret < len(text) && isWordByte(text[caret]) {
		return 0, "", false
	}
	start = caret
	for start > begin+1 && isWordByte(text[start-1]) {
		start--
	}
	prefix = text[start:caret]
	if prefix == "" || !isWordStartByte(prefix[0]) || prefix[0] == '$' {
		return 0, "", false
	}
	if start > 0 && (text[start-1] == '!' || text[start-1] == ':') {
		return 0, "", false
	}
	for _, r := range prefix {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' && r != '_' {
			return 0, "", false
		}
	}
	return start, prefix, true
}

type functionHint struct {
	signature string
	summary   string
}

var functionHints = map[string]functionHint{
	"SUM":         {"SUM(value, ...)", "Adds numbers and ranges"},
	"AVERAGE":     {"AVERAGE(value, ...)", "Arithmetic mean of the numbers"},
	"AVG":         {"AVG(value, ...)", "Arithmetic mean of the numbers"},
	"MIN":         {"MIN(value, ...)", "Smallest number"},
	"MAX":         {"MAX(value, ...)", "Largest number"},
	"PRODUCT":     {"PRODUCT(value, ...)", "Multiplies numbers and ranges"},
	"MEDIAN":      {"MEDIAN(value, ...)", "Middle value of the numbers"},
	"STDEV":       {"STDEV(value, ...)", "Sample standard deviation"},
	"STDEV.S":     {"STDEV.S(value, ...)", "Sample standard deviation"},
	"STDEVP":      {"STDEVP(value, ...)", "Population standard deviation"},
	"STDEV.P":     {"STDEV.P(value, ...)", "Population standard deviation"},
	"VAR":         {"VAR(value, ...)", "Sample variance"},
	"VAR.S":       {"VAR.S(value, ...)", "Sample variance"},
	"VARP":        {"VARP(value, ...)", "Population variance"},
	"VAR.P":       {"VAR.P(value, ...)", "Population variance"},
	"COUNT":       {"COUNT(value, ...)", "How many cells hold numbers"},
	"COUNTA":      {"COUNTA(value, ...)", "How many cells are not empty"},
	"COUNTIF":     {"COUNTIF(range, criterion)", "Counts cells matching a criterion"},
	"SUMIF":       {"SUMIF(range, criterion, [sum_range])", "Adds cells matching a criterion"},
	"SUMIFS":      {"SUMIFS(sum_range, range, criterion, ...)", "Adds cells matching every criterion"},
	"COUNTIFS":    {"COUNTIFS(range, criterion, ...)", "Counts cells matching every criterion"},
	"AVERAGEIF":   {"AVERAGEIF(range, criterion, [average_range])", "Mean of cells matching a criterion"},
	"ROUND":       {"ROUND(number, [places])", "Rounds to the nearest value"},
	"ROUNDUP":     {"ROUNDUP(number, [places])", "Rounds away from zero"},
	"ROUNDDOWN":   {"ROUNDDOWN(number, [places])", "Rounds toward zero"},
	"FLOOR":       {"FLOOR(number, [multiple])", "Rounds down to a multiple"},
	"CEILING":     {"CEILING(number, [multiple])", "Rounds up to a multiple"},
	"INT":         {"INT(number)", "Rounds down to a whole number"},
	"ABS":         {"ABS(number)", "Absolute value"},
	"SQRT":        {"SQRT(number)", "Square root"},
	"POWER":       {"POWER(base, exponent)", "Raises a number to a power"},
	"MOD":         {"MOD(number, divisor)", "Remainder of a division"},
	"IF":          {"IF(condition, then, [else])", "Chooses a value by a condition"},
	"IFERROR":     {"IFERROR(value, fallback)", "Replaces an error with a fallback"},
	"AND":         {"AND(condition, ...)", "True when every condition holds"},
	"OR":          {"OR(condition, ...)", "True when any condition holds"},
	"NOT":         {"NOT(condition)", "Inverts a condition"},
	"CONCAT":      {"CONCAT(text, ...)", "Joins texts together"},
	"CONCATENATE": {"CONCATENATE(text, ...)", "Joins texts together"},
	"LEN":         {"LEN(text)", "Number of characters"},
	"UPPER":       {"UPPER(text)", "Converts to upper case"},
	"LOWER":       {"LOWER(text)", "Converts to lower case"},
	"TRIM":        {"TRIM(text)", "Removes surplus spaces"},
	"LEFT":        {"LEFT(text, [count])", "First characters of a text"},
	"RIGHT":       {"RIGHT(text, [count])", "Last characters of a text"},
	"MID":         {"MID(text, start, count)", "Characters from the middle of a text"},
	"TEXT":        {"TEXT(value, pattern)", "Formats a value with a pattern"},
	"VALUE":       {"VALUE(text)", "Converts a text to a number"},
	"TODAY":       {"TODAY()", "The current date"},
	"NOW":         {"NOW()", "The current date and time"},
	"DATE":        {"DATE(year, month, day)", "Builds a date"},
	"YEAR":        {"YEAR(date)", "Year of a date"},
	"MONTH":       {"MONTH(date)", "Month of a date"},
	"DAY":         {"DAY(date)", "Day of the month of a date"},
	"VLOOKUP":     {"VLOOKUP(key, range, column, [sorted])", "Finds a key in the first column of a range"},
	"XLOOKUP":     {"XLOOKUP(key, lookup_range, result_range, [if_missing])", "Finds a key and returns the matching result"},
	"INDEX":       {"INDEX(range, row, [column])", "The value at a position in a range"},
	"MATCH":       {"MATCH(key, range, [mode])", "Position of a key in a range"},
	"LN":          {"LN(number)", "Natural logarithm"},
	"LOG":         {"LOG(number, [base])", "Logarithm, base 10 unless given"},
	"LOG10":       {"LOG10(number)", "Base-10 logarithm"},
	"EXP":         {"EXP(number)", "e raised to a power"},
	"DAYS":        {"DAYS(end, start)", "Days from one date to another"},
	"EDATE":       {"EDATE(date, months)", "The same day some months later or earlier"},
	"EOMONTH":     {"EOMONTH(date, months)", "Last day of the month some months away"},
	"WEEKDAY":     {"WEEKDAY(date, [type])", "Day of the week, 1 for Sunday unless type says otherwise"},
	"WEEKNUM":     {"WEEKNUM(date, [type])", "Week of the year, 21 for ISO weeks"},
	"DATEDIF":     {"DATEDIF(start, end, unit)", "Whole Y, M or D between dates, or YM, MD, YD"},
	"NETWORKDAYS": {"NETWORKDAYS(start, end, [holidays])", "Working days between dates"},
	"COUNTBLANK":  {"COUNTBLANK(range)", "How many cells are empty"},
	"TEXTJOIN":    {"TEXTJOIN(separator, skip_empty, text, ...)", "Joins texts with a separator"},
	"IFS":         {"IFS(condition, value, ...)", "Value of the first condition that holds"},
	"SWITCH":      {"SWITCH(value, case, result, ..., [default])", "Result for the first matching case"},
}

func hintFor(name string) functionHint {
	if hint, ok := functionHints[name]; ok {
		return hint
	}
	return functionHint{signature: name + "(...)"}
}

func functionNames() []string { return sheet.NewRegistry().Names() }

func matchingFunctions(prefix string) []string {
	upper := strings.ToUpper(prefix)
	var out []string
	for _, name := range functionNames() {
		if strings.HasPrefix(name, upper) {
			out = append(out, name)
		}
	}
	return out
}
