package mathlines_test

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestQA2ManualWidthsFollowColumnUndoAndRedo(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{cols: 100, rows: 14})
	tm.Press("right", "alt+.", "alt+.", "alt+.", "alt+.")
	wide := "│ 1  Month │         Income │ Costs │ Net │"
	tm.WaitFor(wide)
	tm.Press("left", "alt+insert")
	shifted := "│ 1      │ Month │         Income │ Costs │ Net │"
	tm.WaitFor(shifted)
	tm.Press("ctrl+z")
	tm.WaitFor(wide)
	tm.Press("ctrl+y")
	tm.WaitFor(shifted)
	tm.Press("ctrl+z")
	tm.WaitFor(wide)

	tm.Press("alt+backspace")
	deleted := "│ 1          Income │ Costs │ Net │"
	tm.WaitFor(deleted)
	tm.Press("ctrl+z")
	tm.WaitFor(wide)
	tm.Press("ctrl+y")
	tm.WaitFor(deleted)
	tm.Press("ctrl+z")
	tm.WaitFor(wide)

	tm.Press("right", "alt+right")
	moved := "│ 1  Month │ Costs │         Income │ Net │"
	tm.WaitFor(moved)
	tm.Press("ctrl+z")
	tm.WaitFor(wide)
	harness.Quit(t, tm)
}

func TestQA2CutPasteMovesCellsAndRedirectsFormulasInOneUndo(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{cols: 100, rows: 16, config: autosaveOff})
	head := "# Budget\n\nBack to [[Roadmap]].\n\n"
	jump(tm, "B2")
	tm.Press("shift+right", "ctrl+x")
	tm.WaitFor("Cut B2:C2, paste to move it")
	tm.ExpectClipboard("1200\t800")
	tm.WaitFor("│ 2  Jan   │   1200 │   800 │ 400 │")
	tm.ExpectNoText("Budget.md ●")
	jump(tm, "B4")
	tm.Press("ctrl+v")
	tm.WaitFor("Moved B2:C2 to B4:C4")
	tm.WaitFor("│ 2  Jan   │        │       │ 400 │")
	tm.WaitFor("│ 4  Total │   1200 │   800 │ 960 │")
	jump(tm, "D2")
	tm.WaitFor("fx =B4-C4")
	tm.Press("ctrl+z")
	tm.WaitFor("│ 2  Jan   │   1200 │   800 │ 400 │")
	tm.WaitFor("│ 4  Total │        │       │ 960 │")
	jump(tm, "D2")
	tm.WaitFor("fx =B2-C2")
	tm.Press("ctrl+z")
	tm.WaitFor("Nothing to undo")
	tm.Press("ctrl+y")
	tm.WaitFor("│ 4  Total │   1200 │   800 │ 960 │")
	jump(tm, "D2")
	tm.WaitFor("fx =B4-C4")
	expectSaved(t, tm, "Budget.md", head+
		"| Month | Income | Costs | Net        |\n"+
		"|-------|-------:|------:|------------|\n"+
		"| Jan   |        |       | =B4-C4     |\n"+
		"| Feb   |   1350 |   790 | =B3-C3     |\n"+
		"| Total |   1200 |   800 | =SUM(D2:D3)|\n", "a move must carry the formulas that pointed at the moved cells")

	jump(tm, "B3")
	tm.Press("ctrl+v")
	tm.WaitFor("Pasted B3:C3")
	tm.WaitFor("│ 3  Feb   │   1200 │   800 │ 400 │")
	tm.WaitFor("│ 4  Total │   1200 │   800 │ 800 │")
	tm.Press("ctrl+z")

	jump(tm, "C3")
	tm.Press("ctrl+x")
	tm.WaitFor("Cut C3, paste to move it")
	tm.Press("esc")
	tm.WaitFor("Cancelled the cut")
	jump(tm, "C2")
	tm.Press("ctrl+v")
	tm.WaitFor("Pasted C2")
	tm.WaitFor("│ 3  Feb   │   1350 │   790 │")
	quitDiscarding(t, tm)
}

func TestQA2SelectionSummaryKeepsAllThreeFiguresWhenNarrow(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		cols int
		want string
	}{
		{60, "Range B2:C3     SUM 4140  AVERAGE 1035  COUNT 4"},
		{50, "Range B2:C3     SUM 4140 AVG 1035 N 4"},
		{40, "Range B2:C3        SUM 4140"},
	} {
		tm := openGrid(t, setup{cols: c.cols, rows: 16})
		tm.Press("right", "shift+down", "shift+right")
		tm.ExpectLine(15, " Budget.md  "+c.want)
		tm.Close()
	}
}

func TestQA2KittyGridChordsWithModifiers(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{kitty: true, cols: 100, rows: 16, config: autosaveOff})
	tm.Press("right", "ctrl+shift+down")
	tm.WaitFor("Range B2:B3")
	tm.Press("ctrl+shift+right")
	tm.WaitFor("Range B2:D3")
	tm.Press("ctrl+x")
	tm.WaitFor("Cut B2:D3, paste to move it")
	tm.Press("esc")
	tm.WaitFor("Cancelled the cut")
	tm.WaitFor("Range B2:D3")
	tm.Press("ctrl+home", "down", "alt+shift+down")
	tm.WaitFor("Rows 2-3 are already in descending order by column A")
	tm.ExpectNoText("Budget.md ●")
	tm.Press("right", "alt+shift+down")
	tm.WaitFor("Sorted rows 2-3 by column B, descending")
	tm.WaitFor("│ 2  Feb   │")
	tm.Press("ctrl+z")
	tm.WaitFor("│ 2  Jan   │")
	tm.Press("ctrl+shift+z")
	tm.WaitFor("│ 2  Feb   │")
	tm.Press("ctrl+z", "alt+.", "alt+.")
	tm.WaitFor("│ 1  Month     │")
	harness.Quit(t, tm)
}

func TestQA2ThemeSwitchKeepsAnOpenCellEdit(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{cols: 100, rows: 16, config: autosaveOff})
	jump(tm, "B2")
	tm.Type("=B3+")
	tm.Press("down")
	tm.WaitFor("fx =B3+B3")
	tm.ClickText("Rainbow Dark")
	tm.WaitFor("Pick a theme")
	tm.Type("paper")
	tm.Press("enter")
	tm.WaitGone("Pick a theme")
	tm.WaitFor("◐ Paper")
	tm.WaitFor("fx =B3+B3")
	tm.Press("enter")
	tm.WaitFor("│ 2  Jan   │   2700 │   800 │ 1900 │")
	quitDiscarding(t, tm)
}
