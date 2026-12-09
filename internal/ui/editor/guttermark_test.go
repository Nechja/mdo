package editor

import (
	"testing"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func markSecondLine(line int) plugin.LineDecorations {
	if line != 1 {
		return plugin.LineDecorations{}
	}
	return plugin.LineDecorations{Gutter: []plugin.GutterMark{{Glyph: "+", Role: theme.GutterInfo}}}
}

func TestGutterMarksShowInAOneCellColumnWithoutLineNumbers(t *testing.T) {
	r := newRig(t, "alpha\nbravo\ncharlie", 30, 4, plain)
	if got := r.row(0); got != "alpha" {
		t.Fatalf("no marks, no column: %q", got)
	}
	r.e.SetHooks(Hooks{Decorate: markSecondLine})
	r.draw()
	if got0, got1 := r.row(0), r.row(1); got0 != " alpha" || got1 != "+bravo" {
		t.Fatalf("rows with a mark column = %q / %q", got0, got1)
	}
	if got := r.click(3, 2); got != at(2, 2) {
		t.Fatalf("a click right of the mark column lands at %+v", got)
	}
}

func TestGutterClicksGoToTheHookWithTheLineAndItsMarks(t *testing.T) {
	r := newRig(t, "alpha\nbravo\ncharlie", 30, 4, plain)
	var line = -1
	var marks []plugin.GutterMark
	handled := true
	r.e.SetHooks(Hooks{Decorate: markSecondLine, GutterClick: func(l int, m []plugin.GutterMark, _ draw.MouseEvent) bool {
		line, marks = l, m
		return handled
	}})
	r.draw()
	r.press(0, 1, 1)
	r.release(0, 1)
	if line != 1 || len(marks) != 1 || marks[0].Glyph != "+" || r.buf.HasSelection() {
		t.Fatalf("gutter click: line %d marks %v selection %v", line, marks, r.buf.HasSelection())
	}
	handled = false
	r.press(0, 2, 1)
	r.release(0, 2)
	if !r.buf.HasSelection() || r.buf.Selection().Anchor.Line != 2 {
		t.Fatalf("an unhandled gutter click still selects the line: %+v", r.buf.Selection())
	}
}

func TestTheCursorScreenPositionIsSafeToAskForInsideADecorator(t *testing.T) {
	r := newRig(t, "alpha\nbravo\ncharlie", 30, 4, plain)
	r.buf.MoveTo(at(1, 2), false)
	r.draw()
	asked := 0
	var seen screenCell
	r.e.SetHooks(Hooks{Decorate: func(line int) plugin.LineDecorations {
		asked++
		x, y, ok := r.e.CursorScreen()
		seen = screenCell{x, y, ok}
		r.e.ScreenPos(at(2, 0))
		return plugin.LineDecorations{}
	}})
	r.draw()
	if asked == 0 || seen != (screenCell{2, 1, true}) {
		t.Fatalf("asked %d times, saw %+v", asked, seen)
	}
}
