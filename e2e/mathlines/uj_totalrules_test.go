package mathlines_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
)

const order = `# Order

| Item     | Cost |
|----------|-----:|
| Widget   |   10 |
| Gadget   |   20 |
| Shipping |      |
| Total    | =SUM(B2:B4) |
`

func TestUJAShippingLineTypedAboveTheTotalLeavesTheTotalAlone(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 120}, "Order.md", order, "5")
	jump(tm, "B4")
	tm.Type("=ROUND((B2+B3)*0.1,2)")
	tm.Press("enter")
	tm.WaitFor("33")
	tm.Press("alt+shift+a")
	time.Sleep(200 * time.Millisecond)
	got := save(t, tm, "Order.md")
	if !strings.Contains(got, "| Total    | =SUM(B2:B4)") {
		t.Fatalf("the total the user did not touch keeps its range:\n%s", got)
	}
	harness.Quit(t, tm)
}

const months = `# Months

| Month | Sales |
|-------|------:|
| Jan   |    10 |
| Feb   |    20 |
| Mar   |    30 |
| Apr   |    40 |
`

func TestUJAQuarterSumTypedUnderALaterMonthIsNotFlagged(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 120}, "Months.md", months, "5")
	jump(tm, "A5")
	tm.Press("down")
	tm.WaitFor("Cell A6")
	tm.Type("Q1")
	tm.Press("tab")
	tm.Type("=SUM(B2:B4)")
	tm.Press("enter")
	tm.WaitFor("60")
	tm.Press("alt+shift+a")
	time.Sleep(200 * time.Millisecond)
	got := save(t, tm, "Months.md")
	if !strings.Contains(got, "| Q1    | =SUM(B2:B4)") && !strings.Contains(got, "=SUM(B2:B4) |") {
		t.Fatalf("a quarter sum the user just typed is theirs:\n%s", got)
	}
	if strings.Contains(got, "=SUM(B2:B5)") {
		t.Fatalf("the quarter sum was extended over April:\n%s", got)
	}
	harness.Quit(t, tm)
}

const inOut = `# Ledger

| Line    | Amount |
|---------|-------:|
| In      |     10 |
| In      |     20 |
| Out     |      5 |
| Balance | =SUM(B2:B3)-B4 |
`

const inOutMerged = `# Ledger

| Line    | Amount |
|---------|-------:|
| In      |     10 |
| In      |     20 |
| Out     |      5 |
| Fee     |      1 |
| Balance | =SUM(B2:B3)-B4 |
`

func TestUJAReloadNeverOffersToExtendABalanceThatIsNotAPlainTotal(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Ledger.md": inOut}, args: []string{"Ledger.md"}, config: autosaveOff, cols: 140})
	tm.WaitFor("# Ledger")
	harness.WriteFile(t, filepath.Join(tm.Dir(), "Ledger.md"), inOutMerged)
	tm.Blur()
	tm.Focus()
	tm.WaitFor("| Fee")
	time.Sleep(300 * time.Millisecond)
	tm.Press("alt+shift+a")
	time.Sleep(200 * time.Millisecond)
	tm.ExpectNoText("Ledger.md ●")
	if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "Ledger.md")); got != inOutMerged {
		t.Fatalf("the balance was rewritten:\n%s", got)
	}
	if s := tm.Screen(); !s.Contains("=SUM(B2:B3)-B4") || s.Contains("=SUM(B2:B4)-B4") {
		t.Fatalf("the balance on screen changed:\n%s", s.Text())
	}
	harness.Quit(t, tm)
}
