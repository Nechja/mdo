package editor

import (
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

func TestUJFoldedByDefaultRangesStartCollapsedAndOpenOnRequest(t *testing.T) {
	r := newRig(t, numbered(10), 40, 8, plain)
	r.e.SetHooks(Hooks{Folds: folds(plugin.FoldRange{Start: 2, End: 5, Folded: true})})
	r.draw()
	if !r.e.Collapsed(2) {
		t.Fatalf("a folded-by-default range is open:\n%s", r.frame.PlainText())
	}
	r.buf.MoveTo(at(2, 0), false)
	r.exec(Unfold)
	r.draw()
	if r.e.Collapsed(2) {
		t.Fatalf("the fold key did not open it:\n%s", r.frame.PlainText())
	}
	r.exec(Fold)
	r.draw()
	if !r.e.Collapsed(2) {
		t.Fatalf("the fold key did not close it again:\n%s", r.frame.PlainText())
	}
	r.buf.MoveTo(buffer.Pos{Line: 4}, false)
	r.draw()
	if r.e.Collapsed(2) {
		t.Fatalf("moving into it did not open it:\n%s", r.frame.PlainText())
	}
}
