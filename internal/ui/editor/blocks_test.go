package editor

import (
	"strings"
	"testing"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type blockProbe struct {
	line   int
	height int
	clicks []int
	drawn  []int
}

func (b *blockProbe) decorate(line int) plugin.LineDecorations {
	if line != b.line {
		return plugin.LineDecorations{}
	}
	return plugin.LineDecorations{Blocks: []plugin.Block{{
		Height: b.height,
		Draw: func(c draw.Canvas, first int) {
			b.drawn = append(b.drawn, first)
			for y := 0; y < c.Height(); y++ {
				c.Text(0, y, "<block "+string(rune('a'+first+y))+">", draw.Style{})
			}
		},
		Mouse: func(e draw.MouseEvent, row int) bool {
			if e.Action == draw.MousePress {
				b.clicks = append(b.clicks, row)
			}
			return true
		},
	}}}
}

func (r *rig) text(y int) string {
	return strings.TrimRight(strings.TrimRight(r.row(y), "#"), " ")
}

func blockRig(t *testing.T, tweak func(*Config), height int) (*rig, *blockProbe) {
	r := newRig(t, numbered(20), 30, 10, tweak)
	b := &blockProbe{line: 1, height: height}
	r.e.SetHooks(Hooks{Decorate: b.decorate})
	r.draw()
	return r, b
}

func TestBlocksRenderUnderTheirLineAndTheCursorSkipsThem(t *testing.T) {
	for name, tweak := range map[string]func(*Config){"plain": plain, "wrapped": wrapped} {
		t.Run(name, func(t *testing.T) {
			r, _ := blockRig(t, tweak, 2)
			rows := []string{"line 0", "line 1", "<block a>", "<block b>", "line 2", "line 3"}
			for y, want := range rows {
				if got := r.text(y); got != want {
					t.Fatalf("row %d = %q, want %q\n%s", y, got, want, r.frame.PlainText())
				}
			}
			r.buf.MoveTo(at(1, 3), false)
			r.exec(CursorDown)
			r.wantCursor(2, 3)
			r.wantScreenCursor(3, 4)
			r.exec(CursorUp)
			r.wantCursor(1, 3)
			r.wantScreenCursor(3, 1)
		})
	}
}

func TestBlockRowsTakeTheMouseAndNeverTheCaret(t *testing.T) {
	r, b := blockRig(t, plain, 2)
	r.buf.MoveTo(at(0, 2), false)
	r.draw()
	r.click(4, 3)
	if len(b.clicks) != 1 || b.clicks[0] != 1 {
		t.Fatalf("block clicks = %v", b.clicks)
	}
	r.wantCursor(0, 2)
	if got := r.click(2, 4); got != at(2, 2) {
		t.Fatalf("a click under the block lands at %+v", got)
	}
}

func TestScrollingThroughABlockShowsItsLowerRows(t *testing.T) {
	r, b := blockRig(t, plain, 3)
	r.e.ScrollBy(4)
	r.draw()
	if got := r.text(0); got != "<block c>" {
		t.Fatalf("top row after scrolling into the block = %q\n%s", got, r.frame.PlainText())
	}
	if last := b.drawn[len(b.drawn)-1]; last != 2 {
		t.Fatalf("the block was asked to draw from row %d", last)
	}
	r.buf.MoveTo(at(9, 0), false)
	r.exec(CursorPageUp)
	r.exec(CursorPageUp)
	r.wantCursor(0, 0)
}

func folds(ranges ...plugin.FoldRange) func() []plugin.FoldRange {
	return func() []plugin.FoldRange { return ranges }
}

func TestFoldingHidesLinesAndTheCursorSkipsOrUnfoldsThem(t *testing.T) {
	for name, tweak := range map[string]func(*Config){"plain": plain, "wrapped": wrapped} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, numbered(10), 40, 6, tweak)
			r.e.SetHooks(Hooks{Folds: folds(plugin.FoldRange{Start: 1, End: 4}, plugin.FoldRange{Start: 6, End: 8})})
			r.buf.MoveTo(at(2, 0), false)
			r.exec(Fold)
			r.wantCursor(1, 6)
			if got := strings.Join([]string{r.text(0), r.text(1), r.text(2)}, "|"); got != " line 0|>line 1  ~ 3 lines| line 5" {
				t.Fatalf("folded rows = %q\n%s", got, r.frame.PlainText())
			}
			r.exec(CursorDown)
			r.wantCursor(5, 6)
			r.exec(CursorUp)
			r.wantCursor(1, 6)
			r.exec(CursorRight)
			r.wantCursor(5, 0)
			r.exec(CursorLeft)
			r.wantCursor(1, 6)
			r.e.Reveal(at(3, 0), false)
			r.buf.MoveTo(at(3, 0), false)
			r.draw()
			if r.e.Collapsed(1) || r.text(3) != "line 3" {
				t.Fatalf("moving the cursor into a fold did not unfold it:\n%s", r.frame.PlainText())
			}
		})
	}
}

func TestFoldAllUnfoldAllAndFoldsFollowEdits(t *testing.T) {
	r := newRig(t, numbered(10), 40, 12, plain)
	ranges := []plugin.FoldRange{{Start: 1, End: 4}, {Start: 6, End: 8}}
	r.e.SetHooks(Hooks{Folds: func() []plugin.FoldRange { return ranges }})
	r.exec(FoldAll)
	if got := r.e.Folded(); len(got) != 2 || got[0] != 1 || got[1] != 6 {
		t.Fatalf("folded after Fold All = %v", got)
	}
	r.buf.MoveTo(at(0, 0), false)
	r.buf.Type("x\n")
	ranges = []plugin.FoldRange{{Start: 2, End: 5}, {Start: 7, End: 9}}
	r.draw()
	if got := r.e.Folded(); len(got) != 2 || got[0] != 2 || got[1] != 7 {
		t.Fatalf("folds after inserting a line above = %v", got)
	}
	r.exec(UnfoldAll)
	if len(r.e.Folded()) != 0 || r.text(4) != "line 3" {
		t.Fatalf("Unfold All left %v\n%s", r.e.Folded(), r.frame.PlainText())
	}
}

func TestClickingTheChevronTogglesAFold(t *testing.T) {
	r := newRig(t, numbered(10), 40, 8, nil)
	r.e.SetHooks(Hooks{Folds: folds(plugin.FoldRange{Start: 1, End: 4})})
	r.draw()
	x, _ := r.e.chevronX()
	r.press(x, 1, 1)
	r.release(x, 1)
	if !r.e.Collapsed(1) || r.buf.HasSelection() {
		t.Fatalf("chevron click: collapsed %v selection %v", r.e.Collapsed(1), r.buf.HasSelection())
	}
	r.press(x, 1, 1)
	r.release(x, 1)
	if r.e.Collapsed(1) {
		t.Fatal("a second chevron click did not unfold")
	}
}

func TestBlocksCanSizeThemselvesToTheTextWidth(t *testing.T) {
	r := newRig(t, numbered(20), 30, 12, plain)
	r.e.SetHooks(Hooks{Decorate: func(line int) plugin.LineDecorations {
		if line != 1 {
			return plugin.LineDecorations{}
		}
		return plugin.LineDecorations{Blocks: []plugin.Block{{Rows: func(width int) int { return width / 10 }}}}
	}})
	r.draw()
	if got := r.text(4); got != "line 2" {
		t.Fatalf("at width 30 the block should take 2 rows:\n%s", r.frame.PlainText())
	}
	r.w = 50
	r.draw()
	if got := r.text(6); got != " line 2" {
		t.Fatalf("at width 50 the block should take 4 rows:\n%s", r.frame.PlainText())
	}
	r.buf.MoveTo(at(1, 0), false)
	r.exec(CursorDown)
	r.wantCursor(2, 0)
	r.wantScreenCursor(r.e.metrics().textX, 6)
}
