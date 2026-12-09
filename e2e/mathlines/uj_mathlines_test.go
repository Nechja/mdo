package mathlines_test

import (
	"regexp"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJInsertingARowAboveTheTotalCopiesTheFormulasAbove(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{config: autosaveOff})
	jump(tm, "A5")
	tm.Press("insert")
	tm.WaitFor("6 rows × 4 columns")
	jump(tm, "D5")
	tm.WaitFor("D5     │ fx =B5*C5")
	got := save(t, tm, "Ledger.md")
	if !strings.Contains(got, "=SUM(D2:D5)") || !strings.Contains(got, "=B5*C5") {
		t.Fatalf("the new row gets the formulas from above and the total grows:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJWriteInsertRowAboveTheTotalCopiesTheFormulasAbove(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Ledger.md": ledger}, args: []string{"Ledger.md"}, config: autosaveOff})
	tm.WaitFor("# Ledger")
	gotoLine(tm, "8")
	harness.RunPalette(tm, "insert row above", "Insert Row Above")
	got := save(t, tm, "Ledger.md")
	if !strings.Contains(got, "=SUM(D2:D5)") || !strings.Contains(got, "=B5*C5") {
		t.Fatalf("Write's Insert Row Above copies formulas and grows the total:\n%s", got)
	}
	harness.Quit(t, tm)
}

const unnamedPair = `# Pair

| Item | Cost |
| ---- | ---: |
| Rent |  900 |

<!-- sheet: summary -->
| What | Value |
| ---- | ----- |
| Rent |       |
`

func TestUJQuotedSheetNamesWorkAndUnnamedTablesExplainHowToNameThem(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff}, "Pair.md", unnamedPair, "10")
	tm.WaitFor("summary")
	jump(tm, "B2")
	tm.Type("=Table 1!B2")
	tm.Press("enter")
	tm.WaitFor("Name Table 1")
	tm.WaitFor("Table 1 has no name yet · Name This Sheet (Alt+N)")
	jump(tm, "B2")
	tm.Type("='Table 1'!B2")
	tm.Press("enter")
	jump(tm, "B2")
	tm.WaitFor("Table 1 has no name yet · Name This Sheet (Alt+N)")
	tm.Press("alt+pgup")
	tm.WaitFor("Rent")
	tm.Press("alt+n")
	tm.WaitFor("Name This Sheet")
	tm.Type("costs")
	tm.Press("enter")
	tm.WaitFor("costs   summary")
	tm.Press("alt+pgdown")
	jump(tm, "B2")
	tm.Type("='costs'!B2*2")
	tm.Press("enter")
	tm.WaitFor("1800")
	got := save(t, tm, "Pair.md")
	if !strings.Contains(got, "='costs'!B2*2") {
		t.Fatalf("the quoted reference is kept:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJGoToCellFailureHandsTheKeysBackToTheGrid(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{config: autosaveOff})
	tm.Press("ctrl+g")
	tm.Type("ZZ99")
	tm.Press("enter")
	s := tm.WaitFor("No such cell: ZZ99")
	if !s.Contains("Cell A2") {
		t.Fatalf("the selection stays put:\n%s", s.Text())
	}
	tm.Type("Quince")
	tm.WaitFor("fx Quince")
	s = tm.WaitGone("No such cell: ZZ99")
	tm.Press("enter")
	tm.WaitFor("Cell A3")
	if got := save(t, tm, "Ledger.md"); !strings.Contains(got, "| Quince |") {
		t.Fatalf("typing after a failed Go to Cell fills the cell:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJFindInTheGridJumpsBetweenMatches(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{config: autosaveOff})
	tm.Press("ctrl+f")
	tm.WaitFor("Find")
	tm.Type("e")
	tm.WaitFor("3 of 4")
	tm.WaitFor("Cell A2")
	tm.Press("enter")
	tm.WaitFor("4 of 4")
	tm.WaitFor("Cell A3")
	tm.Press("enter")
	tm.WaitFor("1 of 4")
	tm.WaitFor("Cell A1")
	tm.Press("up")
	tm.WaitFor("Cell A3")
	tm.Press("esc")
	tm.WaitGone("4 of 4")
	tm.WaitFor("Cell A3")
	tm.Press("ctrl+f")
	tm.Type("fig")
	tm.WaitFor("1 of 1")
	tm.WaitFor("Cell A4")
	tm.Press("ctrl+a")
	tm.Type("nothing here")
	tm.WaitFor("No matches")
	tm.Press("esc")
	tm.WaitFor("Cell A4")
	harness.Quit(t, tm)
}

func TestUJEscFromTheGridSaysHowToComeBack(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{config: autosaveOff})
	tm.Press("esc")
	tm.WaitFor("Back to editing text · Alt+A reopens the sheet")
	harness.Quit(t, tm)
}

const moneyNotes = `# Money

| Item  | Cost        |
| ----- | ----------: |
| Rent  | $900.00     |
| Fee   | =B2*0.1     |
| Total | =SUM(B2:B3) |
`

func TestUJTypingOverAFormulaKeepsTheMoneyFormat(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff}, "Money.md", moneyNotes, "5")
	tm.WaitFor("$990.00")
	jump(tm, "B3")
	tm.Type("50")
	tm.Press("enter")
	tm.WaitFor("Replaced the formula in B3 · Ctrl+Z to undo")
	tm.WaitFor("$950.00")
	if got := save(t, tm, "Money.md"); !strings.Contains(got, "$50.00") {
		t.Fatalf("the typed number keeps the money format:\n%s", got)
	}
	harness.Quit(t, tm)
}

var ghostZero = regexp.MustCompile(`│\s+0 │`)

func TestUJFormulaRowsWithoutInputsShowNoZeros(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff}, "Shop.md", shopping, "5")
	s := tm.WaitFor("Total")
	if ghostZero.MatchString(s.Text()) {
		t.Fatalf("empty rows show no zeros:\n%s", s.Text())
	}
	tm.Type("Pens")
	tm.Press("tab")
	tm.Type("0")
	tm.Press("tab")
	tm.Type("3")
	tm.Press("enter")
	s = tm.WaitFor("Cell A3")
	if !ghostZero.MatchString(s.Text()) {
		t.Fatalf("a real zero still shows:\n%s", s.Text())
	}
	quitDiscarding(t, tm)
}

func TestUJSavingOnTheNewRowLeavesItOutAndTypingCarriesOn(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff}, "Shop.md", shopping, "5")
	typeRows(tm, [][]string{{"Pens", "3", "1.5"}, {"Paper", "2", "4"}, {"Ink", "1", "20"}, {"Tape", "2", "3"}})
	tm.WaitFor("7 rows × 4 columns")
	tm.WaitFor("Cell A6")
	got := save(t, tm, "Shop.md")
	if !strings.Contains(got, "| Tape  |   2 |     3 |      =B5*C5 |\n| Total |     |       | =SUM(D2:D5) |\n") {
		t.Fatalf("the unused new row stays out of the file:\n%s", got)
	}
	tm.WaitFor("6 rows × 4 columns")
	tm.Type("Glue")
	tm.WaitFor("7 rows × 4 columns")
	tm.Press("tab")
	tm.Type("1")
	tm.Press("tab")
	tm.Type("2")
	tm.Press("enter")
	got = save(t, tm, "Shop.md")
	if !strings.Contains(got, "| Tape  |   2 |     3 |      =B5*C5 |") || !strings.Contains(got, "Glue") || !strings.Contains(got, "=SUM(D2:D6)") {
		t.Fatalf("typing after saving starts the next row:\n%s", got)
	}
	harness.Quit(t, tm)
}
