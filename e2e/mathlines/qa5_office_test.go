package mathlines_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const shopping = `# Shopping

| Item  | Qty | Price | Total       |
| ----- | --: | ----: | ----------: |
|       |     |       | =B2*C2      |
|       |     |       | =B3*C3      |
|       |     |       | =B4*C4      |
| Total |     |       | =SUM(D2:D4) |
`

func typeRows(tm interface {
	Type(string)
	Press(...string)
}, rows [][]string) {
	for _, row := range rows {
		for i, cell := range row {
			if i > 0 {
				tm.Press("tab")
			}
			tm.Type(cell)
		}
		tm.Press("enter")
	}
}

func TestQA5ANewSheetOpensOnItsPlaceholderHeadersSoTypingNamesTheColumns(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Notes.md": "# Notes\n"}, args: []string{"Notes.md"}, config: autosaveOff})
	tm.WaitFor("# Notes")
	tm.Press("ctrl+end")
	palette(tm, "insert sheet")
	tm.WaitFor("Size (columns x rows)")
	tm.Press("ctrl+a")
	tm.Type("2x2")
	tm.Press("enter")
	tm.WaitFor("Cell A1")
	typeRows(tm, [][]string{{"Item", "Cost"}, {"Rent", "900"}})
	tm.WaitFor("Cell A3")
	got := save(t, tm, "Notes.md")
	if !strings.Contains(got, "| Item | Cost |\n| ---- | ---- |\n| Rent | 900  |\n") {
		t.Fatalf("typing on the new sheet replaces its placeholder headers:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestQA5EnteringRowsAboveATotalLeavesNoSpareBlankRow(t *testing.T) {
	t.Parallel()
	rows := [][]string{{"Pens", "3", "1.5"}, {"Paper", "2", "4"}, {"Ink", "1", "20"}, {"Tape", "2", "3"}}
	want := "| Tape  |   2 |     3 |      =B5*C5 |\n| Total |     |       | =SUM(D2:D5) |\n"

	tm := start(t, setup{files: map[string]string{"Shop.md": shopping}, args: []string{"Shop.md"}, config: autosaveOff})
	tm.WaitFor("# Shopping")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	typeRows(tm, rows)
	tm.WaitFor("7 rows × 4 columns")
	tm.WaitFor("Cell A6")
	tm.Press("up")
	tm.WaitFor("6 rows × 4 columns")
	s := tm.WaitFor("Cell A5")
	if !s.Contains("38.5") {
		t.Fatalf("the total still adds every row:\n%s", s.Text())
	}
	if got := save(t, tm, "Shop.md"); !strings.Contains(got, want) {
		t.Fatalf("moving off the unused new row removes it:\n%s", got)
	}
	tm.Press("ctrl+z")
	tm.WaitFor("7 rows × 4 columns")
	tm.Press("ctrl+y")
	tm.WaitFor("6 rows × 4 columns")
	harness.Quit(t, tm)

	tm = start(t, setup{files: map[string]string{"Shop.md": shopping}, args: []string{"Shop.md"}, config: autosaveOff})
	tm.WaitFor("# Shopping")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	typeRows(tm, rows)
	tm.WaitFor("Cell A6")
	tm.Press("ctrl+e")
	tm.WaitFor("| Total |")
	if got := save(t, tm, "Shop.md"); !strings.Contains(got, want) {
		t.Fatalf("leaving the grid from the unused new row removes it:\n%s", got)
	}
	harness.Quit(t, tm)

	tm = start(t, setup{files: map[string]string{"Shop.md": shopping}, args: []string{"Shop.md"}, config: autosaveOff})
	tm.WaitFor("# Shopping")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	typeRows(tm, append(rows, []string{"Glue", "1", "2"}))
	tm.WaitFor("Cell A7")
	tm.Press("down")
	s = tm.WaitFor("Cell A7")
	if !s.Contains("40.5") {
		t.Fatalf("a row that was used stays:\n%s", s.Text())
	}
	save(t, tm, "Shop.md")
	harness.Quit(t, tm)
}

const twoSheets = `# Books

<!-- sheet: costs -->
| Item | Amount | Double |
| ---- | -----: | -----: |
| Rent |    900 | =B2*2  |
| Food |    300 | =B3+C2 |

<!-- sheet: summary -->
| What  | Value     |
| ----- | --------- |
| Rent  | =costs!B2 |
|       |           |
`

func TestQA5CutOnOneSheetAndPasteOnAnotherKeepsEveryFormulaPointingRight(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Books.md": twoSheets}, args: []string{"Books.md"}, config: autosaveOff})
	tm.WaitFor("# Books")
	gotoLine(tm, "6")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	jump(tm, "B2")
	tm.Press("shift+right", "ctrl+x")
	tm.WaitFor("Cut B2:C2, paste to move it")
	tm.Press("alt+pgdown")
	tm.WaitFor("summary")
	jump(tm, "A3")
	tm.Press("ctrl+v")
	tm.WaitFor("Moved B2:C2 to A3:B3")
	s := tm.WaitFor("1800")
	if !s.Contains("900") {
		t.Fatalf("the moved cells keep their values on the other sheet:\n%s", s.Text())
	}
	got := save(t, tm, "Books.md")
	for _, want := range []string{"| Food |    300 | =B3+summary!B3 |", "| Rent  | =A3  |", "|       | 900  | =A3*2 |"} {
		if !strings.Contains(strings.Join(strings.Fields(got), " "), strings.Join(strings.Fields(want), " ")) {
			t.Fatalf("the source after the move lacks %q:\n%s", want, got)
		}
	}
	tm.Press("ctrl+z")
	tm.WaitForFunc("the move undone", func(s *rig.Screen) bool { return !s.Contains("1800") })
	quitDiscarding(t, tm)
}

const german = `---
number_locale: de
---

# Haushalt

| Posten | Betrag   |
| ------ | -------: |
| Miete  | 1.234,50 |
| Essen  |   300,25 |
| Summe  | =SUM(B2:B3) |
`

func TestQA5ADocumentWithAGermanNumberLocaleReadsAndShowsDecimalCommas(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Haus.md": german}, args: []string{"Haus.md"}, config: autosaveOff})
	tm.WaitFor("=SUM(B2:B3) → 1.534,75")
	gotoLine(tm, "9")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("right", "shift+down")
	tm.WaitFor("SUM 1534,75")
	jump(tm, "B3")
	tm.Type("0,25")
	tm.Press("enter")
	tm.WaitFor("4  Summe  │ 1.234,75 │")
	quitDiscarding(t, tm)
}

func TestQA5NewDateFunctionsAreSuggestedAndExplained(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Dates.md": "# Dates\n\n| Start | End |\n| --- | --- |\n| 2024-01-31 | |\n"}, args: []string{"Dates.md"}, config: autosaveOff})
	tm.WaitFor("# Dates")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("right")
	tm.Type("=eom")
	tm.WaitFor("EOMONTH(date, months)")
	tm.Press("tab")
	tm.WaitFor("fx =EOMONTH(")
	tm.Type("A2,1)")
	tm.Press("enter")
	tm.WaitFor("2024-02-29")
	quitDiscarding(t, tm)
}
