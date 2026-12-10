package spell

import (
	"slices"
	"strings"
	"sync"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	corespell "mdoffice/internal/core/spell"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
)

type lineEntry struct {
	text    string
	state   markdown.State
	rev     uint64
	checked bool
	issues  []corespell.Misspelling
	lo, hi  int
}

const longLine = 64 << 10

func longLineSpan(d plugin.Document, line int, text string, reach int) (lo, hi int) {
	center := 0
	if c := d.Buffer().Cursor(); c.Line == line {
		center = c.Col
	}
	lo = max(min(center-reach, len(text)-2*reach), 0)
	return lo, min(lo+2*reach, len(text))
}

type ignoredOnce struct {
	line, start int
	word        string
	text        string
}

type docState struct {
	entries []lineEntry
	count   int
	swept   bool
	pending map[int]bool
	sweepID int
	ignored []ignoredOnce
	lex     sweepCache
}

type snapshot struct{ lines []string }

func (s *snapshot) Len() int          { return len(s.lines) }
func (s *snapshot) Line(i int) string { return s.lines[i] }

type sweepCache struct {
	mu    sync.Mutex
	src   snapshot
	cache *markdown.Cache
}

func (c *sweepCache) update(lines []string, lang string) *markdown.Cache {
	if c.cache == nil || c.cache.Language() != lang {
		c.src.lines = lines
		c.cache = markdown.NewCache(&c.src)
		c.cache.SetLanguage(lang)
		return c.cache
	}
	old := c.src.lines
	c.src.lines = lines
	head := 0
	for head < len(old) && head < len(lines) && old[head] == lines[head] {
		head++
	}
	if head == len(old) && head == len(lines) {
		return c.cache
	}
	tail := 0
	for tail < len(old)-head && tail < len(lines)-head && old[len(old)-1-tail] == lines[len(lines)-1-tail] {
		tail++
	}
	c.cache.Invalidate(head, len(old)-1-tail, len(lines)-1-tail)
	return c.cache
}

func (st *docState) ignores(line int, m corespell.Misspelling) bool {
	for _, ig := range st.ignored {
		if ig.line == line && ig.start == m.Start && ig.word == m.Word {
			return true
		}
	}
	return false
}

func (st *docState) visible(line int, issues []corespell.Misspelling) []corespell.Misspelling {
	if len(st.ignored) == 0 || len(issues) == 0 {
		return issues
	}
	kept := make([]corespell.Misspelling, 0, len(issues))
	for _, m := range issues {
		if !st.ignores(line, m) {
			kept = append(kept, m)
		}
	}
	return kept
}

func wholeWordAt(text string, start int, word string) bool {
	return start >= 0 && start+len(word) <= len(text) && text[start:start+len(word)] == word &&
		!wordByte(text, start-1) && !wordByte(text, start+len(word))
}

func commonPrefix(a, b string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

func commonSuffix(a, b string, limit int) int {
	n := 0
	for n < limit && a[len(a)-1-n] == b[len(b)-1-n] {
		n++
	}
	return n
}

func (ig ignoredOnce) keptByPrefix(now string) (ignoredOnce, bool) {
	if commonPrefix(ig.text, now) < ig.start+len(ig.word) || !wholeWordAt(now, ig.start, ig.word) {
		return ig, false
	}
	ig.text = now
	return ig, true
}

func (ig ignoredOnce) keptBySuffix(now string) (ignoredOnce, bool) {
	suffix := commonSuffix(ig.text, now, min(len(ig.text), len(now)))
	moved := ig.start + len(now) - len(ig.text)
	if len(ig.text)-suffix > ig.start || !wholeWordAt(now, moved, ig.word) {
		return ig, false
	}
	ig.start, ig.text = moved, now
	return ig, true
}

func (st *docState) trackIgnored(change buffer.Change, lineAt func(line int) string) {
	kept := st.ignored[:0]
	for _, ig := range st.ignored {
		switch {
		case ig.line < change.FirstLine:
			kept = append(kept, ig)
			continue
		case ig.line > change.OldLastLine:
			ig.line += change.NewLastLine - change.OldLastLine
			kept = append(kept, ig)
			continue
		}
		if ig.line == change.FirstLine {
			if moved, ok := ig.keptByPrefix(lineAt(change.FirstLine)); ok {
				kept = append(kept, moved)
				continue
			}
		}
		if ig.line == change.OldLastLine && change.NewLastLine >= change.FirstLine {
			if moved, ok := ig.keptBySuffix(lineAt(change.NewLastLine)); ok {
				moved.line = change.NewLastLine
				kept = append(kept, moved)
			}
		}
	}
	st.ignored = kept
}

type typingState struct {
	docID     int
	active    bool
	anchored  bool
	line, col int
}

func (p *Plugin) state(d plugin.Document) *docState {
	st := p.docs[d.ID()]
	if st == nil {
		st = &docState{pending: map[int]bool{}}
		p.docs[d.ID()] = st
	}
	if n := d.Buffer().LineCount(); len(st.entries) != n {
		st.entries, st.count = make([]lineEntry, n), 0
		st.pending = map[int]bool{}
	}
	return st
}

func (st *docState) set(line int, e lineEntry) {
	old := &st.entries[line]
	if old.checked {
		st.count -= len(old.issues)
	}
	if e.checked {
		st.count += len(e.issues)
	}
	*old = e
}

func (st *docState) splice(change buffer.Change) {
	first, oldLast, newLast := change.FirstLine, change.OldLastLine, change.NewLastLine
	if first < 0 || oldLast < first || oldLast >= len(st.entries) || newLast < first-1 {
		st.entries, st.count = nil, 0
		return
	}
	single := oldLast == first && newLast == first
	for i := first; i <= oldLast; i++ {
		if e := &st.entries[i]; e.checked {
			st.count -= len(e.issues)
			e.checked = false
		}
		if !single {
			st.entries[i] = lineEntry{}
		}
	}
	if single {
		return
	}
	st.entries = slices.Replace(st.entries, first, oldLast+1, make([]lineEntry, newLast-first+1)...)
	pending := map[int]bool{}
	for line := range st.pending {
		switch {
		case line < first:
			pending[line] = true
		case line > oldLast:
			pending[line+newLast-oldLast] = true
		}
	}
	st.pending = pending
}

func (p *Plugin) ready() bool {
	return p.enabled && p.missing == "" && p.loaded && p.checker.Ready()
}

func (p *Plugin) checkLine(d plugin.Document, st *docState, line int) {
	md := d.Markdown()
	md.Prepare(line)
	text := d.Buffer().Line(line)
	lo, hi := 0, len(text)
	if len(text) > longLine {
		lo, hi = longLineSpan(d, line, text, longLine/2)
		lo, hi = corespell.Window(text, lo, hi)
	}
	st.set(line, lineEntry{
		text: text, state: md.StartState(line), rev: p.checker.Revision(), checked: true, lo: lo, hi: hi,
		issues: st.visible(line, p.checker.CheckWindow(text, documentSkipRanges(md.Language(), text, md.Line(line)), lo, hi)),
	})
	delete(st.pending, line)
}

func (p *Plugin) current(d plugin.Document, st *docState, line int) bool {
	e := &st.entries[line]
	text := d.Buffer().Line(line)
	if !e.checked || e.rev != p.checker.Revision() || e.text != text || e.state != d.Markdown().StartState(line) {
		return false
	}
	if len(text) <= longLine {
		return true
	}
	lo, hi := longLineSpan(d, line, text, longLine/4)
	return e.lo <= lo && hi <= e.hi
}

func surviving(e *lineEntry, text string) []corespell.Misspelling {
	var out []corespell.Misspelling
	for _, m := range e.issues {
		if m.End <= len(text) && text[m.Start:m.End] == m.Word && !wordByte(text, m.Start-1) && !wordByte(text, m.End) {
			out = append(out, m)
		}
	}
	return out
}

func wordByte(text string, i int) bool {
	if i < 0 || i >= len(text) {
		return false
	}
	c := text[i]
	return c >= 0x80 || c == '\'' || (c >= '0' && c <= '9') || (c|0x20 >= 'a' && c|0x20 <= 'z')
}

func (p *Plugin) lineIssues(d plugin.Document, st *docState, line int) []corespell.Misspelling {
	if line < 0 || line >= len(st.entries) {
		return nil
	}
	if !p.current(d, st, line) {
		e := &st.entries[line]
		if st.pending[line] && e.text != "" && e.rev == p.checker.Revision() {
			return surviving(e, d.Buffer().Line(line))
		}
		p.checkLine(d, st, line)
		p.revision++
	}
	return st.entries[line].issues
}

func (p *Plugin) hiddenWhileTyping(d plugin.Document, line int, m corespell.Misspelling) bool {
	if !p.typing.active || p.typing.docID != d.ID() {
		return false
	}
	cursor := d.Buffer().Cursor()
	return cursor.Line == line && m.Start <= cursor.Col && cursor.Col <= m.End
}

func (p *Plugin) decorate(d plugin.Document, line int) plugin.LineDecorations {
	var out plugin.LineDecorations
	if !p.checks(d) {
		return out
	}
	st := p.state(d)
	for _, m := range p.lineIssues(d, st, line) {
		if p.hiddenWhileTyping(d, line, m) {
			continue
		}
		out.Spans = append(out.Spans, plugin.SpanDecoration{Start: m.Start, End: m.End, Role: theme.DiagSpelling, Priority: plugin.LayerSpelling})
	}
	return out
}

func (p *Plugin) flushPending(d plugin.Document, st *docState) {
	for line := range st.pending {
		if line < len(st.entries) {
			p.checkLine(d, st, line)
		}
	}
	st.pending = map[int]bool{}
}

func (p *Plugin) recheckPending() {
	if !p.ready() {
		return
	}
	for _, d := range p.h.Documents() {
		st := p.docs[d.ID()]
		if st == nil || len(st.entries) != d.Buffer().LineCount() {
			continue
		}
		p.flushPending(d, st)
	}
	p.revision++
	p.learnSuggestions()
	p.h.Redraw()
}

func (p *Plugin) noteTyping(d plugin.Document) {
	p.typing = typingState{docID: d.ID(), active: true}
}

func (p *Plugin) cursorMoved(d plugin.Document) {
	t := &p.typing
	if !t.active || t.docID != d.ID() {
		return
	}
	cursor := d.Buffer().Cursor()
	if !t.anchored {
		t.anchored, t.line, t.col = true, cursor.Line, cursor.Col
		return
	}
	text := d.Buffer().Line(cursor.Line)
	lo, hi := min(t.col, cursor.Col), max(t.col, cursor.Col)
	if cursor.Line == t.line && hi <= len(text) && !strings.ContainsAny(text[lo:hi], " \t") {
		return
	}
	t.active = false
	p.revision++
}

func (p *Plugin) documentChanged(d plugin.Document, change buffer.Change) {
	st := p.docs[d.ID()]
	if st == nil {
		return
	}
	st.trackIgnored(change, d.Buffer().Line)
	st.splice(change)
	if p.typing.active && p.typing.docID == d.ID() {
		p.typing.anchored = false
	}
	if change.FirstLine == change.OldLastLine && change.FirstLine == change.NewLastLine && change.FirstLine < len(st.entries) {
		st.pending[change.FirstLine] = true
		p.recheckSoon()
	}
	p.revision++
	p.sweepSoon()
}

type sweepResult struct {
	issues [][]corespell.Misspelling
	states []markdown.State
	kept   []bool
}

func (p *Plugin) sweep(d plugin.Document) {
	if !p.checks(d) {
		return
	}
	st := p.state(d)
	b := d.Buffer()
	lines := make([]string, b.LineCount())
	for i := range lines {
		lines[i] = b.Line(i)
	}
	st.sweepID++
	id, rev, checker, docID := st.sweepID, p.checker.Revision(), p.checker, d.ID()
	known := slices.Clone(st.entries)
	lang := d.Markdown().Language()
	p.h.Go(func() any {
		return st.sweepLines(lines, lang, known, rev, checker)
	}, func(result any) {
		p.applySweep(docID, id, rev, lines, result.(sweepResult))
	})
}

func (st *docState) sweepLines(lines []string, lang string, known []lineEntry, rev uint64, checker *corespell.Checker) sweepResult {
	st.lex.mu.Lock()
	defer st.lex.mu.Unlock()
	cache := st.lex.update(lines, lang)
	cache.Prepare(len(lines) - 1)
	out := sweepResult{
		issues: make([][]corespell.Misspelling, len(lines)), states: make([]markdown.State, len(lines)), kept: make([]bool, len(lines)),
	}
	for i, text := range lines {
		out.states[i] = cache.StartState(i)
		if len(text) > longLine || i < len(known) && known[i].checked && known[i].rev == rev && known[i].text == text && known[i].state == out.states[i] {
			out.kept[i] = true
			continue
		}
		out.issues[i] = checker.CheckLine(text, documentSkipRanges(lang, text, cache.Line(i)))
	}
	return out
}

func (p *Plugin) applySweep(docID, id int, rev uint64, lines []string, result sweepResult) {
	d := p.document(docID)
	st := p.docs[docID]
	if d == nil || st == nil || st.sweepID != id || !p.ready() {
		return
	}
	if rev != p.checker.Revision() {
		p.sweep(d)
		return
	}
	b := d.Buffer()
	if len(st.entries) != b.LineCount() {
		st = p.state(d)
	}
	for i := 0; i < len(lines) && i < len(st.entries); i++ {
		if result.kept[i] || b.Line(i) != lines[i] || st.pending[i] {
			continue
		}
		st.set(i, lineEntry{text: lines[i], state: result.states[i], rev: rev, checked: true, issues: st.visible(i, result.issues[i])})
	}
	st.swept = true
	p.revision++
	p.learnSuggestions()
	p.h.Redraw()
}

func (p *Plugin) sweepActive() {
	if d := p.h.ActiveDocument(); d != nil {
		p.sweep(d)
	}
}

func (p *Plugin) document(id int) plugin.Document {
	for _, d := range p.h.Documents() {
		if d.ID() == id {
			return d
		}
	}
	return nil
}

func (p *Plugin) refreshFlagged() {
	if !p.ready() {
		return
	}
	rev := p.checker.Revision()
	for _, d := range p.h.Documents() {
		st := p.docs[d.ID()]
		if st == nil || len(st.entries) != d.Buffer().LineCount() {
			continue
		}
		for i := range st.entries {
			e := &st.entries[i]
			switch {
			case !e.checked:
			case len(e.issues) == 0:
				e.rev = rev
			default:
				p.checkLine(d, st, i)
			}
		}
	}
	p.revision++
	p.learnSuggestions()
}

func (p *Plugin) invalidateAll() {
	p.docs = map[int]*docState{}
	p.revision++
	p.sweepActive()
	p.h.Redraw()
}

func (p *Plugin) ensureChecked(d plugin.Document, st *docState, line int) []corespell.Misspelling {
	if !p.current(d, st, line) {
		p.checkLine(d, st, line)
	}
	return st.entries[line].issues
}

func (p *Plugin) checked(d plugin.Document) bool {
	st := p.docs[d.ID()]
	return st != nil && st.swept
}

func (p *Plugin) problemCount(d plugin.Document) int {
	st := p.docs[d.ID()]
	if st == nil {
		return 0
	}
	count := st.count
	cursor := d.Buffer().Cursor()
	if cursor.Line < len(st.entries) && st.entries[cursor.Line].checked {
		for _, m := range st.entries[cursor.Line].issues {
			if p.hiddenWhileTyping(d, cursor.Line, m) {
				count--
			}
		}
	}
	return count
}
