package mathlines_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJEnterAfterTabbingOntoAFormulaStartsTheNextRow(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff}, "Shop.md", shopping, "5")
	tm.Type("Pens")
	tm.Press("tab")
	tm.Type("3")
	tm.Press("tab")
	tm.Type("2")
	tm.Press("tab")
	tm.WaitFor("Cell D2")
	tm.Press("enter")
	tm.WaitFor("Cell A3")
	tm.Type("Ink")
	tm.Press("enter")
	got := save(t, tm, "Shop.md")
	if !strings.Contains(got, "| Pens  |   3 |     2 | =B2*C2      |") || !strings.Contains(got, "| Ink ") {
		t.Fatalf("the formula is kept and the next row is typed into:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJTabOnTheLastColumnExplainsTheSameRuleWhileEditing(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff}, "Heads.md", twoColumns, "5")
	jump(tm, "B2")
	tm.Press("tab")
	tm.WaitFor("Last column · Tab after typing adds one · Alt+C adds a column")
	tm.Press("f2")
	tm.Press("tab")
	tm.WaitFor("Last column · Tab after typing adds one · Alt+C adds a column")
	tm.WaitFor("2 rows × 2 columns")
	jump(tm, "B1")
	tm.Press("f2")
	tm.Press("tab")
	tm.WaitFor("Last column · Tab after typing adds one · Alt+C adds a column")
	tm.WaitFor("2 rows × 2 columns")
	jump(tm, "B2")
	tm.Press("f2")
	tm.Type("x")
	tm.Press("tab")
	tm.WaitFor("2 rows × 3 columns")
	quitDiscarding(t, tm)
}

const handWritten = "# Messy\n\n|Item|Qty|\n|-|-:|\n|Pen|2|\n|Ink||\n"

func TestUJLookingAtAHandWrittenTableLeavesItAlone(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff}, "Messy.md", handWritten, "5")
	tm.Press("down", "right", "up")
	tm.WaitFor("Cell B2")
	tm.Press("down")
	tm.WaitFor("Cell B3")
	tm.Press("enter")
	tm.Press("enter")
	tm.Press("up")
	tm.WaitFor("Cell B2")
	tm.Press("esc")
	s := tm.WaitFor("Back to editing text")
	if s.Contains("Messy.md ●") {
		t.Fatalf("only looking marked the note as changed:\n%s", s.Text())
	}
	if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "Messy.md")); got != handWritten {
		t.Fatalf("the table was rewritten:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJStartersNameTheirFileAndOfferATeamBudget(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{config: autosaveOff})
	tm.WaitFor("New Spreadsheet…")
	harness.RunPalette(tm, "new spreadsheet", "New Spreadsheet…")
	tm.WaitFor("What kind of sheet?")
	tm.Type("team")
	tm.WaitFor("Team Budget")
	tm.Press("enter")
	s := tm.WaitFor("Cell A1")
	for _, want := range []string{"Travel", "Software", "Equipment", "Training", "Catering", "Other", "Budget", "Actual", "Difference"} {
		if !s.Contains(want) {
			t.Fatalf("the team budget lacks %q:\n%s", want, s.Text())
		}
	}
	tm.Press("ctrl+s")
	tm.WaitFor("Team Budget.md")
	tm.Press("esc")
	quitDiscarding(t, tm)

	tm = start(t, setup{config: autosaveOff})
	tm.WaitFor("New Spreadsheet…")
	harness.RunPalette(tm, "new spreadsheet", "New Spreadsheet…")
	tm.Type("gradebook")
	tm.Press("enter")
	tm.WaitFor("Cell A1")
	tm.Press("ctrl+s")
	tm.WaitFor("Gradebook.md")
	tm.Press("esc")
	quitDiscarding(t, tm)
}

func TestUJSortFromTheCellMenu(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{config: autosaveOff})
	tm.Press("shift+f10")
	tm.WaitFor("Sort")
	tm.ClickText("Sort")
	tm.WaitFor("Sort Rows by Column, Ascending")
	tm.ClickText("Sort Rows by Column, Ascending")
	tm.WaitFor("Sorted rows 2-4 by column A, ascending (totals kept in place)")
	got := save(t, tm, "Ledger.md")
	if !strings.Contains(got, "| Apple |   1 |     5 |      =B2*C2 |\n| Fig   |") {
		t.Fatalf("the cell menu sorts the rows:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJInsertOnTheNewEmptyRowKeepsJustThatRow(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff}, "Shop.md", shopping, "5")
	typeRows(tm, [][]string{{"Pens", "3", "1.5"}, {"Paper", "2", "4"}, {"Ink", "1", "20"}})
	tm.WaitFor("Cell A5")
	tm.WaitFor("6 rows × 4 columns")
	typeRows(tm, [][]string{{"Tape", "2", "3"}})
	tm.WaitFor("Cell A6")
	tm.WaitFor("7 rows × 4 columns")
	tm.Press("insert")
	tm.WaitFor("Cell A6")
	s := tm.WaitFor("7 rows × 4 columns")
	if s.Contains("8 rows") {
		t.Fatalf("Insert added a second blank row:\n%s", s.Text())
	}
	tm.Press("up")
	tm.WaitFor("Cell A5")
	got := save(t, tm, "Shop.md")
	if strings.Count(got, "|       |     |       |") != 1 {
		t.Fatalf("exactly one blank row is kept:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJTheBackToTextToastStaysWithItsNote(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Ledger.md": ledger, "Other.md": "# Other\n\nPlain words.\n"}, args: []string{"Other.md", "Ledger.md"}, config: autosaveOff})
	tm.WaitFor("# Ledger")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("esc")
	tm.WaitFor("Back to editing text · Alt+A reopens the sheet")
	tm.Press("ctrl+pgup")
	s := tm.WaitFor("Plain words.")
	if s.Contains("Back to editing text") {
		t.Fatalf("the sheet's toast followed into another note:\n%s", s.Text())
	}
	harness.Quit(t, tm)
}
