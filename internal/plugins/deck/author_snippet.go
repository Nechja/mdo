package deck

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

const (
	snippetOpen     = "${"
	snippetClose    = "}"
	snippetPriority = 70
)

type snippetMark struct {
	line, start, end int
}

func expandSnippet(text string) ([]string, []snippetMark) {
	var out []string
	var marks []snippetMark
	for i, line := range strings.Split(text, "\n") {
		var b strings.Builder
		for {
			open := strings.Index(line, snippetOpen)
			if open < 0 {
				break
			}
			shut := strings.Index(line[open+len(snippetOpen):], snippetClose)
			if shut < 0 {
				break
			}
			b.WriteString(line[:open])
			start := b.Len()
			b.WriteString(line[open+len(snippetOpen) : open+len(snippetOpen)+shut])
			marks = append(marks, snippetMark{line: i, start: start, end: b.Len()})
			line = line[open+len(snippetOpen)+shut+len(snippetClose):]
		}
		b.WriteString(line)
		out = append(out, b.String())
	}
	return out, marks
}

func stripSnippet(text string) string {
	lines, _ := expandSnippet(text)
	return strings.Join(lines, "\n")
}

type placeholders struct {
	doc     int
	version uint64
	first   int
	lines   []string
	marks   []buffer.Range
	active  int
	end     buffer.Pos
}

func (s *placeholders) last() int { return s.first + len(s.lines) - 1 }

func (s *placeholders) covers(pos buffer.Pos) bool {
	return pos.Line >= s.first && pos.Line <= s.last()
}

func offsetIn(lines []string, p buffer.Pos) int {
	n := 0
	for i := 0; i < p.Line && i < len(lines); i++ {
		n += len(lines[i]) + 1
	}
	return n + p.Col
}

func posIn(lines []string, offset int) buffer.Pos {
	for i, l := range lines {
		if offset <= len(l) {
			return buffer.Pos{Line: i, Col: offset}
		}
		offset -= len(l) + 1
	}
	last := len(lines) - 1
	return buffer.Pos{Line: last, Col: len(lines[last])}
}

func commonEnds(a, b string) (prefix, suffix int) {
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	for suffix < len(a)-prefix && suffix < len(b)-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}
	return prefix, suffix
}

func shiftMark(r buffer.Range, oldLines, newLines []string, from, to, grown int) (buffer.Range, bool) {
	start, end := offsetIn(oldLines, r.Start), offsetIn(oldLines, r.End)
	switch {
	case from >= start && to <= end:
		end += grown
	case end <= from:
	case start >= to:
		start, end = start+grown, end+grown
	default:
		return buffer.Range{}, false
	}
	return buffer.Range{Start: posIn(newLines, start), End: posIn(newLines, end)}, true
}

func (s *placeholders) edited(c buffer.Change, line func(int) string) bool {
	delta := c.NewLastLine - c.OldLastLine
	if c.OldLastLine < s.first {
		s.first += delta
		return true
	}
	if c.FirstLine > s.last() {
		return true
	}
	if c.FirstLine < s.first || c.OldLastLine > s.last() {
		return false
	}
	oldLines := s.lines
	newLines := make([]string, len(oldLines)+delta)
	if len(newLines) == 0 {
		return false
	}
	for i := range newLines {
		newLines[i] = line(s.first + i)
	}
	lo, hi := c.FirstLine-s.first, c.OldLastLine-s.first
	oldText := strings.Join(oldLines[lo:hi+1], "\n")
	newText := strings.Join(newLines[lo:hi+1+delta], "\n")
	prefix, suffix := commonEnds(oldText, newText)
	base := offsetIn(oldLines, buffer.Pos{Line: lo})
	from, to := base+prefix, base+len(oldText)-suffix
	grown := len(newText) - len(oldText)
	for i, r := range s.marks {
		next, ok := shiftMark(r, oldLines, newLines, from, to, grown)
		if !ok {
			return false
		}
		s.marks[i] = next
	}
	if end, ok := shiftMark(buffer.Range{Start: s.end, End: s.end}, oldLines, newLines, from, to, grown); ok {
		s.end = end.End
	}
	s.lines = newLines
	return true
}

func absolute(r buffer.Range, first int) buffer.Range {
	r.Start.Line += first
	r.End.Line += first
	return r
}

func (s *placeholders) mark(i int) buffer.Range { return absolute(s.marks[i], s.first) }

type snippets struct {
	p       *Plugin
	session *placeholders
}

func (sn *snippets) register() {
	sn.p.h.AddKeyInterceptor(snippetPriority, sn.key)
	sn.p.h.AddDocumentListener(sn.documentEvent)
}

func (sn *snippets) begin(d plugin.Document, first int, lines []string, marks []snippetMark) {
	sn.session = nil
	if len(lines) == 0 {
		return
	}
	s := &placeholders{doc: d.ID(), first: first, lines: append([]string(nil), lines...)}
	for _, m := range marks {
		s.marks = append(s.marks, buffer.Range{Start: buffer.Pos{Line: m.line, Col: m.start}, End: buffer.Pos{Line: m.line, Col: m.end}})
	}
	s.end = buffer.Pos{Line: len(lines) - 1, Col: len(lines[len(lines)-1])}
	b := d.Buffer()
	if len(s.marks) == 0 {
		b.MoveTo(absolute(buffer.Range{Start: s.end}, first).Start, false)
		return
	}
	s.version = b.Version()
	sn.session = s
	sn.selectMark(d, 0)
}

func (sn *snippets) selectMark(d plugin.Document, i int) {
	s := sn.session
	s.active = i
	r := s.mark(i)
	sn.p.h.RevealRange(d, r)
	d.Buffer().SetSelection(buffer.Selection{Anchor: r.Start, Head: r.End})
}

func (sn *snippets) end() { sn.session = nil }

func (sn *snippets) documentEvent(e plugin.DocumentEvent) {
	s := sn.session
	if s == nil || e.Doc == nil || e.Doc.ID() != s.doc {
		return
	}
	if e.Kind == plugin.DocumentClosed {
		sn.end()
		return
	}
	if e.Kind != plugin.DocumentChanged {
		return
	}
	b := e.Doc.Buffer()
	if !s.edited(e.Change, b.Line) {
		sn.end()
		return
	}
	s.version = b.Version()
}

func (sn *snippets) key(d plugin.Document, e plugin.KeyEvent) bool {
	s := sn.session
	if s == nil {
		return false
	}
	switch e.Key {
	case "tab", "shift+tab", "esc":
	default:
		return false
	}
	if d == nil || d.ID() != s.doc {
		return false
	}
	b := d.Buffer()
	if b.Version() != s.version || !s.covers(b.Cursor()) {
		sn.end()
		return false
	}
	switch e.Key {
	case "esc":
		sn.end()
		return false
	case "shift+tab":
		if s.active > 0 {
			sn.selectMark(d, s.active-1)
		}
		return true
	}
	if s.active+1 < len(s.marks) {
		sn.selectMark(d, s.active+1)
		return true
	}
	end := absolute(buffer.Range{Start: s.end, End: s.end}, s.first).End
	sn.end()
	b.MoveTo(end, false)
	sn.p.h.RevealPosition(d, end)
	return true
}

func (sn *snippets) active(d plugin.Document) bool {
	s := sn.session
	return s != nil && d != nil && s.doc == d.ID() && s.version == d.Buffer().Version()
}
