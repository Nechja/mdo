package mdedit

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

type continuation struct {
	docID   int
	line    int
	prefix  string
	carried string
	marker  item
}

func (p *Plugin) rememberContinuation(d plugin.Document) {
	b := d.Buffer()
	cur := b.Cursor()
	line := b.Line(cur.Line)
	marker := parseItem(line[:cur.Col])
	if !marker.hasMarker() || marker.content != cur.Col {
		p.continued = nil
		return
	}
	p.continued = &continuation{docID: d.ID(), line: cur.Line, prefix: line[:cur.Col], carried: line[cur.Col:], marker: marker}
}

func (c *continuation) typedMarker(b *buffer.Buffer) (buffer.Range, bool, bool) {
	cur := b.Cursor()
	line := b.Line(cur.Line)
	if cur.Line != c.line || b.HasSelection() || !strings.HasPrefix(line, c.prefix) || cur.Col < len(c.prefix) {
		return buffer.Range{}, false, false
	}
	typed := line[len(c.prefix):cur.Col]
	if !c.couldBecomeMarker(typed) {
		return buffer.Range{}, false, false
	}
	whole := line[cur.Col:] == c.carried && c.duplicates(typed)
	return buffer.Range{Start: buffer.Pos{Line: cur.Line, Col: len(c.prefix)}, End: cur}, whole, true
}

func (c *continuation) candidates() []string {
	own := c.prefix[c.marker.markStart:]
	if c.marker.ordered {
		return []string{own}
	}
	bullet := own[:1]
	if c.marker.hasTask() {
		return []string{own, bullet + " [ ] "}
	}
	return []string{"- ", "* ", "+ "}
}

func (c *continuation) couldBecomeMarker(typed string) bool {
	if c.marker.ordered && orderedMarker(typed, true) {
		return true
	}
	for _, m := range c.candidates() {
		if strings.HasPrefix(m, typed) {
			return true
		}
	}
	return false
}

func (c *continuation) duplicates(typed string) bool {
	if c.marker.ordered {
		return orderedMarker(typed, false) && typed[len(typed)-2] == c.prefix[c.marker.markEnd-1]
	}
	for _, m := range c.candidates() {
		if typed == m {
			return true
		}
	}
	return false
}

func orderedMarker(typed string, partial bool) bool {
	digits := 0
	for digits < len(typed) && isDigit(typed[digits]) {
		digits++
	}
	rest := typed[digits:]
	if partial && (rest == "" || rest == "." || rest == ")") {
		return true
	}
	return digits > 0 && digits <= 9 && (rest == ". " || rest == ") ")
}

func (p *Plugin) swallowDuplicateMarker(d plugin.Document, _ string) {
	if !prose(d) {
		return
	}
	c := p.continued
	if c == nil || c.docID != d.ID() {
		return
	}
	b := d.Buffer()
	typed, whole, alive := c.typedMarker(b)
	if !alive {
		p.continued = nil
		return
	}
	if !whole {
		return
	}
	p.continued = nil
	b.BreakUndo()
	p.apply(d, []buffer.Edit{{Range: typed}}, caret(typed.Start))
	b.BreakUndo()
}
