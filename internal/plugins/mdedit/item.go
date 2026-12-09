package mdedit

import (
	"strconv"
	"strings"

	"mdoffice/internal/core/markdown"
)

type item struct {
	quoteEnd  int
	depth     int
	indent    int
	markStart int
	markEnd   int
	ordered   bool
	num       int
	taskStart int
	content   int
}

func (it item) hasMarker() bool { return it.markEnd > it.markStart }

func (it item) hasTask() bool { return it.taskStart >= 0 }

func (it item) blankIn(line string) bool { return strings.TrimSpace(line[it.quoteEnd:]) == "" }

func (it item) sameLevel(o item) bool { return it.depth == o.depth && it.indent == o.indent }

func (it item) childOffset() int { return it.indent + it.markEnd - it.markStart + 1 }

func isBlank(c byte) bool { return c == ' ' || c == '\t' }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func skipBlanks(s string, i int) int {
	for i < len(s) && isBlank(s[i]) {
		i++
	}
	return i
}

func quoteStep(line string, pos int) (next int, ok bool) {
	i := pos
	for i < len(line) && i-pos < 3 && line[i] == ' ' {
		i++
	}
	if i >= len(line) || line[i] != '>' {
		return pos, false
	}
	next = i + 1
	if next < len(line) && line[next] == ' ' {
		next++
	}
	return next, true
}

func isRule(s string) bool {
	c := s[0]
	if c != '-' && c != '*' && c != '_' {
		return false
	}
	count := 0
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			count++
		} else if !isBlank(s[i]) {
			return false
		}
	}
	return count >= 3
}

func parseItem(line string) item {
	it := item{taskStart: -1}
	n := len(line)
	pos := 0
	for {
		next, ok := quoteStep(line, pos)
		if !ok {
			break
		}
		pos = next
		it.depth++
	}
	it.quoteEnd = pos
	i := pos
	for i < n && isBlank(line[i]) {
		if line[i] == '\t' {
			it.indent += 4 - it.indent%4
		} else {
			it.indent++
		}
		i++
	}
	it.markStart, it.markEnd, it.content = i, i, i
	if i == n || isRule(line[i:]) {
		return it
	}
	switch c := line[i]; {
	case c == '-' || c == '+' || c == '*':
		if i+1 < n && !isBlank(line[i+1]) {
			return it
		}
		it.markEnd = i + 1
	case isDigit(c):
		j := i
		for j < n && j-i < 9 && isDigit(line[j]) {
			j++
		}
		if j+1 >= n || line[j] != '.' && line[j] != ')' || !isBlank(line[j+1]) {
			return it
		}
		it.ordered = true
		it.num, _ = strconv.Atoi(line[i:j])
		it.markEnd = j + 1
	default:
		return it
	}
	j := skipBlanks(line, it.markEnd)
	it.content = j
	if j > it.markEnd && j+3 <= n && line[j] == '[' && line[j+2] == ']' &&
		(line[j+1] == ' ' || line[j+1] == 'x' || line[j+1] == 'X' || line[j+1] == '>') && (j+3 == n || isBlank(line[j+3])) {
		it.taskStart = j
		it.content = skipBlanks(line, j+3)
	}
	return it
}

func withNumber(line string, it item, num int) string {
	return line[:it.markStart] + strconv.Itoa(num) + line[it.markEnd-1:]
}

func withMarker(line string, it item, marker string) string {
	return line[:it.markStart] + marker + line[it.markEnd:]
}

func neighborBefore(src markdown.Source, at int) (int, bool) {
	self := parseItem(src.Line(at))
	for i := at - 1; i >= 0; i-- {
		line := src.Line(i)
		it := parseItem(line)
		switch {
		case it.blankIn(line) && it.depth == self.depth:
			continue
		case it.depth != self.depth || it.indent < self.indent:
			return 0, false
		case it.indent > self.indent:
			continue
		}
		return i, it.hasMarker()
	}
	return 0, false
}

func neighborAfter(src markdown.Source, at int) (int, bool) {
	self := parseItem(src.Line(at))
	for i := at + 1; i < src.Len(); i++ {
		line := src.Line(i)
		it := parseItem(line)
		switch {
		case it.blankIn(line) && it.depth == self.depth:
			continue
		case it.depth != self.depth || it.indent < self.indent:
			return 0, false
		case it.indent > self.indent:
			continue
		}
		return i, it.hasMarker()
	}
	return 0, false
}

func parentOf(src markdown.Source, at int) (int, bool) {
	self := parseItem(src.Line(at))
	for i := at - 1; i >= 0; i-- {
		line := src.Line(i)
		it := parseItem(line)
		switch {
		case it.blankIn(line) && it.depth == self.depth:
			continue
		case it.depth != self.depth:
			return 0, false
		case it.indent < self.indent:
			return i, it.hasMarker()
		}
	}
	return 0, false
}

func subtreeEnd(src markdown.Source, at int) int {
	self := parseItem(src.Line(at))
	end := at
	for i := at + 1; i < src.Len(); i++ {
		line := src.Line(i)
		it := parseItem(line)
		if it.blankIn(line) && it.depth == self.depth {
			continue
		}
		if it.depth != self.depth || it.indent <= self.indent {
			break
		}
		end = i
	}
	return end
}

type numbering struct {
	first    int
	start    int
	constant bool
	items    int
}

func listNumbering(src markdown.Source, at int) (numbering, bool) {
	self := parseItem(src.Line(at))
	if !self.ordered {
		return numbering{}, false
	}
	first := at
	for {
		prev, ok := neighborBefore(src, first)
		if !ok || !parseItem(src.Line(prev)).ordered {
			break
		}
		first = prev
	}
	n := numbering{first: first, start: parseItem(src.Line(first)).num, constant: true}
	for i, ok := first, true; ok; i, ok = neighborAfter(src, i) {
		it := parseItem(src.Line(i))
		if !it.ordered {
			break
		}
		n.items++
		if it.num != n.start {
			n.constant = false
		}
	}
	n.constant = n.constant && n.items > 1
	return n, true
}

func (d *draft) renumber(at int) bool {
	if at < 0 || at >= d.Len() {
		return false
	}
	n, ok := listNumbering(d, at)
	if !ok || n.constant {
		return false
	}
	e, changed := markdown.RenumberList(d, at)
	if changed {
		d.replace(e)
	}
	return changed
}

func (d *draft) renumberAround(at int) bool {
	changed := false
	for _, i := range []int{at - 1, at, at + 1} {
		if d.renumber(i) {
			changed = true
		}
	}
	return changed
}

func (d *draft) adoptSiblingMarker(at int, fresh int) {
	line := d.Line(at)
	it := parseItem(line)
	if !it.hasMarker() {
		return
	}
	sib, ok := neighborBefore(d, at)
	if !ok {
		if it.ordered && fresh > 0 {
			d.set(at, withNumber(line, it, fresh))
		}
		return
	}
	sibLine := d.Line(sib)
	s := parseItem(sibLine)
	marker := sibLine[s.markStart:s.markEnd]
	if s.ordered {
		num := s.num + 1
		if n, ok := listNumbering(d, sib); ok && n.constant {
			num = s.num
		}
		marker = strconv.Itoa(num) + sibLine[s.markEnd-1:s.markEnd]
	}
	d.set(at, withMarker(line, it, marker))
}
