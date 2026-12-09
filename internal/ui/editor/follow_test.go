package editor

import (
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

type sizedBlocks struct {
	rows  map[int]int
	word  string
	tall  int
	lines []string
}

func (s *sizedBlocks) catchUp(r *rig) {
	s.lines = strings.Split(r.buf.Text(), "\n")
}

func (s *sizedBlocks) decorate(r *rig) func(line int) plugin.LineDecorations {
	return func(line int) plugin.LineDecorations {
		n := s.rows[line]
		if s.word != "" && line < len(s.lines) && strings.Contains(s.lines[line], s.word) {
			n = s.tall
		}
		if n == 0 {
			return plugin.LineDecorations{}
		}
		return plugin.LineDecorations{Blocks: []plugin.Block{{Height: n}}}
	}
}

func (r *rig) wantCursorShown(what string) {
	r.t.Helper()
	if c := r.frame.Cursor(); !c.Visible {
		r.t.Fatalf("%s: the cursor line %d is off screen (top %d):\n%s", what, r.buf.Cursor().Line, r.e.ScrollTop(), r.frame.PlainText())
	}
}

func TestRevealCountsBlocksItHasNotSeenYet(t *testing.T) {
	for name, tweak := range map[string]func(*Config){"plain": plain, "wrapped": wrapped} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, numbered(60), 30, 10, tweak)
			s := &sizedBlocks{rows: map[int]int{35: 6}}
			r.e.SetHooks(Hooks{Decorate: s.decorate(r)})
			r.draw()
			r.buf.MoveTo(buffer.Pos{Line: 40}, false)
			r.e.RevealCursor()
			r.draw()
			r.wantCursorShown("RevealCursor")
			r.e.SetScrollTop(0)
			r.draw()
			r.e.Reveal(buffer.Pos{Line: 38}, false)
			r.draw()
			if !strings.Contains(r.frame.PlainText(), "line 38") {
				t.Fatalf("Reveal left line 38 off screen:\n%s", r.frame.PlainText())
			}
		})
	}
}

func TestTheCursorStaysOnScreenWhenABlockAboveItGrows(t *testing.T) {
	r := newRig(t, numbered(60), 30, 10, plain)
	s := &sizedBlocks{rows: map[int]int{22: 1}}
	r.e.SetHooks(Hooks{Decorate: s.decorate(r)})
	r.draw()
	r.buf.MoveTo(buffer.Pos{Line: 28}, false)
	r.e.RevealCursor()
	r.draw()
	r.wantCursorShown("before")
	s.rows[22] = 6
	r.draw()
	r.wantCursorShown("after the block grew")
	r.e.ScrollBy(-8)
	r.draw()
	if r.frame.Cursor().Visible {
		t.Fatalf("scrolling away by hand should leave the cursor off screen:\n%s", r.frame.PlainText())
	}
	s.rows[22] = 2
	r.draw()
	if r.frame.Cursor().Visible {
		t.Fatalf("a block resize after a manual scroll should not pull the view back:\n%s", r.frame.PlainText())
	}
}

func TestUndoRevealsTheCursorBelowABlockItsDecoratorCatchesUpOnLater(t *testing.T) {
	r := newRig(t, numbered(60), 30, 10, plain)
	s := &sizedBlocks{word: "PIC", tall: 7}
	s.catchUp(r)
	r.e.SetHooks(Hooks{Decorate: s.decorate(r)})
	r.draw()
	r.buf.MoveTo(buffer.Pos{Line: 30}, false)
	r.e.RevealCursor()
	r.draw()
	r.buf.MoveTo(buffer.Pos{Line: 26, Col: 7}, false)
	r.e.InsertText("PIC")
	r.buf.MoveTo(buffer.Pos{Line: 30, Col: 0}, false)
	r.e.InsertText("x")
	s.catchUp(r)
	r.draw()
	r.wantCursorShown("after typing")
	r.e.Exec(Undo)
	r.e.Exec(Undo)
	s.catchUp(r)
	r.draw()
	r.e.SetScrollTop(0)
	r.draw()
	r.e.Exec(Redo)
	r.e.Exec(Redo)
	r.draw()
	s.catchUp(r)
	r.draw()
	r.wantCursorShown("redo once the decorator caught up")
}

func TestScrollBlocksOffTheTopKeepsTheCursorLine(t *testing.T) {
	r := newRig(t, numbered(60), 30, 10, plain)
	s := &sizedBlocks{rows: map[int]int{9: 8}}
	r.e.SetHooks(Hooks{Decorate: s.decorate(r)})
	r.draw()
	r.repeat(CursorDown, 12)
	r.wantCursorShown("moving down past the block")
	r.repeat(CursorUp, 12)
	r.wantCursorShown("moving back up")
	r.wantCursor(0, 0)
}
