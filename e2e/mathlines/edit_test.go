package mathlines_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func budgetWith(income, net, total string) string {
	return "# Budget\n\nBack to [[Roadmap]].\n\n" +
		"| Month | Income | Costs | Net        |\n" +
		"|-------|-------:|------:|------------|\n" +
		"| Jan   | " + income + " |   800 | " + net + "|\n" +
		"| Feb   |   1350 |   790 | =B3-C3     |\n" +
		"| Total |        |       | " + total + "|\n"
}

func TestEditingACellWritesTheDocumentAsOneUndoStep(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{config: autosaveOff})
	path := filepath.Join(tm.Dir(), "Budget.md")
	original := harness.ReadFile(t, path)
	tm.Press("right")
	tm.WaitFor("Cell B2")
	tm.Type("999")
	s := tm.WaitFor("B2     │ fx 999")
	if len(s.FindAll("999")) != 2 {
		t.Fatalf("the typed text is not mirrored in the cell and the formula bar:\n%s", s.Text())
	}
	tm.Press("enter")
	tm.WaitFor("Cell B3")
	s = tm.WaitFor("│    999 │   800 │ 199 │")
	if !s.Contains("│ 759 │") {
		t.Fatalf("dependent formulas were not recalculated:\n%s", s.Text())
	}
	if got, want := save(t, tm, "Budget.md"), budgetWith("   999", "=B2-C2     ", "=SUM(D2:D3)"); got != want {
		t.Fatalf("file after the edit:\n%s\nwant\n%s", got, want)
	}
	tm.Press("ctrl+z")
	tm.WaitFor("│   1200 │   800 │ 400 │")
	if got := save(t, tm, "Budget.md"); got != original {
		t.Fatalf("one undo did not restore the file exactly:\n%s", got)
	}
	tm.Press("ctrl+y")
	tm.WaitFor("│    999 │   800 │ 199 │")
	tm.Press("ctrl+z")
	tm.WaitFor("│   1200 │   800 │ 400 │")

	tm.WaitFor("Cell B2")
	tm.Press("f2")
	tm.WaitFor("B2     │ fx 1200")
	tm.Type("5")
	tm.WaitFor("fx 12005")
	tm.Press("esc")
	tm.WaitFor("B2     │ fx 1200")
	tm.WaitFor("│   1200 │   800 │ 400 │")
	tm.ExpectNoText("12005")

	tm.Press("enter")
	tm.Type("0")
	tm.WaitFor("fx 12000")
	tm.Press("tab")
	tm.WaitFor("Cell C2")
	tm.WaitFor("│  12000 │   800 │ 11200 │")

	x, y := find(t, tm.Screen(), "790")
	tm.DoubleClick(x, y)
	tm.WaitFor("C3     │ fx 790")
	tm.Type("1")
	tm.WaitFor("fx 7901")
	tm.Press("esc")
	tm.Type("5")
	tm.Press("right")
	tm.WaitFor("Cell D3")
	tm.WaitFor("│   1350 │     5 │  1345 │")
	tm.Press("ctrl+z", "ctrl+z")
	tm.WaitFor("│   1200 │   800 │ 400 │")
	tm.WaitFor("Cell B2")
	jump(tm, "D3")

	tm.Type("=B3*2")
	tm.Press("enter")
	tm.WaitFor("│   1350 │   790 │ 2700 │")
	tm.Press("esc")
	tm.WaitFor("=B3*2 → 2700")
	tm.WaitFor("Back to [[Roadmap]].")
	tm.Press("ctrl+z")
	tm.WaitFor("=B3-C3 → 560")
	tm.ExpectNoText("Budget.md ●")
	harness.Quit(t, tm)
}

func TestFormulaEditingCompletesNamesAndPointsAtCells(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{theme: darkTheme, config: autosaveOff})
	th := themeOf(darkTheme)
	tm.Press("ctrl+end")
	tm.WaitFor("Cell D4")
	tm.Type("=su")
	s := tm.WaitFor("SUMIF(range, criterion, [sum_range])")
	tm.SnapshotPNG("autocomplete")
	if !s.Contains("SUM(value1, [value2], ...)") {
		t.Fatalf("the completion popup has no signature hints:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("SUMIF(range")
	tm.WaitFor("D4     │ fx =su")
	tm.Press("backspace")
	tm.Type("u")
	tm.WaitFor("SUMIF(range")
	tm.Press("down", "up", "tab")
	tm.WaitFor("fx =SUM(")
	tm.WaitGone("SUMIF(range")
	tm.WaitFor("SUM(value1, [value2], ...)")
	tm.Press("up")
	tm.WaitFor("fx =SUM(D3")
	tm.Press("shift+up")
	s = tm.WaitFor("fx =SUM(D2:D3")
	tm.SnapshotPNG("point-mode")
	accent := color(th.Accent(0))
	x, y := find(t, s, "D2:D3")
	if token := s.Cell(x, y); token.Fg != accent {
		t.Fatalf("the reference token in the formula bar is drawn in %v, want the accent %v", token.Fg, accent)
	}
	cx, cy := find(t, s, "400")
	editor := color(th.Style(theme.EditorBG).BG)
	pointed := s.Cell(cx, cy)
	if pointed.Bg == editor || pointed.UnderlineColor != accent || s.Cell(cx, cy+1).Bg != pointed.Bg {
		t.Fatalf("the referenced cells are not outlined in the accent colour: %+v", pointed)
	}
	if other := cellOf(t, s, "800"); other.Bg != editor {
		t.Fatalf("a cell outside the reference is highlighted: %+v", other)
	}
	tm.Type(")")
	tm.Press("enter")
	tm.WaitFor("D4     │ fx =SUM(D2:D3)")
	tm.WaitFor("│ 960 │")
	tm.ExpectNoText("Budget.md ●")

	tm.Press("left")
	tm.WaitFor("Cell C4")
	tm.Type("=SUM(")
	s = tm.WaitFor("fx =SUM(")
	x1, y1 := find(t, s, "800")
	tm.Drag(x1, y1, x1, y1+1)
	tm.WaitFor("fx =SUM(C2:C3")
	tm.Type(")")
	tm.Press("tab")
	tm.WaitFor("│  1590 │ 960 │")

	tm.Press("left", "left")
	tm.WaitFor("Cell B4")
	tm.Type("=")
	bx, by := find(t, tm.Screen(), "1200")
	tm.Click(bx, by)
	tm.WaitFor("fx =B2")
	tm.Type("+")
	tm.Click(bx, by+1)
	tm.WaitFor("fx =B2+B3")
	tm.Click(bx+8, by, rig.Shift)
	tm.WaitFor("fx =B2+B2:C3")
	tm.Click(bx, by+1)
	tm.WaitFor("fx =B2+B3")
	tm.Press("enter")
	tm.WaitFor("│   2550 │  1590 │ 960 │")
	want := "# Budget\n\nBack to [[Roadmap]].\n\n" +
		"| Month | Income |       Costs | Net        |\n" +
		"|-------|-------:|------------:|------------|\n" +
		"| Jan   |   1200 |         800 | =B2-C2     |\n" +
		"| Feb   |   1350 |         790 | =B3-C3     |\n" +
		"| Total | =B2+B3 | =SUM(C2:C3) | =SUM(D2:D3)|\n"
	if got := save(t, tm, "Budget.md"); got != want {
		t.Fatalf("file after pointing at cells:\n%s\nwant\n%s", got, want)
	}
	harness.Quit(t, tm)
}

func TestFormulaErrorsAreExplainedAndNeverCrash(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{theme: darkTheme, config: autosaveOff})
	th := themeOf(darkTheme)
	failure := color(th.Style(theme.DiagError).FG)
	tm.Press("ctrl+end")
	tm.Type("=SUM(")
	tm.Press("esc")
	tm.Type("=SUM(D2:D3")
	tm.Press("enter")
	s := tm.WaitFor("#ERR!")
	tm.SnapshotPNG("syntax-error")
	tm.WaitFor("Cell D4")
	if cell := cellOf(t, s, "#ERR!"); cell.Fg != failure {
		t.Fatalf("the failed cell is drawn in %v, want the error colour", cell.Fg)
	}
	_, bar := find(t, s, "fx =SUM(D2:D3")
	line := s.Line(bar)
	if !strings.Contains(line, "Expected") && !strings.Contains(line, "expected") && !strings.Contains(line, "Missing") {
		t.Fatalf("the formula bar does not explain the syntax error: %q", line)
	}
	tm.Press("f2")
	tm.Type(")")
	tm.Press("enter")
	tm.WaitFor("│ 960 │")
	tm.ExpectNoText("#ERR!")

	for formula, shown := range map[string]string{"=1/0": "Division by zero", "=D4": "Circular reference", "=NOPE(1)": "There is no function called NOPE", "=ZZ9": "Invalid cell or range reference"} {
		tm.Press("ctrl+end")
		tm.Type(formula)
		tm.Press("enter")
		tm.Press("ctrl+end")
		s = tm.WaitFor(shown)
		if formula == "=1/0" {
			if cell := cellOf(t, s, "#DIV/0!"); cell.Fg != failure {
				t.Fatalf("#DIV/0! is drawn in %v, want the error colour", cell.Fg)
			}
			x, y := find(t, s, shown)
			if s.Cell(x, y).Fg != failure {
				t.Fatalf("the explanation in the formula bar is not in the error colour")
			}
		}
	}
	tm.Press("ctrl+z", "ctrl+z", "ctrl+z", "ctrl+z", "ctrl+z", "ctrl+z")
	tm.WaitFor("│ 960 │")
	tm.WaitGone("Budget.md ●")
	harness.Quit(t, tm)
}

func TestEditModesMoveTheCaretOrTheSelection(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{})
	tm.Press("right", "f2")
	tm.WaitFor("B2     │ fx 1200")
	tm.Press("left")
	tm.Type("9")
	tm.WaitFor("fx 12090")
	tm.Press("home")
	tm.Type("1")
	tm.WaitFor("fx 112090")
	tm.Press("enter")
	tm.WaitFor("Cell B3")
	tm.WaitFor("│ 112090 │")
	tm.Type("5")
	tm.Press("left")
	tm.WaitFor("Cell A3")
	tm.WaitFor("│      5 │   790 │")
	tm.Type("=B2")
	tm.Press("f2", "left")
	tm.Type("$")
	tm.WaitFor("fx =B$2")
	tm.Press("shift+tab")
	tm.WaitFor("Cell A3")
	s := tm.Screen()
	x, y := find(t, s, "112090")
	tm.Click(x, y)
	tm.Type("=A3")
	tm.WaitFor("fx =A3")
	tm.Click(x+12, y+1)
	tm.WaitFor("Cell C3")
	tm.Press("up", "left")
	tm.WaitFor("B2     │ fx =A3")
	tm.Press("ctrl+z", "ctrl+z", "ctrl+z", "ctrl+z")
	tm.WaitFor("│   1200 │   800 │ 400 │")
	harness.Quit(t, tm)
}

func TestNameBoxJumpsToCellsAndRanges(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{})
	tm.ClickText("A2     │")
	tm.Type("d4")
	tm.Press("enter")
	tm.WaitFor("Cell D4")
	tm.WaitFor("D4     │ fx =SUM(D2:D3)")
	tm.Press("ctrl+g")
	tm.Type("b2:c3")
	tm.Press("enter")
	tm.WaitFor("Range B2:C3")
	tm.WaitFor("SUM 4140")
	tm.Press("ctrl+g")
	tm.Type("ZZ99")
	tm.Press("enter")
	tm.WaitFor("No such cell: ZZ99")
	tm.WaitFor("Range B2:C3")
	tm.Press("ctrl+g")
	tm.Type("A1")
	tm.Press("esc")
	tm.WaitFor("Range B2:C3")
	palette(tm, "go to cell")
	tm.Type("a4")
	tm.Press("enter")
	tm.WaitFor("Cell A4")
	tm.ClickText("Cell A4")
	tm.Type("c2")
	tm.Press("enter")
	tm.WaitFor("Cell C2")
	harness.Quit(t, tm)
}
