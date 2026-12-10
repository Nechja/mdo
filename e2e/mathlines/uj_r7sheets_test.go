package mathlines_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const timesheet = `# Timesheet

| Task   | Mon | Tue | Wed | Hours       |
|--------|----:|----:|----:|------------:|
| Design |   2 | 1.5 |     | =SUM(B2:D2) |
| Build  |     |   3 |   4 | =SUM(B3:D3) |
| Total  |     |     |     | =SUM(E2:E3) |
`

func TestUJARowAddedAboveTheTotalKeepsEveryRowTotalOnItsOwnRow(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 120}, "Timesheet.md", timesheet, "5")
	jump(tm, "C3")
	tm.Press("alt+r")
	tm.WaitFor("Cell A4")
	tm.Type("Admin")
	tm.Press("tab")
	tm.Type("1")
	tm.Press("enter")
	got := save(t, tm, "Timesheet.md")
	for _, want := range []string{"| =SUM(B3:D3) |", "| =SUM(B4:D4) |", "| =SUM(E2:E4) |", "| Admin  |   1 |"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q after adding a row:\n%s", want, got)
		}
	}
	if strings.Contains(got, "B3:D4") || strings.Contains(got, "B4:D5") {
		t.Fatalf("a row total grew over the next row:\n%s", got)
	}

	jump(tm, "D2")
	tm.Press("alt+c")
	tm.WaitFor("Cell E2")
	tm.Type("2")
	tm.Press("enter")
	got = save(t, tm, "Timesheet.md")
	for _, want := range []string{"=SUM(B2:E2)", "=SUM(B3:E3)", "=SUM(B4:E4)", "=SUM(F2:F4)"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q after adding a Thursday column:\n%s", want, got)
		}
	}
	harness.Quit(t, tm)
}

func TestUJTypingOverAFormulaFilledByInsertRowAsksFirst(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 120}, "Timesheet.md", timesheet, "5")
	jump(tm, "B3")
	tm.Press("alt+r")
	tm.WaitFor("Cell A4")
	jump(tm, "E4")
	tm.Type("5")
	tm.WaitFor("Replace the Formula?")
	tm.WaitGone("waiting until you stop typing")
	tm.ClickText("Keep Formula")
	tm.WaitGone("Replace the Formula?")
	tm.Type("6")
	tm.WaitFor("Replace the Formula?")
	tm.WaitGone("waiting until you stop typing")
	tm.Press("left", "enter")
	tm.WaitGone("Replace the Formula?")
	tm.Press("enter")
	got := save(t, tm, "Timesheet.md")
	if !strings.Contains(got, " 6 |") || strings.Contains(got, "=SUM(B4:D4)") {
		t.Fatalf("the confirmed replacement was not typed:\n%s", got)
	}
	harness.Quit(t, tm)
}

const plate = `# Plate

| Well    | OD              |
|---------|----------------:|
| A1      | 0.52            |
| A2      | 0.61            |
| A3      | 0.48            |
| Mean A  | =AVERAGE(B2:B4) |
| B1      | 0.30            |
| B2      | 0.90            |
| Moyenne | =AVERAGE(B6:B7) |
| SD      | =STDEV.S(B2:B4,B6:B7) |
`

func TestUJSortingAPlateSortsWithinEachBlockAndSaysSo(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 140}, "Plate.md", plate, "5")
	jump(tm, "B3")
	tm.Press("alt+shift+down")
	tm.WaitFor("Sorted rows 2-4 and 6-7 by column B, descending · rows 5 and 8-9 kept in place")
	got := save(t, tm, "Plate.md")
	order := []string{"| A2 ", "| A1 ", "| A3 ", "| Mean A ", "| B2 ", "| B1 ", "| Moyenne ", "| SD "}
	at := 0
	for _, row := range order {
		i := strings.Index(got[at:], row)
		if i < 0 {
			t.Fatalf("row %q out of place:\n%s", row, got)
		}
		at += i
	}
	for _, kept := range []string{"=AVERAGE(B2:B4)", "=AVERAGE(B6:B7)", "=STDEV.S(B2:B4,B6:B7)"} {
		if !strings.Contains(got, kept) {
			t.Fatalf("summary %q changed:\n%s", kept, got)
		}
	}
	harness.Quit(t, tm)
}

func TestUJAMistypedFunctionNameSuggestsTheRightOne(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 140}, "Plate.md", plate, "5")
	jump(tm, "B9")
	tm.Press("f2", "ctrl+a")
	tm.Type("=STDEVS(B2:B4)")
	tm.Press("enter")
	jump(tm, "B9")
	tm.WaitFor("There is no function called STDEVS · did you mean STDEV.S")
	quitDiscarding(t, tm)
}

const balanceLedger = `# Ledger

| Date | In  | Out | Balance   |
|------|----:|----:|----------:|
| Mon  | 100 |     | =B2-C2    |
| Tue  |     |  30 | =D2+B3-C3 |
| Wed  |  50 |     | =D3+B4-C4 |
| Thu  |     |  20 | =D4+B5-C5 |
`

func TestUJARowInsertedInARunningBalanceKeepsTheChainLinked(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 120}, "Ledger.md", balanceLedger, "5")
	jump(tm, "A3")
	tm.Press("alt+r")
	tm.WaitFor("Cell A4")
	tm.Type("Tue2")
	tm.Press("tab", "tab")
	tm.Type("5")
	tm.Press("enter")
	got := save(t, tm, "Ledger.md")
	for _, want := range []string{"=D3+B4-C4", "=D4+B5-C5", "=D5+B6-C6"} {
		if !strings.Contains(got, want) {
			t.Fatalf("the running balance lost its link (%q):\n%s", want, got)
		}
	}
	harness.Quit(t, tm)
}

const wellsOnDisk = `# Wells

| Well  | OD   |
|-------|-----:|
| A1    | 0.5  |
| A2    | 0.7  |
| Mean  | =AVERAGE(B2:B3) |
| B1    | 0.2  |
| Total | =B4+B5 |
`

func TestUJARowAddedToTheFileOutsideIsFollowedByTheFormulas(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Wells.md": wellsOnDisk}, args: []string{"Wells.md"}, config: autosaveOff, cols: 140})
	tm.WaitFor("# Wells")
	path := filepath.Join(tm.Dir(), "Wells.md")
	harness.WriteFile(t, path, strings.Replace(wellsOnDisk, "| A2    | 0.7  |\n", "| A1b   | 0.9  |\n| A2    | 0.7  |\n", 1))
	s := tm.WaitForFunc("the change on disk", func(s *rig.Screen) bool {
		return s.Contains("File changed on disk") || s.Contains("Row 3 was added")
	}, 15*time.Second)
	if s.Contains("File changed on disk") {
		tm.ClickText("Reload from disk")
	}
	tm.WaitFor("Row 3 was added outside MDO · 2 formulas still")
	tm.WaitFor("› Fix Formulas")
	tm.WaitFor("=AVERAGE(B2:B3)")
	if s := tm.Screen(); !strings.Contains(s.Line(1), "Wells.md ×") {
		t.Fatalf("the reload changed the note before being asked:\n%s", s.Text())
	}
	if got := harness.ReadFile(t, path); !strings.Contains(got, "=AVERAGE(B2:B3)") {
		t.Fatalf("the offer rewrote the file:\n%s", got)
	}
	tm.ClickText("Fix Formulas")
	tm.WaitFor("=AVERAGE(B2:B4)")
	got := save(t, tm, "Wells.md")
	for _, want := range []string{"=AVERAGE(B2:B4)", "=B5+B6", "| A1b   | 0.9  |"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q after the outside row:\n%s", want, got)
		}
	}
	harness.Quit(t, tm)
}

func TestUJAFormulaPointingAtACellThatChangedKindOnDiskIsFlagged(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Wells.md": wellsOnDisk}, args: []string{"Wells.md"}, config: autosaveOff, cols: 160})
	tm.WaitFor("# Wells")
	path := filepath.Join(tm.Dir(), "Wells.md")
	moved := strings.Replace(wellsOnDisk, "| A1    | 0.5  |\n", "| A0    | 0.1  |\n| A1    | 0.5  |\n", 1)
	moved = strings.Replace(moved, "| B1    | 0.2  |\n", "| B0    | 0.1  |\n| B1    | 0.2  |\n", 1)
	harness.WriteFile(t, path, moved)
	s := tm.WaitForFunc("the change on disk", func(s *rig.Screen) bool {
		return s.Contains("File changed on disk") || s.Contains("B8 refers to B4")
	}, 15*time.Second)
	if s.Contains("File changed on disk") {
		tm.ClickText("Reload from disk")
	}
	tm.WaitFor("B8 refers to B4")
	if got := harness.ReadFile(t, path); got != moved {
		t.Fatalf("a warning must not rewrite the file:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJTypingFastOverAFilledFormulaAsksOnlyOnce(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 120}, "Timesheet.md", timesheet, "5")
	jump(tm, "B3")
	tm.Press("alt+r")
	tm.WaitFor("Cell A4")
	jump(tm, "E4")
	tm.Type("12")
	tm.WaitFor("Replace the Formula?")
	tm.WaitGone("waiting until you stop typing")
	if s := tm.Screen(); strings.Count(s.Text(), "Replace the Formula?") != 1 {
		t.Fatalf("more than one question:\n%s", s.Text())
	}
	tm.Press("enter")
	tm.WaitGone("Replace the Formula?")
	time.Sleep(300 * time.Millisecond)
	tm.ExpectNoText("Replace the Formula?")
	got := save(t, tm, "Timesheet.md")
	if !strings.Contains(got, "=SUM(B4:D4)") {
		t.Fatalf("keeping the formula is the default:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJUndoingAReloadNeverRewritesTheOriginalFormulas(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Wells.md": wellsOnDisk}, args: []string{"Wells.md"}, config: autosaveOff, cols: 140})
	tm.WaitFor("# Wells")
	path := filepath.Join(tm.Dir(), "Wells.md")
	harness.WriteFile(t, path, strings.Replace(wellsOnDisk, "| A2    | 0.7  |\n", "| A1b   | 0.9  |\n| A2    | 0.7  |\n", 1))
	s := tm.WaitForFunc("the change on disk", func(s *rig.Screen) bool {
		return s.Contains("File changed on disk") || s.Contains("Row 3 was added")
	}, 15*time.Second)
	if s.Contains("File changed on disk") {
		tm.ClickText("Reload from disk")
	}
	tm.WaitFor("Row 3 was added outside MDO · 2 formulas still")
	tm.ClickText("Fix Formulas")
	tm.WaitFor("=AVERAGE(B2:B4)")
	tm.Press("ctrl+z")
	tm.WaitFor("=AVERAGE(B2:B3)")
	tm.Press("ctrl+z")
	tm.WaitGone("A1b")
	time.Sleep(300 * time.Millisecond)
	tm.ExpectNoText("was removed")
	got := save(t, tm, "Wells.md")
	if got != wellsOnDisk {
		t.Fatalf("undoing the reload must give back the original:\n%s", got)
	}
	harness.Quit(t, tm)
}

const invoice = `# Invoice

| Item   | Hours | Rate   | Fee              | Share |
|--------|------:|-------:|-----------------:|------:|
| Design |   2.5 | $40.00 | =ROUND(B2*C2,2)  | 0.20  |
| Build  |     4 | $35.00 | =ROUND(B3*C3,2)  | =1-E2 |
| Total  | =SUM(B2:B3) |  | =SUM(D2:D3)      | =COUNT(B2:B3) |
`

func TestUJExportedValuesLookLikeTheGrid(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 140}, "Invoice.md", invoice, "5")
	palette(tm, "export sheet to csv (values)")
	tm.WaitFor("Save as")
	tm.Press("ctrl+a")
	tm.Type("invoice.csv")
	tm.Press("enter")
	tm.WaitFor("Exported Table 1 to invoice.csv")
	want := "Item,Hours,Rate,Fee,Share\nDesign,2.5,$40.00,$100.00,0.20\nBuild,4,$35.00,$140.00,0.80\nTotal,6.5,,$240.00,2\n"
	if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "invoice.csv")); got != want {
		t.Fatalf("exported values:\n%q\nwant\n%q", got, want)
	}
	harness.Quit(t, tm)
}
