package sheet

import (
	"strings"

	"github.com/rivo/uniseg"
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

func placed(text string, width int, anchor anchoring, minLeft, minRight int) string {
	free := max(0, width-uniseg.StringWidth(text)-minLeft-minRight)
	left, right := minLeft, minRight+free
	switch anchor {
	case anchorRight:
		left, right = minLeft+free, minRight
	case anchorCenter:
		left = minLeft + free/2
		right = minRight + free - free/2
	}
	return strings.Repeat(" ", left) + text + strings.Repeat(" ", right)
}

func minimums(old string, closed bool) (left, right int) {
	width := uniseg.StringWidth(old)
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
	texts := make([]string, len(src.lines))
	uniform, width := true, -1
	for line, text := range src.lines {
		if col >= len(slots[line]) {
			texts[line] = ""
			uniform = false
			continue
		}
		at := slots[line][col]
		texts[line] = text[at.start:at.end]
		if strings.Contains(texts[line], "\t") || !at.closed {
			uniform = false
			continue
		}
		if w := uniseg.StringWidth(texts[line]); width < 0 {
			width = w
		} else if w != width {
			uniform = false
		}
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
		needed = max(needed, uniseg.StringWidth(s.cells[row][col])+minLeft+minRight)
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
			replaced[line] = placed(strings.TrimSpace(old), needed, anchorOf(paddingOf(old), src.aligns[col]), minLeft, minRight)
		}
	} else if realigned {
		replaced[1] = placedDelimiter(texts[1], s.aligns[col], uniseg.StringWidth(texts[1]))
	}
	for _, c := range changes {
		old := texts[c.line]
		at := slots[c.line][col]
		minLeft, minRight := minimums(old, at.closed)
		switch {
		case strings.Contains(old, "\t") || !at.closed:
			lead := old[:len(old)-len(strings.TrimLeft(old, " \t"))]
			replaced[c.line] = lead + c.text
			if c.text == "" && !at.closed {
				replaced[c.line] = old[:0] + lead
			}
		case uniform:
			replaced[c.line] = placed(c.text, max(needed, width), anchorOf(paddingOf(old), src.aligns[col]), minLeft, minRight)
		default:
			own := uniseg.StringWidth(c.text) + minLeft + minRight
			if sharedWidth(texts, uniseg.StringWidth(old)) {
				own = max(own, uniseg.StringWidth(old))
			}
			replaced[c.line] = placed(c.text, own, anchorOf(paddingOf(old), src.aligns[col]), minLeft, minRight)
		}
	}
	return replaced, true
}

func sharedWidth(texts []string, width int) bool {
	same := 0
	for _, text := range texts {
		if uniseg.StringWidth(text) == width {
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
	for line := range lines {
		text := lines[line]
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

func (s *Sheet) reshape() {
	if s.source != nil {
		s.source.reshaped = true
	}
}
