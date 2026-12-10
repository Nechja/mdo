package mathlines_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

const differenceBudget = `# Team

| Item     | Budget | Actual | Difference |
|----------|-------:|-------:|-----------:|
| Travel   |    500 |    420 | =B2-C2 |
| Software |    300 |    250 | =B3-C3 |
| Total    | =SUM(B2:B3) | =SUM(C2:C3) | =SUM(D2:D3) |
`

const printingAdded = `# Team

| Item     | Budget | Actual | Difference |
|----------|-------:|-------:|-----------:|
| Travel   |    500 |    420 | =B2-C2 |
| Software |    300 |    250 | =B3-C3 |
| Printing |    150 |     90 | =B4-C4 |
| Total    | =SUM(B2:B3) | =SUM(C2:C3) | =SUM(D2:D3) |
`

func TestUJSeveralShortTotalsShareOneToastThatExtendsThemAll(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Team.md": differenceBudget}, args: []string{"Team.md"}, config: autosaveOff, cols: 140})
	tm.WaitFor("# Team")
	harness.WriteFile(t, filepath.Join(tm.Dir(), "Team.md"), printingAdded)
	tm.Blur()
	tm.Focus()
	tm.WaitFor("3 totals leave out row 4")
	tm.ClickText("Extend all")
	got := save(t, tm, "Team.md")
	for _, want := range []string{"=SUM(B2:B4)", "=SUM(C2:C4)", "=SUM(D2:D4)"} {
		if !strings.Contains(got, want) {
			t.Fatalf("Extend all reaches row 4 in every total, %s is missing:\n%s", want, got)
		}
	}
	tm.Press("ctrl+z")
	tm.WaitFor("=SUM(D2:D3)")
	if s := tm.Screen(); !s.Contains("=SUM(B2:B3)") {
		t.Fatalf("one undo takes back every extended total:\n%s", s.Text())
	}
	quitDiscarding(t, tm)
}

const costs = `# Costs

| Item  | Cost |
|-------|-----:|
| Rent  | 1000 |
| Food  |  700 |
| Fun   |  350 |
| Total | =SUM(B2:B4) |
`

func TestUJAMeanTypedInTheRowAboveTheTotalStaysOutOfTheTotal(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 120}, "Costs.md", costs, "5")
	jump(tm, "A4")
	tm.Type("Fun")
	tm.Press("tab")
	tm.Type("360")
	tm.Press("enter")
	tm.WaitFor("Cell A5")
	tm.WaitFor("6 rows × 2 columns")
	tm.Type("Mean")
	tm.Press("tab")
	tm.Type("=AVERAGE(B2:B4)")
	tm.Press("enter")
	tm.WaitFor("Kept row 5 out of the total in B6")
	s := tm.WaitFor("2060")
	if s.Contains("leave out") || s.Contains("leaves out") {
		t.Fatalf("a total that stops above the mean is not short:\n%s", s.Text())
	}
	got := save(t, tm, "Costs.md")
	if !strings.Contains(got, "=AVERAGE(B2:B4)") || !strings.Contains(got, "| Total | =SUM(B2:B4)") {
		t.Fatalf("the total keeps adding up the costs only:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJDownFromTheTotalRowOpensANewRowAboveIt(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 120}, "Costs.md", costs, "5")
	jump(tm, "A5")
	tm.Press("down")
	tm.WaitFor("6 rows × 2 columns")
	tm.WaitFor("Cell A5")
	tm.Type("Scarf")
	tm.Press("tab")
	tm.Type("40")
	tm.Press("enter")
	tm.WaitFor("2090")
	got := save(t, tm, "Costs.md")
	if !strings.Contains(got, "| Scarf") || !strings.Contains(got, "| Total | =SUM(B2:B5)") {
		t.Fatalf("the new row goes above the total and into it:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJDownFromTheLastRowAddsARowThatGoesAwayIfLeftEmpty(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 120}, "Scores.md", scores, "5")
	jump(tm, "A3")
	tm.Press("down")
	tm.WaitFor("4 rows × 2 columns")
	tm.WaitFor("Cell A4")
	tm.Press("up")
	tm.WaitFor("3 rows × 2 columns")
	tm.Press("down")
	tm.WaitFor("Cell A4")
	tm.Type("Cy")
	tm.Press("tab")
	tm.Type("9")
	tm.Press("enter")
	got := save(t, tm, "Scores.md")
	if !strings.Contains(got, "| Cy ") {
		t.Fatalf("typing in the new row keeps it:\n%s", got)
	}
	harness.Quit(t, tm)
}
