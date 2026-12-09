package find

import (
	"fmt"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	scopePriority  = plugin.LayerSearchScope
	matchPriority  = plugin.LayerSearch
	activePriority = plugin.LayerSearchActive
	scopeTint      = 0.35
)

type lineCache struct {
	version    uint64
	generation int
	lines      map[int][]buffer.Range
}

type session struct {
	doc        plugin.Document
	pattern    string
	query      *buffer.Query
	problem    string
	scoped     bool
	scope      buffer.Range
	scopeTail  int
	current    buffer.Range
	hasCurrent bool
	matches    []buffer.Range
	counted    bool
	capped     bool
	generation int
	cache      lineCache
}

type tally struct {
	matches []buffer.Range
	capped  bool
}

func (s *session) within() buffer.Range {
	if s.scoped {
		return s.scope
	}
	return wholeDocument(s.doc.Buffer())
}

func (s *session) onCurrent(b *buffer.Buffer) bool {
	return s.hasCurrent && !b.HasSelection() && b.Cursor() == s.current.Start
}

func (s *session) lineMatches(line int) []buffer.Range {
	b := s.doc.Buffer()
	if s.cache.lines == nil || s.cache.version != b.Version() || s.cache.generation != s.generation {
		s.cache = lineCache{version: b.Version(), generation: s.generation, lines: map[int][]buffer.Range{}}
	}
	found, known := s.cache.lines[line]
	if !known {
		found = matchesOnLine(b, s.query, line, s.within())
		s.cache.lines[line] = found
	}
	return found
}

func (s *session) rememberScopeTail() {
	b := s.doc.Buffer()
	s.scopeTail = len(b.Line(s.scope.End.Line)) - s.scope.End.Col
}

func (s *session) counter() (text string, failed bool) {
	switch {
	case s.problem != "":
		return "Bad regex", true
	case s.query == nil:
		return "", false
	case !s.counted:
		return "Searching", false
	case len(s.matches) == 0:
		return "No results", true
	}
	total := fmt.Sprint(len(s.matches))
	if s.capped {
		total += "+"
	}
	if s.hasCurrent {
		if i, ok := matchIndex(s.matches, s.current); ok {
			return fmt.Sprintf("%d of %s", i+1, total), false
		}
	}
	return total + " found", false
}

func (p *Plugin) large() bool { return p.s.doc.Buffer().LineCount() > largeDocLines }

func (p *Plugin) rebuildQuery() {
	s := p.s
	s.generation++
	s.pattern = p.bar.find.Value()
	s.query, s.problem = nil, ""
	s.matches, s.counted, s.capped = nil, true, false
	s.hasCurrent = false
	if s.pattern == "" {
		return
	}
	q, err := buffer.Compile(s.pattern, p.findOptions())
	if err != nil {
		s.problem = patternProblem(err)
		return
	}
	s.query, s.counted = q, false
}

func (p *Plugin) queryChanged() {
	if p.autoRegex && !strings.Contains(p.bar.find.Value(), `\n`) && !strings.Contains(p.bar.replace.Value(), `\n`) {
		p.dropAutoRegex()
		literal, cursor := unquoteMeta(p.bar.find.Value(), p.bar.find.Cursor())
		p.bar.find.SetValue(literal)
		p.bar.find.SetCursor(cursor)
		p.h.SetStatusMessage("Regular expression off: the search is one line again")
	}
	p.rebuildQuery()
	p.lastQuery = p.s.pattern
	if p.large() {
		p.searchSoon()
		return
	}
	p.searchNow()
}

func (p *Plugin) searchNow() {
	if p.s == nil {
		return
	}
	p.jump()
	p.recountNow()
}

func (p *Plugin) jump() {
	s := p.s
	if s.query == nil {
		return
	}
	b := s.doc.Buffer()
	r, ok := nextMatch(b, s.query, b.Selection().Range().Start, s.within(), true)
	if !ok {
		s.hasCurrent = false
		return
	}
	p.goTo(r)
}

func (p *Plugin) goTo(r buffer.Range) {
	s := p.s
	s.current, s.hasCurrent = r, true
	s.doc.Buffer().MoveTo(r.Start, false)
	p.keepCurrentVisible(true)
}

type visibility int

const (
	shown visibility = iota
	offscreen
	covered
)

func (p *Plugin) cursorVisibility() visibility {
	x, y, visible := p.h.CursorScreenPosition()
	switch {
	case !visible:
		return offscreen
	case p.bar.covers(x, y):
		return covered
	}
	return shown
}

func (p *Plugin) currentVisibility() visibility {
	b := p.s.doc.Buffer()
	b.MoveTo(p.s.current.End, false)
	end := p.cursorVisibility()
	b.MoveTo(p.s.current.Start, false)
	return max(end, p.cursorVisibility())
}

func (p *Plugin) keepCurrentVisible(mayFlip bool) {
	s := p.s
	if s == nil || !s.onCurrent(s.doc.Buffer()) {
		return
	}
	if p.currentVisibility() == shown {
		return
	}
	p.h.RevealPosition(s.doc, s.current.End)
	p.h.RevealPosition(s.doc, s.current.Start)
	if mayFlip && p.currentVisibility() == covered {
		p.flipDock()
	}
}

func (p *Plugin) step(forward bool) {
	s := p.s
	if s.query == nil {
		return
	}
	b := s.doc.Buffer()
	selected := b.Selection().Range()
	var r buffer.Range
	var ok bool
	switch {
	case !forward:
		r, ok = prevMatch(b, s.query, selected.Start, s.within(), p.wraps())
	case s.onCurrent(b):
		r, ok = nextAfter(b, s.query, s.current, s.within(), p.wraps())
	default:
		r, ok = nextMatch(b, s.query, selected.End, s.within(), p.wraps())
	}
	if !ok {
		if len(s.matches) > 0 {
			p.h.SetStatusMessage("No more results")
		}
		return
	}
	p.goTo(r)
}

func (p *Plugin) recountNow() {
	s := p.s
	if s == nil {
		return
	}
	if s.query == nil {
		s.matches, s.counted, s.capped = nil, true, false
		return
	}
	b := s.doc.Buffer()
	if !p.large() {
		s.matches, s.capped = countMatches(b, s.query, s.within(), matchLimit)
		s.counted = true
		return
	}
	s.counted = false
	generation, q, within, data := s.generation, s.query, s.within(), b.Bytes()
	p.h.Go(func() any {
		snapshot := buffer.NewFromBytes(data, buffer.Options{})
		found, capped := countMatches(snapshot, q, within, matchLimit)
		return tally{found, capped}
	}, func(result any) {
		if p.s != s || s.generation != generation {
			return
		}
		t := result.(tally)
		s.matches, s.capped, s.counted = t.matches, t.capped, true
	})
}

func (p *Plugin) documentEdited(c buffer.Change) {
	s := p.s
	b := s.doc.Buffer()
	s.generation++
	if s.scoped {
		s.scope = shiftedScope(s.scope, scopeEdit{change: c, cursor: b.Cursor(), tail: s.scopeTail, internal: p.selfEdit},
			func(line int) int { return len(b.Line(line)) }, b.LineCount())
		s.rememberScopeTail()
	}
	if s.hasCurrent && s.query != nil {
		shifted, touched := shiftedMatch(s.current, c)
		s.current = shifted
		if touched || shifted.Start.Line >= b.LineCount() {
			s.hasCurrent = containsRange(matchesOnLine(b, s.query, shifted.Start.Line, s.within()), shifted)
		}
	}
	if s.query == nil {
		return
	}
	if p.large() {
		s.counted = false
		p.recountSoon()
		return
	}
	p.recountNow()
}

func (p *Plugin) setScope(r buffer.Range) {
	s := p.s
	s.scoped, s.scope = true, r
	s.rememberScopeTail()
	s.generation++
}

func (p *Plugin) clearScope() {
	p.s.scoped = false
	p.s.generation++
}

func (p *Plugin) toggleScope() {
	s := p.s
	if s.scoped {
		p.clearScope()
	} else {
		b := s.doc.Buffer()
		if !b.HasSelection() {
			p.h.SetStatusMessage("Select the text to search within first")
			return
		}
		p.setScope(b.Selection().Range())
		b.MoveTo(s.scope.Start, false)
	}
	p.rebuildQuery()
	p.searchNow()
}

func (p *Plugin) dropAutoRegex() {
	p.flags.regex, p.autoRegex = false, false
}

func (p *Plugin) toggleFlag(flag *bool) {
	if flag == &p.flags.regex {
		p.autoRegex = false
	}
	*flag = !*flag
	p.rebuildQuery()
	p.searchNow()
}

func (p *Plugin) replacement() string {
	text := p.bar.replace.Value()
	p.lastReplace = text
	p.replaceHistory.add(text)
	groups := 0
	if p.s.query != nil {
		groups = p.s.query.Groups()
	}
	return replacementTemplate(text, p.flags.regex, groups)
}

func (p *Plugin) replaceCurrent() {
	s := p.s
	if s.query == nil {
		return
	}
	b := s.doc.Buffer()
	if !s.onCurrent(b) {
		p.step(true)
		return
	}
	replaced := s.current
	p.findHistory.add(s.pattern)
	text := p.replacement()
	b.BreakUndo()
	p.selfEdit = true
	ok := false
	if p.flags.keepCase {
		ok = p.replaceKeepingCase(text, []buffer.Range{replaced}) == 1
		if ok {
			b.SetSelection(buffer.Selection{Anchor: replaced.Start, Head: endOfInsert(replaced.Start, p.lastInserted)})
		}
	} else {
		ok = b.ReplaceMatch(s.query, replaced, text)
	}
	p.selfEdit = false
	b.BreakUndo()
	if !ok {
		p.step(true)
		return
	}
	end := b.Selection().Range().End
	b.MoveTo(end, false)
	s.hasCurrent = false
	inserted := buffer.Range{Start: end, End: end}
	var next buffer.Range
	if replaced.Empty() {
		next, ok = nextAfter(b, s.query, inserted, s.within(), p.wraps())
	} else {
		next, ok = nextMatch(b, s.query, end, s.within(), p.wraps())
	}
	if ok {
		p.goTo(next)
	}
}

func (p *Plugin) replaceAll() {
	s := p.s
	if s.query == nil {
		return
	}
	b := s.doc.Buffer()
	p.findHistory.add(s.pattern)
	text := p.replacement()
	b.BreakUndo()
	p.selfEdit = true
	n := 0
	if p.flags.keepCase {
		n = p.replaceKeepingCase(text, b.FindInRange(s.query, s.within()))
	} else {
		n = b.ReplaceAllIn(s.query, text, s.within())
	}
	p.selfEdit = false
	b.BreakUndo()
	switch n {
	case 0:
		p.h.SetStatusMessage("Nothing to replace")
	case 1:
		p.report("Replaced 1 occurrence")
	default:
		p.report(fmt.Sprintf("Replaced %d occurrences", n))
	}
}

func (p *Plugin) report(message string) {
	if p.bar != nil && p.bar.anchor == plugin.AnchorEditorBottomRight {
		p.h.SetStatusMessage(message)
		return
	}
	p.h.Toast(plugin.ToastSuccess, message)
}

func (p *Plugin) replaceKeepingCase(template string, matches []buffer.Range) int {
	s := p.s
	x, err := newExpander(s.pattern, p.flags, template, true)
	if err != nil || len(matches) == 0 {
		return 0
	}
	x.query = s.query
	b := s.doc.Buffer()
	edits := make([]buffer.Edit, len(matches))
	for i, r := range matches {
		edits[i] = buffer.Edit{Range: r, Text: x.expand(b, r)}
	}
	p.lastInserted = edits[0].Text
	if err := s.doc.Apply(edits); err != nil {
		return 0
	}
	return len(edits)
}

func (p *Plugin) scopeStyle() *draw.Style {
	selection, editor := p.h.Style(theme.Selection).BG, p.h.Style(theme.EditorBG).BG
	return &draw.Style{BG: selection.Mix(editor, scopeTint)}
}

func scopeColumns(scope buffer.Range, line, length int) (from, to int, ok bool) {
	if line < scope.Start.Line || line > scope.End.Line {
		return 0, 0, false
	}
	from, to = 0, length
	if line == scope.Start.Line {
		from = scope.Start.Col
	}
	if line == scope.End.Line {
		to = scope.End.Col
	}
	return from, to, to > from
}

func (p *Plugin) decorate(d plugin.Document, line int) plugin.LineDecorations {
	var out plugin.LineDecorations
	s := p.s
	if s == nil || d.ID() != s.doc.ID() {
		return out
	}
	if s.scoped {
		if from, to, ok := scopeColumns(s.scope, line, len(d.Buffer().Line(line))); ok {
			out.Spans = append(out.Spans, plugin.SpanDecoration{Start: from, End: to, Style: p.scopeStyle(), Priority: scopePriority})
		}
	}
	if s.query == nil {
		return out
	}
	length := len(d.Buffer().Line(line))
	for _, r := range s.lineMatches(line) {
		from, to := columnsOnLine(r, line, length)
		if from >= to {
			continue
		}
		span := plugin.SpanDecoration{Start: from, End: to, Role: theme.FindMatch, Priority: matchPriority, KeepForeground: true}
		if s.hasCurrent && r == s.current {
			span.Role, span.Priority, span.KeepForeground = theme.FindMatchActive, activePriority, false
		}
		out.Spans = append(out.Spans, span)
	}
	if len(out.Spans) > 0 && out.Spans[len(out.Spans)-1].Style == nil {
		out.Gutter = []plugin.GutterMark{{Glyph: " ", Role: gutterRole(out.Spans)}}
	}
	return out
}

func gutterRole(spans []plugin.SpanDecoration) theme.Role {
	for _, span := range spans {
		if span.Role == theme.FindMatchActive && span.Style == nil {
			return theme.FindMatchActive
		}
	}
	return theme.FindMatch
}
