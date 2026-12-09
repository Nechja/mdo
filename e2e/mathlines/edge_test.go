package mathlines_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const edgy = "# Edge\n\n| Name | Code | Note |\n|:--|:-:|--:|\n| a \\| b | `x | y` | 日本語 |\n| 🎉 party | 1 | 2 | 3 |\n| short |\n| =LEN(A2) | =B3*2 | =C9 |"

func TestRaggedEscapedAndWideCellsSurviveEditing(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Edge.md": edgy}, args: []string{"Edge.md"}, config: autosaveOff})
	tm.WaitFor("=B3*2 → 2")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	s := tm.WaitFor("A2     │ fx a | b")
	for _, want := range []string{
		"      A     │    B    │   C    │  D  │",
		"1  Name     │  Code   │   Note │     │",
		"2  a | b    │ `x | y` │ 日本語 │     │",
		"3  🎉 party │    1    │      2 │   3 │",
		"4  short    │         │        │     │",
		"5  5        │    2    │  #REF! │     │",
	} {
		if !s.Contains(want) {
			t.Fatalf("the grid does not show %q:\n%s", want, s.Text())
		}
	}
	tm.Press("down", "down", "right", "right")
	tm.WaitFor("Cell C4")
	tm.Type("p|q")
	tm.Press("enter")
	tm.WaitFor("4  short    │         │    p|q │")
	want := "# Edge\n\n" +
		"| Name     |  Code   |   Note |   |\n" +
		"|:---------|:-------:|-------:|---|\n" +
		"| a \\| b   | `x | y` | 日本語 |   |\n" +
		"| 🎉 party |    1    |      2 | 3 |\n" +
		"| short    |         |   p\\|q |   |\n" +
		"| =LEN(A2) |  =B3*2  |    =C9 |   |"
	if got := save(t, tm, "Edge.md"); strings.TrimSuffix(got, "\n") != want {
		t.Fatalf("file after editing a ragged table:\n%s\nwant\n%s", got, want)
	}
	tm.Press("ctrl+z")
	tm.WaitFor("4  short    │         │        │")
	if got := save(t, tm, "Edge.md"); strings.TrimSuffix(got, "\n") != edgy {
		t.Fatalf("undo did not restore the ragged table:\n%q\nwant\n%q", got, edgy)
	}
	tm.WaitFor("Cell C4")
	tm.Press("up", "left")
	tm.WaitFor("B3     │ fx 1")
	tm.Press("up", "f2")
	tm.WaitFor("B2     │ fx `x | y`")
	tm.Press("esc", "esc")
	tm.WaitFor("| a \\| b | `x | y` | 日本語 |")
	harness.Quit(t, tm)
}

func TestLineEndingsAndIndentationArePreserved(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{
		"In.md":   "Text\n\n  | A | B |\n  | - | - |\n  | 1 | =A2+1 |\n\nEnd\n",
		"Crlf.md": "# C\r\n\r\n| A | B |\r\n| - | - |\r\n| 1 | =A2+1 |\r\n",
	}, args: []string{"In.md", "Crlf.md"}, config: autosaveOff})
	tm.WaitFor("# C")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Type("5")
	tm.Press("enter")
	tm.WaitFor("2    5 │   6 │")
	if got, want := save(t, tm, "Crlf.md"), "# C\r\n\r\n| A | B |\r\n| - | - |\r\n| 5 | =A2+1 |\r\n"; got != want {
		t.Fatalf("CRLF file after an edit: %q\nwant %q", got, want)
	}
	tm.ClickText("In.md")
	tm.WaitFor("Text")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Type("7")
	tm.Press("enter")
	tm.WaitFor("2    7 │   8 │")
	if got, want := save(t, tm, "In.md"), "Text\n\n  | A | B |\n  | - | - |\n  | 7 | =A2+1 |\n\nEnd\n"; got != want {
		t.Fatalf("indented table after an edit: %q\nwant %q", got, want)
	}
	harness.Quit(t, tm)
}

const scrollbarThumb = '▐'

func nonASCII(lines []string) string {
	for _, line := range lines {
		for _, r := range line {
			if r > 127 && r != scrollbarThumb {
				return line
			}
		}
	}
	return ""
}

func TestSmallTerminalAsciiIconsAndResizeWhileEditing(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Big.md": bigTable(40, 30)}, args: []string{"Big.md"}, cols: 60, rows: 16, env: []string{"MDO_ICONS=ascii"}})
	tm.WaitFor("# Big")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	s := tm.WaitFor("fx 100")
	if line := nonASCII(s.Lines()[2:]); line != "" {
		t.Fatalf("MDO_ICONS=ascii still draws a non-ASCII glyph: %q", line)
	}
	if !s.Contains("W Write") || !s.Contains("41 rows x 30 columns") || !s.Contains(" 2   100 |  101 |") {
		t.Fatalf("the small ASCII grid is incomplete:\n%s", s.Text())
	}
	tm.Press("end")
	s = tm.WaitFor("Cell AD2")
	if !s.Contains("|  AD") || !s.Contains("  129") || s.Contains("  100 |") {
		t.Fatalf("the grid did not scroll to the last column:\n%s", s.Text())
	}
	tm.Press("home")
	tm.WaitFor(" 2   100 |  101 |")
	x, y := find(t, tm.Screen(), "100 |")
	tm.Wheel(x, y, 2, rig.Shift)
	tm.WaitForFunc("scrolled sideways", func(s *rig.Screen) bool { return !s.Contains(" 2   100 |") && s.Contains("fx 100") })
	tm.Press("ctrl+end")
	tm.WaitFor("Cell AD41")
	tm.Type("=su")
	tm.WaitFor("SUMIF(range, criterion, [sum_range])")
	tm.Resize(44, 10)
	s = tm.WaitFor(" 41 ")
	if !s.Contains("=su") || !s.Contains("AD41") {
		t.Fatalf("the edited cell is not kept in view after shrinking:\n%s", s.Text())
	}
	tm.Resize(110, 30)
	tm.WaitFor("Mathlines")
	tm.WaitFor("SUMIF(range, criterion, [sum_range])")
	tm.Press("tab")
	tm.WaitFor("fx =SUM(")
	tm.Press("up", "shift+up")
	tm.WaitFor("fx =SUM(AD39:AD40")
	tm.Type(")")
	tm.Press("enter")
	tm.WaitFor("7758 |")
	tm.Press("ctrl+z")
	tm.WaitFor("4029 |")
	harness.Quit(t, tm)
}

func TestThemeSwitchWhileTheGridIsOpen(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{theme: lightTheme})
	registry := theme.NewRegistry()
	check := func(th *theme.Theme) {
		t.Helper()
		want := color(th.On(theme.MDTableHeader, theme.EditorBG).FG)
		s := tm.WaitForFunc("header in the colours of "+th.Name, func(s *rig.Screen) bool {
			x, y, ok := s.Find("Month")
			return ok && s.Cell(x, y).Fg == want
		})
		x, y := find(t, s, "2  Jan")
		if got := s.Cell(x+3, y).Bg; got != color(th.Style(theme.Selection).BG) {
			t.Fatalf("%s: the active cell has background %v", th.Name, got)
		}
		if got := cellOf(t, s, "1350").Bg; got != color(th.Style(theme.EditorBG).BG) {
			t.Fatalf("%s: a plain cell has background %v", th.Name, got)
		}
		if got := cellOf(t, s, "│").Fg; got == color(th.Style(theme.EditorBG).BG) {
			t.Fatalf("%s: separators are invisible", th.Name)
		}
	}
	current := themeOf(lightTheme)
	check(current)
	tm.SnapshotPNG("light")
	for i := 0; i < 3; i++ {
		current = registry.Next(current.ID)
		tm.Press("f8")
		check(current)
	}
	tm.Type("=B2")
	tm.WaitFor("fx =B2")
	current = registry.Next(current.ID)
	tm.Press("f8")
	tm.WaitFor("fx =B2")
	tm.Press("esc")
	tm.WaitFor("fx Jan")
	check(current)
	harness.Quit(t, tm)
}

func TestShiftEnterMovesUpOnModernKeyboards(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{kitty: true})
	tm.Press("down", "down")
	tm.WaitFor("Cell A4")
	tm.Press("shift+enter")
	tm.WaitFor("Cell A3")
	tm.Type("March")
	tm.Press("shift+enter")
	tm.WaitFor("Cell A2")
	tm.WaitFor("3  March │")
	tm.Press("shift+tab")
	tm.WaitFor("Cell A2")
	tm.Press("tab", "shift+tab")
	tm.WaitFor("Cell A2")
	tm.Press("ctrl+z")
	tm.WaitFor("3  Feb   │")
	harness.Quit(t, tm)
}
