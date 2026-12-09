package buffer

import (
	"errors"
	"slices"
	"strings"
	"unicode"
)

type Edit struct {
	Range Range
	Text  string
}

var ErrBadRange = errors.New("buffer: edit range outside the document")

var ErrReadOnly = errors.New("the document is read-only")

var ErrOverlap = errors.New("buffer: overlapping edits")

func (b *Buffer) validPos(p Pos) bool {
	return p.Line >= 0 && p.Line < len(b.lines) && p.Col >= 0 && p.Col <= len(b.lines[p.Line])
}

func (b *Buffer) ApplyEdits(edits []Edit) error {
	if b.refuse() {
		return ErrReadOnly
	}
	sorted := make([]Edit, len(edits))
	for i, e := range edits {
		if !b.validPos(e.Range.Start) || !b.validPos(e.Range.End) || e.Range.End.Before(e.Range.Start) {
			return ErrBadRange
		}
		e.Text = normalizeNewlines(e.Text)
		sorted[i] = e
	}
	slices.SortStableFunc(sorted, func(x, y Edit) int {
		if c := x.Range.Start.Compare(y.Range.Start); c != 0 {
			return c
		}
		return x.Range.End.Compare(y.Range.End)
	})
	for i := 1; i < len(sorted); i++ {
		if sorted[i].Range.Start.Before(sorted[i-1].Range.End) {
			return ErrOverlap
		}
	}
	b.edit(kindOther, typeNone, func() { b.applySorted(sorted) })
	return nil
}

func (b *Buffer) applySorted(edits []Edit) {
	b.batched(func() {
		for i := len(edits) - 1; i >= 0; i-- {
			e := edits[i]
			newEnd := b.replace(e.Range.Start, e.Range.End, e.Text)
			b.sel.Anchor = adjust(b.sel.Anchor, e.Range.Start, e.Range.End, newEnd, false)
			b.sel.Head = adjust(b.sel.Head, e.Range.Start, e.Range.End, newEnd, false)
		}
	})
}

func (b *Buffer) ReplaceRange(start, end Pos, text string) error {
	return b.ApplyEdits([]Edit{{Range{start, end}, text}})
}

func (b *Buffer) insert(kind opKind, tclass typeClass, text string) {
	if text == "" && b.sel.Empty() {
		return
	}
	b.edit(kind, tclass, func() {
		r := b.sel.Range()
		end := b.replace(r.Start, r.End, text)
		b.sel = Selection{end, end}
	})
}

func (b *Buffer) InsertText(text string) {
	b.insert(kindOther, typeNone, normalizeNewlines(text))
}

func (b *Buffer) InsertLinesAbove(text string) {
	text = normalizeNewlines(text)
	if text == "" {
		return
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	b.edit(kindOther, typeNone, func() {
		h := b.sel.Head
		end := b.replace(Pos{h.Line, 0}, Pos{h.Line, 0}, text)
		at := Pos{end.Line, end.Col + h.Col}
		b.sel = Selection{at, at}
	})
}

func (b *Buffer) Type(text string) {
	text = normalizeNewlines(text)
	if strings.Contains(text, "\n") {
		b.insert(kindOther, typeNone, text)
		return
	}
	tc := typeOther
	if text != "" && strings.TrimFunc(text, unicode.IsSpace) == "" {
		tc = typeFirstSpace
	}
	b.insert(kindType, tc, text)
}

func (b *Buffer) Newline() {
	start := b.sel.Range().Start
	line := b.lines[start.Line]
	indent := line[:min(indentLen(line), start.Col)]
	b.insert(kindOther, typeNone, "\n"+indent)
}

func (b *Buffer) DeleteSelection() bool {
	if b.sel.Empty() {
		return false
	}
	b.insert(kindOther, typeNone, "")
	return true
}

func (b *Buffer) deleteTo(kind opKind, p Pos) {
	h := b.sel.Head
	if p == h {
		return
	}
	if h.Before(p) {
		h, p = p, h
	}
	b.edit(kind, typeNone, func() {
		b.replace(p, h, "")
		b.sel = Selection{p, p}
	})
}

func (b *Buffer) Backspace() {
	if b.DeleteSelection() {
		return
	}
	h := b.sel.Head
	before := b.lines[h.Line][:h.Col]
	if !b.opts.UseTabs && h.Col > 0 && strings.Trim(before, " ") == "" {
		n := h.Col % b.opts.IndentWidth
		if n == 0 {
			n = b.opts.IndentWidth
		}
		b.deleteTo(kindBackspace, Pos{h.Line, h.Col - n})
		return
	}
	b.deleteTo(kindBackspace, b.prevPos(h))
}

func (b *Buffer) Delete() {
	if b.DeleteSelection() {
		return
	}
	b.deleteTo(kindDelete, b.nextPos(b.sel.Head))
}

func (b *Buffer) DeleteWordLeft() {
	if b.DeleteSelection() {
		return
	}
	h := b.sel.Head
	if h.Col == 0 {
		b.deleteTo(kindOther, b.prevPos(h))
		return
	}
	b.deleteTo(kindOther, b.wordLeftPos(h))
}

func (b *Buffer) DeleteWordRight() {
	if b.DeleteSelection() {
		return
	}
	h := b.sel.Head
	if h.Col == len(b.lines[h.Line]) {
		b.deleteTo(kindOther, b.nextPos(h))
		return
	}
	b.deleteTo(kindOther, b.wordRightPos(h))
}

func (b *Buffer) DeleteLines() {
	first, last := b.lineSpan()
	x := b.CellOf(b.sel.Head)
	b.edit(kindOther, typeNone, func() {
		switch {
		case last < len(b.lines)-1:
			b.replace(Pos{first, 0}, Pos{last + 1, 0}, "")
		case first > 0:
			b.replace(Pos{first - 1, len(b.lines[first-1])}, Pos{last, len(b.lines[last])}, "")
			first--
		default:
			b.replace(Pos{}, b.End(), "")
		}
		p := Pos{first, CellToCol(b.lines[first], x, b.opts.TabWidth)}
		b.sel = Selection{p, p}
	})
}

func (b *Buffer) DuplicateLines() {
	first, last := b.lineSpan()
	text := strings.Join(b.lines[first:last+1], "\n")
	breaks := b.endsOf(append(append([]int{last}, span(first, last-1)...), last)...)
	sel := b.sel
	b.edit(kindOther, typeNone, func() {
		b.replaceKeepingEnds(Pos{last, len(b.lines[last])}, Pos{last, len(b.lines[last])}, "\n"+text, breaks)
		n := last - first + 1
		sel.Anchor.Line += n
		sel.Head.Line += n
		b.sel = sel
	})
}

func (b *Buffer) DuplicateSelection() {
	if b.sel.Empty() {
		b.DuplicateLines()
		return
	}
	r := b.sel.Range()
	text := b.textRange(r.Start, r.End)
	forward := b.sel.Anchor == r.Start
	b.edit(kindOther, typeNone, func() {
		end := b.replace(r.End, r.End, text)
		b.sel = Selection{r.End, end}
		if !forward {
			b.sel = Selection{end, r.End}
		}
	})
}

func (b *Buffer) MoveLinesUp() bool {
	if b.refuse() {
		return false
	}
	first, last := b.lineSpan()
	if first == 0 {
		return false
	}
	text := strings.Join(b.lines[first:last+1], "\n") + "\n" + b.lines[first-1]
	breaks := b.endsOf(append(span(first, last), first-1)...)
	b.shiftLines(Pos{first - 1, 0}, Pos{last, len(b.lines[last])}, text, breaks, -1)
	return true
}

func (b *Buffer) MoveLinesDown() bool {
	if b.refuse() {
		return false
	}
	first, last := b.lineSpan()
	if last == len(b.lines)-1 {
		return false
	}
	text := b.lines[last+1] + "\n" + strings.Join(b.lines[first:last+1], "\n")
	breaks := b.endsOf(append([]int{last + 1}, span(first, last)...)...)
	b.shiftLines(Pos{first, 0}, Pos{last + 1, len(b.lines[last+1])}, text, breaks, 1)
	return true
}

func (b *Buffer) RearrangeLines(first, last int, lines []string, from []int, sel Selection) error {
	if b.refuse() {
		return ErrReadOnly
	}
	if first < 0 || last < first || last >= len(b.lines) || len(lines) == 0 || len(lines) != len(from) {
		return ErrBadRange
	}
	for _, l := range from {
		if l < 0 || l >= len(b.lines) {
			return ErrBadRange
		}
	}
	text := normalizeNewlines(strings.Join(lines, "\n"))
	if strings.Count(text, "\n") != len(lines)-1 {
		return ErrBadRange
	}
	b.edit(kindOther, typeNone, func() {
		b.replaceKeepingEnds(Pos{first, 0}, Pos{last, len(b.lines[last])}, text, b.endsOf(from...))
		b.sel = sel
	})
	return nil
}

func (b *Buffer) shiftLines(start, end Pos, text string, breaks []LineEnding, delta int) {
	sel := b.sel
	b.edit(kindOther, typeNone, func() {
		b.replaceKeepingEnds(start, end, text, breaks)
		sel.Anchor.Line += delta
		sel.Head.Line += delta
		b.sel = sel
	})
}

func (b *Buffer) indentUnit() string {
	if b.opts.UseTabs {
		return "\t"
	}
	return strings.Repeat(" ", b.opts.IndentWidth)
}

func (b *Buffer) Indent() {
	unit := b.indentUnit()
	first, last := b.lineSpan()

	var pinned *Pos
	if !b.sel.Empty() {
		if s := b.sel.Range().Start; s.Col == 0 {
			pinned = &s
		}
	}
	shift := func(p Pos, line int) Pos {
		if p.Line == line && (pinned == nil || p != *pinned) {
			p.Col += len(unit)
		}
		return p
	}
	b.edit(kindOther, typeNone, func() {
		for l := last; l >= first; l-- {
			if b.lines[l] == "" && first != last {
				continue
			}
			b.replace(Pos{l, 0}, Pos{l, 0}, unit)
			b.sel = Selection{shift(b.sel.Anchor, l), shift(b.sel.Head, l)}
		}
	})
}

func (b *Buffer) Outdent() {
	first, last := b.lineSpan()
	shift := func(p Pos, line, n int) Pos {
		if p.Line == line {
			p.Col = max(p.Col-n, 0)
		}
		return p
	}
	b.edit(kindOther, typeNone, func() {
		for l := last; l >= first; l-- {
			n := b.outdentLen(b.lines[l])
			if n == 0 {
				continue
			}
			b.replace(Pos{l, 0}, Pos{l, n}, "")
			b.sel = Selection{shift(b.sel.Anchor, l, n), shift(b.sel.Head, l, n)}
		}
	})
}

func (b *Buffer) outdentLen(line string) int {
	n := 0
	for n < len(line) && n < b.opts.IndentWidth && line[n] == ' ' {
		n++
	}
	if n < b.opts.IndentWidth && n < len(line) && line[n] == '\t' {
		n++
	}
	return n
}

func (b *Buffer) Tab() {
	r := b.sel.Range()
	if r.Start.Line != r.End.Line {
		b.Indent()
		return
	}
	if b.opts.UseTabs {
		b.insert(kindOther, typeNone, "\t")
		return
	}
	x := ColToCell(b.lines[r.Start.Line], r.Start.Col, b.opts.TabWidth)
	b.insert(kindOther, typeNone, strings.Repeat(" ", b.opts.IndentWidth-x%b.opts.IndentWidth))
}

func (b *Buffer) ToggleSurround(open, closing string) {
	if open+closing == "" || strings.Contains(open+closing, "\n") {
		return
	}
	sel := b.sel
	r := sel.Range()
	caretOnly := sel.Empty()
	if caretOnly {
		if w, ok := b.wordAt(sel.Head); ok {
			r = w
		}
	}
	s, e := r.Start, r.End

	var newS, newE Pos
	b.edit(kindOther, typeNone, func() {
		inner := b.textRange(s, e)
		switch {
		case b.wrappedOutside(s, e, open, closing):
			b.replace(e, Pos{e.Line, e.Col + len(closing)}, "")
			b.replace(Pos{s.Line, s.Col - len(open)}, s, "")
			newS, newE = Pos{s.Line, s.Col - len(open)}, shiftIfSameLine(e, s, -len(open))
		case !r.Empty() && len(inner) >= len(open)+len(closing) &&
			strings.HasPrefix(inner, open) && strings.HasSuffix(inner, closing) &&
			runOK(open, leadingRun(inner, open)) && runOK(closing, trailingRun(inner, closing)):
			b.replace(Pos{e.Line, e.Col - len(closing)}, e, "")
			b.replace(s, Pos{s.Line, s.Col + len(open)}, "")
			newS = s
			newE = shiftIfSameLine(Pos{e.Line, e.Col - len(closing)}, s, -len(open))
		default:
			b.replace(e, e, closing)
			b.replace(s, s, open)
			newS, newE = Pos{s.Line, s.Col + len(open)}, shiftIfSameLine(e, s, len(open))
		}
		switch {
		case caretOnly:

			h := sel.Head
			h.Col = min(max(h.Col+newS.Col-s.Col, newS.Col), newE.Col)
			b.sel = Selection{h, h}
		case sel.Head.Before(sel.Anchor):
			b.sel = Selection{newE, newS}
		default:
			b.sel = Selection{newS, newE}
		}
	})
}

func shiftIfSameLine(p, ref Pos, delta int) Pos {
	if p.Line == ref.Line {
		p.Col += delta
	}
	return p
}

func (b *Buffer) wrappedOutside(s, e Pos, open, closing string) bool {
	before := b.lines[s.Line][:s.Col]
	after := b.lines[e.Line][e.Col:]
	return strings.HasSuffix(before, open) && strings.HasPrefix(after, closing) &&
		runOK(open, trailingRun(before, open)) && runOK(closing, leadingRun(after, closing))
}

func runOK(marker string, run int) bool {
	return len(marker) != 1 || run != 2
}

func leadingRun(s, marker string) int {
	if marker == "" || strings.Trim(marker, marker[:1]) != "" {
		return 0
	}
	n := 0
	for n < len(s) && s[n] == marker[0] {
		n++
	}
	return n
}

func trailingRun(s, marker string) int {
	if marker == "" || strings.Trim(marker, marker[:1]) != "" {
		return 0
	}
	n := 0
	for n < len(s) && s[len(s)-1-n] == marker[0] {
		n++
	}
	return n
}
