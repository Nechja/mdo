package e2e

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
)

const pluginBudgetTableLine = "7"

func pluginGrid(t testing.TB, l launch) *rig.Term {
	t.Helper()
	l.args = []string{".", "projects/Budget.md"}
	if l.cols == 0 {
		l.cols = 150
	}
	tm := startPlugin(t, l)
	tm.WaitFor("# Budget")
	pluginEvents(tm)
	pluginOpenGrid(tm)
	return tm
}

func pluginOpenGrid(tm *rig.Term) {
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type(pluginBudgetTableLine)
	tm.Press("enter")
	tm.WaitFor("Ln 7, Col 1")
	tm.Press("f7")
	tm.WaitFor("Cell A2")
}

func TestPluginGridViewEditsTheTableThroughTheDocument(t *testing.T) {
	t.Parallel()
	tm := startPlugin(t, launch{args: []string{".", "projects/Budget.md"}, cols: 150})
	tm.WaitFor("# Budget")
	budget := filepath.Join(tm.Dir(), "projects", "Budget.md")
	original := readFile(t, budget)
	pluginEvents(tm)
	tm.Press("f7")
	tm.WaitFor("Test Grid: this view is not available here")
	pluginClickMenu(t, tm, "View")
	tm.WaitFor("Open As")
	tm.ClickText("Open As")
	disabled := chromeColor(pluginTheme().Style(theme.MenuItemDisabled).FG)
	tm.ExpectStyleAt("Test Grid", func(c rig.Cell) bool { return c.Fg == disabled })
	tm.Press("esc", "esc")
	tm.WaitGone("Open As")

	pluginOpenGrid(tm)
	s := tm.WaitFor("A2 │ Jan")
	tm.SnapshotPNG("grid")
	tm.WaitFor("4 rows × 4 columns")
	tm.WaitFor("grid opened at A2")
	if menus := s.Line(0); !strings.Contains(menus, " Go   Preferences   Test   Panic   Grid   Help") {
		t.Fatalf("the view's menu is not in the menu bar before Help: %q", menus)
	}
	if s.Contains("Back to [[Roadmap]]") {
		t.Fatalf("the Write editor is still drawn under the view:\n%s", s.Text())
	}
	sheet := icons.New(icons.KindUnicode).Glyph(icons.Sheet)
	if !strings.Contains(s.Line(1), sheet+" Budget.md") {
		t.Fatalf("the tab does not show the view's icon %q: %q", sheet, s.Line(1))
	}
	tm.Press("right")
	tm.WaitFor("Cell B2")
	s = tm.WaitFor("B2 │ 1200")
	selection := chromeColor(pluginTheme().Style(theme.Selection).BG)
	cells := s.FindAll("1200")
	if len(cells) != 2 || s.Cell(cells[1].X, cells[1].Y).Bg != selection {
		t.Fatalf("the selected cell is not highlighted with the selection colour:\n%s", s.Text())
	}
	tm.Type("999")
	tm.WaitFor("B2 │ 999")
	tm.Press("enter")
	tm.WaitFor("Cell B3")
	tm.WaitFor("Budget.md ●")
	tm.Press("up")
	tm.WaitFor("B2 │ 999")

	pluginClickMenu(t, tm, "View")
	tm.WaitFor("Open As")
	tm.ClickText("Open As")
	tm.WaitFor("Write")
	radio := icons.New(icons.KindUnicode).Glyph(icons.Radio)
	s = tm.WaitForFunc("Open As to list Write and Test Grid", func(s *rig.Screen) bool {
		return len(s.FindAll("Test Grid")) > 0 && len(s.FindAll("  Write")) > 0
	})
	tm.SnapshotPNG("open-as")
	if !s.Contains(radio+" Test Grid") || s.Contains(radio+" Write") {
		t.Fatalf("Open As does not mark the active view:\n%s", s.Text())
	}
	tm.Press("esc", "esc")
	tm.WaitGone("Open As")

	tm.Press("ctrl+s")
	tm.WaitFor("Saved Budget.md")
	edited := "# Budget\n\nBack to [[Roadmap]].\n\n| Month | Income | Costs | Net         |\n| ----- | -----: | ----: | ----------- |\n| Jan   |    999 |   800 | =B2-C2      |\n| Feb   |   1350 |   790 | =B3-C3      |\n| Total |        |       | =SUM(D2:D3) |\n"
	if got := readFile(t, budget); got != edited {
		t.Fatalf("file after the grid edit:\n%s\nwant\n%s", got, edited)
	}

	tm.Press("esc")
	tm.WaitFor("Back to [[Roadmap]].")
	tm.WaitFor("grid closed at B2")
	s = tm.WaitFor("|    999 |")
	if strings.Contains(s.Line(0), " Grid ") || s.Contains("Cell B2") {
		t.Fatalf("the view's menu or status segment outlived the view:\n%s", s.Text())
	}
	tm.Press("ctrl+z")
	tm.WaitFor("|   1200 |")
	tm.ExpectNoText("|    999 |")
	tm.WaitFor("Budget.md ●")
	tm.Press("ctrl+s")
	tm.WaitFor("Budget.md ×")
	if got := readFile(t, budget); got != original {
		t.Fatalf("one undo did not restore the table exactly:\n%s", got)
	}
	quit(t, tm)
}

func TestPluginGridViewIsListedOnTheWelcomeTab(t *testing.T) {
	t.Parallel()
	tm := startPlugin(t, launch{})
	s := tm.WaitFor("Test Grid")
	_, write := pluginFind(t, s, "Notes, letters and reports")
	_, grid := pluginFind(t, s, "Grid view of the table under the cursor")
	if grid <= write {
		t.Fatalf("the view is not listed under Write on the welcome tab:\n%s", s.Text())
	}
	quit(t, tm)
}

func TestPluginGridViewRoutesKeysMousePasteAndMenus(t *testing.T) {
	t.Parallel()
	tm := pluginGrid(t, launch{})
	tm.Press("f6", "f5")
	tm.WaitFor("global 1 editor 0")
	tm.Type("q")
	tm.WaitFor("A2 │ q")
	tm.Press("esc")
	tm.WaitFor("A2 │ Jan")
	tm.Press("ctrl+z", "ctrl+a", "ctrl+x")
	tm.WaitFor("Budget.md ×")

	tm.Paste("Pasted")
	tm.WaitFor("A2 │ Pasted")
	tm.WaitFor("Budget.md ●")
	tm.Press("f4")
	tm.WaitFor("A2 │ Jan")

	s := tm.Screen()
	x, y := pluginFind(t, s, "Feb")
	tm.Click(x+1, y)
	tm.WaitFor("Cell A3")
	x, y = pluginFind(t, s, "790")
	tm.Click(x, y)
	tm.WaitFor("C3 │ 790")
	tm.Wheel(x, y, 1)
	tm.WaitFor("Cell C4")
	tm.Wheel(x, y, -1)
	tm.WaitFor("Cell C3")
	tm.ClickText("Cell C3")
	tm.WaitFor("Cell A1")
	tm.WaitFor("A1 │ Month")

	pluginClickMenu(t, tm, "Grid")
	s = tm.WaitFor("Insert Row Below")
	tm.SnapshotPNG("grid-menu")
	_, back := pluginFind(t, s, "Back to Write")
	if !strings.Contains(s.Line(back), "Ctrl+E") {
		t.Fatalf("the view menu's command item has no shortcut: %q", s.Line(back))
	}
	tm.ClickText("Insert Row Below")
	tm.WaitFor("5 rows × 4 columns")
	tm.WaitFor("Cell A2")
	tm.Press("down", "delete")
	tm.WaitFor("Cell A3")
	pluginClickMenu(t, tm, "Grid")
	tm.WaitFor("Clear Cell")
	tm.Press("esc")
	tm.WaitGone("Clear Cell")

	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("zz")
	tm.Press("esc")
	tm.WaitGone("Command Palette")
	tm.Press("right")
	tm.WaitFor("Cell B3")

	tm.Press("ctrl+e")
	tm.WaitFor("Back to [[Roadmap]].")
	tm.WaitFor("grid closed at B3")
	tm.Type("W")
	tm.WaitFor("Ln 7, Col 2")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Budget.md")
	want := "# Budget\n\nBack to [[Roadmap]].\n\n| Month | Income | Costs | Net         |\n| ----- | -----: | ----: | ----------- |\nW|       |        |       |             |\n|       |   1200 |   800 | =B2-C2      |\n| Feb   |   1350 |   790 | =B3-C3      |\n| Total |        |       | =SUM(D2:D3) |\n"
	if got := readFile(t, filepath.Join(tm.Dir(), "projects", "Budget.md")); got != want {
		t.Fatalf("file after grid menu actions:\n%s\nwant\n%s", got, want)
	}
	quit(t, tm)
}

func TestPluginGridViewFollowsTheBufferAndTabs(t *testing.T) {
	t.Parallel()
	tm := pluginGrid(t, launch{})
	budget := filepath.Join(tm.Dir(), "projects", "Budget.md")
	original := readFile(t, budget)

	pluginRun(tm, "testplugin.open-roadmap")
	s := tm.WaitFor("# Roadmap")
	if strings.Contains(s.Line(0), " Grid ") || s.Contains("Cell A2") {
		t.Fatalf("the view's chrome leaked into another tab:\n%s", s.Text())
	}
	tm.Press("alt+1")
	tm.WaitFor("A2 │ Jan")
	tm.Press("right")
	tm.WaitFor("Cell B2")
	pluginRun(tm, "testplugin.view-state")
	tm.WaitFor(`active view "testplugin.grid" of 2 registered`)

	writeFile(t, budget, strings.Replace(original, "1200", "4321", 1))
	tm.Blur()
	tm.Focus()
	tm.WaitFor("B2 │ 4321")

	writeFile(t, budget, "# Budget\n\nThe table was deleted.\n")
	tm.Blur()
	tm.Focus()
	tm.WaitFor("The table is gone, back to Write")
	tm.WaitFor("The table was deleted.")
	tm.WaitFor("grid closed at B2")
	pluginRun(tm, "testplugin.view-state")
	tm.WaitFor(`active view "" of 2 registered`)

	writeFile(t, budget, original)
	tm.Blur()
	tm.Focus()
	tm.WaitFor("| Month | Income |")
	pluginRun(tm, "testplugin.clear-events")
	pluginOpenGrid(tm)
	tm.Press("ctrl+w")
	tm.WaitFor("grid closed at A2")
	tm.WaitFor("closed Budget.md")
	tm.WaitFor("# Roadmap")
	quit(t, tm)
}
