package mathlines_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const shop = `# Shop

<!-- sheet: prices -->
| Item  | Price |
| ----- | ----: |
| Pear  |     2 |
| Apple |     5 |

Orders follow.

| Item  | Qty |          Cost |
| ----- | --: | ------------: |
| Pear  |   3 | =B2*prices!B2 |
| Apple |   4 | =B3*prices!B3 |
`

func openShop(t testing.TB, s setup) *rig.Term {
	t.Helper()
	s.files = map[string]string{"Shop.md": shop}
	s.args = []string{"Shop.md"}
	tm := start(t, s)
	tm.WaitFor("# Shop")
	tm.WaitFor("=B3*prices!B3 → 20")
	gotoLine(tm, "13")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	return tm
}

func TestSheetsReferenceEachOtherAndSwitchByTabsAndKeys(t *testing.T) {
	t.Parallel()
	tm := openShop(t, setup{theme: darkTheme, config: autosaveOff})
	s := tm.WaitFor("2  Pear  │   3 │    6 │")
	tm.SnapshotPNG("tabs")
	if !s.Contains("prices") || !s.Contains("Table 2") || !s.Contains("3  Apple │   4 │   20 │") {
		t.Fatalf("the sheet tabs or the cross-sheet values are missing:\n%s", s.Text())
	}
	x, y := find(t, s, "Table 2")
	if !s.Cell(x, y).Bold {
		t.Fatalf("the active sheet tab is not emphasised")
	}
	tm.Press("alt+pgup")
	s = tm.WaitFor("2  Pear  │     2 │")
	tm.WaitFor("3 rows × 2 columns")
	x, y = find(t, s, "prices")
	if !s.Cell(x, y).Bold {
		t.Fatalf("the active sheet tab is not emphasised after switching")
	}
	tm.Press("right")
	tm.Type("10")
	tm.Press("enter")
	tm.WaitFor("2  Pear  │    10 │")
	tm.ClickText("Table 2")
	tm.WaitFor("2  Pear  │   3 │   30 │")
	tm.Press("alt+pgdown")
	tm.WaitFor("3 rows × 2 columns")
	tm.Press("alt+pgdown")
	tm.WaitFor("3 rows × 3 columns")
	tm.Press("ctrl+z")
	tm.WaitFor("2  Pear  │   3 │    6 │")

	clickMenu(t, tm, "Mathlines")
	tm.ClickText("Sheets")
	tm.WaitFor("Name This Sheet…")
	tm.ClickText("prices")
	tm.WaitFor("3 rows × 2 columns")
	palette(tm, "next sheet")
	tm.WaitFor("3 rows × 3 columns")
	tm.Press("ctrl+g")
	tm.Type("prices!B3")
	tm.Press("enter")
	tm.WaitFor("Cell B3")
	tm.WaitFor("B3     │ fx 5")
	tm.Press("ctrl+g")
	tm.Type("nowhere!A1")
	tm.Press("enter")
	tm.WaitFor("No sheet is named nowhere")
	tm.WaitGone("Shop.md ●")
	harness.Quit(t, tm)
}

func TestNamingASheetWritesTheSheetComment(t *testing.T) {
	t.Parallel()
	tm := openShop(t, setup{config: autosaveOff})
	path := filepath.Join(tm.Dir(), "Shop.md")
	tm.Press("alt+n")
	tm.WaitFor("Name This Sheet")
	tm.Type("prices")
	tm.WaitFor("Another sheet already has this name")
	tm.Press("enter")
	tm.WaitFor("Name This Sheet")
	tm.Press("ctrl+a")
	tm.Type("B2")
	tm.WaitFor("A cell address cannot be a sheet name")
	tm.Press("esc")
	tm.WaitGone("Name This Sheet")
	tm.ExpectNoText("Shop.md ●")

	clickMenu(t, tm, "Mathlines")
	tm.ClickText("Sheets")
	tm.ClickText("Name This Sheet…")
	tm.WaitFor("Name")
	tm.Type("orders")
	tm.Press("enter")
	tm.WaitFor("  orders")
	tm.ExpectNoText("Table 2")
	want := strings.Replace(shop, "Orders follow.\n\n", "Orders follow.\n\n<!-- sheet: orders -->\n", 1)
	if got := save(t, tm, "Shop.md"); got != want {
		t.Fatalf("file after naming the sheet:\n%s", got)
	}
	tm.Press("alt+n")
	tm.WaitFor("Name This Sheet")
	tm.Press("ctrl+a")
	tm.Type("sales")
	tm.Press("enter")
	tm.WaitFor("  sales")
	if got := save(t, tm, "Shop.md"); got != strings.Replace(want, "sheet: orders", "sheet: sales", 1) {
		t.Fatalf("file after renaming the sheet:\n%s", got)
	}
	tm.Press("ctrl+z")
	tm.WaitFor("  orders")
	tm.Press("ctrl+z")
	tm.WaitFor("Table 2")
	if got := save(t, tm, "Shop.md"); got != shop {
		t.Fatalf("undo did not restore the document:\n%s", got)
	}
	tm.Press("ctrl+y")
	tm.WaitFor("  orders")
	tm.Press("alt+n")
	tm.WaitFor("Name This Sheet")
	tm.Press("ctrl+a", "backspace", "enter")
	tm.WaitFor("Table 2")
	if got := harness.ReadFile(t, path); got != shop {
		t.Fatalf("the file changed without a save:\n%s", got)
	}
	tm.Press("esc")
	tm.WaitFor("Orders follow.")
	tm.ExpectNoText("sheet: orders")
	quitDiscarding(t, tm)
}

func TestTwentySheetsScrollTheTabStrip(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("# Many\n\n")
	for i := 1; i <= 20; i++ {
		b.WriteString("| K | V |\n| - | -: |\n| a | " + strings.Repeat("1", 1+i%3) + " |\n| s | =B2*2 |\n\n")
	}
	tm := start(t, setup{files: map[string]string{"Many.md": b.String()}, args: []string{"Many.md"}, cols: 80, rows: 24})
	tm.WaitFor("# Many")
	tm.Press("alt+a")
	s := tm.WaitFor("Open Sheet")
	if !s.Contains("Table 1") || !s.Contains("2 columns · line 3") {
		t.Fatalf("the sheet picker does not describe the tables:\n%s", s.Text())
	}
	tm.Type("table 17")
	tm.Press("enter")
	s = tm.WaitFor("Cell A2")
	x, y := find(t, s, "Table 17")
	if !s.Cell(x, y).Bold {
		t.Fatalf("the picked sheet's tab is not visible and active:\n%s", s.Text())
	}
	tm.Press("alt+pgdown", "alt+pgdown", "alt+pgdown", "alt+pgdown")
	s = tm.WaitFor("Table 1 ")
	if x, y := find(t, s, "Table 1 "); !s.Cell(x, y).Bold {
		t.Fatalf("stepping past the last sheet did not wrap to the first:\n%s", s.Text())
	}
	tm.Press("alt+pgup")
	s = tm.WaitFor("Table 20")
	lx, ly := find(t, s, "Table 20")
	tm.Wheel(lx, ly, -20)
	tm.WaitFor("Table 1 ")
	tm.ClickText("Table 2 ")
	tm.WaitFor("2  a   │ 111 │")
	tm.Press("down", "right")
	tm.WaitFor("B3     │ fx =B2*2")
	harness.Quit(t, tm)
}

func TestWideningAColumnRepadsCellsWithSoftHyphens(t *testing.T) {
	t.Parallel()
	doc := "# T\n\n| Name  | N |\n|-------|--:|\n| co\u00adop | 1 |\n| x     | 3 |\n"
	tm := start(t, setup{files: map[string]string{"T.md": doc}, args: []string{"T.md"}, config: autosaveOff})
	tm.WaitFor("# T")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("down")
	tm.WaitFor("Cell A3")
	tm.Type("longer name")
	tm.Press("enter")
	want := "# T\n\n| Name        | N |\n|-------------|--:|\n| co\u00adop       | 1 |\n| longer name | 3 |\n"
	if got := save(t, tm, "T.md"); got != want {
		t.Fatalf("file after widening the column:\n%q\nwant\n%q", got, want)
	}
	tm.Press("esc")
	tm.WaitGone("Cell A")
	s := tm.WaitFor("| longer name | 3 |")
	x, y, ok := s.Find("| longer name | 3 |")
	if !ok {
		t.Fatal("the table is not on screen")
	}
	cols, _ := s.Size()
	for row := y - 3; row <= y; row++ {
		line := []rune(s.Region(x, row, cols-x, 1).Line(0))
		if len(line) < 19 || line[0] != '|' || line[14] != '|' || line[18] != '|' {
			t.Fatalf("row %d does not line up: %q\n%s", row, string(line), s.Text())
		}
	}
}

func TestWideningAColumnRepadsCellsWithTabs(t *testing.T) {
	t.Parallel()
	doc := "# T\n\n| Name    | N |\n|---------|--:|\n| ab\tc | 1 |\n| x       | 3 |\n"
	tm := start(t, setup{files: map[string]string{"T.md": doc}, args: []string{"T.md"}, config: autosaveOff})
	tm.WaitFor("# T")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("down")
	tm.WaitFor("Cell A3")
	tm.Type("longer name")
	tm.Press("enter")
	want := "# T\n\n| Name        | N |\n|-------------|--:|\n| ab\tc     | 1 |\n| longer name | 3 |\n"
	if got := save(t, tm, "T.md"); got != want {
		t.Fatalf("file after widening the column:\n%q\nwant\n%q", got, want)
	}
	tm.Press("esc")
	tm.WaitGone("Cell A")
	s := tm.WaitFor("| longer name | 3 |")
	x, y, ok := s.Find("| longer name | 3 |")
	if !ok {
		t.Fatal("the table is not on screen")
	}
	cols, _ := s.Size()
	for row := y - 3; row <= y; row++ {
		line := []rune(s.Region(x, row, cols-x, 1).Line(0))
		if len(line) < 19 || line[0] != '|' || line[14] != '|' || line[18] != '|' {
			t.Fatalf("row %d does not line up: %q\n%s", row, string(line), s.Text())
		}
	}
}
