package diagrams

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

const small = "```mermaid\n" +
	"flowchart TD\n" +
	"    a[Start] --> b[Middle]\n" +
	"    b --> c[Finish]\n" +
	"```\n"

func TestKeyboardOnlyBuildsAFlowchartAndEveryStepIsOneUndo(t *testing.T) {
	t.Parallel()
	tm := openEditor(t, note(small), harness.Launch{Cols: 140, Rows: 40})
	tm.WaitFor("Start")
	tm.Press("down")
	tm.WaitFor("Edit   Middle")
	tm.Press("down")
	tm.WaitFor("Edit   Finish")
	tm.Press("a")
	tm.WaitFor("Type the label")
	tm.Type("Ship it")
	tm.Press("enter")
	tm.WaitFor("Added Ship it")
	s := tm.WaitFor("Ship it")
	if !s.Contains("Finish") {
		t.Fatalf("the old nodes vanished:\n%s", s.Text())
	}
	tm.Press("esc", "esc")
	saved := save(t, tm)
	if !strings.Contains(saved, "    c --> n1\n") && !strings.Contains(saved, "c --> n1[Ship it]") {
		t.Fatalf("the new node is not connected from Finish:\n%s", saved)
	}
	if !strings.Contains(saved, "Ship it") || strings.Contains(saved, "New node") {
		t.Fatalf("the label was not written in place of the placeholder:\n%s", saved)
	}
	tm.Press(editKey)
	tm.WaitFor("Arrows select")
	tm.Press("ctrl+z")
	tm.WaitGone("Ship it")
	s = tm.WaitFor("Finish")
	if s.Contains("New node") {
		t.Fatalf("one undo must remove the named node, not just its name:\n%s", s.Text())
	}
	tm.Press("ctrl+y")
	tm.WaitFor("Ship it")
	harness.Quit(t, tm)
}

func TestKeyboardConnectRenameShapeAndDelete(t *testing.T) {
	t.Parallel()
	tm := openEditor(t, note(small), harness.Launch{Cols: 140, Rows: 40})
	tm.WaitFor("Edit   Start")
	tm.Press("c")
	tm.WaitFor("Connect from Start")
	tm.Press("down", "down")
	tm.WaitFor("Connect  Finish")
	tm.Press("enter")
	tm.WaitFor("Connected Start to Finish")
	tm.Press("tab")
	tm.Press("enter")
	tm.WaitFor("Type the label")
	tm.Type("skip")
	tm.Press("enter")
	tm.WaitFor("skip")
	tm.Press("shift+tab")
	tm.Press("shift+tab")
	tm.Press("shift+tab")
	tm.Press("shift+tab")
	tm.WaitFor("Edit   Finish")
	tm.Press("s")
	tm.WaitFor("Shape: Rounded")
	tm.Press("f2")
	tm.WaitFor("Type the label")
	tm.Press("ctrl+u")
	tm.Type("Done")
	tm.Press("enter")
	tm.WaitFor("Renamed to Done")
	tm.Press("up")
	tm.WaitFor("Edit   Middle")
	tm.Press("delete")
	tm.WaitFor("Deleted 1 node")
	tm.WaitGone("Middle")
	tm.Press("esc")
	saved := save(t, tm)
	for _, want := range []string{"a --> c", "skip", "c(Done)"} {
		if !strings.Contains(saved, want) {
			t.Fatalf("%q is not in the saved diagram:\n%s", want, saved)
		}
	}
	if strings.Contains(saved, "Middle") || strings.Contains(saved, " b ") {
		t.Fatalf("the deleted node is still in the source:\n%s", saved)
	}
	harness.Quit(t, tm)
}

func TestDraggingANodePinsItAndAutoLayoutForgetsThePin(t *testing.T) {
	t.Parallel()
	tm := openEditor(t, note(small), harness.Launch{Cols: 140, Rows: 40})
	s := tm.WaitFor("Finish")
	x, y := find(t, s, "Finish")
	ax, ay := find(t, s, "Start")
	bx, by := find(t, s, "Middle")
	tm.Drag(x+2, y, x+22, y+3)
	tm.WaitFor("Moved 1 node")
	s = tm.WaitFor("Finish")
	nx, ny := find(t, s, "Finish")
	if nx < x+19 || nx > x+20 || ny != y+3 {
		t.Fatalf("Finish moved from %d,%d to %d,%d, want 20 right (snapped to an even column) and 3 down:\n%s", x, y, nx, ny, s.Text())
	}
	if cx, cy := find(t, s, "Start"); cx != ax || cy != ay {
		t.Fatalf("Start moved from %d,%d to %d,%d when only Finish was dragged", ax, ay, cx, cy)
	}
	if cx, cy := find(t, s, "Middle"); cx != bx || cy != by {
		t.Fatalf("Middle moved from %d,%d to %d,%d when only Finish was dragged", bx, by, cx, cy)
	}
	tm.Press("esc", "esc")
	saved := save(t, tm)
	if !strings.Contains(saved, "    %% mdo: pos c ") {
		t.Fatalf("the hand-placed position is not kept in a mermaid comment:\n%s", saved)
	}
	if !strings.Contains(saved, "    a[Start] --> b[Middle]\n    b --> c[Finish]\n") {
		t.Fatalf("moving a node rewrote its statements:\n%s", saved)
	}
	tm.Press(editKey)
	tm.WaitFor("Arrows select")
	tm.Press("shift+l")
	tm.WaitFor("every node is placed automatically")
	tm.Press("esc", "esc")
	saved = save(t, tm)
	if strings.Contains(saved, "mdo: pos") {
		t.Fatalf("auto-layout kept the pin:\n%s", saved)
	}
	harness.Quit(t, tm)
}

func TestDraggingFromANodeEdgeConnectsAndDoubleClickAddsANode(t *testing.T) {
	t.Parallel()
	tm := openEditor(t, note(small), harness.Launch{Cols: 140, Rows: 40})
	s := tm.WaitFor("Finish")
	sx, sy := find(t, s, "Start")
	fx, fy := find(t, s, "Finish")
	tm.Drag(sx-2, sy, fx+2, fy)
	tm.WaitFor("Connected Start to Finish")
	tm.DoubleClick(fx+40, fy)
	tm.WaitFor("Type the label")
	tm.Type("Elsewhere")
	tm.Press("enter")
	s = tm.WaitFor("Elsewhere")
	ex, ey := find(t, s, "Elsewhere")
	if ex < fx+40 || ex > fx+44 || ey != fy+1 {
		t.Fatalf("the double-clicked node is at %d,%d, not where the click was (%d,%d):\n%s", ex, ey, fx+40, fy, s.Text())
	}
	tm.Press("esc", "esc")
	saved := save(t, tm)
	if !strings.Contains(saved, "a --> c") || !strings.Contains(saved, "[Elsewhere]") || !strings.Contains(saved, "%% mdo: pos n1 ") {
		t.Fatalf("the mouse edits are not in the source:\n%s", saved)
	}
	harness.Quit(t, tm)
}

func TestClickingAConnectionSelectsItAndDeleteRemovesOnlyIt(t *testing.T) {
	t.Parallel()
	tm := openEditor(t, note("```mermaid\nflowchart LR\n    a[Start] -->|go on| b[Middle]\n```\n"), harness.Launch{Cols: 140, Rows: 40})
	s := tm.WaitFor("go on")
	x, y := find(t, s, "go on")
	tm.Click(x+1, y)
	tm.WaitFor("Start → Middle (go on)")
	tm.Press("delete")
	tm.WaitFor("Deleted 1 connection")
	tm.WaitGone("go on")
	tm.Press("esc", "esc")
	saved := save(t, tm)
	if strings.Contains(saved, "-->") || !strings.Contains(saved, "Start") || !strings.Contains(saved, "Middle") {
		t.Fatalf("deleting the connection did more or less than that:\n%s", saved)
	}
	harness.Quit(t, tm)
}

func TestEscLeavesTheEditorAtTheBlockAndTheKeyTogglesBack(t *testing.T) {
	t.Parallel()
	tm := openEditor(t, note(small), harness.Launch{})
	tm.Press("esc")
	tm.Press("esc")
	tm.WaitGone("Arrows select")
	tm.WaitFor("Ln 5, Col 1")
	tm.Press(editKey)
	tm.WaitFor("Arrows select")
	tm.Press(editKey)
	tm.WaitGone("Arrows select")
	harness.Quit(t, tm)
}

func TestKeyboardMultiSelectGroupMoveAndUppercaseActions(t *testing.T) {
	t.Parallel()
	tm := openEditor(t, note(small), harness.Launch{Cols: 140, Rows: 40})
	tm.WaitFor("Edit   Start")
	tm.Press("space")
	tm.WaitFor("1 item selected")
	tm.Press("down")
	tm.Press("space")
	tm.WaitFor("2 items selected")
	tm.Press("g")
	tm.WaitFor("Name of the group")
	tm.Press("ctrl+a")
	tm.Type("Core")
	tm.Press("enter")
	tm.WaitFor("Grouped 2 nodes")
	tm.WaitFor("Core")
	tm.Press("esc")
	tm.Press("down")
	tm.WaitFor("Edit   Finish")
	tm.Press("shift+right")
	tm.WaitFor("Moved 1 node")
	tm.Press("S")
	tm.WaitFor("Which shape?")
	tm.Type("decision")
	tm.Press("enter")
	tm.WaitFor("Shape: Decision")
	tm.Press("L")
	tm.WaitFor("every node is placed automatically")
	tm.Press("esc", "esc")
	saved := save(t, tm)
	for _, want := range []string{"subgraph", "Core", "c{Finish}"} {
		if !strings.Contains(saved, want) {
			t.Fatalf("%q is missing from the saved diagram:\n%s", want, saved)
		}
	}
	if strings.Contains(saved, "mdo: pos") {
		t.Fatalf("Shift+L did not clear the pin from Shift+Right:\n%s", saved)
	}
	harness.Quit(t, tm)
}

func TestTheChipBarShrinksSoTheTitleStaysVisible(t *testing.T) {
	t.Parallel()
	for _, size := range []struct {
		cols, rows  int
		shown, gone []string
	}{
		{200, 60, []string{"Auto-layout", "Connect"}, []string{"↻"}},
		{120, 36, []string{"↻", "→"}, []string{"Auto-layout", "Connect"}},
		{80, 30, []string{"⋯"}, []string{"Auto-layout", "↻"}},
	} {
		t.Run(fmt.Sprintf("%dx%d", size.cols, size.rows), func(t *testing.T) {
			t.Parallel()
			tm := openEditor(t, note(pipeline), harness.Launch{Cols: size.cols, Rows: size.rows})
			s := tm.WaitFor("Diagrams · flowchart · 8 nodes TD")
			_, ty := find(t, s, "Diagrams · flowchart · 8 nodes TD")
			for _, want := range size.shown {
				x, y, ok := s.Find(want)
				if !ok || y != ty {
					t.Fatalf("%q is not on the header row (%d, %d, %v):\n%s", want, x, y, ok, s.Text())
				}
			}
			for _, unwanted := range size.gone {
				if _, y, ok := s.Find(unwanted); ok && y == ty {
					t.Fatalf("%q still crowds the header:\n%s", unwanted, s.Text())
				}
			}
			tm.SnapshotPNG("header")
			if size.cols == 80 {
				tm.ClickText("⋯")
				tm.WaitFor("Switch Direction")
				tm.ClickText("Switch Direction")
				tm.WaitFor("Diagrams · flowchart · 8 nodes LR")
			}
			harness.Quit(t, tm)
		})
	}
}
