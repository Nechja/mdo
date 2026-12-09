package editor

import (
	"strings"

	"mdoffice/internal/core/buffer"
)

const (
	commentOpen  = "<!--"
	commentClose = "-->"
)

func (e *Editor) toggleComment() {
	sel := e.buf.Selection()
	target := e.commentTarget(sel.Range())
	text := e.buf.TextRange(target)
	replacement, opened := commented(text)
	if inner, ok := uncommented(text); ok {
		replacement, opened = inner, -(len(text) - len(inner) - trailingMarkerLen(text))
	}
	e.buf.BreakUndo()
	if e.buf.ReplaceRange(target.Start, target.End, replacement) != nil {
		return
	}
	e.buf.BreakUndo()
	move := func(p buffer.Pos) buffer.Pos {
		if p.Line == target.Start.Line && p.Col >= target.Start.Col {
			p.Col = max(target.Start.Col, p.Col+opened)
		}
		return e.buf.Clamp(p)
	}
	e.buf.SetSelection(buffer.Selection{Anchor: move(sel.Anchor), Head: move(sel.Head)})
}

func (e *Editor) commentTarget(r buffer.Range) buffer.Range {
	if r.Start.Line == r.End.Line && !r.Empty() {
		line := e.buf.Line(r.Start.Line)
		first := e.buf.FirstNonBlank(r.Start.Line)
		end := len(strings.TrimRight(line, " \t"))
		if r.Start.Col > first || r.End.Col < end {
			return r
		}
	}
	last := r.End.Line
	if last > r.Start.Line && r.End.Col == 0 {
		last--
	}
	start := buffer.Pos{Line: r.Start.Line, Col: e.buf.FirstNonBlank(r.Start.Line)}
	end := buffer.Pos{Line: last, Col: len(strings.TrimRight(e.buf.Line(last), " \t"))}
	if end.Before(start) {
		end = start
	}
	return buffer.Range{Start: start, End: end}
}

func commented(text string) (string, int) {
	return commentOpen + " " + text + " " + commentClose, len(commentOpen) + 1
}

func uncommented(text string) (string, bool) {
	if len(text) < len(commentOpen)+len(commentClose) || !strings.HasPrefix(text, commentOpen) || !strings.HasSuffix(text, commentClose) {
		return "", false
	}
	inner := text[len(commentOpen) : len(text)-len(commentClose)]
	inner = strings.TrimPrefix(inner, " ")
	inner = strings.TrimSuffix(inner, " ")
	return inner, true
}

func trailingMarkerLen(text string) int {
	n := len(commentClose)
	if strings.HasSuffix(strings.TrimSuffix(text, commentClose), " ") {
		n++
	}
	return n
}
