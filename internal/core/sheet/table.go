package sheet

import (
	"errors"
	"strings"

	"mdoffice/internal/core/layout"
)

type Alignment uint8

const (
	AlignNone Alignment = iota
	AlignLeft
	AlignCenter
	AlignRight
)

var ErrNotATable = errors.New("sheet: lines do not form a markdown table")

func separatorPositions(body string) []int {
	var positions []int
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '\\':
			i++
		case '`':
			run := backtickRun(body, i)
			if closing := closingBackticks(body, i+run, run); closing >= 0 {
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

func backtickRun(body string, start int) int {
	end := start
	for end < len(body) && body[end] == '`' {
		end++
	}
	return end - start
}

func closingBackticks(body string, from, length int) int {
	for i := from; i < len(body); i++ {
		if body[i] != '`' {
			continue
		}
		run := backtickRun(body, i)
		if run == length {
			return i
		}
		i += run - 1
	}
	return -1
}

func splitRow(line string) []string {
	body := strings.TrimSpace(line)
	body = strings.TrimPrefix(body, "|")
	positions := separatorPositions(body)
	cells := make([]string, 0, len(positions)+1)
	start := 0
	for _, position := range positions {
		cells = append(cells, strings.TrimSpace(body[start:position]))
		start = position + 1
	}
	if last := strings.TrimSpace(body[start:]); last != "" || len(positions) == 0 {
		cells = append(cells, last)
	}
	return cells
}

func delimiterAlignment(cell string) (Alignment, bool) {
	left := strings.HasPrefix(cell, ":")
	right := len(cell) > 1 && strings.HasSuffix(cell, ":")
	dashes := strings.TrimSuffix(strings.TrimPrefix(cell, ":"), ":")
	if dashes == "" || strings.Trim(dashes, "-") != "" {
		return AlignNone, false
	}
	switch {
	case left && right:
		return AlignCenter, true
	case left:
		return AlignLeft, true
	case right:
		return AlignRight, true
	}
	return AlignNone, true
}

func parseDelimiterRow(line string) ([]Alignment, bool) {
	if !strings.Contains(line, "-") {
		return nil, false
	}
	cells := splitRow(line)
	aligns := make([]Alignment, len(cells))
	for i, cell := range cells {
		align, ok := delimiterAlignment(cell)
		if !ok {
			return nil, false
		}
		aligns[i] = align
	}
	return aligns, true
}

func hasSpacedDelimiter(body string) bool {
	body = strings.TrimSpace(body)
	return strings.HasPrefix(strings.TrimPrefix(body, "|"), " ") || !strings.HasPrefix(body, "|")
}

func skipBlanks(line string, i int) int {
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return i
}

func quotePrefix(line string) (length, depth int) {
	i := 0
	for {
		j := skipBlanks(line, i)
		if j >= len(line) || line[j] != '>' {
			break
		}
		depth++
		i = j + 1
	}
	return skipBlanks(line, i), depth
}

func listMarkerEnd(line string, i int) (int, bool) {
	j := i
	switch {
	case j < len(line) && strings.IndexByte("-*+", line[j]) >= 0:
		j++
	default:
		for j < len(line) && isDigit(line[j]) {
			j++
		}
		if j == i || j-i > 9 || j >= len(line) || line[j] != '.' && line[j] != ')' {
			return i, false
		}
		j++
	}
	if j >= len(line) || line[j] != ' ' && line[j] != '\t' {
		return i, false
	}
	return skipBlanks(line, j), true
}

func prefixWidth(prefix string) int {
	return layout.TextWidth(strings.ReplaceAll(prefix, "\t", "    "))
}

func headerPrefix(header, delimiter string) int {
	length, depth := quotePrefix(header)
	continuation, continuationDepth := quotePrefix(delimiter)
	if depth != continuationDepth {
		return length
	}
	for {
		end, ok := listMarkerEnd(header, length)
		if !ok || prefixWidth(delimiter[:continuation]) < prefixWidth(header[:end]) {
			return length
		}
		length = end
	}
}

func tableBody(line string) string {
	length, _ := quotePrefix(line)
	return line[length:]
}

func blankBody(line string) bool { return strings.TrimSpace(tableBody(line)) == "" }

func startsTable(header, delimiter string) bool {
	return strings.Contains(header, "|") && !blankBody(header) && delimits(header, delimiter)
}

func delimits(header, delimiter string) bool {
	_, depth := quotePrefix(header)
	_, delimiterDepth := quotePrefix(delimiter)
	if depth != delimiterDepth {
		return false
	}
	_, ok := parseDelimiterRow(tableBody(delimiter))
	return ok
}

func continuesTable(header string, marker int, line string) bool {
	quote, depth := quotePrefix(header)
	length, lineDepth := quotePrefix(line)
	if depth != lineDepth || blankBody(line) {
		return false
	}
	return marker == quote || prefixWidth(line[:length]) >= prefixWidth(header[:marker])
}

func ParseTable(lines []string, options ...Option) (*Sheet, error) {
	if len(lines) < 2 || blankBody(lines[0]) || !delimits(lines[0], lines[1]) {
		return nil, ErrNotATable
	}
	aligns, _ := parseDelimiterRow(tableBody(lines[1]))
	prefixes := []int{headerPrefix(lines[0], lines[1])}
	rows := [][]string{splitRow(lines[0][prefixes[0]:])}
	count := 2
	for _, line := range lines[2:] {
		if !continuesTable(lines[0], prefixes[0], line) {
			break
		}
		rows = append(rows, splitRow(tableBody(line)))
		count++
	}
	for _, line := range lines[1:count] {
		length, _ := quotePrefix(line)
		prefixes = append(prefixes, length)
	}
	s := newSheet(rows, aligns, options)
	s.headerPrefix = lines[0][:prefixes[0]]
	s.rowPrefix = lines[1][:prefixes[1]]
	s.spacedDelimiter = hasSpacedDelimiter(tableBody(lines[1]))
	s.source = &sourceLayout{lines: append([]string(nil), lines[:count]...), prefixes: prefixes, aligns: append([]Alignment(nil), s.aligns...)}
	s.source.cells = make([][]string, len(s.cells))
	for i, row := range s.cells {
		s.source.cells[i] = append([]string(nil), row...)
	}
	return s, nil
}

func (s *Sheet) RowPrefix(row int) string {
	if row == 0 {
		return s.headerPrefix
	}
	if s.source != nil && !s.source.reshaped && row+1 < len(s.source.lines) {
		return s.source.lines[row+1][:s.source.prefixes[row+1]]
	}
	return s.rowPrefix
}

func (s *Sheet) columnWidths() []int {
	widths := make([]int, s.columns)
	for col := range widths {
		widths[col] = 1
		if s.spacedDelimiter {
			widths[col] = 3
		}
	}
	tab := s.tabWidth()
	x := layout.TextWidthAt(s.headerPrefix, 0, tab) + 1
	for col := range widths {
		for _, row := range s.cells {
			widths[col] = max(widths[col], layout.TextWidthAt(row[col], x+1, tab))
		}
		x += widths[col] + 3
	}
	return widths
}

func (s *Sheet) formatRow(prefix string, row []string, widths []int) string {
	var b strings.Builder
	b.WriteString(prefix)
	b.WriteByte('|')
	tab := s.tabWidth()
	x := layout.TextWidthAt(prefix, 0, tab) + 1
	for col, text := range row {
		padding := widths[col] - layout.TextWidthAt(text, x+1, tab)
		lead := 0
		switch s.aligns[col] {
		case AlignRight:
			lead = padding
		case AlignCenter:
			lead = padding / 2
		}
		left := layout.Fit(text, x+1, widths[col], lead, tab)
		right := widths[col] - left - layout.TextWidthAt(text, x+1+left, tab)
		x += widths[col] + 3
		b.WriteString(strings.Repeat(" ", left+1))
		b.WriteString(text)
		b.WriteString(strings.Repeat(" ", right+1))
		b.WriteByte('|')
	}
	return b.String()
}

func (s *Sheet) formatDelimiter(widths []int) string {
	var b strings.Builder
	b.WriteString(s.rowPrefix)
	b.WriteByte('|')
	for col, align := range s.aligns {
		left, right := "-", "-"
		if align == AlignLeft || align == AlignCenter {
			left = ":"
		}
		if align == AlignRight || align == AlignCenter {
			right = ":"
		}
		if s.spacedDelimiter {
			b.WriteString(" " + left + strings.Repeat("-", widths[col]-2) + right + " |")
		} else {
			b.WriteString(left + strings.Repeat("-", widths[col]) + right + "|")
		}
	}
	return b.String()
}

func (s *Sheet) canonicalLines() []string {
	widths := s.columnWidths()
	lines := make([]string, 0, len(s.cells)+1)
	for i, row := range s.cells {
		if i == 0 {
			lines = append(lines, s.formatRow(s.headerPrefix, row, widths), s.formatDelimiter(widths))
			continue
		}
		lines = append(lines, s.formatRow(s.rowPrefix, row, widths))
	}
	return lines
}

func (s *Sheet) Lines() []string {
	if lines, ok := s.patchedLines(); ok {
		return lines
	}
	return s.canonicalLines()
}

func (s *Sheet) Markdown() string {
	return strings.Join(s.Lines(), "\n") + "\n"
}

func unescapePipes(text string) string {
	return strings.ReplaceAll(text, `\|`, "|")
}

func normalizeCellText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimSpace(text)
	text = strings.ReplaceAll(text, "\n", "<br>")
	text = escapeLooseBackticks(text)
	positions := separatorPositions(text)
	if len(positions) > 0 {
		var b strings.Builder
		start := 0
		for _, position := range positions {
			b.WriteString(text[start:position])
			b.WriteByte('\\')
			start = position
		}
		b.WriteString(text[start:])
		text = b.String()
	}
	return text
}

func escapeLooseBackticks(text string) string {
	if !strings.Contains(text, "`") {
		return text
	}
	var b strings.Builder
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\\':
			b.WriteByte(text[i])
			if i+1 < len(text) {
				i++
				b.WriteByte(text[i])
			}
		case '`':
			run := backtickRun(text, i)
			if closing := closingBackticks(text, i+run, run); closing >= 0 {
				b.WriteString(text[i : closing+run])
				i = closing + run - 1
			} else {
				b.WriteString(strings.Repeat("\\`", run))
				i += run - 1
			}
		default:
			b.WriteByte(text[i])
		}
	}
	return b.String()
}
