package sheet

import (
	"slices"
	"strings"

	"mdoffice/internal/core/layout"
)

type sourceLayout struct {
	lines    []string
	prefixes []int
	cells    [][]string
	aligns   []Alignment
	reshaped bool
}

type slot struct {
	start, end int
	closed     bool
}

func lineSlots(line string, prefix int) []slot {
	body := line[prefix:]
	offset := prefix
	if strings.HasPrefix(body, "|") {
		body = body[1:]
		offset++
	}
	positions := separatorPositions(body)
	slots := make([]slot, 0, len(positions)+1)
	start := 0
	for _, position := range positions {
		slots = append(slots, slot{offset + start, offset + position, true})
		start = position + 1
	}
	if strings.TrimSpace(body[start:]) != "" || len(positions) == 0 {
		slots = append(slots, slot{offset + start, offset + len(body), false})
	}
	return slots
}

type padding struct {
	left, right int
	blank       bool
}

func paddingOf(text string) padding {
	trimmed := strings.TrimLeft(text, " ")
	left := len(text) - len(trimmed)
	if trimmed == "" {
		return padding{blank: true}
	}
	return padding{left: left, right: len(trimmed) - len(strings.TrimRight(trimmed, " "))}
}

type anchoring uint8

const (
	anchorLeft anchoring = iota
	anchorCenter
	anchorRight
)

func anchorOf(pad padding, align Alignment) anchoring {
	switch {
	case !pad.blank && pad.left > 1 && pad.right <= 1:
		return anchorRight
	case !pad.blank && pad.left <= 1 && pad.right > 1:
		return anchorLeft
	case align == AlignRight:
		return anchorRight
	case align == AlignCenter:
		return anchorCenter
	}
	return anchorLeft
}

func placed(text string, x, width int, anchor anchoring, minLeft, minRight, tab int) string {
	inner := width - minLeft - minRight
	free := max(0, inner-layout.TextWidthAt(text, x+minLeft, tab))
	lead := 0
	switch anchor {
	case anchorRight:
		lead = free
	case anchorCenter:
		lead = free / 2
	}
	left := minLeft + layout.Fit(text, x+minLeft, inner, lead, tab)
	right := max(minRight, width-left-layout.TextWidthAt(text, x+left, tab))
	return strings.Repeat(" ", left) + text + strings.Repeat(" ", right)
}

func minimums(old string, closed bool) (left, right int) {
	width := layout.TextWidth(old)
	pad := paddingOf(old)
	if pad.blank {
		left = min(1, width)
		right = min(1, width-left)
	} else {
		left, right = min(1, pad.left), min(1, pad.right)
	}
	if !closed {
		right = 0
	}
	return left, right
}

func delimiterCore(align Alignment, width int) string {
	left, right := "-", "-"
	if align == AlignLeft || align == AlignCenter {
		left = ":"
	}
	if align == AlignRight || align == AlignCenter {
		right = ":"
	}
	if width < 2 {
		if align == AlignNone {
			return "-"
		}
		width = 2
	}
	if align == AlignCenter {
		width = max(width, 3)
	}
	return left + strings.Repeat("-", width-2) + right
}

func placedDelimiter(old string, align Alignment, width int) string {
	trimmed := strings.TrimLeft(old, " ")
	left := len(old) - len(trimmed)
	right := len(trimmed) - len(strings.TrimRight(trimmed, " "))
	return strings.Repeat(" ", left) + delimiterCore(align, width-left-right) + strings.Repeat(" ", right)
}

type columnPatch struct {
	col      int
	replaced map[int]string
}

func (s *Sheet) lineOfRow(row int) int {
	if row == 0 {
		return 0
	}
	return row + 1
}

func (s *Sheet) patchColumn(col int, slots [][]slot) (map[int]string, bool) {
	src := s.source
	tab := s.tabWidth()
	texts := make([]string, len(src.lines))
	starts := make([]int, len(src.lines))
	widths := make([]int, len(src.lines))
	uniform, width, start, tabbed, shifted := true, -1, -1, false, false
	for line, text := range src.lines {
		if col >= len(slots[line]) {
			texts[line] = ""
			uniform = false
			continue
		}
		at := slots[line][col]
		texts[line] = text[at.start:at.end]
		starts[line] = layout.TextWidthAt(text[:at.start], 0, tab)
		widths[line] = layout.TextWidthAt(texts[line], starts[line], tab)
		tabbed = tabbed || strings.Contains(texts[line], "\t")
		switch {
		case !at.closed:
			uniform = false
		case width < 0:
			width, start = widths[line], starts[line]
		case widths[line] != width:
			uniform = false
		case starts[line] != start:
			shifted = true
		}
	}
	if tabbed && shifted {
		uniform = false
	}
	replaced := map[int]string{}
	needed := width
	type change struct {
		line int
		text string
	}
	var changes []change
	for row := range s.cells {
		if s.cells[row][col] == src.cells[row][col] {
			continue
		}
		line := s.lineOfRow(row)
		if col >= len(slots[line]) {
			return nil, false
		}
		changes = append(changes, change{line, s.cells[row][col]})
		minLeft, minRight := minimums(texts[line], slots[line][col].closed)
		needed = max(needed, layout.TextWidthAt(s.cells[row][col], starts[line]+minLeft, tab)+minLeft+minRight)
	}
	realigned := s.aligns[col] != src.aligns[col]
	if realigned {
		if col >= len(slots[1]) {
			return nil, false
		}
		old := texts[1]
		core := delimiterCore(s.aligns[col], len(strings.TrimSpace(old)))
		needed = max(needed, len(old)-len(strings.TrimSpace(old))+len(core))
	}
	if uniform && needed > width {
		for line, old := range texts {
			if line == 1 {
				replaced[line] = placedDelimiter(old, s.aligns[col], needed)
				continue
			}
			minLeft, minRight := minimums(old, true)
			replaced[line] = placed(strings.TrimSpace(old), starts[line], needed, anchorOf(paddingOf(old), src.aligns[col]), minLeft, minRight, tab)
		}
	} else if realigned {
		replaced[1] = placedDelimiter(texts[1], s.aligns[col], widths[1])
	}
	for _, c := range changes {
		old := texts[c.line]
		at := slots[c.line][col]
		minLeft, minRight := minimums(old, at.closed)
		switch {
		case !at.closed || (!uniform && strings.Contains(old, "\t")):
			lead := old[:len(old)-len(strings.TrimLeft(old, " \t"))]
			replaced[c.line] = lead + c.text
			if c.text == "" && !at.closed {
				replaced[c.line] = old[:0] + lead
			}
		case uniform:
			replaced[c.line] = placed(c.text, starts[c.line], max(needed, width), anchorOf(paddingOf(old), src.aligns[col]), minLeft, minRight, tab)
		default:
			own := layout.TextWidthAt(c.text, starts[c.line]+minLeft, tab) + minLeft + minRight
			if sharedWidth(widths, widths[c.line]) {
				own = max(own, widths[c.line])
			}
			replaced[c.line] = placed(c.text, starts[c.line], own, anchorOf(paddingOf(old), src.aligns[col]), minLeft, minRight, tab)
		}
	}
	return replaced, true
}

func sharedWidth(widths []int, width int) bool {
	same := 0
	for _, w := range widths {
		if w == width {
			same++
		}
	}
	return same >= 3
}

func (s *Sheet) patchedLines() ([]string, bool) {
	src := s.source
	if src == nil || src.reshaped || len(src.lines) != len(s.cells)+1 || len(src.aligns) != s.columns {
		return nil, false
	}
	slots := make([][]slot, len(src.lines))
	for line, text := range src.lines {
		slots[line] = lineSlots(text, src.prefixes[line])
	}
	patches := make([]map[int]string, s.columns)
	touched := false
	for col := 0; col < s.columns; col++ {
		dirty := s.aligns[col] != src.aligns[col]
		for row := 0; row < len(s.cells) && !dirty; row++ {
			dirty = s.cells[row][col] != src.cells[row][col]
		}
		if !dirty {
			continue
		}
		replaced, ok := s.patchColumn(col, slots)
		if !ok {
			return nil, false
		}
		patches[col] = replaced
		touched = true
	}
	lines := append([]string(nil), src.lines...)
	if !touched {
		return lines, true
	}
	tab := s.tabWidth()
	for line := range lines {
		text := lines[line]
		for col, at := range slots[line] {
			if col >= len(patches) || patches[col] == nil {
				continue
			}
			replacement, ok := patches[col][line]
			if !ok || !strings.Contains(text[at.end:], "\t") {
				continue
			}
			x := layout.TextWidthAt(text[:at.start], 0, tab)
			if layout.TextWidthAt(replacement, x, tab) != layout.TextWidthAt(text[at.start:at.end], x, tab) {
				return nil, false
			}
		}
		for col := len(slots[line]) - 1; col >= 0; col-- {
			if col >= len(patches) || patches[col] == nil {
				continue
			}
			replacement, ok := patches[col][line]
			if !ok {
				continue
			}
			at := slots[line][col]
			text = text[:at.start] + replacement + text[at.end:]
		}
		lines[line] = text
	}
	return lines, true
}

func (s *Sheet) sourceRowsAre(rows int) bool {
	src := s.source
	return src != nil && !src.reshaped && len(src.lines) == rows+1 && len(src.cells) == rows
}

func (s *Sheet) rowTemplate(at int) int {
	for _, row := range []int{at - 1, at, 1} {
		if row >= 1 && row < len(s.cells) && !s.AggregatesRowsAbove(row) {
			return row
		}
	}
	if at-1 >= 1 {
		return at - 1
	}
	return -1
}

func (s *Sheet) insertSourceRow(at, template int) {
	if !s.sourceRowsAre(len(s.cells)-1) || template < 1 {
		s.reshape()
		return
	}
	src := s.source
	line, ok := blankedLine(src.lines[template+1], src.prefixes[template+1])
	if !ok {
		s.reshape()
		return
	}
	src.lines = slices.Insert(src.lines, at+1, line)
	src.prefixes = slices.Insert(src.prefixes, at+1, src.prefixes[template+1])
	src.cells = slices.Insert(src.cells, at, make([]string, s.columns))
}

func blankedLine(line string, prefix int) (string, bool) {
	if strings.Contains(line, "\t") {
		return "", false
	}
	slots := lineSlots(line, prefix)
	for i := len(slots) - 1; i >= 0; i-- {
		at := slots[i]
		line = line[:at.start] + strings.Repeat(" ", layout.TextWidth(line[at.start:at.end])) + line[at.end:]
	}
	return line, true
}

func (s *Sheet) deleteSourceRow(at int) {
	if !s.sourceRowsAre(len(s.cells) + 1) {
		s.reshape()
		return
	}
	src := s.source
	src.lines = slices.Delete(src.lines, at+1, at+2)
	src.prefixes = slices.Delete(src.prefixes, at+1, at+2)
	src.cells = slices.Delete(src.cells, at, at+1)
}

func (s *Sheet) reorderSourceRows(first int, order []int) {
	if !s.sourceRowsAre(len(s.cells)) {
		s.reshape()
		return
	}
	src := s.source
	lines, prefixes, cells := slices.Clone(src.lines), slices.Clone(src.prefixes), slices.Clone(src.cells)
	for i, from := range order {
		to := first + i
		src.lines[to+1], src.prefixes[to+1], src.cells[to] = lines[from+1], prefixes[from+1], cells[from]
	}
}

func (s *Sheet) reshape() {
	if s.source != nil {
		s.source.reshaped = true
	}
}
