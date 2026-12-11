package mdedit_test

import (
	"slices"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestTableTabWalksCellsSelectingContentAndAddsARowAtTheEnd(t *testing.T) {
	t.Parallel()
	e := open(t, "| a | b |\n|---|:-:|\n| 1 | 2 |", harness.Launch{})
	e.Press("right", "right", "tab")
	e.expectRows("| a   |  b  |", "| --- | :-: |", "| 1   |  2  |")
	e.selected("1")
	e.at(1, 11)
	e.Type("long")
	e.expectRow(0, "| a   |  long  |")
	e.Press("tab")
	e.expectRows("| a   | long |", "| --- | :--: |", "| 1   |  2   |")
	e.at(3, 4)
	e.selected("1")
	e.Press("tab")
	e.at(3, 11)
	e.Press("tab")
	e.expectRows("| a   | long |", "| --- | :--: |", "| 1   |  2   |", "|     |      |")
	e.at(4, 3)
	e.Type("q")
	e.Press("shift+tab")
	e.at(3, 11)
	e.selected("1")
	e.Press("shift+tab", "shift+tab")
	e.at(1, 13)
	e.selected("4")
	e.Press("shift+tab")
	e.at(1, 4)
	e.Press("shift+tab")
	e.at(1, 4)
	e.expectSaved("| a   | long |\n| --- | :--: |\n| 1   |  2   |\n| q   |      |")
	e.Press("ctrl+z")
	e.expectRow(3, "| q    |      |")
	e.Press("ctrl+z")
	e.expectRow(3, "|     |      |")
	e.Press("ctrl+z")
	e.expectRows("| a   | long |", "| --- | :--: |", "| 1   |  2   |", "")
	e.discard()
}

func TestTableEnterMovesDownTheColumnAndLeavesFromAnEmptyLastRow(t *testing.T) {
	t.Parallel()
	e := open(t, "| a | b |\n|--|--|\n| x | 1 |\n| y | 2 |\n\nafter\n", harness.Launch{})
	e.goTo(1, 8)
	e.Press("enter")
	e.expectRows("| a   | b   |", "| --- | --- |", "| x   | 1   |", "| y   | 2   |", "", "after")
	e.at(3, 10)
	e.selected("1")
	e.Press("enter")
	e.at(4, 10)
	e.Press("enter")
	e.expectRows("| a   | b   |", "| --- | --- |", "| x   | 1   |", "| y   | 2   |", "|     |     |", "", "after")
	e.at(5, 9)
	e.Press("enter")
	e.expectRows("| a   | b   |", "| --- | --- |", "| x   | 1   |", "| y   | 2   |", "", "", "", "after")
	e.at(6, 1)
	e.Type("free")
	e.expectRow(5, "free")
	e.Press("ctrl+z", "ctrl+z")
	e.expectRows("| a   | b   |", "| --- | --- |", "| x   | 1   |", "| y   | 2   |", "|     |     |", "", "after")
	e.Press("ctrl+z")
	e.expectRows("| a   | b   |", "| --- | --- |", "| x   | 1   |", "| y   | 2   |", "", "after")
	e.goTo(2, 4)
	e.Press("enter")
	e.at(3, 4)
	e.selected("1")
	e.goTo(3, 1)
	e.Press("enter")
	e.expectRows("| a   | b   |", "| --- | --- |", "", "| x   | 1   |")
	e.discard()
}

func TestTableFormatsWhenTheCursorLeavesAnEditedCell(t *testing.T) {
	t.Parallel()
	e := open(t, "text\n\n| 名前 | `a|b` | c\\|d |\n|--|--:|--|\n| x | 1 | 2 |\n| y | 10 | 3 |", harness.Launch{})
	e.goTo(5, 11)
	e.Type("00")
	e.expectRow(4, "| x | 1 | 002 |")
	e.Press("left")
	e.expectRow(3, "|--|--:|--|")
	e.Press("down")
	e.expectRows("text", "", "| 名前 | `a|b` | c\\|d |", "| ---- | ----: | ---- |", "| x    |     1 | 002  |", "| y    |    10 | 3    |")
	e.Press("ctrl+z")
	e.expectRows("text", "", "| 名前 | `a|b` | c\\|d |", "|--|--:|--|", "| x | 1 | 002 |", "| y | 10 | 3 |")
	e.Press("ctrl+home")
	e.at(1, 1)
	e.expectRow(3, "|--|--:|--|")
	e.Press("ctrl+y")
	e.expectRow(3, "| ---- | ----: | ---- |")
	e.expectSaved("text\n\n| 名前 | `a|b` | c\\|d |\n| ---- | ----: | ---- |\n| x    |     1 | 002  |\n| y    |    10 | 3    |")
	e.quit()
}

func TestTableFormatsWhenAClickLeavesTheCellButNotWhileTypingByHand(t *testing.T) {
	t.Parallel()
	e := open(t, "intro\n\n", harness.Launch{})
	e.Press("ctrl+end")
	e.Type("| a | b |")
	e.Press("enter")
	e.Type("|-|-|")
	e.Press("enter")
	e.expectRows("intro", "", "| a   | b   |", "| --- | --- |", "|     |     |")
	e.Type("wide cell")
	e.expectRow(4, "| wide cell    |     |")
	e.Click(e.x+2, e.y)
	e.expectRows("intro", "", "| a         | b   |", "| --------- | --- |", "| wide cell |     |")
	e.at(1, 3)
	e.expectSaved("intro\n\n| a         | b   |\n| --------- | --- |\n| wide cell |     |\n")
	e.quit()
}

func TestTableKeepsCRLFAndQuotedTables(t *testing.T) {
	t.Parallel()
	e := open(t, "> | a | b |\r\n> |--|--|\r\n> | 1 | 2 |\r\n", harness.Launch{})
	e.goTo(3, 5)
	e.Press("tab")
	e.expectRows("> | a   | b   |", "> | --- | --- |", "> | 1   | 2   |")
	e.Press("tab")
	e.expectRow(3, "> |     |     |")
	e.Type("z")
	e.expectSaved("> | a   | b   |\r\n> | --- | --- |\r\n> | 1   | 2   |\r\n> | z    |     |\r\n")
	e.quit()
}

func TestTableKeysStayPlainInsideCodeBlocks(t *testing.T) {
	t.Parallel()
	e := open(t, "```\n| a | b |\n|--|--|\n| 1 | 2 |\n```\n", harness.Launch{})
	e.goTo(4, 4)
	e.Press("enter")
	e.expectRows("```", "| a | b |", "|--|--|", "| 1", " | 2 |", "```")
	e.Press("tab")
	e.expectRow(4, "     | 2 |")
	e.discard()
}

const fruit = "| name | qty |\n| ---- | --- |\n| pear | 10  |\n| fig  | 2   |\n| kiwi | 30  |\n"

func TestTableRowCommandsFromMenuPaletteAndUndo(t *testing.T) {
	t.Parallel()
	e := open(t, fruit, harness.Launch{})
	e.goTo(4, 4)
	e.menu("Format", "Table", "Insert Row Above")
	e.expectRows("| name | qty |", "| ---- | --- |", "| pear | 10  |", "|      |     |", "| fig  | 2   |", "| kiwi | 30  |")
	e.at(4, 3)
	e.Press("ctrl+z")
	e.expectRows("| name | qty |", "| ---- | --- |", "| pear | 10  |", "| fig  | 2   |", "| kiwi | 30  |")
	e.at(4, 4)
	e.palette("Insert Row Below")
	e.expectRows("| name | qty |", "| ---- | --- |", "| pear | 10  |", "| fig  | 2   |", "|      |     |", "| kiwi | 30  |")
	e.at(5, 3)
	e.palette("Delete Row")
	e.expectRows("| name | qty |", "| ---- | --- |", "| pear | 10  |", "| fig  | 2   |", "| kiwi | 30  |")
	e.at(5, 3)
	e.menu("Format", "Table", "Move Row Up")
	e.expectRows("| name | qty |", "| ---- | --- |", "| pear | 10  |", "| kiwi | 30  |", "| fig  | 2   |")
	e.at(4, 7)
	e.palette("Move Row Up")
	e.expectRows("| name | qty |", "| ---- | --- |", "| kiwi | 30  |", "| pear | 10  |", "| fig  | 2   |")
	e.at(3, 7)
	e.palette("Move Row Up")
	e.WaitFor("Move Row Up is not possible here")
	e.palette("Move Row Down")
	e.expectRows("| name | qty |", "| ---- | --- |", "| pear | 10  |", "| kiwi | 30  |", "| fig  | 2   |")
	e.Press("ctrl+z", "ctrl+z", "ctrl+z")
	e.expectRows("| name | qty |", "| ---- | --- |", "| pear | 10  |", "| fig  | 2   |", "| kiwi | 30  |")
	e.goTo(1, 4)
	e.palette("Delete Row")
	e.WaitFor("Delete Row is not possible here")
	e.expectSaved(fruit)
	e.quit()
}

func TestTableColumnCommandsAlignmentAndSorting(t *testing.T) {
	t.Parallel()
	e := open(t, fruit, harness.Launch{})
	e.goTo(4, 4)
	e.menu("Format", "Table", "Insert Column Right")
	e.expectRows("| name |     | qty |", "| ---- | --- | --- |", "| pear |     | 10  |", "| fig  |     | 2   |", "| kiwi |     | 30  |")
	e.at(4, 10)
	e.Type("x")
	e.palette("Insert Column Left")
	e.expectRows("| name |     |     | qty |", "| ---- | --- | --- | --- |", "| pear |     |     | 10  |", "| fig  |     | x   | 2   |", "| kiwi |     |     | 30  |")
	e.at(4, 10)
	e.palette("Delete Column")
	e.expectRows("| name |     | qty |", "| ---- | --- | --- |", "| pear |     | 10  |", "| fig  | x   | 2   |", "| kiwi |     | 30  |")
	e.palette("Delete Column")
	e.expectRows("| name | qty |", "| ---- | --- |", "| pear | 10  |", "| fig  | 2   |", "| kiwi | 30  |")
	e.at(4, 10)
	e.palette("Move Column Left")
	e.expectRows("| qty | name |", "| --- | ---- |", "| 10  | pear |", "| 2   | fig  |", "| 30  | kiwi |")
	e.at(4, 4)
	e.palette("Move Column Left")
	e.WaitFor("Move Column Left is not possible here")
	e.menu("Format", "Table", "Align Column Right")
	e.expectRows("| qty | name |", "| --: | ---- |", "|  10 | pear |", "|   2 | fig  |", "|  30 | kiwi |")
	e.at(4, 6)
	e.palette("Align Column Center")
	e.expectRows("| qty | name |", "| :-: | ---- |", "| 10  | pear |", "|  2  | fig  |", "| 30  | kiwi |")
	e.palette("Align Column Left")
	e.expectRow(1, "| :-- | ---- |")
	e.palette("Align Column Left")
	e.expectRow(1, "| --- | ---- |")
	e.menu("Format", "Table", "Sort Rows by Column (Ascending)")
	e.expectRows("| qty | name |", "| --- | ---- |", "| 2   | fig  |", "| 10  | pear |", "| 30  | kiwi |")
	e.at(3, 4)
	e.palette("Sort Rows by Column (Descending)")
	e.expectRows("| qty | name |", "| --- | ---- |", "| 30  | kiwi |", "| 10  | pear |", "| 2   | fig  |")
	e.at(5, 4)
	e.Press("ctrl+z")
	e.expectRows("| qty | name |", "| --- | ---- |", "| 2   | fig  |", "| 10  | pear |", "| 30  | kiwi |")
	e.palette("Move Column Right")
	e.expectSaved("| name | qty |\n| ---- | --- |\n| fig  | 2   |\n| pear | 10  |\n| kiwi | 30  |\n")
	e.quit()
}

func TestTableContextMenuAndFormatCommandOnAMessyTable(t *testing.T) {
	t.Parallel()
	e := open(t, "|a|b|c\n|-|-\n|1|2|3|4\nplain\n", harness.Launch{})
	e.Click(e.x+1, e.y+2)
	e.at(3, 2)
	e.contextMenu(1, 2, "Table", "Format Table")
	e.expectRows("| a   | b   | c   |     |", "| --- | --- | --- | --- |", "| 1   | 2   | 3   | 4   |", "plain")
	e.Press("ctrl+z")
	e.expectRows("|a|b|c", "|-|-", "|1|2|3|4", "plain")
	e.goTo(4, 2)
	e.contextMenu(1, 3)
	if e.Screen().Contains("Table") {
		t.Fatal("the context menu offers table commands outside a table")
	}
	e.Press("esc")
	e.Press("f1")
	e.WaitFor("Type a command")
	e.Type("Format Table")
	e.WaitFor("No matching commands")
	e.Press("esc")
	e.WaitGone("Command Palette")
	e.expectRows("|a|b|c", "|-|-", "|1|2|3|4", "plain")
	e.discard()
}

func pipeColumns(row string) []int {
	var cols []int
	for i, r := range []rune(row) {
		if r == '|' {
			cols = append(cols, i)
		}
	}
	return cols
}

func TestTableFormatLinesUpCellsWithSoftHyphens(t *testing.T) {
	t.Parallel()
	e := open(t, "|a|b|\n|-|-|\n|co\u00adop|x|\n|plain|z|\n", harness.Launch{})
	e.Click(e.x+1, e.y+2)
	e.at(3, 2)
	e.contextMenu(1, 2, "Table", "Format Table")
	e.WaitForFunc("the formatted table to line up on screen", func(s *rig.Screen) bool {
		rows := e.rowsOf(s, 4)
		if !strings.HasPrefix(rows[1], "| -") {
			return false
		}
		for _, row := range rows {
			if !slices.Equal(pipeColumns(row), []int{0, 8, 14}) {
				return false
			}
		}
		return true
	})
	e.discard()
}

func TestQC5PinTableFormatLinesUpCellsWithTabs(t *testing.T) {
	t.Parallel()
	e := open(t, "|a|b|\n|-|-|\n|ab\tc|z|\n|plain|w|\n", harness.Launch{})
	e.Click(e.x+1, e.y+2)
	e.at(3, 2)
	e.contextMenu(1, 2, "Table", "Format Table")
	s := e.WaitForFunc("the table to be formatted", func(s *rig.Screen) bool { return strings.HasPrefix(e.rowsOf(s, 2)[1], "| -") })
	rows := e.rowsOf(s, 4)
	for _, row := range rows {
		if !slices.Equal(pipeColumns(row), pipeColumns(rows[0])) {
			t.Fatalf("misaligned:\n%s", strings.Join(rows, "\n"))
		}
	}
	e.discard()
}

func TestTableFormatUsesTheTabWidthFromSettings(t *testing.T) {
	t.Parallel()
	e := open(t, "|a|b|\n|-|-|\n|a\tb|z|\n|plain|w|\n", harness.Launch{Config: "[editor]\ntab_width = 8\n"})
	e.WaitFor("Spaces: 8")
	e.Click(e.x+1, e.y+2)
	e.at(3, 2)
	e.contextMenu(1, 2, "Table", "Format Table")
	s := e.WaitForFunc("the table to be formatted", func(s *rig.Screen) bool { return strings.HasPrefix(e.rowsOf(s, 2)[1], "| -") })
	rows := e.rowsOf(s, 4)
	for _, row := range rows {
		if !slices.Equal(pipeColumns(row), []int{0, 10, 16}) {
			t.Fatalf("misaligned at tab width 8:\n%s", strings.Join(rows, "\n"))
		}
	}
	e.discard()
}
