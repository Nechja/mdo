package editor

import (
	"slices"
	"sort"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

type lineSpan struct{ from, to int }

func (e *Editor) foldRanges() []plugin.FoldRange {
	if e.hooks.Folds == nil {
		return nil
	}
	return e.hooks.Folds()
}

func (e *Editor) isCollapsed(f plugin.FoldRange) bool {
	return e.collapsed[f.Start] || f.Folded && !e.expanded[f.Start]
}

func (e *Editor) expand(f plugin.FoldRange) {
	delete(e.collapsed, f.Start)
	if f.Folded {
		if e.expanded == nil {
			e.expanded = map[int]bool{}
		}
		e.expanded[f.Start] = true
	}
}

func (e *Editor) refreshFolds() {
	e.hidden = e.hidden[:0]
	last := e.buf.LineCount() - 1
	for _, f := range e.foldRanges() {
		if !e.isCollapsed(f) || f.Start >= last {
			continue
		}
		span := lineSpan{f.Start + 1, min(f.End, last)}
		if n := len(e.hidden); n > 0 && span.from <= e.hidden[n-1].to+1 {
			e.hidden[n-1].to = max(e.hidden[n-1].to, span.to)
			continue
		}
		e.hidden = append(e.hidden, span)
	}
}

func (e *Editor) hiddenSpan(line int) (lineSpan, bool) {
	i := sort.Search(len(e.hidden), func(i int) bool { return e.hidden[i].to >= line })
	if i < len(e.hidden) && e.hidden[i].from <= line {
		return e.hidden[i], true
	}
	return lineSpan{}, false
}

func (e *Editor) isHidden(line int) bool {
	_, hidden := e.hiddenSpan(line)
	return hidden
}

func (e *Editor) nextVisible(line int) int {
	line++
	if span, hidden := e.hiddenSpan(line); hidden {
		line = span.to + 1
	}
	if line >= e.buf.LineCount() {
		return -1
	}
	return line
}

func (e *Editor) prevVisible(line int) int {
	line--
	if span, hidden := e.hiddenSpan(line); hidden {
		line = span.from - 1
	}
	return line
}

func (e *Editor) visibleLine(line int) int {
	if span, hidden := e.hiddenSpan(line); hidden {
		return span.from - 1
	}
	return line
}

func (e *Editor) foldStartingAt(line int) (plugin.FoldRange, bool) {
	for _, f := range e.foldRanges() {
		if f.Start == line {
			return f, true
		}
	}
	return plugin.FoldRange{}, false
}

func (e *Editor) Fold(line int) bool {
	target, found := plugin.FoldRange{}, false
	for _, f := range e.foldRanges() {
		if f.Start <= line && line <= f.End && !e.isCollapsed(f) && (!found || f.Start >= target.Start) {
			target, found = f, true
		}
	}
	if !found {
		return false
	}
	e.collapse(target.Start)
	return true
}

func (e *Editor) collapse(start int) {
	if e.collapsed == nil {
		e.collapsed = map[int]bool{}
	}
	e.collapsed[start] = true
	delete(e.expanded, start)
	e.foldsChanged()
}

func (e *Editor) foldsChanged() {
	e.refreshFolds()
	if cur := e.buf.Cursor(); e.isHidden(cur.Line) {
		header := e.visibleLine(cur.Line)
		e.buf.MoveTo(buffer.Pos{Line: header, Col: len(e.buf.Line(header))}, false)
	}
}

func (e *Editor) Unfold(line int) bool {
	target, found := plugin.FoldRange{}, false
	for _, f := range e.foldRanges() {
		if e.isCollapsed(f) && f.Start <= line && line <= f.End && (!found || f.Start > target.Start) {
			target, found = f, true
		}
	}
	if !found {
		return false
	}
	e.expand(target)
	e.refreshFolds()
	return true
}

func (e *Editor) ToggleFold(line int) bool {
	f, ok := e.foldStartingAt(line)
	if !ok {
		return false
	}
	if e.isCollapsed(f) {
		e.expand(f)
		e.refreshFolds()
		return true
	}
	e.collapse(line)
	return true
}

func (e *Editor) FoldAll() bool {
	changed := false
	for _, f := range e.foldRanges() {
		if !e.isCollapsed(f) {
			if e.collapsed == nil {
				e.collapsed = map[int]bool{}
			}
			e.collapsed[f.Start], changed = true, true
			delete(e.expanded, f.Start)
		}
	}
	if changed {
		e.foldsChanged()
	}
	return changed
}

func (e *Editor) UnfoldAll() bool {
	changed := false
	for _, f := range e.foldRanges() {
		if e.isCollapsed(f) {
			e.expand(f)
			changed = true
		}
	}
	if changed {
		e.refreshFolds()
	}
	return changed
}

func (e *Editor) Folded() []int {
	out := make([]int, 0, len(e.collapsed))
	for start := range e.collapsed {
		if _, ok := e.foldStartingAt(start); ok {
			out = append(out, start)
		}
	}
	slices.Sort(out)
	return out
}

func (e *Editor) SetFolded(starts []int) {
	e.collapsed = map[int]bool{}
	for _, start := range starts {
		e.collapsed[start] = true
	}
	e.refreshFolds()
}

func (e *Editor) Collapsed(line int) bool {
	span, hidden := e.hiddenSpan(line + 1)
	return hidden && span.from == line+1 && !e.isHidden(line)
}

func (e *Editor) unfoldAround(line int) {
	for e.isHidden(line) {
		f, ok := e.foldStartingAt(e.visibleLine(line))
		if !ok || !e.isCollapsed(f) {
			return
		}
		e.expand(f)
		e.refreshFolds()
	}
}

func (e *Editor) shiftFolds(ch buffer.Change) {
	e.collapsed = shiftedStarts(e.collapsed, ch)
	e.expanded = shiftedStarts(e.expanded, ch)
}

func shiftedStarts(starts map[int]bool, ch buffer.Change) map[int]bool {
	if len(starts) == 0 {
		return starts
	}
	delta := ch.NewLastLine - ch.OldLastLine
	moved := map[int]bool{}
	for start := range starts {
		switch {
		case start > ch.OldLastLine:
			moved[start+delta] = true
		case start <= ch.FirstLine:
			moved[start] = true
		}
	}
	return moved
}

func (e *Editor) skipHidden(backward, extend bool) {
	cur := e.buf.Cursor()
	span, hidden := e.hiddenSpan(cur.Line)
	if !hidden {
		return
	}
	if backward {
		e.buf.MoveTo(buffer.Pos{Line: span.from - 1, Col: len(e.buf.Line(span.from - 1))}, extend)
		return
	}
	if span.to+1 < e.buf.LineCount() {
		e.buf.MoveTo(buffer.Pos{Line: span.to + 1}, extend)
		return
	}
	e.unfoldAround(cur.Line)
}
