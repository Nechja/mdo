package mdedit

import (
	"slices"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
)

func (p *Plugin) enter(d plugin.Document) bool {
	b := d.Buffer()
	cur := b.Cursor()
	if info := d.Markdown().Info(cur.Line); info.Block == markdown.BlockCode && info.Quote == 0 {
		return p.bracketEnter(d)
	}
	if structural(d, cur.Line) {
		return false
	}
	if r := b.Selection().Range(); r.Start.Line != r.End.Line {
		return false
	}
	if t, ok := markdown.TableAt(bufferLines{b}, cur.Line); ok {
		return p.tableEnter(d, t)
	}
	if b.HasSelection() {
		return false
	}
	c := markdown.ContinueList(b.Line(cur.Line), cur.Col)
	switch {
	case c.Empty:
		p.endItem(d, cur.Line, c.Replace)
	case c.Prefix != "":
		p.continueItem(d, cur, c.Prefix)
	default:
		return false
	}
	return true
}

func continuationPrefix(src markdown.Source, at int, prefix string) string {
	n, ok := listNumbering(src, at)
	if !ok || !n.constant {
		return prefix
	}
	it := parseItem(prefix)
	if !it.ordered {
		return prefix
	}
	return withNumber(prefix, it, n.start)
}

func (p *Plugin) continueItem(d plugin.Document, cur buffer.Pos, prefix string) {
	b := d.Buffer()
	line := b.Line(cur.Line)
	prefix = continuationPrefix(bufferLines{b}, cur.Line, prefix)
	carried := strings.TrimLeft(line[cur.Col:], " \t")
	dr := newDraft(b)
	dr.set(cur.Line, line[:cur.Col])
	dr.insert(cur.Line+1, prefix+carried)
	if !dr.renumberAround(cur.Line+1) && carried == line[cur.Col:] {
		b.BreakUndo()
		b.InsertText("\n" + prefix)
		b.BreakUndo()
		p.reveal(d)
		p.rememberContinuation(d)
		return
	}
	next := dr.Line(cur.Line + 1)
	col := parseItem(next).content
	if carried == "" {
		col = len(next)
	}
	if p.commit(d, dr, caret(buffer.Pos{Line: cur.Line + 1, Col: col})) {
		p.rememberContinuation(d)
	}
}

func (p *Plugin) endItem(d plugin.Document, line int, replacement string) {
	dr := newDraft(d.Buffer())
	if current := dr.Line(line); parseItem(current).hasMarker() && parseItem(current).indent > 0 {
		replacement = outdentToParent(dr, line, d.Buffer().Options().UseTabs)
	}
	dr.set(line, replacement)
	if parseItem(replacement).hasMarker() {
		dr.adoptSiblingMarker(line, 0)
	}
	dr.renumberAround(line)
	p.commit(d, dr, caret(buffer.Pos{Line: line, Col: len(dr.Line(line))}))
}

func outdentToParent(dr *draft, at int, tabs bool) string {
	line := dr.Line(at)
	it := parseItem(line)
	target := 0
	if parent, ok := parentOf(dr, at); ok {
		target = parseItem(dr.Line(parent)).indent
	}
	return reindent(line, it, target-it.indent, tabs)
}

func (p *Plugin) tab(d plugin.Document, direction int) bool {
	b := d.Buffer()
	first, last := selectedLines(b)
	if structural(d, first) {
		return false
	}
	if first == last {
		if t, ok := markdown.TableAt(bufferLines{b}, first); ok {
			return p.tableTab(d, t, direction)
		}
	}
	if !listLines(d, first, last) {
		return false
	}
	sel := b.Selection()
	before := [2]string{b.Line(sel.Anchor.Line), b.Line(sel.Head.Line)}
	dr := newDraft(b)
	if !shiftItems(dr, first, last, direction, b.Options().UseTabs) {
		return true
	}
	start := sel.Range().Start
	pinned := !sel.Empty() && start.Col <= parseItem(b.Line(start.Line)).markStart
	remap := func(pos buffer.Pos, line string) int {
		if pinned && pos == start {
			return min(pos.Col, parseItem(dr.Line(pos.Line)).markStart)
		}
		return mapItemCol(line, dr.Line(pos.Line), pos.Col)
	}
	sel.Anchor.Col, sel.Head.Col = remap(sel.Anchor, before[0]), remap(sel.Head, before[1])
	p.commit(d, dr, sel)
	return true
}

func mapItemCol(before, after string, col int) int {
	old, moved := parseItem(before), parseItem(after)
	if !old.hasMarker() || !moved.hasMarker() || col > old.markStart {
		return mapCol(before, after, col)
	}
	return min(max(col+moved.markStart-old.markStart, moved.quoteEnd), moved.markStart)
}

func listLines(d plugin.Document, first, last int) bool {
	b := d.Buffer()
	found := false
	for i := first; i <= last; i++ {
		line := b.Line(i)
		it := parseItem(line)
		switch {
		case it.blankIn(line):
		case structural(d, i):
			return false
		case it.hasMarker():
			found = true
		case !found:
			return false
		}
	}
	return found
}

func shiftItems(dr *draft, first, last, direction int, tabs bool) bool {
	changed := false
	for i := first; i <= last; i++ {
		line := dr.Line(i)
		it := parseItem(line)
		if it.blankIn(line) || !it.hasMarker() {
			continue
		}
		end := subtreeEnd(dr, i)
		if shiftItem(dr, i, end, direction, tabs) {
			changed = true
		}
		i = end
	}
	return changed
}

func shiftItem(dr *draft, at, end, direction int, tabs bool) bool {
	it := parseItem(dr.Line(at))
	target := 0
	if direction > 0 {
		sib, ok := neighborBefore(dr, at)
		if !ok {
			return false
		}
		above := parseItem(dr.Line(sib))
		if above.ordered != it.ordered && strings.TrimSpace(dr.Line(at-1)) == "" {
			return false
		}
		target = above.childOffset()
	} else {
		if it.indent == 0 {
			return false
		}
		if parent, ok := parentOf(dr, at); ok {
			target = parseItem(dr.Line(parent)).indent
		}
	}
	for i := at; i <= end; i++ {
		line := dr.Line(i)
		if li := parseItem(line); !li.blankIn(line) {
			dr.set(i, reindent(line, li, target-it.indent, tabs))
		}
	}
	fresh := 0
	if direction > 0 {
		fresh = 1
	}
	dr.adoptSiblingMarker(at, fresh)
	if direction < 0 {
		restartOrphans(dr, end+1)
	}
	dr.renumber(at)
	dr.renumber(end + 1)
	return true
}

func restartOrphans(dr *draft, at int) {
	if at >= dr.Len() {
		return
	}
	line := dr.Line(at)
	it := parseItem(line)
	if !it.ordered {
		return
	}
	if prev, ok := neighborBefore(dr, at); !ok || !parseItem(dr.Line(prev)).ordered {
		dr.set(at, withNumber(line, it, 1))
	}
}

func reindent(line string, it item, delta int, tabs bool) string {
	ws := line[it.quoteEnd:it.markStart]
	rest := line[it.markStart:]
	if tabs || strings.Contains(ws, "\t") {
		if delta > 0 {
			return line[:it.quoteEnd] + ws + "\t" + rest
		}
		if k := strings.LastIndexByte(ws, '\t'); k >= 0 {
			return line[:it.quoteEnd] + ws[:k] + ws[k+1:] + rest
		}
	}
	width := max(0, it.indent+delta)
	return line[:it.quoteEnd] + strings.Repeat(" ", width) + rest
}

type listAnchor struct {
	line  int
	level item
	start int
}

func anchorsOf(src markdown.Source, lines ...int) []listAnchor {
	var out []listAnchor
	for _, i := range lines {
		if i < 0 || i >= src.Len() {
			continue
		}
		n, ok := listNumbering(src, i)
		if !ok || n.constant {
			continue
		}
		out = append(out, listAnchor{line: n.first, level: parseItem(src.Line(n.first)), start: n.start})
	}
	return out
}

func restoreStarts(dr *draft, anchors []listAnchor) {
	for _, a := range anchors {
		if a.line >= dr.Len() {
			continue
		}
		line := dr.Line(a.line)
		it := parseItem(line)
		if it.ordered && it.sameLevel(a.level) && it.num != a.start {
			dr.set(a.line, withNumber(line, it, a.start))
		}
	}
}

func orderedNear(b *buffer.Buffer, first, last int) bool {
	for i := max(0, first-1); i <= min(last+1, b.LineCount()-1); i++ {
		if parseItem(b.Line(i)).ordered {
			return true
		}
	}
	return false
}

var lineCommands = []struct {
	id  string
	run func(p *Plugin, d plugin.Document) bool
}{
	{"editor.move-line-up", (*Plugin).moveLinesUp},
	{"editor.move-line-down", (*Plugin).moveLinesDown},
	{"editor.delete-line", (*Plugin).deleteLines},
	{"editor.duplicate-line", (*Plugin).duplicateLines},
}

func (p *Plugin) lineCommandKey(d plugin.Document, key string) bool {
	for _, command := range lineCommands {
		if !slices.Contains(p.h.AllCommandKeys(command.id), key) {
			continue
		}
		b := d.Buffer()
		first, last := selectedLines(b)
		if !orderedNear(b, first, last) || structural(d, first) {
			return false
		}
		return command.run(p, d)
	}
	return false
}

func (p *Plugin) moveLinesUp(d plugin.Document) bool {
	b := d.Buffer()
	first, last := selectedLines(b)
	if first == 0 {
		return false
	}
	anchors := anchorsOf(bufferLines{b}, first-1, first, last)
	dr := newDraft(b)
	above := dr.Line(first - 1)
	dr.remove(first-1, first-1)
	dr.insert(last, above)
	restoreStarts(dr, anchors)
	for _, i := range []int{first - 1, last - 1, last} {
		dr.renumberAround(i)
	}
	return p.commitRearranged(d, dr, movedSelection(b, dr, first, last, -1), func(i int) int {
		switch {
		case i == last:
			return first - 1
		case i >= first-1 && i < last:
			return i + 1
		}
		return i
	})
}

func (p *Plugin) moveLinesDown(d plugin.Document) bool {
	b := d.Buffer()
	first, last := selectedLines(b)
	if last >= b.LineCount()-1 {
		return false
	}
	anchors := anchorsOf(bufferLines{b}, first, last, last+1)
	dr := newDraft(b)
	below := dr.Line(last + 1)
	dr.remove(last+1, last+1)
	dr.insert(first, below)
	restoreStarts(dr, anchors)
	for _, i := range []int{first, first + 1, last + 1} {
		dr.renumberAround(i)
	}
	return p.commitRearranged(d, dr, movedSelection(b, dr, first, last, 1), func(i int) int {
		switch {
		case i == first:
			return last + 1
		case i > first && i <= last+1:
			return i - 1
		}
		return i
	})
}

func movedSelection(b *buffer.Buffer, dr *draft, first, last, delta int) buffer.Selection {
	sel := b.Selection()
	move := func(pos buffer.Pos) buffer.Pos {
		if pos.Line < first || pos.Line > last {
			pos.Line += delta
			return pos
		}
		old := b.Line(pos.Line)
		pos.Line += delta
		pos.Col = mapCol(old, dr.Line(pos.Line), pos.Col)
		return pos
	}
	return buffer.Selection{Anchor: move(sel.Anchor), Head: move(sel.Head)}
}

func (p *Plugin) deleteLines(d plugin.Document) bool {
	b := d.Buffer()
	first, last := selectedLines(b)
	anchors := anchorsOf(bufferLines{b}, first, last+1)
	cell := b.CellOf(b.Cursor())
	dr := newDraft(b)
	if first == 0 && last == b.LineCount()-1 {
		return false
	}
	dr.remove(first, last)
	restoreStarts(dr, anchors)
	dr.renumberAround(first)
	target := min(first, dr.Len()-1)
	col := buffer.CellToCol(dr.Line(target), cell, b.Options().TabWidth)
	return p.commit(d, dr, caret(buffer.Pos{Line: target, Col: col}))
}

func (p *Plugin) duplicateLines(d plugin.Document) bool {
	b := d.Buffer()
	first, last := selectedLines(b)
	dr := newDraft(b)
	copies := make([]string, 0, last-first+1)
	for i := first; i <= last; i++ {
		copies = append(copies, dr.Line(i))
	}
	dr.insert(last+1, copies...)
	dr.renumberAround(last + 1)
	dr.renumberAround(last + len(copies))
	count := len(copies)
	sel := b.Selection()
	move := func(pos buffer.Pos) buffer.Pos {
		old := b.Line(pos.Line)
		pos.Line += count
		if pos.Line >= first+count && pos.Line <= last+count {
			pos.Col = mapCol(old, dr.Line(pos.Line), pos.Col)
		}
		return pos
	}
	return p.commitRearranged(d, dr, buffer.Selection{Anchor: move(sel.Anchor), Head: move(sel.Head)}, func(i int) int {
		if i <= last {
			return i
		}
		return i - count
	})
}

func (p *Plugin) commitRearranged(d plugin.Document, dr *draft, sel buffer.Selection, source func(int) int) bool {
	b := d.Buffer()
	if !b.MixedLineEndings() || !dr.started {
		return p.commit(d, dr, sel)
	}
	from := make([]int, len(dr.lines))
	for i := range from {
		from[i] = source(dr.first + i)
	}
	b.BreakUndo()
	err := b.RearrangeLines(dr.first, dr.first+dr.count-1, dr.lines, from, sel)
	b.BreakUndo()
	if err != nil {
		p.report("Edit", err)
		return false
	}
	p.reveal(d)
	return true
}
