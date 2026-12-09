package mdedit

import (
	"slices"
	"strings"
	"unicode/utf8"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
)

type draft struct {
	b       *buffer.Buffer
	started bool
	first   int
	count   int
	lines   []string
}

func newDraft(b *buffer.Buffer) *draft { return &draft{b: b} }

func (d *draft) Len() int { return d.b.LineCount() - d.count + len(d.lines) }

func (d *draft) Line(i int) string {
	switch {
	case !d.started || i < d.first:
		return d.b.Line(i)
	case i < d.first+len(d.lines):
		return d.lines[i-d.first]
	}
	return d.b.Line(i - len(d.lines) + d.count)
}

func (d *draft) cover(first, last int) {
	if !d.started {
		d.started, d.first = true, first
	}
	if first < d.first {
		head := make([]string, 0, d.first-first)
		for i := first; i < d.first; i++ {
			head = append(head, d.b.Line(i))
		}
		d.lines = slices.Insert(d.lines, 0, head...)
		d.count += d.first - first
		d.first = first
	}
	for d.first+len(d.lines) <= last {
		d.lines = append(d.lines, d.b.Line(d.first+d.count))
		d.count++
	}
}

func (d *draft) set(i int, line string) {
	d.cover(i, i)
	d.lines[i-d.first] = line
}

func (d *draft) insert(at int, lines ...string) {
	if at >= d.Len() {
		last := d.Len() - 1
		d.cover(last, last)
		d.lines = append(d.lines, lines...)
		return
	}
	d.cover(at, at)
	d.lines = slices.Insert(d.lines, at-d.first, lines...)
}

func (d *draft) remove(first, last int) {
	d.cover(first, last)
	d.lines = slices.Delete(d.lines, first-d.first, last-d.first+1)
}

func (d *draft) replace(e markdown.Edit) {
	d.cover(e.First, e.Last)
	d.lines = slices.Replace(d.lines, e.First-d.first, e.Last-d.first+1, e.Lines...)
}

func (d *draft) edit() (buffer.Edit, bool) {
	if !d.started {
		return buffer.Edit{}, false
	}
	b := d.b
	first, last, lines := d.first, d.first+d.count-1, d.lines
	for len(lines) > 0 && first <= last && lines[0] == b.Line(first) {
		lines, first = lines[1:], first+1
	}
	for len(lines) > 0 && first <= last && lines[len(lines)-1] == b.Line(last) {
		lines, last = lines[:len(lines)-1], last-1
	}
	text := strings.Join(lines, "\n")
	lineEnd := func(i int) buffer.Pos { return buffer.Pos{Line: i, Col: len(b.Line(i))} }
	switch {
	case first > last && len(lines) == 0:
		return buffer.Edit{}, false
	case first > last && first < b.LineCount():
		at := buffer.Pos{Line: first}
		return buffer.Edit{Range: buffer.Range{Start: at, End: at}, Text: text + "\n"}, true
	case first > last:
		at := lineEnd(b.LineCount() - 1)
		return buffer.Edit{Range: buffer.Range{Start: at, End: at}, Text: "\n" + text}, true
	case len(lines) > 0:
		return buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: first}, End: lineEnd(last)}, Text: text}, true
	case last < b.LineCount()-1:
		return buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: first}, End: buffer.Pos{Line: last + 1}}}, true
	case first > 0:
		return buffer.Edit{Range: buffer.Range{Start: lineEnd(first - 1), End: lineEnd(last)}}, true
	}
	return buffer.Edit{Range: buffer.Range{End: b.End()}}, true
}

const steerLimit = 400

func (d *draft) coverOriginal(line int) {
	switch {
	case !d.started || line < d.first:
		d.cover(line, line)
	case line >= d.first+d.count:
		virtual := line - d.count + len(d.lines)
		d.cover(virtual, virtual)
	}
}

func offsetIn(lines []string, line, col int) int {
	offset := col
	for i := 0; i < line; i++ {
		offset += len(lines[i]) + 1
	}
	return offset
}

func advance(pos buffer.Pos, text string) buffer.Pos {
	if k := strings.LastIndexByte(text, '\n'); k >= 0 {
		return buffer.Pos{Line: pos.Line + strings.Count(text, "\n"), Col: len(text) - k - 1}
	}
	return buffer.Pos{Line: pos.Line, Col: pos.Col + len(text)}
}

func trimmedEdit(start buffer.Pos, before, after string) (buffer.Edit, bool) {
	prefix := 0
	for prefix < len(before) && prefix < len(after) && before[prefix] == after[prefix] {
		prefix++
	}
	for prefix > 0 && prefix < len(before) && !utf8.RuneStart(before[prefix]) {
		prefix--
	}
	suffix := 0
	for suffix < len(before)-prefix && suffix < len(after)-prefix && before[len(before)-1-suffix] == after[len(after)-1-suffix] {
		suffix++
	}
	for suffix > 0 && !utf8.RuneStart(before[len(before)-suffix]) {
		suffix--
	}
	if prefix+suffix == len(before) && len(before) == len(after) {
		return buffer.Edit{}, false
	}
	from := advance(start, before[:prefix])
	to := advance(start, before[:len(before)-suffix])
	return buffer.Edit{Range: buffer.Range{Start: from, End: to}, Text: after[prefix : len(after)-suffix]}, true
}

func pushing(origin buffer.Pos, head string, e buffer.Edit) buffer.Edit {
	if e.Range.Start != e.Range.End || head == "" || e.Range.Start != advance(origin, head) {
		return e
	}
	_, size := utf8.DecodeLastRuneInString(head)
	kept := head[len(head)-size:]
	return buffer.Edit{
		Range: buffer.Range{Start: advance(origin, head[:len(head)-size]), End: e.Range.End},
		Text:  kept + e.Text,
	}
}

func (d *draft) edits(caret, target buffer.Pos) []buffer.Edit {
	plain, changed := d.edit()
	if !changed {
		return nil
	}
	d.coverOriginal(caret.Line)
	if caret.Col == 0 && caret.Line == d.first && d.first > 0 {
		d.cover(d.first-1, d.first-1)
	}
	if target.Line < d.Len() {
		d.cover(target.Line, target.Line)
	}
	inside := target.Line >= d.first && target.Line < d.first+len(d.lines) && target.Col <= len(d.Line(target.Line))
	if !inside || d.count > steerLimit || len(d.lines) > steerLimit {
		return []buffer.Edit{plain}
	}
	original := make([]string, d.count)
	for i := range original {
		original[i] = d.b.Line(d.first + i)
	}
	before, after := strings.Join(original, "\n"), strings.Join(d.lines, "\n")
	at := offsetIn(original, caret.Line-d.first, caret.Col)
	to := offsetIn(d.lines, target.Line-d.first, target.Col)
	var out []buffer.Edit
	if e, ok := trimmedEdit(buffer.Pos{Line: d.first}, before[:at], after[:to]); ok {
		out = append(out, pushing(buffer.Pos{Line: d.first}, before[:at], e))
	}
	if e, ok := trimmedEdit(caret, before[at:], after[to:]); ok {
		out = append(out, e)
	}
	return out
}

func mapCol(before, after string, col int) int {
	suffix := 0
	for suffix < len(before) && suffix < len(after) && before[len(before)-1-suffix] == after[len(after)-1-suffix] {
		suffix++
	}
	if col >= len(before)-suffix {
		return col + len(after) - len(before)
	}
	prefix := 0
	limit := min(len(before), len(after)) - suffix
	for prefix < limit && before[prefix] == after[prefix] {
		prefix++
	}
	if col <= prefix {
		return col
	}
	return len(after) - suffix
}
