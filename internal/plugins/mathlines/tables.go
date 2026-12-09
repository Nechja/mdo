package mathlines

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"mdoffice/internal/core/sheet"
	"mdoffice/internal/plugin"
)

type cellSpan struct {
	start, end int
}

func backtickRunLength(body string, start int) int {
	end := start
	for end < len(body) && body[end] == '`' {
		end++
	}
	return end - start
}

func closingBacktickRun(body string, from, length int) int {
	for i := from; i < len(body); i++ {
		if body[i] != '`' {
			continue
		}
		run := backtickRunLength(body, i)
		if run == length {
			return i
		}
		i += run - 1
	}
	return -1
}

func pipePositions(body string) []int {
	var positions []int
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '\\':
			i++
		case '`':
			run := backtickRunLength(body, i)
			if closing := closingBacktickRun(body, i+run, run); closing >= 0 {
				i = closing + run - 1
			} else {
				i += run - 1
			}
		case '|':
			positions = append(positions, i)
		}
	}
	return positions
}

func trimmedSpan(line string, start, end int) cellSpan {
	for start < end && unicode.IsSpace(rune(line[start])) {
		start++
	}
	for end > start && unicode.IsSpace(rune(line[end-1])) {
		end--
	}
	return cellSpan{start, end}
}

func prefixLength(sh *sheet.Sheet, row int, line string) int {
	if prefix := sh.RowPrefix(row); strings.HasPrefix(line, prefix) {
		return len(prefix)
	}
	return len(line) - len(strings.TrimLeft(line, " \t>"))
}

func rowCellSpans(line string, prefix int) []cellSpan {
	body := strings.TrimSpace(line[prefix:])
	offset := prefix + strings.Index(line[prefix:], body)
	if strings.HasPrefix(body, "|") {
		body = body[1:]
		offset++
	}
	positions := pipePositions(body)
	spans := make([]cellSpan, 0, len(positions)+1)
	start := 0
	for _, position := range positions {
		spans = append(spans, trimmedSpan(line, offset+start, offset+position))
		start = position + 1
	}
	if last := trimmedSpan(line, offset+start, offset+len(body)); last.start < last.end || len(positions) == 0 {
		spans = append(spans, last)
	}
	return spans
}

func columnAtByte(line string, prefix, col int) int {
	spans := rowCellSpans(line, prefix)
	for i, span := range spans {
		if col <= span.end {
			return i
		}
	}
	return max(0, len(spans)-1)
}

func startsWithListMarker(trimmed string) bool {
	if len(trimmed) >= 2 && strings.ContainsRune("-*+", rune(trimmed[0])) && trimmed[1] == ' ' {
		return true
	}
	digits := 0
	for digits < len(trimmed) && trimmed[digits] >= '0' && trimmed[digits] <= '9' {
		digits++
	}
	return digits > 0 && digits+1 < len(trimmed) && (trimmed[digits] == '.' || trimmed[digits] == ')') && trimmed[digits+1] == ' '
}

func looseListRow(sh *sheet.Sheet, line string) bool {
	return startsWithListMarker(line[prefixLength(sh, 0, line):])
}

func parseBook(lines []string, decimals int, options ...sheet.Option) *sheet.Workbook {
	return sheet.ParseDocument(lines, append([]sheet.Option{sheet.WithClock(time.Now), sheet.WithMaxDecimals(decimals)}, options...)...)
}

func documentLines(d plugin.Document) []string {
	b := d.Buffer()
	lines := make([]string, b.LineCount())
	for i := range lines {
		lines[i] = b.Line(i)
	}
	return lines
}

type tableSet struct {
	book        *sheet.Workbook
	addressable []bool
}

func parseTables(lines []string, decimals int, options ...sheet.Option) *tableSet {
	set := &tableSet{book: parseBook(lines, decimals, options...)}
	set.addressable = make([]bool, set.book.Tables())
	for i := range set.addressable {
		set.addressable[i] = !looseListRow(set.book.Sheet(i), lines[set.book.Span(i).First])
	}
	return set
}

func (s *tableSet) count() int {
	n := 0
	for _, ok := range s.addressable {
		if ok {
			n++
		}
	}
	return n
}

func (s *tableSet) indexes() []int {
	var out []int
	for i, ok := range s.addressable {
		if ok {
			out = append(out, i)
		}
	}
	return out
}

func (s *tableSet) at(line int) int {
	for i := 0; i < s.book.Tables(); i++ {
		span := s.book.Span(i)
		if line >= span.First && line < span.End {
			return i
		}
	}
	return -1
}

func (s *tableSet) addressableAt(line int) int {
	if i := s.at(line); i >= 0 && s.addressable[i] {
		return i
	}
	return -1
}

func (s *tableSet) label(table int) string {
	if name := s.book.Sheet(table).Name(); name != "" {
		return name
	}
	return fmt.Sprintf("Table %d", table+1)
}

func (s *tableSet) describe(table int) string {
	sh := s.book.Sheet(table)
	return fmt.Sprintf("%d rows × %d columns · line %d", sh.Rows(), sh.Columns(), s.book.Span(table).First+1)
}

func sheetRowOfLine(span sheet.TableSpan, line int) (row int, ok bool) {
	switch offset := line - span.First; {
	case offset == 0:
		return 0, true
	case offset == 1 || offset < 0 || line >= span.End:
		return 0, false
	default:
		return offset - 1, true
	}
}

func lineOfSheetRow(span sheet.TableSpan, row int) int {
	if row == 0 {
		return span.First
	}
	return span.First + row + 1
}

func hasFormulas(sh *sheet.Sheet) bool {
	for row := 0; row < sh.Rows(); row++ {
		for col := 0; col < sh.Columns(); col++ {
			if sh.IsFormula(sheet.Ref{Col: col, Row: row}) {
				return true
			}
		}
	}
	return false
}

var errorExplanations = map[sheet.ErrorCode]string{
	sheet.ErrorDivisionByZero: "Division by zero",
	sheet.ErrorReference:      "Refers to a cell or sheet that does not exist",
	sheet.ErrorName:           "Unknown function name",
	sheet.ErrorValue:          "A value has the wrong type for this formula",
	sheet.ErrorCycle:          "Circular reference: the formula depends on itself",
	sheet.ErrorSyntax:         "The formula cannot be parsed",
	sheet.ErrorNumber:         "The result is not a valid number",
	sheet.ErrorNotAvailable:   "No matching value is available",
}

func cellError(sh *sheet.Sheet, ref sheet.Ref) (code, message string, ok bool) {
	value := sh.Value(ref)
	if !sh.IsFormula(ref) || !value.IsError() {
		return "", "", false
	}
	code = string(value.ErrorCode())
	if failure, failed := sh.FormulaError(ref); failed {
		return code, capitalize(failure.Message), true
	}
	return code, errorExplanations[value.ErrorCode()], true
}

func capitalize(s string) string {
	for i, r := range s {
		return string(unicode.ToUpper(r)) + s[i+len(string(r)):]
	}
	return s
}

func shownText(sh *sheet.Sheet, ref sheet.Ref) string {
	if awaitsInput(sh, ref, map[sheet.Ref]bool{}) {
		return ""
	}
	return displayText(sh, ref)
}

func awaitsInput(sh *sheet.Sheet, ref sheet.Ref, seen map[sheet.Ref]bool) bool {
	value := sh.Value(ref)
	zero := value.Kind == sheet.KindNumber && value.Num == 0
	divided := value.IsError() && value.ErrorCode() == sheet.ErrorDivisionByZero
	if seen[ref] || !sh.IsFormula(ref) || !zero && !divided {
		return false
	}
	seen[ref] = true
	inputs := sh.Precedents(ref)
	for _, input := range inputs {
		if sh.Text(input) != "" && !awaitsInput(sh, input, seen) {
			return false
		}
	}
	return len(inputs) > 0
}

func displayText(sh *sheet.Sheet, ref sheet.Ref) string {
	return strings.ReplaceAll(sh.Display(ref), `\|`, "|")
}

func editableText(sh *sheet.Sheet, ref sheet.Ref) string {
	text := strings.ReplaceAll(sh.Text(ref), `\|`, "|")
	return strings.ReplaceAll(text, "\\`", "`")
}

func generalResult(sh *sheet.Sheet, ref sheet.Ref) bool {
	value := sh.Value(ref)
	return ref.Row > 0 && sh.IsFormula(ref) && value.Kind == sheet.KindNumber && value.Layout == sheet.LayoutGeneral
}

func fractionDigits(text string, comma bool) (int, bool) {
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

func columnDecimals(sh *sheet.Sheet, col int) int {
	places := 0
	for row := 1; row < sh.Rows(); row++ {
		ref := sheet.Ref{Col: col, Row: row}
		if !generalResult(sh, ref) {
			continue
		}
		if digits, ok := fractionDigits(sh.Display(ref), sh.DecimalComma()); ok {
			places = max(places, digits)
		}
	}
	return places
}

func padDecimals(text string, places int, comma bool) string {
	digits, ok := fractionDigits(text, comma)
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
