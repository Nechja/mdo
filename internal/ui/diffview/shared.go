package diffview

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	backKey   = "diffview.back"
	layoutKey = "diffview.layout"
	BackKey   = "alt+left"
)

type sharer interface {
	Shared(key string, create func() any) any
}

type Back struct {
	doc    plugin.Document
	line   int
	reopen func()
}

func BackFrom(h sharer) *Back {
	return h.Shared(backKey, func() any { return &Back{} }).(*Back)
}

func (b *Back) Arm(d plugin.Document, reopen func()) {
	if d == nil {
		return
	}
	b.doc, b.line, b.reopen = d, d.Buffer().Cursor().Line, reopen
}

func (b *Back) Intercept(d plugin.Document, e plugin.KeyEvent) bool {
	if b.reopen == nil || e.Key != BackKey {
		return false
	}
	run := b.reopen
	b.reopen = nil
	if d == nil || d != b.doc || d.Buffer().Cursor().Line != b.line {
		return false
	}
	run()
	return true
}

type Layout struct {
	chosen bool
	side   bool
}

func LayoutFrom(h sharer) *Layout {
	return h.Shared(layoutKey, func() any { return &Layout{} }).(*Layout)
}

func (l *Layout) Side(prose bool) bool {
	if l.chosen {
		return l.side
	}
	return prose
}

func (l *Layout) Set(side bool) { l.chosen, l.side = true, side }

func TakeBack(d plugin.Document, lines []string, c Change) error {
	b := d.Buffer()
	switch {
	case c.NewEnd > c.NewStart:
		return d.ReplaceLines(c.NewStart, c.NewEnd-1, lines)
	case c.NewStart < b.LineCount():
		at := buffer.Pos{Line: c.NewStart}
		return d.Apply([]buffer.Edit{{Range: buffer.Range{Start: at, End: at}, Text: strings.Join(lines, "\n") + "\n"}})
	}
	end := b.End()
	return d.Apply([]buffer.Edit{{Range: buffer.Range{Start: end, End: end}, Text: "\n" + strings.Join(lines, "\n")}})
}

func FirstNonBlank(d plugin.Document, line int) buffer.Pos {
	b := d.Buffer()
	pos := b.Clamp(buffer.Pos{Line: line})
	text := b.Line(pos.Line)
	return buffer.Pos{Line: pos.Line, Col: len(text) - len(strings.TrimLeft(text, " \t"))}
}

func TruncateLeft(s string, width int) string {
	if width <= 0 || draw.TextWidth(s) <= width {
		return s
	}
	runes := []rune(s)
	for i := range runes {
		if tail := "…" + string(runes[i:]); draw.TextWidth(tail) <= width {
			return tail
		}
	}
	return ""
}
