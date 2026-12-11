package buffer

import (
	"slices"
	"strings"
)

type LineEnding int

const (
	LF LineEnding = iota
	CRLF
)

const byteOrderMark = "\uFEFF"

func (e LineEnding) String() string {
	if e == CRLF {
		return "\r\n"
	}
	return "\n"
}

type Options struct {
	TabWidth int

	IndentWidth int

	UseTabs bool
}

func (o Options) normalized() Options {
	if o.TabWidth < 1 {
		o.TabWidth = 4
	}
	if o.IndentWidth < 1 {
		o.IndentWidth = 4
	}
	return o
}

type Change struct {
	FirstLine, OldLastLine, NewLastLine int
}

type Buffer struct {
	lines []string
	eol   LineEnding
	ends  []LineEnding
	odd   int
	opts  Options
	sel   Selection

	sticky int

	undo, redo []*step
	undoBytes  int
	tx         *step
	nextID     uint64
	savedID    uint64
	floorID    uint64
	eolDirty   bool
	bom        bool
	indent     indentStyle

	broken bool

	version   uint64
	listeners []func(Change)
	join      *joinedText
	batch     *changeBatch
	readOnly  bool
	refused   uint64
}

func (b *Buffer) SetReadOnly(on bool) { b.readOnly = on }

func (b *Buffer) ReadOnly() bool { return b.readOnly }

func (b *Buffer) Refused() uint64 { return b.refused }

func (b *Buffer) refuse() bool {
	if b.readOnly {
		b.refused++
	}
	return b.readOnly
}

func New(opts Options) *Buffer {
	return &Buffer{lines: []string{""}, opts: opts.normalized(), sticky: -1}
}

func NewFromBytes(data []byte, opts Options) *Buffer {
	b := New(opts)
	b.Load(data)
	return b
}

func (b *Buffer) Load(data []byte) {
	old := len(b.lines) - 1
	text, bom := strings.CutPrefix(string(data), byteOrderMark)
	b.bom = bom
	b.lines, b.ends, b.eol = splitLines(text)
	b.odd = countOdd(b.ends, b.eol)
	b.indent = detectIndent(b.lines)
	b.opts = b.indent.apply(b.opts)
	b.sel = Selection{}
	b.sticky = -1
	b.undo, b.redo, b.undoBytes = nil, nil, 0
	b.savedID, b.floorID = 0, 0
	b.eolDirty = false
	b.broken = true
	b.version++
	b.emit(Change{0, old, len(b.lines) - 1})
}

func splitLines(data string) ([]string, []LineEnding, LineEnding) {
	n := strings.Count(data, "\n") + 1
	lines := make([]string, 0, n)
	ends := make([]LineEnding, 0, n)
	crlf, lf := 0, 0
	for {
		i := strings.IndexByte(data, '\n')
		if i < 0 {
			lines = append(lines, data)
			break
		}
		line := data[:i]
		if strings.HasSuffix(line, "\r") {
			line = line[:len(line)-1]
			crlf++
			ends = append(ends, CRLF)
		} else {
			lf++
			ends = append(ends, LF)
		}
		lines = append(lines, line)
		data = data[i+1:]
	}
	eol := LF
	if crlf > lf {
		eol = CRLF
	}
	if crlf == 0 || lf == 0 {
		return lines, nil, eol
	}
	return lines, append(ends, eol), eol
}

func countOdd(ends []LineEnding, eol LineEnding) int {
	n := 0
	for _, e := range ends {
		if e != eol {
			n++
		}
	}
	return n
}

func normalizeNewlines(s string) string {
	if strings.IndexByte(s, '\r') < 0 {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func (b *Buffer) Options() Options { return b.opts }

func (b *Buffer) SetOptions(o Options) { b.opts = b.indent.apply(o.normalized()) }

type indentKind uint8

const (
	indentUnknown indentKind = iota
	indentTabs
	indentSpaces
)

type indentStyle struct {
	kind  indentKind
	width int
}

const indentSampleLines = 5000

func (s indentStyle) apply(o Options) Options {
	if s.kind != indentUnknown {
		o.UseTabs = s.kind == indentTabs
	}
	if s.kind == indentSpaces && s.width > 0 {
		o.IndentWidth = s.width
	}
	return o
}

func detectIndent(lines []string) indentStyle {
	tabs, spaces := 0, 0
	steps := map[int]int{}
	previous := -1
	for _, line := range lines[:min(len(lines), indentSampleLines)] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "\t"):
			tabs++
			previous = -1
			continue
		case strings.HasPrefix(line, "  "):
			spaces++
		}
		n := len(line) - len(strings.TrimLeft(line, " "))
		if previous >= 0 && n > previous {
			steps[n-previous]++
		}
		previous = n
	}
	var style indentStyle
	switch {
	case tabs > spaces:
		style.kind = indentTabs
	case spaces > tabs:
		style.kind = indentSpaces
	}
	best := 0
	if spaces < 2 {
		return style
	}
	for _, width := range []int{2, 4, 8} {
		if steps[width] > best {
			best, style.width = steps[width], width
		}
	}
	return style
}

func (b *Buffer) LineEnding() LineEnding { return b.eol }

func (b *Buffer) SetLineEnding(e LineEnding) {
	if b.refuse() {
		return
	}
	if e != b.eol || b.ends != nil {
		b.eol = e
		b.ends, b.odd = nil, 0
		b.eolDirty = true
		forgetBreaks(b.undo)
		forgetBreaks(b.redo)
	}
}

func forgetBreaks(steps []*step) {
	for _, st := range steps {
		for i := range st.recs {
			st.recs[i].removedBreaks, st.recs[i].insertedBreaks = nil, nil
		}
	}
}

func (b *Buffer) endsOf(lines ...int) []LineEnding {
	if b.ends == nil {
		return nil
	}
	out := make([]LineEnding, len(lines))
	for i, l := range lines {
		out[i] = b.ends[l]
	}
	return out
}

func span(first, last int) []int {
	out := make([]int, 0, last-first+1)
	for l := first; l <= last; l++ {
		out = append(out, l)
	}
	return out
}

func (b *Buffer) MixedLineEndings() bool { return b.ends != nil }

func (b *Buffer) Text() string {
	if b.ends != nil {
		return b.mixedText()
	}
	eol := b.eol.String()
	n := (len(b.lines) - 1) * len(eol)
	for _, l := range b.lines {
		n += len(l)
	}
	var sb strings.Builder
	sb.Grow(n)
	for i, l := range b.lines {
		if i > 0 {
			sb.WriteString(eol)
		}
		sb.WriteString(l)
	}
	return sb.String()
}

func (b *Buffer) mixedText() string {
	n := 2 * len(b.lines)
	for _, l := range b.lines {
		n += len(l)
	}
	var sb strings.Builder
	sb.Grow(n)
	for i, l := range b.lines {
		if i > 0 {
			sb.WriteString(b.ends[i-1].String())
		}
		sb.WriteString(l)
	}
	return sb.String()
}

func (b *Buffer) Bytes() []byte {
	if b.bom {
		return []byte(byteOrderMark + b.Text())
	}
	return []byte(b.Text())
}

func (b *Buffer) HasByteOrderMark() bool { return b.bom }

func (b *Buffer) LineCount() int { return len(b.lines) }

func (b *Buffer) Line(i int) string {
	if i < 0 || i >= len(b.lines) {
		return ""
	}
	return b.lines[i]
}

func (b *Buffer) Lines() []string {
	lines := make([]string, len(b.lines))
	copy(lines, b.lines)
	return lines
}

func (b *Buffer) End() Pos {
	last := len(b.lines) - 1
	return Pos{last, len(b.lines[last])}
}

func (b *Buffer) Clamp(p Pos) Pos {
	if p.Line < 0 {
		return Pos{}
	}
	if p.Line >= len(b.lines) {
		return b.End()
	}
	return Pos{p.Line, SnapCol(b.lines[p.Line], p.Col)}
}

func (b *Buffer) TextRange(r Range) string {
	s, e := b.Clamp(r.Start), b.Clamp(r.End)
	if e.Before(s) {
		s, e = e, s
	}
	return b.textRange(s, e)
}

func (b *Buffer) textRange(s, e Pos) string {
	if s.Line == e.Line {
		return b.lines[s.Line][s.Col:e.Col]
	}
	var sb strings.Builder
	sb.WriteString(b.lines[s.Line][s.Col:])
	for l := s.Line + 1; l < e.Line; l++ {
		sb.WriteByte('\n')
		sb.WriteString(b.lines[l])
	}
	sb.WriteByte('\n')
	sb.WriteString(b.lines[e.Line][:e.Col])
	return sb.String()
}

func (b *Buffer) Selection() Selection { return b.sel }

func (b *Buffer) Cursor() Pos { return b.sel.Head }

func (b *Buffer) HasSelection() bool { return !b.sel.Empty() }

func (b *Buffer) SelectedText() string {
	r := b.sel.Range()
	return b.textRange(r.Start, r.End)
}

func (b *Buffer) CellOf(p Pos) int {
	p = b.Clamp(p)
	return ColToCell(b.lines[p.Line], p.Col, b.opts.TabWidth)
}

func (b *Buffer) Version() uint64 { return b.version }

func (b *Buffer) OnChange(fn func(Change)) (cancel func()) {
	b.listeners = append(b.listeners, fn)
	i := len(b.listeners) - 1
	return func() { b.listeners[i] = nil }
}

type changeBatch struct {
	started bool
	merged  Change
}

func (cb *changeBatch) add(c Change) {
	if !cb.started {
		cb.started, cb.merged = true, c
		return
	}
	m := &cb.merged
	end, origEnd := m.NewLastLine, m.OldLastLine
	if c.OldLastLine > end {
		origEnd = c.OldLastLine - (m.NewLastLine - m.OldLastLine)
		end = c.OldLastLine
	}
	m.FirstLine = min(m.FirstLine, c.FirstLine)
	m.OldLastLine = origEnd
	m.NewLastLine = end + c.NewLastLine - c.OldLastLine
}

func (b *Buffer) batched(fn func()) {
	if b.batch != nil {
		fn()
		return
	}
	cb := &changeBatch{}
	b.batch = cb
	defer func() {
		b.batch = nil
		if cb.started {
			b.emit(cb.merged)
		}
	}()
	fn()
}

func (b *Buffer) emit(c Change) {
	if b.batch != nil {
		b.batch.add(c)
		return
	}
	for _, fn := range b.listeners {
		if fn != nil {
			fn(c)
		}
	}
}

func (b *Buffer) rawReplace(start, end Pos, text string, breaks []LineEnding) (removed string, removedBreaks []LineEnding, newEnd Pos) {
	removed = b.textRange(start, end)
	removedBreaks = b.breaksBetween(start.Line, end.Line)
	prefix := b.lines[start.Line][:start.Col]
	suffix := b.lines[end.Line][end.Col:]
	if start.Line == end.Line && strings.IndexByte(text, '\n') < 0 {
		b.lines[start.Line] = prefix + text + suffix
		newEnd = Pos{start.Line, start.Col + len(text)}
	} else {
		parts := strings.Split(text, "\n")
		newEnd = advance(start, text)
		parts[0] = prefix + parts[0]
		parts[len(parts)-1] += suffix
		b.spliceEnds(start.Line, end.Line, len(parts), breaks, suffix == "" && prefix != "")
		b.lines = slices.Replace(b.lines, start.Line, end.Line+1, parts...)
	}
	b.version++
	b.join = nil
	b.emit(Change{start.Line, end.Line, newEnd.Line})
	return removed, removedBreaks, newEnd
}

func (b *Buffer) breaksBetween(first, last int) []LineEnding {
	if b.ends == nil {
		return nil
	}
	return slices.Clone(b.ends[first : last+1])
}

func (b *Buffer) spliceEnds(first, last, count int, breaks []LineEnding, appended bool) {
	if b.ends == nil && countOdd(breaks, b.eol) == 0 {
		return
	}
	if b.ends == nil {
		b.ends = make([]LineEnding, len(b.lines))
		for i := range b.ends {
			b.ends[i] = b.eol
		}
	}
	repl := breaks
	if len(repl) != count {
		repl = make([]LineEnding, count)
		for i := range repl {
			repl[i] = b.eol
		}
		if appended {
			repl[0] = b.ends[last]
		} else {
			repl[count-1] = b.ends[last]
		}
	}
	b.odd += countOdd(repl, b.eol) - countOdd(b.ends[first:last+1], b.eol)
	b.ends = slices.Replace(b.ends, first, last+1, repl...)
	if b.odd == 0 {
		b.ends = nil
	}
}

func (b *Buffer) lineSpan() (first, last int) {
	r := b.sel.Range()
	first, last = r.Start.Line, r.End.Line
	if last > first && r.End.Col == 0 {
		last--
	}
	return first, last
}

type Snapshot struct {
	lines []string
	eol   LineEnding
	ends  []LineEnding
	bom   bool
}

func (b *Buffer) Snapshot() Snapshot {
	return Snapshot{lines: slices.Clone(b.lines), eol: b.eol, ends: slices.Clone(b.ends), bom: b.bom}
}

func (s Snapshot) Bytes() []byte {
	b := Buffer{lines: s.lines, eol: s.eol, ends: s.ends, bom: s.bom}
	return b.Bytes()
}
