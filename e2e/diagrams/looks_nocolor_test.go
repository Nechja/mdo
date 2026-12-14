package diagrams

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestNoColorShowsTheSelectionInReverseVideo(t *testing.T) {
	t.Parallel()
	tm := openEditor(t, note(small), harness.Launch{Env: []string{"NO_COLOR=1"}})
	s := tm.WaitFor("Edit   Start")
	x, y := find(t, s, "Start")
	if !s.Cell(x, y).Reverse {
		t.Fatalf("the selected node is not marked without colour:\n%s", s.Dump())
	}
	mx, my := find(t, s, "Middle")
	if s.Cell(mx, my).Reverse {
		t.Fatalf("an unselected node is reversed too")
	}
	tm.Press("down")
	s = tm.WaitFor("Edit   Middle")
	if !s.Cell(mx, my).Reverse || s.Cell(x, y).Reverse {
		t.Fatalf("the reverse mark did not follow the selection:\n%s", s.Dump())
	}
	harness.Quit(t, tm)
}
