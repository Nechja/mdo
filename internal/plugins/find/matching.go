package find

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/buffer"
)

const countChunkLines = 512

func wholeDocument(b *buffer.Buffer) buffer.Range { return buffer.Range{End: b.End()} }

func inside(r, within buffer.Range) bool {
	return r.Start.Compare(within.Start) >= 0 && r.End.Compare(within.End) <= 0
}

func positionAfter(b *buffer.Buffer, r buffer.Range) (buffer.Pos, bool) {
	if !r.Empty() {
		return r.End, true
	}
	line := b.Line(r.End.Line)
	switch {
	case r.End.Col < len(line):
		return buffer.Pos{Line: r.End.Line, Col: buffer.NextCol(line, r.End.Col)}, true
	case r.End.Line+1 < b.LineCount():
		return buffer.Pos{Line: r.End.Line + 1}, true
	}
	return buffer.Pos{}, false
}

func firstMatch(b *buffer.Buffer, q *buffer.Query, within buffer.Range) (buffer.Range, bool) {
	r, ok := b.FindNext(q, within.Start, false)
	return r, ok && inside(r, within)
}

func nextMatch(b *buffer.Buffer, q *buffer.Query, from buffer.Pos, within buffer.Range, wrap bool) (buffer.Range, bool) {
	if from.Before(within.Start) {
		from = within.Start
	}
	if r, ok := b.FindNext(q, from, false); ok && inside(r, within) {
		return r, true
	}
	if !wrap {
		return buffer.Range{}, false
	}
	return firstMatch(b, q, within)
}

func nextAfter(b *buffer.Buffer, q *buffer.Query, current buffer.Range, within buffer.Range, wrap bool) (buffer.Range, bool) {
	from, more := positionAfter(b, current)
	if more {
		return nextMatch(b, q, from, within, wrap)
	}
	if !wrap {
		return buffer.Range{}, false
	}
	return firstMatch(b, q, within)
}

func lineRange(b *buffer.Buffer, line int, within buffer.Range) (buffer.Range, bool) {
	if line < within.Start.Line || line > within.End.Line || line >= b.LineCount() {
		return buffer.Range{}, false
	}
	r := buffer.Range{Start: buffer.Pos{Line: line}, End: buffer.Pos{Line: line, Col: len(b.Line(line))}}
	if line == within.Start.Line {
		r.Start = within.Start
	}
	if line == within.End.Line {
		r.End = within.End
	}
	return r, true
}

func matchesOnLine(b *buffer.Buffer, q *buffer.Query, line int, within buffer.Range) []buffer.Range {
	r, ok := lineRange(b, line, within)
	if !ok {
		return nil
	}
	if !q.Multiline() {
		return b.FindInRange(q, r)
	}
	var found []buffer.Range
	for _, m := range b.FindTouchingLine(q, line) {
		if inside(m, within) {
			found = append(found, m)
		}
	}
	return found
}

func columnsOnLine(r buffer.Range, line, length int) (from, to int) {
	from, to = r.Start.Col, r.End.Col
	if r.Start.Line < line {
		from = 0
	}
	if r.End.Line > line {
		to = length
	}
	return from, to
}

func lastMatch(b *buffer.Buffer, q *buffer.Query, within buffer.Range) (buffer.Range, bool) {
	for line := within.End.Line; line >= within.Start.Line; line-- {
		if found := matchesOnLine(b, q, line, within); len(found) > 0 {
			return found[len(found)-1], true
		}
	}
	return buffer.Range{}, false
}

func prevMatch(b *buffer.Buffer, q *buffer.Query, from buffer.Pos, within buffer.Range, wrap bool) (buffer.Range, bool) {
	r, ok := b.FindPrev(q, from, false)
	for ok && within.End.Before(r.End) {
		r, ok = b.FindPrev(q, r.Start, false)
	}
	if ok && inside(r, within) {
		return r, true
	}
	if !wrap {
		return buffer.Range{}, false
	}
	return lastMatch(b, q, within)
}

func countMatches(b *buffer.Buffer, q *buffer.Query, within buffer.Range, limit int) (found []buffer.Range, capped bool) {
	within = buffer.Range{Start: b.Clamp(within.Start), End: b.Clamp(within.End)}
	if q.Multiline() {
		found = b.FindInRange(q, within)
		if len(found) > limit {
			return found[:limit], true
		}
		return found, false
	}
	for first := within.Start.Line; first <= within.End.Line; first += countChunkLines {
		last := min(first+countChunkLines-1, within.End.Line)
		chunk := buffer.Range{Start: buffer.Pos{Line: first}, End: buffer.Pos{Line: last, Col: len(b.Line(last))}}
		if first == within.Start.Line {
			chunk.Start = within.Start
		}
		if last == within.End.Line {
			chunk.End = within.End
		}
		found = append(found, b.FindInRange(q, chunk)...)
		if len(found) > limit {
			return found[:limit], true
		}
	}
	return found, false
}

func matchIndex(matches []buffer.Range, r buffer.Range) (int, bool) {
	i := sort.Search(len(matches), func(i int) bool { return !matches[i].Start.Before(r.Start) })
	return i, i < len(matches) && matches[i] == r
}

func containsRange(matches []buffer.Range, r buffer.Range) bool {
	for _, m := range matches {
		if m == r {
			return true
		}
	}
	return false
}

var groupReference = regexp.MustCompile(`\$\$|\$(\d+)`)

func replacementTemplate(text string, regex bool, groups int) string {
	if !regex {
		return text
	}
	text = groupReference.ReplaceAllStringFunc(text, func(ref string) string {
		if ref == "$$" {
			return ref
		}
		digits := ref[1:]
		group := len(digits)
		for group > 1 && !existingGroup(digits[:group], groups) {
			group--
		}
		return "${" + digits[:group] + "}" + digits[group:]
	})
	return unescapeReplacement(text)
}

func existingGroup(digits string, groups int) bool {
	n, err := strconv.Atoi(digits)
	return err == nil && n <= groups
}

func unescapeReplacement(text string) string {
	if !strings.Contains(text, `\`) {
		return text
	}
	var out strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] != '\\' || i+1 == len(text) {
			out.WriteByte(text[i])
			continue
		}
		i++
		switch text[i] {
		case 'n':
			out.WriteByte('\n')
		case 't':
			out.WriteByte('\t')
		case '\\':
			out.WriteByte('\\')
		default:
			out.WriteByte('\\')
			out.WriteByte(text[i])
		}
	}
	return out.String()
}

func preserveCase(matched, replacement string) string {
	letters, upper, lower := 0, 0, 0
	for _, r := range matched {
		switch {
		case unicode.IsUpper(r):
			upper++
			letters++
		case unicode.IsLower(r):
			lower++
			letters++
		}
	}
	first, _ := utf8.DecodeRuneInString(matched)
	switch {
	case letters == 0 || replacement == "":
		return replacement
	case lower == 0:
		return strings.ToUpper(replacement)
	case upper == 0:
		return strings.ToLower(replacement)
	case unicode.IsUpper(first):
		r, n := utf8.DecodeRuneInString(replacement)
		return string(unicode.ToUpper(r)) + replacement[n:]
	}
	return replacement
}

type expander struct {
	re      *regexp.Regexp
	query   *buffer.Query
	literal bool
	text    string
	keep    bool
	line    int
	found   [][]int
	known   bool
}

func newExpander(pattern string, f flags, template string, keepCase bool) (*expander, error) {
	expr := pattern
	if !f.regex {
		expr = regexp.QuoteMeta(pattern)
	}
	if !f.matchCase {
		expr = "(?i)" + expr
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return nil, err
	}
	return &expander{re: re, literal: !f.regex, text: strings.ReplaceAll(template, "\r\n", "\n"), keep: keepCase}, nil
}

func (x *expander) expand(b *buffer.Buffer, r buffer.Range) string {
	if r.Start.Line != r.End.Line {
		return x.expandAcrossLines(b, r)
	}
	line := b.Line(r.Start.Line)
	out := x.text
	if !x.literal {
		if !x.known || x.line != r.Start.Line {
			x.found, x.line, x.known = x.re.FindAllStringSubmatchIndex(line, -1), r.Start.Line, true
		}
		for _, m := range x.found {
			if m[0] == r.Start.Col && m[1] == r.End.Col {
				out = string(x.re.ExpandString(nil, x.text, line, m))
				break
			}
		}
	}
	if x.keep && r.End.Col <= len(line) {
		out = preserveCase(line[r.Start.Col:r.End.Col], out)
	}
	return out
}

func (x *expander) expandAcrossLines(b *buffer.Buffer, r buffer.Range) string {
	out := x.text
	if !x.literal && x.query != nil {
		if expanded, ok := b.ExpandMatch(x.query, r, x.text); ok {
			out = expanded
		}
	}
	if x.keep {
		out = preserveCase(b.TextRange(r), out)
	}
	return out
}

func endOfInsert(start buffer.Pos, text string) buffer.Pos {
	last := strings.LastIndexByte(text, '\n')
	if last < 0 {
		return buffer.Pos{Line: start.Line, Col: start.Col + len(text)}
	}
	return buffer.Pos{Line: start.Line + strings.Count(text, "\n"), Col: len(text) - last - 1}
}

func patternProblem(err error) string {
	reason := strings.TrimPrefix(err.Error(), "error parsing regexp: ")
	return "Invalid pattern: " + strings.Replace(reason, "`(?i)", "`", 1)
}

type scopeEdit struct {
	change   buffer.Change
	cursor   buffer.Pos
	tail     int
	internal bool
}

func shiftedScope(scope buffer.Range, e scopeEdit, lineLength func(line int) int, lineCount int) buffer.Range {
	c := e.change
	delta := c.NewLastLine - c.OldLastLine
	switch {
	case c.FirstLine > scope.End.Line:
		return scope
	case c.OldLastLine < scope.Start.Line:
		scope.Start.Line += delta
		scope.End.Line += delta
		return scope
	}
	scope.Start.Line = min(scope.Start.Line, max(c.NewLastLine, c.FirstLine), lineCount-1)
	if c.OldLastLine < scope.End.Line {
		scope.End.Line += delta
	} else {
		scope.End.Line = min(scope.End.Line+delta, c.NewLastLine)
		scope.End.Line = max(scope.End.Line, scope.Start.Line, 0)
		scope.End.Line = min(scope.End.Line, lineCount-1)
		kept := max(lineLength(scope.End.Line)-e.tail, 0)
		editedBeyond := !e.internal && e.cursor.Line == scope.End.Line && e.cursor.Col > kept
		if !editedBeyond {
			scope.End.Col = kept
		}
	}
	scope.End.Line = min(max(scope.End.Line, scope.Start.Line), lineCount-1)
	scope.Start.Col = min(scope.Start.Col, lineLength(scope.Start.Line))
	scope.End.Col = min(scope.End.Col, lineLength(scope.End.Line))
	if scope.End.Before(scope.Start) {
		scope.End = scope.Start
	}
	return scope
}

func shiftedMatch(r buffer.Range, c buffer.Change) (shifted buffer.Range, touched bool) {
	switch {
	case c.FirstLine > r.End.Line:
		return r, false
	case c.OldLastLine < r.Start.Line:
		delta := c.NewLastLine - c.OldLastLine
		r.Start.Line += delta
		r.End.Line += delta
		return r, false
	}
	return r, true
}
