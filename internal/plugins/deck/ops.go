package deck

import (
	"strings"

	"mdoffice/internal/core/markdown"
)

const newSlideTitle = "New slide"

type lineEdit struct {
	First, Last int
	Lines       []string
	Cursor      int
	SelectFrom  int
	SelectTo    int
}

func blank(line string) bool { return strings.TrimSpace(line) == "" }

func trimBlankLines(lines []string) []string {
	for len(lines) > 0 && blank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func slideBody(lines []string, s markdown.Slide) []string {
	first, last := min(max(s.First, 0), len(lines)), min(s.Last, len(lines)-1)
	if last < first {
		return nil
	}
	return lines[first : last+1]
}

func leadingBlank(lines []string) []string {
	n := 0
	for n < len(lines) && blank(lines[n]) {
		n++
	}
	return lines[:n]
}

func trailingBlank(lines []string) []string {
	n := len(lines)
	for n > 0 && blank(lines[n-1]) {
		n--
	}
	if n == 0 {
		return nil
	}
	return lines[n:]
}

func firstContentLine(lines []string, s markdown.Slide) int {
	for i := max(s.First, 0); i <= s.Last && i < len(lines); i++ {
		if !blank(lines[i]) {
			return i
		}
	}
	return min(max(s.First, 0), max(len(lines)-1, 0))
}

func insertionAnchor(lines []string, s markdown.Slide) int {
	for i := min(s.Last, len(lines)-1); i >= s.First && i >= 0; i-- {
		if !blank(lines[i]) {
			return i
		}
	}
	return min(max(s.First-1, 0), max(len(lines)-1, 0))
}

func appendAfter(lines []string, s markdown.Slide, content []string) lineEdit {
	anchor := insertionAnchor(lines, s)
	out := append([]string{lines[anchor], "", "---", ""}, content...)
	if anchor+1 < len(lines) && !blank(lines[anchor+1]) {
		out = append(out, "")
	}
	return lineEdit{First: anchor, Last: anchor, Lines: out, Cursor: anchor + 4}
}

func newSlideEdit(lines []string, slides []markdown.Slide, k int) lineEdit {
	heading := "## " + newSlideTitle
	e := appendAfter(lines, slides[k], []string{heading})
	e.SelectFrom, e.SelectTo = len("## "), len(heading)
	return e
}

func duplicateSlideEdit(lines []string, slides []markdown.Slide, k int) lineEdit {
	content := append([]string(nil), trimBlankLines(slideBody(lines, slides[k]))...)
	return appendAfter(lines, slides[k], content)
}

func deleteSlideEdit(lines []string, slides []markdown.Slide, k int) (lineEdit, bool) {
	s := slides[k]
	switch {
	case len(slides) == 1:
		if len(trimBlankLines(slideBody(lines, s))) == 0 {
			return lineEdit{}, false
		}
		return lineEdit{First: s.First, Last: s.Last, Lines: []string{""}, Cursor: s.First}, true
	case k == 0:
		last := slides[1].First - 1
		if last < s.First {
			return lineEdit{}, false
		}
		extra := len(leadingBlank(slideBody(lines, slides[1]))) - len(leadingBlank(slideBody(lines, s)))
		last = min(last+max(extra, 0), len(lines)-2)
		return lineEdit{First: s.First, Last: last, Cursor: s.First}, true
	}
	cursor := s.First
	if k == len(slides)-1 {
		cursor = firstContentLine(lines, slides[k-1])
	}
	return lineEdit{First: s.First - 1, Last: s.Last, Cursor: cursor}, true
}

func moveSlideEdit(lines []string, slides []markdown.Slide, k, delta int) (lineEdit, bool) {
	a := min(k, k+delta)
	b := a + 1
	if a < 0 || b >= len(slides) || (delta != 1 && delta != -1) {
		return lineEdit{}, false
	}
	bodyA, bodyB := slideBody(lines, slides[a]), slideBody(lines, slides[b])
	separator := lines[slides[b].First-1]
	lead := leadingBlank(bodyA)
	upper, lower := trimBlankLines(bodyB), trimBlankLines(bodyA)
	var out []string
	out = append(out, lead...)
	out = append(out, upper...)
	out = append(out, "", separator, "")
	out = append(out, lower...)
	trail := trailingBlank(bodyB)
	if len(trail) == 0 && slides[b].Last+1 < len(lines) {
		trail = []string{""}
	}
	out = append(out, trail...)
	e := lineEdit{First: slides[a].First, Last: slides[b].Last, Lines: out}
	e.Cursor = slides[a].First + len(lead)
	if delta > 0 {
		e.Cursor += len(upper) + 3
	}
	return e, true
}
