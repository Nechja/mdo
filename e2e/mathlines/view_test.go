package mathlines_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func TestGridFollowsTheDocumentAndClosesWhenTheTableGoes(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{config: autosaveOff})
	path := filepath.Join(tm.Dir(), "Budget.md")
	tm.Press("right")
	tm.WaitFor("Cell B2")
	harness.WriteFile(t, path, strings.Replace(budget, "1200", "4321", 1))
	tm.Blur()
	tm.Focus()
	tm.WaitFor("│   4321 │   800 │ 3521 │")
	tm.WaitFor("Cell B2")
	harness.WriteFile(t, path, "Intro line.\n\n"+budget)
	tm.Blur()
	tm.Focus()
	tm.WaitFor("│   1200 │   800 │ 400 │")
	tm.Type("7")
	tm.Press("enter")
	tm.WaitFor("│      7 │   800 │ -793 │")
	if got, want := save(t, tm, "Budget.md"), "Intro line.\n\n"+budgetWith("     7", "=B2-C2     ", "=SUM(D2:D3)"); got != want {
		t.Fatalf("an edit after an outside change landed in the wrong place:\n%s\nwant\n%s", got, want)
	}
	harness.WriteFile(t, path, "# Budget\n\nThe table was deleted.\n")
	tm.Blur()
	tm.Focus()
	tm.WaitFor("missing text you saved here")
	tm.ClickText("Reload from disk")
	tm.WaitFor("The table is gone, back to Write")
	tm.WaitFor("The table was deleted.")
	tm.ExpectNoText("fx")
	tm.Press("alt+a")
	tm.WaitFor("Insert Sheet")
	tm.Press("esc")
	tm.WaitGone("Insert Sheet")
	harness.Quit(t, tm)
}

func TestLeavingTheGridByButtonKeysAndViewSwitch(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{config: autosaveOff})
	tm.Press("down", "right", "right")
	tm.WaitFor("Cell C3")
	tm.ClickText("¶ Write")
	s := tm.WaitFor("Back to [[Roadmap]].")
	if !s.Contains("Ln 8, Col 22") {
		t.Fatalf("Write did not land on the cell that was active in the grid:\n%s", s.Text())
	}
	tm.Press("alt+a")
	tm.WaitFor("Cell C3")
	tm.Type("12")
	tm.WaitFor("fx 12")
	tm.Press("esc")
	tm.WaitFor("C3     │ fx 790")
	tm.Press("esc")
	tm.WaitFor("Back to [[Roadmap]].")
	tm.Press("alt+a")
	tm.WaitFor("Cell C3")
	tm.Press("ctrl+e")
	tm.WaitFor("Back to [[Roadmap]].")
	tm.Press("alt+a")
	tm.WaitFor("Cell C3")
	clickMenu(t, tm, "Mathlines")
	tm.ClickText("Back to Write")
	tm.WaitFor("Back to [[Roadmap]].")
	tm.Press("alt+a")
	tm.WaitFor("Cell C3")
	tm.Type("=1+")
	tm.Press("ctrl+s")
	tm.WaitFor("#ERR!")
	tm.WaitGone("Budget.md ●")
	if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "Budget.md")); !strings.Contains(got, "|   1350 |   =1+ | =B3-C3     |") {
		t.Fatalf("ctrl+s while editing did not commit and save the cell:\n%s", got)
	}
	tm.Press("ctrl+z")
	tm.WaitFor("│   1350 │   790 │ 560 │")
	quitDiscarding(t, tm)
}

func TestColumnWidthsByKeysDragAndDoubleClick(t *testing.T) {
	t.Parallel()
	full := "long words long words long words long words end"
	files := map[string]string{"Wide.md": "| Name | Note |\n| --- | --- |\n| a | " + full + " |\n| b | short |\n"}
	tm := start(t, setup{files: files, args: []string{"Wide.md"}, config: autosaveOff})
	tm.WaitFor("| Name |")
	tm.Press("alt+a")
	s := tm.WaitFor("Cell A1")
	if !s.Contains("long words long words long … │") {
		t.Fatalf("a long cell is not truncated with an ellipsis at the maximum width:\n%s", s.Text())
	}
	tm.Press("down", "right")
	tm.WaitFor("fx " + full)
	tm.Press("alt+w")
	tm.WaitFor(full + " │")
	tm.Press("alt+,", "alt+,")
	tm.WaitFor("long words long words long words long word… │")
	tm.Press("alt+.", "alt+.")
	s = tm.WaitFor(full + " │")
	bx, by := find(t, s, "words end │")
	border := bx + len([]rune("words end "))
	tm.Drag(border, by-2, border-20, by-2)
	s = tm.WaitFor("long words long words long… │")
	ax, _ := find(t, s, "2  a    │")
	edge := ax + len([]rune("2  a    "))
	tm.Drag(edge, by-2, edge+6, by-2)
	tm.WaitFor("2  a          │")
	tm.DoubleClick(edge+6, by-2)
	s = tm.WaitFor("2  a    │")
	bx, _ = find(t, s, "long words long words long… │")
	tm.DoubleClick(bx+len([]rune("long words long words long… ")), by-2)
	tm.WaitFor(full + " │")
	clickMenu(t, tm, "Mathlines")
	tm.ClickText("Column")
	tm.ClickText("Narrow Column")
	tm.WaitFor("long words long words long words long words … │")
	tm.WaitFor("Cell B2")
	tm.ExpectNoText("Wide.md ●")
	harness.Quit(t, tm)
}

func TestTraceHighlightsPrecedentsAndDependents(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{theme: darkTheme, config: autosaveOff})
	th := themeOf(darkTheme)
	editor := color(th.Style(theme.EditorBG).BG)
	tm.Press("down", "right", "right", "right")
	s := tm.WaitFor("D3     │ fx =B3-C3")
	x, y := find(t, s, "1350")
	s = tm.WaitForFunc("precedents highlighted", func(s *rig.Screen) bool { return s.Cell(x, y).Bg != editor })
	tm.SnapshotPNG("trace")
	precedent := s.Cell(x, y)
	if precedent.UnderlineColor != color(th.Accent(1)) {
		t.Fatalf("a precedent is marked with %v, want accent 1", precedent.UnderlineColor)
	}
	dx, dy := find(t, s, "960")
	dependent := s.Cell(dx, dy)
	if dependent.UnderlineColor != color(th.Accent(4)) || dependent.Bg == editor {
		t.Fatalf("the dependent cell is not marked with accent 4: %+v", dependent)
	}
	if other := s.Cell(x, y-1); other.Bg != editor {
		t.Fatalf("an unrelated cell is highlighted: %+v", other)
	}
	tm.Press("alt+p")
	tm.WaitForFunc("highlight cleared", func(s *rig.Screen) bool { return s.Cell(x, y).Bg == editor })
	clickMenu(t, tm, "Mathlines")
	tm.ClickText("Highlight Precedents and Dependents")
	tm.WaitForFunc("highlight restored", func(s *rig.Screen) bool { return s.Cell(x, y).Bg != editor })
	palette(tm, "highlight precedents")
	tm.WaitForFunc("highlight cleared again", func(s *rig.Screen) bool { return s.Cell(x, y).Bg == editor })
	harness.Quit(t, tm)

	tm = openGrid(t, setup{theme: darkTheme, config: autosaveOff + "[plugins.mathlines]\ntrace_references = false\nmax_decimals = 1\nmax_column_width = 5\n"})
	tm.Press("down", "right", "right", "right")
	s = tm.WaitFor("D3     │ fx =B3-C3")
	if x, y := find(t, s, "1350"); s.Cell(x, y).Bg != editor {
		t.Fatalf("trace_references = false still highlights precedents")
	}
	if !s.Contains("Inco…") {
		t.Fatalf("max_column_width is not honoured:\n%s", s.Text())
	}
	tm.Type("=10/4")
	tm.Press("enter")
	tm.WaitFor("│   2.5 │")
	tm.Press("up")
	tm.Type("=10/3")
	tm.Press("enter")
	tm.WaitFor("│   3.3 │")
	quitDiscarding(t, tm)
}

func TestFunctionReferenceInsertsAFunction(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{config: autosaveOff})
	tm.Press("ctrl+end", "f3")
	s := tm.WaitFor("Function Reference")
	if !s.Contains("ABS(number)") || !s.Contains("Absolute value") {
		t.Fatalf("the function reference does not list signatures and summaries:\n%s", s.Text())
	}
	tm.Type("vlook")
	tm.WaitFor("VLOOKUP(key, range, column, [sorted])")
	tm.Press("esc")
	tm.WaitGone("Function Reference")
	tm.WaitFor("D4     │ fx =SUM(D2:D3)")
	clickMenu(t, tm, "Mathlines")
	tm.ClickText("Function Reference…")
	tm.WaitFor("Function Reference")
	tm.Type("average")
	tm.WaitFor("AVERAGE(value, ...)")
	tm.Press("enter")
	tm.WaitFor("fx =AVERAGE(")
	tm.Press("up", "shift+up")
	tm.WaitFor("fx =AVERAGE(D2:D3")
	tm.Type(")+")
	tm.Press("f3")
	tm.WaitFor("Function Reference")
	tm.Type("max")
	tm.Press("enter")
	tm.WaitFor("fx =AVERAGE(D2:D3)+MAX(")
	tm.Type("B2:B3)")
	tm.Press("enter")
	tm.WaitFor("│ 1830 │")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("Mathlines: ")
	s = tm.WaitFor("Mathlines: Fill Down")
	for _, entry := range []string{"Ctrl+D", "Mathlines: Copy Cells", "Ctrl+C", "Mathlines: Edit Cell", "F2"} {
		if !s.Contains(entry) {
			t.Fatalf("the palette does not list %q:\n%s", entry, s.Text())
		}
	}
	tm.Press("esc")
	tm.WaitGone("Command Palette")
	quitDiscarding(t, tm)
}
