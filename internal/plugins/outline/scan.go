package outline

import (
	"sort"
	"strings"

	"mdoffice/internal/core/fuzzy"
	"mdoffice/internal/core/markdown"
)

type heading struct {
	line     int
	level    int
	title    string
	parent   int
	depth    int
	children bool
}

func scanHeadings(lines []string) []heading {
	var out []heading
	var state markdown.State
	for i, line := range lines {
		next := ""
		if i+1 < len(lines) {
			next = lines[i+1]
		}
		spans, after, info := markdown.TokenizeLine(line, next, state)
		state = after
		if info.Block != markdown.BlockHeading {
			continue
		}
		title := strings.TrimSpace(markdown.PlainText(line, spans))
		if title == "" {
			title = "(untitled)"
		}
		out = append(out, heading{line: i, level: int(info.Level), title: title, parent: -1})
	}
	linkTree(out)
	return out
}

func linkTree(headings []heading) {
	var stack []int
	for i := range headings {
		for len(stack) > 0 && headings[stack[len(stack)-1]].level >= headings[i].level {
			stack = stack[:len(stack)-1]
		}
		if len(stack) > 0 {
			parent := stack[len(stack)-1]
			headings[i].parent = parent
			headings[i].depth = headings[parent].depth + 1
			headings[parent].children = true
		}
		stack = append(stack, i)
	}
}

func headingAt(headings []heading, line int) int {
	return sort.Search(len(headings), func(i int) bool { return headings[i].line > line }) - 1
}

type row struct {
	index     int
	positions []int
	context   bool
}

func (h heading) key() string { return strings.Repeat("#", h.level) + " " + h.title }

func visibleRows(headings []heading, collapsed map[int]bool, filter string) []row {
	if strings.TrimSpace(filter) != "" {
		return filteredRows(headings, filter)
	}
	rows := make([]row, 0, len(headings))
	hiddenBelow := 0
	for i, h := range headings {
		if hiddenBelow > 0 && h.level > hiddenBelow {
			continue
		}
		hiddenBelow = 0
		rows = append(rows, row{index: i})
		if h.children && collapsed[i] {
			hiddenBelow = h.level
		}
	}
	return rows
}

func filteredRows(headings []heading, filter string) []row {
	pattern := fuzzy.Compile(filter)
	matched := map[int][]int{}
	shown := map[int]bool{}
	for i, h := range headings {
		if _, positions, ok := pattern.Match(h.title); ok {
			matched[i] = positions
			for j := i; j >= 0 && !shown[j]; j = headings[j].parent {
				shown[j] = true
			}
		}
	}
	rows := make([]row, 0, len(shown))
	for i := range headings {
		if !shown[i] {
			continue
		}
		positions, hit := matched[i]
		rows = append(rows, row{index: i, positions: positions, context: !hit})
	}
	return rows
}

func carried(old, fresh []heading) map[int]int {
	moved := map[int]int{}
	head := 0
	for head < len(old) && head < len(fresh) && old[head].key() == fresh[head].key() {
		moved[head] = head
		head++
	}
	tail := 0
	for tail < len(old)-head && tail < len(fresh)-head && old[len(old)-1-tail].key() == fresh[len(fresh)-1-tail].key() {
		moved[len(old)-1-tail] = len(fresh) - 1 - tail
		tail++
	}
	oldMiddle, freshMiddle := old[head:len(old)-tail], fresh[head:len(fresh)-tail]
	if len(oldMiddle) == len(freshMiddle) {
		for i := range oldMiddle {
			moved[head+i] = head + i
		}
		return moved
	}
	next := 0
	for i, h := range oldMiddle {
		for j := next; j < len(freshMiddle); j++ {
			if freshMiddle[j].key() == h.key() {
				moved[head+i] = head + j
				next = j + 1
				break
			}
		}
	}
	return moved
}
