package mathlines_test

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func cellOf(t testing.TB, s *rig.Screen, text string) rig.Cell {
	t.Helper()
	x, y := find(t, s, text)
	return s.Cell(x, y)
}

func bigTable(rows, columns int) string {
	var b strings.Builder
	b.WriteString("# Big\n\n|")
	for c := 0; c < columns; c++ {
		fmt.Fprintf(&b, " H%d |", c+1)
	}
	b.WriteString("\n|")
	for c := 0; c < columns; c++ {
		b.WriteString(" --- |")
	}
	for r := 1; r <= rows; r++ {
		b.WriteString("\n|")
		for c := 0; c < columns; c++ {
			if c == columns-1 {
				fmt.Fprintf(&b, " =A%d+%d |", r+1, c)
				continue
			}
			fmt.Fprintf(&b, " %d |", r*100+c)
		}
	}
	b.WriteString("\n")
	return b.String()
}

func TestGridRendersTheSheetWithThemeRoles(t *testing.T) {
	t.Parallel()
	for _, id := range []string{darkTheme, lightTheme} {
		tm := openGrid(t, setup{theme: id})
		s := tm.WaitFor("960")
		tm.SnapshotPNG("grid-" + id)
		th := themeOf(id)
		for _, want := range []string{"A   │   B    │   C   │  D  │", "1  Month │ Income │ Costs │ Net │", "2  Jan   │   1200 │   800 │ 400 │", "4  Total │        │       │ 960 │"} {
			if !s.Contains(want) {
				t.Fatalf("%s: the grid does not show %q:\n%s", id, want, s.Text())
			}
		}
		if !s.Contains("A2     │ fx Jan") || !s.Contains("¶ Write") || !s.Contains("  Table 1") {
			t.Fatalf("%s: the formula bar, back button or sheet tab is missing:\n%s", id, s.Text())
		}
		header := cellOf(t, s, "Month")
		if header.Fg != color(th.On(theme.MDTableHeader, theme.EditorBG).FG) || !header.Bold || header.Bg != color(th.Style(theme.CurrentLine).BG) {
			t.Fatalf("%s: the header row is not styled as a header: %+v", id, header)
		}
		x, y := find(t, s, "2  Jan")
		active := s.Cell(x+3, y)
		if active.Bg != color(th.Style(theme.Selection).BG) {
			t.Fatalf("%s: the active cell has background %v, want the selection colour", id, active.Bg)
		}
		plain, formula := cellOf(t, s, "1200"), cellOf(t, s, "400")
		if plain.Italic || !formula.Italic || plain.Fg == formula.Fg {
			t.Fatalf("%s: formula cells are not marked apart from plain ones: %+v vs %+v", id, plain, formula)
		}
		if plain.Fg != color(th.On(theme.Text, theme.EditorBG).FG) {
			t.Fatalf("%s: a plain cell is drawn in %v", id, plain.Fg)
		}
		if row := s.Cell(x, y); !row.Bold || row.Fg != color(th.On(theme.LineNumberActive, theme.EditorBG).FG) {
			t.Fatalf("%s: the active row number is not emphasised: %+v", id, row)
		}
		x, y = find(t, s, "3  Feb")
		if row := s.Cell(x, y); row.Bold || row.Fg != color(th.On(theme.LineNumber, theme.EditorBG).FG) {
			t.Fatalf("%s: an inactive row number is emphasised: %+v", id, row)
		}
		harness.Quit(t, tm)
	}
}

func TestGridNavigationKeys(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Big.md": bigTable(60, 8)}, args: []string{"Big.md"}})
	tm.WaitFor("# Big")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	steps := []struct{ key, cell string }{
		{"right", "B2"}, {"down", "B3"}, {"left", "A3"}, {"up", "A2"},
		{"tab", "B2"}, {"shift+tab", "A2"}, {"end", "H2"}, {"home", "A2"},
		{"ctrl+end", "H61"}, {"ctrl+home", "A1"}, {"ctrl+down", "A61"}, {"ctrl+right", "H61"},
		{"ctrl+up", "H1"}, {"ctrl+left", "A1"}, {"pgdown", "A29"}, {"pgdown", "A57"}, {"pgup", "A29"},
		{"up", "A28"},
	}
	for _, step := range steps {
		tm.Press(step.key)
		tm.WaitFor("Cell " + step.cell + " ")
	}
	s := tm.Screen()
	if !s.Contains(" 1  H1") || !s.Contains("28  2700") {
		t.Fatalf("the header row is not frozen above the scrolled rows:\n%s", s.Text())
	}
	tm.Press("shift+right", "shift+down")
	tm.WaitFor("Range A28:B29")
	tm.WaitFor("SUM 11002  AVERAGE 2750.5  COUNT 4")
	tm.Press("left")
	tm.WaitFor("Cell A29 ")
	tm.ExpectNoText("SUM")
	harness.Quit(t, tm)
}

func TestGridMouseSelectsCellsRangesColumnsAndRows(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{theme: darkTheme})
	s := tm.WaitFor("960")
	th := themeOf(darkTheme)
	x1, y1 := find(t, s, "1200")
	x2, y2 := find(t, s, "790")
	tm.Click(x1, y1)
	tm.WaitFor("Cell B2")
	tm.WaitFor("B2     │ fx 1200")
	tm.Drag(x1+2, y1, x2, y2)
	s = tm.WaitFor("Range B2:C3")
	tm.WaitFor("SUM 4140  AVERAGE 1035  COUNT 4")
	tm.SnapshotPNG("range")
	selection := color(th.Style(theme.Selection).BG)
	editor := color(th.Style(theme.EditorBG).BG)
	ranged := s.Cell(x2, y1).Bg
	if s.Cell(x2, y2).Bg != selection {
		t.Fatalf("the active corner of the range is not drawn in the selection colour")
	}
	if ranged == selection || ranged == editor {
		t.Fatalf("a cell inside the range has background %v, want a tint between editor and selection", ranged)
	}
	tm.Click(x1+3, y1)
	tm.WaitFor("Cell B2")
	tm.Click(x2+8, y2+1, rig.Shift)
	tm.WaitFor("Range B2:D4")
	tm.WaitFor("SUM 6060  AVERAGE 865.71  COUNT 7")

	lx, ly := find(t, s, "   C   ")
	tm.Click(lx+3, ly)
	tm.WaitFor("Range C1:C4")
	tm.WaitFor("SUM 1590  AVERAGE 795  COUNT 3")
	tm.Click(lx+10, ly, rig.Shift)
	tm.WaitFor("Range C1:D4")
	rx, ry := find(t, s, "3  Feb")
	tm.Click(rx, ry)
	tm.WaitFor("Range A3:D3")
	tm.Drag(rx, ry, rx, ry+1)
	tm.WaitFor("Range A3:D4")
	tm.Click(rx, ly)
	tm.WaitFor("Range A1:D4")
	tm.Click(x1+1, y1)
	tm.WaitFor("Cell B2")
	harness.Quit(t, tm)
}

func TestGridScrollsBigSheetsWithTheWheelAndStaysResponsive(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Big.md": bigTable(500, 30)}, args: []string{"Big.md"}})
	tm.WaitFor("# Big")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	s := tm.WaitFor("Cell A2")
	tm.WaitFor("501 rows × 30 columns")
	x, y := find(t, s, "100")
	tm.Wheel(x, y, 4)
	s = tm.WaitFor("  42   4100")
	if !s.Contains("   1  H1") || s.Contains("  13   1200") {
		t.Fatalf("the wheel did not scroll three rows per notch under a frozen header:\n%s", s.Text())
	}
	tm.Wheel(x, y, -4)
	tm.WaitFor("   2    100")
	tm.WheelH(x, y, 3)
	s = tm.WaitFor("   1  H4")
	if s.Contains("H1 ") {
		t.Fatalf("horizontal wheel did not scroll the columns:\n%s", s.Text())
	}
	tm.Wheel(x, y, -3, rig.Shift)
	tm.WaitFor("   1  H1")
	tm.Press("ctrl+end")
	tm.WaitFor("Cell AD501")
	s = tm.WaitFor(" 501 ")
	tm.SnapshotPNG("big-end")
	if !s.Contains(" AD ") || !s.Contains("50029") {
		t.Fatalf("the last cell is not visible after ctrl+end:\n%s", s.Text())
	}
	tm.Type("7")
	tm.Press("enter")
	tm.WaitFor("AD501  │ fx 7")
	tm.Press("ctrl+z")
	tm.WaitFor("AD501  │ fx =A501+29")
	tm.Press("ctrl+home")
	tm.WaitFor("   2    100")
	harness.Quit(t, tm)
}
