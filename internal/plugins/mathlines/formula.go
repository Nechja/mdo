package mathlines

import (
	"cmp"
	"slices"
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

var builtinRegistry = sheet.NewRegistry()

func hintFor(name string) functionHint {
	if info, ok := builtinRegistry.Describe(name); ok {
		return functionHint{signature: info.Signature, summary: info.Summary}
	}
	return functionHint{signature: name + "(...)"}
}

func functionNames() []string { return builtinRegistry.Names() }

func matchingFunctions(prefix string) []string {
	upper := strings.ToUpper(prefix)
	var out []string
	for _, name := range functionNames() {
		if strings.HasPrefix(name, upper) {
			out = append(out, name)
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		if c := cmp.Compare(len(a), len(b)); c != 0 {
			return c
		}
		return cmp.Compare(a, b)
	})
	return out
}
