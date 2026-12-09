package buffer

import (
	"errors"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type CaseMode int

const (
	CaseInsensitive CaseMode = iota

	CaseSensitive

	SmartCase
)

type FindOptions struct {
	Regex bool
	Case  CaseMode

	WholeWord bool
}

var ErrEmptyPattern = errors.New("buffer: empty search pattern")

type Query struct {
	re        *regexp.Regexp
	literal   bool
	wholeWord bool
	multiline bool
}

func Compile(pattern string, o FindOptions) (*Query, error) {
	if pattern == "" {
		return nil, ErrEmptyPattern
	}
	expr := pattern
	if !o.Regex {
		expr = regexp.QuoteMeta(pattern)
	}
	insensitive := o.Case == CaseInsensitive
	if o.Case == SmartCase {
		insensitive = !hasUpper(pattern, o.Regex)
	}
	multiline := strings.Contains(pattern, "\n") || o.Regex && mentionsNewline(pattern)
	if insensitive {
		expr = "(?i)" + expr
	}
	if multiline {
		expr = "(?m)" + expr
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return nil, err
	}
	return &Query{re: re, literal: !o.Regex, wholeWord: o.WholeWord, multiline: multiline}, nil
}

func mentionsNewline(pattern string) bool {
	for i := 0; i+1 < len(pattern); i++ {
		if pattern[i] != '\\' {
			continue
		}
		if pattern[i+1] == 'n' {
			return true
		}
		i++
	}
	return false
}

func (q *Query) Multiline() bool { return q.multiline }

func (q *Query) Groups() int { return q.re.NumSubexp() }

func hasUpper(pattern string, isRegex bool) bool {
	escaped := false
	for _, r := range pattern {
		switch {
		case escaped:
			escaped = false
		case isRegex && r == '\\':
			escaped = true
		case unicode.IsUpper(r):
			return true
		}
	}
	return false
}

func (q *Query) lineMatches(line string) [][]int {
	ms := q.alignToClusters(line, q.re.FindAllStringSubmatchIndex(line, -1))
	if !q.wholeWord {
		return ms
	}
	kept := ms[:0]
	for _, m := range ms {
		if continuesWord(line[:m[0]], false) || continuesWord(line[m[1]:], true) {
			continue
		}
		kept = append(kept, m)
	}
	return kept
}

func continuesWord(side string, forward bool) bool {
	next := utf8.DecodeLastRuneInString
	if forward {
		next = utf8.DecodeRuneInString
	}
	r, size := next(side)
	if size == 0 {
		return false
	}
	if classOf(r).wordish() {
		return true
	}
	if !isWordApostrophe(r) {
		return false
	}
	if forward {
		side = side[size:]
	} else {
		side = side[:len(side)-size]
	}
	after, _ := next(side)
	return unicode.IsLetter(after)
}

func isWordApostrophe(r rune) bool { return r == '\'' || r == '’' || r == 'ʼ' }

func (q *Query) alignToClusters(text string, ms [][]int) [][]int {
	kept := ms[:0]
	walk := clusterWalk{text: text}
	for _, m := range ms {
		if walk.boundaryFrom(m[0]) != m[0] {
			continue
		}
		if m[1] > m[0] {
			if end := walk.boundaryFrom(m[1]); end != m[1] {
				if q.literal {
					continue
				}
				m[1] = end
			}
		}
		kept = append(kept, m)
	}
	return kept
}

type clusterWalk struct {
	text   string
	cursor int
}

func (w *clusterWalk) boundaryFrom(p int) int {
	if p <= w.cursor {
		return w.cursor
	}
	if asciiBoundary(w.text, p) {
		w.cursor = p
		return p
	}
	for w.cursor < p {
		end, _ := NextCluster(w.text, w.cursor)
		w.cursor = max(end, w.cursor+1)
	}
	return w.cursor
}

func asciiBoundary(text string, p int) bool {
	if p <= 0 || p >= len(text) {
		return true
	}
	before, at := text[p-1], text[p]
	return before < utf8.RuneSelf && at < utf8.RuneSelf && !(before == '\r' && at == '\n')
}

func (q *Query) expand(src string, m []int, replacement string) string {
	if q.literal {
		return replacement
	}
	return string(q.re.ExpandString(nil, replacement, src, m))
}

type joinedText struct {
	version uint64
	text    string
	starts  []int
	query   *Query
	matches [][]int
}

func (b *Buffer) joined(q *Query) *joinedText {
	j := b.join
	if j == nil || j.version != b.version {
		starts := make([]int, len(b.lines))
		off := 0
		for i, l := range b.lines {
			starts[i] = off
			off += len(l) + 1
		}
		j = &joinedText{version: b.version, text: strings.Join(b.lines, "\n"), starts: starts}
		b.join = j
	}
	if j.query != q {
		j.query, j.matches = q, q.lineMatches(j.text)
	}
	return j
}

func (j *joinedText) pos(off int) Pos {
	line := sort.SearchInts(j.starts, off+1) - 1
	return Pos{line, off - j.starts[line]}
}

func (j *joinedText) offset(p Pos) int { return j.starts[p.Line] + p.Col }

func (j *joinedText) rangeOf(m []int) Range { return Range{j.pos(m[0]), j.pos(m[1])} }

func (j *joinedText) firstAtOrAfter(off int) int {
	return sort.Search(len(j.matches), func(i int) bool { return j.matches[i][0] >= off })
}

func (b *Buffer) FindAll(q *Query) []Range {
	return b.FindInRange(q, Range{Pos{}, b.End()})
}

func (b *Buffer) FindInRange(q *Query, within Range) []Range {
	var out []Range
	b.eachMatch(q, within, func(r Range, _ string, _ []int) {
		out = append(out, r)
	})
	return out
}

func (b *Buffer) FindTouchingLine(q *Query, line int) []Range {
	if line < 0 || line >= len(b.lines) {
		return nil
	}
	if !q.multiline {
		return b.FindInRange(q, Range{Pos{line, 0}, Pos{line, len(b.lines[line])}})
	}
	j := b.joined(q)
	lineStart, lineEnd := j.starts[line], j.starts[line]+len(b.lines[line])
	var out []Range
	first := sort.Search(len(j.matches), func(i int) bool { return j.matches[i][1] > lineStart || j.matches[i][0] >= lineStart })
	for i := first; i < len(j.matches); i++ {
		m := j.matches[i]
		if m[0] > lineEnd {
			break
		}
		out = append(out, j.rangeOf(m))
	}
	return out
}

func (b *Buffer) eachMatch(q *Query, within Range, fn func(r Range, src string, m []int)) {
	s, e := b.Clamp(within.Start), b.Clamp(within.End)
	if q.multiline {
		j := b.joined(q)
		so, eo := j.offset(s), j.offset(e)
		for i := j.firstAtOrAfter(so); i < len(j.matches); i++ {
			m := j.matches[i]
			if m[0] > eo {
				break
			}
			if m[1] <= eo {
				fn(j.rangeOf(m), j.text, m)
			}
		}
		return
	}
	for l := s.Line; l <= e.Line; l++ {
		for _, m := range q.lineMatches(b.lines[l]) {
			if (l == s.Line && m[0] < s.Col) || (l == e.Line && m[1] > e.Col) {
				continue
			}
			fn(Range{Pos{l, m[0]}, Pos{l, m[1]}}, b.lines[l], m)
		}
	}
}

func (b *Buffer) FindNext(q *Query, from Pos, wrap bool) (Range, bool) {
	from = b.Clamp(from)
	if q.multiline {
		j := b.joined(q)
		if i := j.firstAtOrAfter(j.offset(from)); i < len(j.matches) {
			return j.rangeOf(j.matches[i]), true
		}
		if wrap && len(j.matches) > 0 {
			return j.rangeOf(j.matches[0]), true
		}
		return Range{}, false
	}
	for l := from.Line; l < len(b.lines); l++ {
		for _, m := range q.lineMatches(b.lines[l]) {
			if l > from.Line || m[0] >= from.Col {
				return Range{Pos{l, m[0]}, Pos{l, m[1]}}, true
			}
		}
	}
	if !wrap {
		return Range{}, false
	}
	for l := 0; l <= from.Line; l++ {
		if ms := q.lineMatches(b.lines[l]); len(ms) > 0 {
			return Range{Pos{l, ms[0][0]}, Pos{l, ms[0][1]}}, true
		}
	}
	return Range{}, false
}

func (b *Buffer) FindPrev(q *Query, from Pos, wrap bool) (Range, bool) {
	from = b.Clamp(from)
	if q.multiline {
		j := b.joined(q)
		if i := j.firstAtOrAfter(j.offset(from)); i > 0 {
			return j.rangeOf(j.matches[i-1]), true
		}
		if wrap && len(j.matches) > 0 {
			return j.rangeOf(j.matches[len(j.matches)-1]), true
		}
		return Range{}, false
	}
	for l := from.Line; l >= 0; l-- {
		ms := q.lineMatches(b.lines[l])
		for i := len(ms) - 1; i >= 0; i-- {
			if l < from.Line || ms[i][0] < from.Col {
				return Range{Pos{l, ms[i][0]}, Pos{l, ms[i][1]}}, true
			}
		}
	}
	if !wrap {
		return Range{}, false
	}
	for l := len(b.lines) - 1; l >= from.Line; l-- {
		if ms := q.lineMatches(b.lines[l]); len(ms) > 0 {
			m := ms[len(ms)-1]
			return Range{Pos{l, m[0]}, Pos{l, m[1]}}, true
		}
	}
	return Range{}, false
}

func (b *Buffer) ReplaceAll(q *Query, replacement string) int {
	return b.ReplaceAllIn(q, replacement, Range{Pos{}, b.End()})
}

func (b *Buffer) ReplaceAllIn(q *Query, replacement string, within Range) int {
	if b.refuse() {
		return 0
	}
	replacement = normalizeNewlines(replacement)
	var edits []Edit
	b.eachMatch(q, within, func(r Range, src string, m []int) {
		edits = append(edits, Edit{r, q.expand(src, m, replacement)})
	})
	if len(edits) > 0 {
		b.edit(kindOther, typeNone, func() { b.applySorted(edits) })
	}
	return len(edits)
}

func (b *Buffer) ExpandMatch(q *Query, at Range, replacement string) (string, bool) {
	replacement = normalizeNewlines(replacement)
	text, found := "", false
	b.eachMatch(q, at, func(r Range, src string, m []int) {
		if !found && r == at {
			text, found = q.expand(src, m, replacement), true
		}
	})
	return text, found
}

func (b *Buffer) ReplaceMatch(q *Query, at Range, replacement string) bool {
	if b.refuse() {
		return false
	}
	if !b.validPos(at.Start) || !b.validPos(at.End) || at.End.Before(at.Start) {
		return false
	}
	if !q.multiline && at.Start.Line != at.End.Line {
		return false
	}
	text, ok := b.ExpandMatch(q, at, replacement)
	if !ok {
		return false
	}
	b.edit(kindOther, typeNone, func() {
		end := b.replace(at.Start, at.End, text)
		b.sel = Selection{at.Start, end}
	})
	return true
}
