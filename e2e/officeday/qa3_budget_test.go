package officeday_test

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func typeRow(tm *rig.Term, cells ...string) {
	for i, c := range cells {
		if i > 0 {
			tm.Press("tab")
		}
		tm.Type(c)
	}
	tm.Press("enter")
}

func find2(t testing.TB, s *rig.Screen, text string) int {
	t.Helper()
	_, y := find(t, s, text)
	return y
}

func rowsTall(tm *rig.Term, rows, columns int) *rig.Screen {
	return tm.WaitFor(strconv.Itoa(rows) + " rows × " + strconv.Itoa(columns) + " columns")
}

func TestQA3BudgetTypedRowByRowGrowsTheSheetInsteadOfOverwritingTheLastRow(t *testing.T) {
	t.Parallel()
	tm := start(t, day{})
	tm.WaitFor("New Spreadsheet")
	tm.Press("ctrl+n")
	tm.WaitFor("Untitled-1")
	tm.Type("# November")
	tm.Press("enter", "enter")
	palette(tm, "insert sheet", "Mathlines: Insert Sheet…")
	tm.WaitFor("Size (columns x rows)")
	tm.Press("ctrl+a")
	tm.Type("3x1")
	tm.Press("enter")
	rowsTall(tm, 2, 3)
	tm.Press("up")
	tm.WaitFor("Cell A1")
	typeRow(tm, "Date", "Amount", "Category")
	tm.WaitFor("Cell A2")
	expenses := [][]string{
		{"2026-11-01", "$12.50", "Food"},
		{"2026-11-02", "$30.00", "Fuel"},
		{"2026-11-03", "$1,200.00", "Rent"},
		{"2026-11-04", "$4.99", "Food"},
		{"2026-11-05", "$20.00", "Fun"},
		{"2026-11-06", "$8.00", "Food"},
	}
	for i, row := range expenses {
		typeRow(tm, row...)
		tm.WaitFor("Cell A" + strconv.Itoa(i+3))
		rowsTall(tm, i+3, 3)
	}
	typeRow(tm, "Total", "=SUM(B2:B7)")
	tm.WaitFor("$1,275.49")
	tm.WaitFor("Cell A9")
	s := rowsTall(tm, 9, 3)
	for _, row := range expenses {
		if !s.Contains(row[0]) {
			t.Fatalf("the expense of %s was overwritten:\n%s", row[0], s.Text())
		}
	}

	tm.Press("up")
	tm.WaitFor("Cell A8")
	rowsTall(tm, 8, 3)
	tm.Press("insert")
	rowsTall(tm, 9, 3)
	typeRow(tm, "2026-11-07", "$9.51", "Fun")
	tm.WaitFor("Cell A9")
	s = rowsTall(tm, 10, 3)
	if _, y := find(t, s, "Total      │"); !strings.Contains(s.Line(y), "$1,285.00") || y != find2(t, s, "2026-11-07")+2 {
		t.Fatalf("the new entry is not counted, or no fresh row waits above the total:\n%s", s.Text())
	}
	tm.Press("alt+delete")
	s = rowsTall(tm, 9, 3)
	if _, y := find(t, s, "Total      │"); !strings.Contains(s.Line(y), "$1,285.00") {
		t.Fatalf("deleting the spare row broke the total:\n%s", s.Text())
	}

	tm.Press("ctrl+s")
	tm.WaitFor("Save As")
	tm.Press("ctrl+a")
	tm.Type("November.md")
	tm.Press("enter")
	tm.WaitFor("November.md ×")
	got := harness.ReadFile(t, filepath.Join(tm.Dir(), "November.md"))
	for _, want := range []string{
		"# November\n\n| Date       | Amount      | Category |\n",
		"| 2026-11-06 | $8.00       | Food     |\n| 2026-11-07 | $9.51       | Fun      |\n| Total      | =SUM(B2:B8) |          |\n",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("November.md lacks %q:\n%s", want, got)
		}
	}
	harness.Quit(t, tm)
}

const november = `# Household

| Date       | Amount    | Category |
| ---------- | --------: | -------- |
| 2026-11-01 | $12.50    | Food     |
| 2026-11-02 | $30.00    | Fuel     |
| 2026-11-03 | $1,200.00 | Rent     |
| 2026-11-04 | $4.99     | Food     |
| Total      | =SUM(B2:B5) |        |
`

func openLedger(t testing.TB, d day) *rig.Term {
	t.Helper()
	d.files = map[string]string{"Household.md": november}
	d.open = "Household.md"
	tm := start(t, d)
	tm.WaitFor("# Household")
	tm.Press("ctrl+g")
	tm.Type("5")
	tm.Press("enter")
	tm.WaitGone("Go to Line")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	return tm
}

func TestQA3BudgetTotalsReadAsMoneyAndCategoriesAddUpWithSumifs(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, day{})
	s := tm.WaitFor("$1,247.49")
	if strings.Contains(s.Text(), "1247.49") {
		t.Fatalf("the total of dollar amounts is shown as a bare number:\n%s", s.Text())
	}
	goToCell(tm, "C6")
	tm.Type(`=SUMIFS(B2:B5,C2:C5,"food")`)
	tm.Press("enter")
	tm.WaitFor("$17.49")

	goToCell(tm, "B3")
	tm.Press("alt+shift+down")
	s = tm.WaitFor("Sorted rows 2-5 by column B, descending (totals kept in place)")
	if !strings.Contains(s.Line(find2(t, s, "Rent")), "$1,200.00") || find2(t, s, "Rent") > find2(t, s, "Fuel") {
		t.Fatalf("sorting by amount did not put the rent first:\n%s", s.Text())
	}

	goToCell(tm, "C2")
	tm.Press("alt+c")
	rowsTall(tm, 6, 4)
	tm.Press("up")
	typeRow(tm, "Paid")
	tm.WaitFor("Cell D2")
	palette(tm, "today's date", "Mathlines: Insert Today's Date")
	tm.WaitFor("fx " + time.Now().Format("2006-01-02"))
	tm.Press("enter")
	tm.WaitFor("Cell D3")

	palette(tm, "mathlines duplicate sheet", "Mathlines: Duplicate Sheet")
	tm.WaitFor("This is a copy of Table 1")
	tm.WaitFor("Cell A2")
	tm.Press("alt+n")
	tm.WaitFor("Name This Sheet")
	tm.Type("December")
	tm.Press("enter")
	tm.WaitFor("December")
	goToCell(tm, "A2")
	tm.Press("shift+down", "shift+down", "shift+down", "shift+right", "shift+right", "shift+right", "delete")
	tm.WaitFor("Range A2:D5")
	tm.WaitFor("Total │        │")
	goToCell(tm, "A2")
	tm.Paste("2026-12-01\t$15.00\tFood\tyes\n2026-12-02\t$1,200.00\tRent\tyes\n")
	s = tm.WaitFor("$1,215.00")

	palette(tm, "csv (values)", "Mathlines: Export Sheet to CSV (Values)…")
	tm.WaitFor("Household-december.csv")
	tm.Press("enter")
	tm.WaitFor("Exported December to Household-december.csv")
	csv := harness.ReadFile(t, filepath.Join(tm.Dir(), "Household-december.csv"))
	if !strings.Contains(csv, "Total,\"$1,215.00\"") || !strings.HasPrefix(csv, "Date,Amount,Category,Paid") {
		t.Fatalf("the December CSV is not what the grid shows:\n%s", csv)
	}

	tm.Press("ctrl+s")
	tm.WaitFor("Saved Household.md")
	raw := harness.ReadFile(t, filepath.Join(tm.Dir(), "Household.md"))
	for _, want := range []string{
		"<!-- sheet: December -->\n| Date       |",
		"| 2026-12-02 |   $1,200.00 | Rent                        | yes        |",
		"| Total      | =SUM(B2:B5) |",
		`=SUMIFS(B2:B5,C2:C5,"food")`,
	} {
		if !strings.Contains(raw, want) {
			t.Fatalf("Household.md lacks %q:\n%s", want, raw)
		}
	}
	harness.Quit(t, tm)
}
