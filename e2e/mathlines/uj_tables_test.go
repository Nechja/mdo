package mathlines_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const twoColumns = `# Heads

| A | B |
| - | - |
|   |   |
`

func TestUJTabOnTheLastColumnAddsAColumnInsteadOfOverwriting(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff}, "Heads.md", twoColumns, "5")
	jump(tm, "A1")
	tm.Type("Name")
	tm.Press("tab")
	tm.Type("Qty")
	tm.Press("tab")
	tm.WaitFor("Cell C1")
	tm.WaitFor("2 rows × 3 columns")
	tm.Type("Price")
	tm.Press("enter")
	tm.WaitFor("Cell A2")
	tm.Press("ctrl+g")
	tm.Type("C2")
	tm.Press("enter")
	tm.WaitFor("Cell C2")
	tm.Press("tab")
	tm.WaitFor("Alt+C adds a column")
	tm.WaitFor("2 rows × 3 columns")
	got := save(t, tm, "Heads.md")
	if !strings.Contains(got, "| Name | Qty | Price |") {
		t.Fatalf("each header is kept and the sheet grew a column:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJGoToCellJustPastTheEdgeSaysHowToGrow(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{config: autosaveOff})
	tm.Press("ctrl+g")
	tm.Type("E2")
	tm.Press("enter")
	tm.WaitFor("E2 is past the edge · Alt+C adds column E")
	tm.WaitFor("Cell D2")
	tm.Press("alt+c")
	tm.WaitFor("Cell E2")
	tm.WaitFor("5 rows × 5 columns")
	tm.Press("ctrl+g")
	tm.Type("a6")
	tm.Press("enter")
	tm.WaitFor("A6 is past the edge · Alt+R adds row 6")
	tm.WaitFor("Cell A5")
	tm.Press("alt+r")
	tm.WaitFor("Cell A6")
	tm.WaitFor("6 rows × 5 columns")
	quitDiscarding(t, tm)
}

const gradebook = `# Grades

| Name | Quiz | Test | Average           | Grade                     |
| ---- | ---: | ---: | ----------------: | ------------------------- |
| Ava  |   65 |   60 | =AVERAGE(B2:C2)   | =IF(D2>=60,"Pass","Fail") |
| Ben  |   70 |   75 | =AVERAGE(B3:C3)   | =IF(D3>=60,"Pass","Fail") |
`

func TestUJARowAddedBelowTheLastRowWaitsForInputInsteadOfShowingErrors(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff}, "Grades.md", gradebook, "5")
	jump(tm, "A3")
	tm.Press("alt+r")
	tm.WaitFor("Cell A4")
	s := tm.WaitFor("4 rows × 5 columns")
	if s.Contains("#DIV/0!") || s.Contains("Fail") {
		t.Fatalf("an empty new row shows no errors or results yet:\n%s", s.Text())
	}
	tm.Type("Cy")
	tm.Press("tab")
	tm.Type("80")
	tm.Press("tab")
	tm.Type("90")
	tm.Press("enter")
	tm.WaitFor("Pass")
	tm.WaitFor("85")
	tm.Press("esc")
	tm.WaitFor("=AVERAGE(B4:C4) → 85")
	quitDiscarding(t, tm)
}

func TestUJWriteHidesErrorsOfAnEmptyNewRow(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Grades.md": gradebook}, args: []string{"Grades.md"}, config: autosaveOff})
	tm.WaitFor("=AVERAGE(B3:C3) → 72.5")
	gotoLine(tm, "6")
	harness.RunPalette(tm, "insert row below", "Insert Row Below")
	s := tm.WaitFor("=AVERAGE(B4:C4)")
	if s.Contains("#DIV/0!") {
		t.Fatalf("an empty new row shows no errors in Write:\n%s", s.Text())
	}
	quitDiscarding(t, tm)
}

func TestUJNoColorStillShowsTheSelectedRange(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{config: autosaveOff, env: []string{"NO_COLOR=1"}})
	tm.Press("ctrl+g")
	tm.Type("A2:B3")
	tm.Press("enter")
	s := tm.WaitFor("Range A2:B3")
	for _, text := range []string{"3  Apple", "2  Pear", "3  Apple │   1"} {
		x, y := find(t, s, text)
		x += len([]rune(text)) - 1
		if cell := s.Cell(x, y); cell.Underline == rig.UnderlineNone && !cell.Reverse {
			t.Fatalf("%q is in the range but looks unselected without colour:\n%s", text, s.Dump())
		}
	}
	x, y := find(t, s, "4  Fig")
	if cell := s.Cell(x+3, y); cell.Underline != rig.UnderlineNone || cell.Reverse {
		t.Fatalf("Fig is outside the range but looks selected")
	}
	harness.Quit(t, tm)
}

func TestUJWriteSaysAltAOpensTheSheetWhenTheCursorEntersATable(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Ledger.md": ledger}, args: []string{"Ledger.md"}, config: autosaveOff})
	tm.WaitFor("# Ledger")
	tm.ExpectNoText("Alt+A opens the sheet")
	gotoLine(tm, "5")
	tm.WaitFor("Alt+A opens the sheet")
	harness.Quit(t, tm)
}

func TestUJAFileThatIsOnlyATableHintsAtTheSheetOnOpen(t *testing.T) {
	t.Parallel()
	only := "| Item | Qty |\n| ---- | --: |\n| Pen  |   2 |\n"
	tm := start(t, setup{files: map[string]string{"Only.md": only}, args: []string{"Only.md"}, config: autosaveOff})
	tm.WaitFor("| Pen  |   2 |")
	tm.WaitFor("Alt+A opens the sheet")
	harness.Quit(t, tm)
}

func TestUJNewSpreadsheetOffersABlankSheetAndStarters(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{config: autosaveOff})
	tm.WaitFor("Spreadsheets in markdown tables")
	harness.RunPalette(tm, "new spreadsheet", "New Spreadsheet…")
	tm.WaitFor("What kind of sheet?")
	for _, name := range []string{"Blank", "Budget", "Gradebook", "Inventory"} {
		tm.WaitFor(name)
	}
	tm.Press("enter")
	s := tm.WaitFor("Cell A1")
	tm.WaitFor("5 rows × 4 columns")
	if s.Contains("Total") {
		t.Fatalf("a blank sheet has no total row:\n%s", s.Text())
	}
	quitDiscarding(t, tm)

	tm = start(t, setup{config: autosaveOff})
	tm.WaitFor("Spreadsheets in markdown tables")
	harness.RunPalette(tm, "new spreadsheet", "New Spreadsheet…")
	tm.WaitFor("What kind of sheet?")
	tm.Type("gradebook")
	tm.Press("enter")
	tm.WaitFor("Cell A1")
	tm.WaitFor("Average")
	quitDiscarding(t, tm)
}

const means = `# Scores

| Name | Score       |
| ---- | ----------: |
| Ava  |          70 |
| Ben  |       71.75 |
| Cy   | =B2+1       |
| Mean | =AVERAGE(B2:B4) |
`

func TestUJFormulaResultsInAColumnShareTheirDecimals(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff}, "Scores.md", means, "5")
	s := tm.WaitFor("71.00")
	if !s.Contains("70.92") {
		t.Fatalf("the mean keeps its decimals:\n%s", s.Text())
	}
	_, y := find(t, s, "Ava")
	if strings.Contains(s.Line(y), "70.00") {
		t.Fatalf("typed numbers are shown as typed:\n%s", s.Line(y))
	}
	jump(tm, "B3")
	tm.Type("71.5")
	tm.Press("enter")
	tm.WaitFor("70.83")
	tm.WaitFor("71.00")
	jump(tm, "B3")
	tm.Type("72")
	tm.Press("enter")
	s = tm.WaitGone("70.83")
	if s.Contains(".00") || !s.Contains("71") {
		t.Fatalf("whole results drop the padding once no result has decimals:\n%s", s.Text())
	}
	tm.Press("ctrl+z")
	tm.WaitFor("70.83")
	tm.WaitFor("71.00")
	quitDiscarding(t, tm)
}

const aligned = `# Net

| Month | Net    | Note |
| ----- | ------ | ---- |
| Jan   | =4-1   | ok   |
| Feb   | 7      | fine |
`

func TestUJInlineResultsKeepTheTableColumnsAligned(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Net.md": aligned}, args: []string{"Net.md"}, config: autosaveOff})
	s := tm.WaitFor("=4-1 → 3")
	pipes := func(text string) []int {
		_, y := find(t, s, text)
		var at []int
		for x, r := range []rune(s.Line(y)) {
			if r == '|' {
				at = append(at, x)
			}
		}
		return at
	}
	want := pipes("| Month")
	for _, row := range []string{"| ----", "| Jan", "| Feb"} {
		if got := pipes(row); len(got) != len(want) || got[2] != want[2] || got[3] != want[3] {
			t.Fatalf("row %q has pipes at %v, the header at %v:\n%s", row, got, want, s.Text())
		}
	}
	harness.Quit(t, tm)
}
