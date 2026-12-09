package mdedit_test

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const (
	outlineTop = 4
	treeDoc    = "# Title\n\nintro\n\n## Alpha section\n\ntext\n\n### Alpha child with a very long heading title that will not fit\n\n## Beta `code` **bold**\n\n#### Skipped level\n\nSetext heading\n--------------\n\n```\n# not heading\n```\n\n## 日本語の見出し\n"
)

var treeRows = []string{
	" ⌄ Title",
	"   ⌄ Alpha section",
	"       Alpha child with a…",
	"   ⌄ Beta code bold",
	"       Skipped level",
	"     Setext heading",
	"     日本語の見出し",
}

func (e *editor) outlineWidth() int { return e.x - 6 }

func (e *editor) outlineRows(s *rig.Screen, count int) []string {
	rows := make([]string, count)
	for y := range rows {
		rows[y] = strings.TrimRight(s.Region(0, outlineTop+y, e.outlineWidth(), 1).Line(0), " ")
	}
	return rows
}

func (e *editor) expectOutline(want ...string) *rig.Screen {
	e.t.Helper()
	want = append(want, "")
	got := func(s *rig.Screen) string { return strings.Join(e.outlineRows(s, len(want)), "\n") }
	wanted := strings.Join(want, "\n")
	return e.WaitForFunc(fmt.Sprintf("the outline to read\n%s\nbut it reads\n%s", wanted, got(e.Screen())), func(s *rig.Screen) bool {
		return got(s) == wanted
	})
}

func (e *editor) showOutline() {
	e.t.Helper()
	e.ClickText("Outline")
	e.WaitFor("Filter headings")
}

func (e *editor) expectCurrentHeading(x, row int) {
	e.t.Helper()
	e.ExpectCellBg(x, outlineTop+row, e.bg(theme.CurrentLine))
}

func (e *editor) expectCurrentLineIn(at rig.Pos) {
	e.t.Helper()
	e.ExpectCellBg(at.X+5, at.Y, e.bg(theme.CurrentLine))
}

func TestOutlineShowsTheHeadingTreeInHeadingColoursAndFollowsTheCursor(t *testing.T) {
	t.Parallel()
	for _, themeID := range []string{darkTheme, "trans-light"} {
		e := open(t, treeDoc, harness.Launch{Args: []string{"--theme", themeID}})
		e.showOutline()
		e.expectOutline(treeRows...)
		e.Press("esc")
		e.ExpectCursorAt(e.x, e.y)
		scr := e.Screen()
		for _, c := range []struct{ x, row, level int }{{3, 0, 1}, {5, 1, 2}, {7, 2, 3}, {5, 3, 2}, {7, 4, 4}, {5, 5, 2}, {5, 6, 2}} {
			cell := scr.Cell(c.x, outlineTop+c.row)
			if want := e.fg(theme.HeadingRole(c.level)); cell.Fg != want {
				t.Errorf("%s: outline row %d is drawn in %v, the level %d heading colour is %v", themeID, c.row, cell.Fg, c.level, want)
			}
		}
		if chevron := scr.Cell(1, outlineTop); chevron.Fg != e.fg(theme.TextMuted) {
			t.Errorf("%s: the chevron is drawn in %v, want the muted colour %v", themeID, chevron.Fg, e.fg(theme.TextMuted))
		}
		e.expectCurrentHeading(3, 0)
		e.ExpectCellBg(5, outlineTop+1, e.bg(theme.Sidebar))
		e.goTo(13, 3)
		e.expectCurrentHeading(7, 4)
		e.ExpectCellBg(3, outlineTop, e.bg(theme.Sidebar))
		e.goTo(19, 2)
		e.expectCurrentHeading(5, 5)
		e.Press("ctrl+end")
		e.expectCurrentHeading(5, 6)
		e.discard()
	}
}

func TestOutlineClickJumpsToTheHeadingAndChevronsCollapse(t *testing.T) {
	t.Parallel()
	e := open(t, treeDoc, harness.Launch{})
	e.showOutline()
	e.expectOutline(treeRows...)
	e.Click(8, outlineTop+5)
	e.at(15, 1)
	e.Type("X")
	e.expectRow(14, "XSetext heading")
	e.expectOutline(" ⌄ Title", "   ⌄ Alpha section", "       Alpha child with a…", "   ⌄ Beta code bold", "       Skipped level", "     XSetext heading", "     日本語の見出し")
	e.Press("ctrl+z")
	e.expectOutline(treeRows...)
	e.Click(3, outlineTop+1)
	e.expectOutline(" ⌄ Title", "   › Alpha section", "   ⌄ Beta code bold", "       Skipped level", "     Setext heading", "     日本語の見出し")
	e.at(15, 1)
	e.Click(3, outlineTop+1)
	e.expectOutline(treeRows...)
	e.Click(1, outlineTop)
	e.expectOutline(" › Title")
	e.Click(6, outlineTop)
	e.at(1, 1)
	e.expectOutline(" › Title")
	e.RightClick(6, outlineTop)
	e.WaitFor("Outline: Collapse All")
	e.ClickText("Outline: Expand All")
	e.expectOutline(treeRows...)
	e.RightClick(8, outlineTop+3)
	e.WaitFor("Outline: Expand All")
	e.ClickText("Outline: Collapse All")
	e.expectOutline(" › Title")
	e.palette("Outline: Expand All")
	e.expectOutline(treeRows...)
	e.RightClick(8, outlineTop+6)
	e.clickLast("Go to Heading")
	e.at(22, 1)
	e.RightClick(8, outlineTop+2)
	e.WaitFor("Outline: Expand All")
	e.Press("esc")
	e.WaitGone("Outline: Expand All")
	e.at(22, 1)
	e.discard()
}

func TestOutlineKeyboardNavigationCollapsesExpandsAndJumps(t *testing.T) {
	t.Parallel()
	e := open(t, treeDoc, harness.Launch{})
	e.showOutline()
	e.Press("esc")
	e.goTo(5, 1)
	e.palette("Focus Outline")
	selected := func(x, row int) {
		t.Helper()
		e.ExpectCellBg(x, outlineTop+row, e.bg(theme.SidebarItemSelected))
	}
	selected(5, 1)
	e.Press("down")
	selected(7, 2)
	e.Press("left")
	selected(5, 1)
	e.Press("left")
	e.expectOutline(" ⌄ Title", "   › Alpha section", "   ⌄ Beta code bold", "       Skipped level", "     Setext heading", "     日本語の見出し")
	e.Press("right")
	e.expectOutline(treeRows...)
	e.Press("right")
	selected(7, 2)
	e.Press("ctrl+end")
	selected(5, 6)
	e.Press("ctrl+home")
	selected(3, 0)
	e.Press("pgdown")
	selected(5, 6)
	e.Press("pgup", "down", "down", "down", "enter")
	e.at(11, 1)
	e.Type("Z")
	e.expectRow(10, "Z## Beta `code` **bold**")
	e.Press("ctrl+z")
	e.menu("Go", "Focus Outline")
	selected(5, 3)
	e.Press("up", "up", "up", "left")
	e.expectOutline(" › Title")
	e.Press("esc")
	e.Type("Y")
	e.expectRow(10, "Y## Beta `code` **bold**")
	e.discard()
}

func TestOutlineFiltersAsYouTypeAndEscClearsTheFilter(t *testing.T) {
	t.Parallel()
	e := open(t, treeDoc, harness.Launch{})
	e.showOutline()
	e.Type("be")
	e.expectOutline(" ⌄ Title", "   ⌄ Beta code bold")
	e.ExpectCellFg(3, outlineTop, e.fg(theme.TextMuted))
	e.ExpectCellFg(5, outlineTop+1, e.fg(theme.PickerMatch))
	if cell := e.Screen().Cell(5, outlineTop+1); cell.Underline == rig.UnderlineNone {
		t.Fatalf("the matched letters are not underlined: %+v", cell)
	}
	e.Type("zz")
	e.WaitFor("No headings match")
	e.Press("backspace", "backspace")
	e.expectOutline(" ⌄ Title", "   ⌄ Beta code bold")
	e.Press("enter")
	e.at(11, 1)
	e.palette("Focus Outline")
	e.Press("esc")
	e.expectOutline(treeRows...)
	e.Type("見出")
	e.expectOutline(" ⌄ Title", "     日本語の見出し")
	e.Click(8, outlineTop+1)
	e.at(22, 1)
	e.Paste("ignored? no")
	e.expectRow(21, "ignored? no## 日本語の見出し")
	e.discard()
}

func TestOutlineUpdatesLiveAndExplainsEmptyStates(t *testing.T) {
	t.Parallel()
	e := open(t, "just text\n", harness.Launch{})
	e.ClickText("Outline")
	e.WaitFor("No headings yet")
	e.WaitFor("Start a line with # to")
	e.Press("esc")
	e.Press("f1")
	e.WaitFor("Type a command")
	e.Type("Outline: Collapse All")
	e.WaitFor("No matching commands")
	e.Press("esc")
	e.WaitGone("Command Palette")
	e.Press("ctrl+end")
	e.Type("# First")
	e.expectOutline("   First")
	e.Press("enter")
	e.Type("## Second")
	e.expectOutline(" ⌄ First", "     Second")
	e.Press("home", "delete", "delete", "delete")
	e.expectOutline("   First")
	e.Press("ctrl+z")
	e.expectOutline(" ⌄ First", "     Second")
	e.Press("ctrl+a", "delete")
	e.WaitFor("No headings yet")
	e.Press("ctrl+z")
	e.expectOutline(" ⌄ First", "     Second")
	e.Press("ctrl+s", "ctrl+w")
	e.WaitFor("No document open")
	e.discard()
}

func TestOutlineTogglesFromTheViewMenuAndPalette(t *testing.T) {
	t.Parallel()
	e := open(t, treeDoc, harness.Launch{})
	e.menu("View", "Outline")
	e.WaitFor("Filter headings")
	e.expectOutline(treeRows...)
	e.openMenu("View")
	scr := e.WaitFor("Word Wrap")
	at := scr.FindAll("Outline")
	if line := scr.Line(at[len(at)-1].Y); !strings.Contains(line, "✓") {
		t.Fatalf("the View menu does not tick the visible outline: %q", line)
	}
	e.Press("esc")
	e.palette("View: Outline")
	e.WaitGone("Filter headings")
	e.palette("View: Outline")
	e.WaitFor("Filter headings")
	e.expectOutline(treeRows...)
	e.discard()
}
