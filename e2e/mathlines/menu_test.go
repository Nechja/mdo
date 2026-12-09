package mathlines_test

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func menuPick(t testing.TB, tm *rig.Term, path ...string) {
	t.Helper()
	clickMenu(t, tm, "Mathlines")
	tm.WaitFor("Back to Write")
	for _, entry := range path {
		s := tm.WaitFor(entry)
		clicked := false
		for _, at := range s.FindAll(entry) {
			if at.Y > 0 {
				tm.Click(at.X, at.Y)
				clicked = true
				break
			}
		}
		if !clicked {
			t.Fatalf("menu entry %q is not on the screen:\n%s", entry, s.Text())
		}
	}
}

func TestMathlinesMenuAndPaletteReachEveryStructuralCommand(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{theme: lightTheme, config: autosaveOff})
	clickMenu(t, tm, "Mathlines")
	s := tm.WaitFor("Back to Write")
	tm.SnapshotPNG("menu")
	for _, entry := range []string{"Edit Cell", "F2", "Go to Cell…", "Ctrl+G", "Cut Cells", "Paste Cells", "Ctrl+V", "Fill Down", "Ctrl+D", "Insert", "Delete", "Move", "Sort", "Column", "Sheets", "Import and Export", "Alt+P", "F3", "Ctrl+E"} {
		if !s.Contains(entry) {
			t.Fatalf("the Mathlines menu lacks %q:\n%s", entry, s.Text())
		}
	}
	tm.Press("esc")
	tm.WaitGone("Back to Write")

	menuPick(t, tm, "Insert", "Insert Row Below")
	tm.WaitFor("6 rows × 4 columns")
	tm.WaitFor("Cell A3")
	menuPick(t, tm, "Delete", "Delete Row")
	tm.WaitFor("5 rows × 4 columns")
	menuPick(t, tm, "Insert", "Insert Column Right")
	tm.WaitFor("5 rows × 5 columns")
	tm.WaitFor("Cell B3")
	menuPick(t, tm, "Delete", "Delete Column")
	tm.WaitFor("5 rows × 4 columns")
	tm.Press("ctrl+z", "ctrl+z", "ctrl+z", "ctrl+z")
	tm.WaitGone("Ledger.md ●")

	tm.Press("ctrl+g")
	tm.Type("B3")
	tm.Press("enter")
	menuPick(t, tm, "Move", "Move Row Up")
	tm.WaitFor("2  Apple │   1 │     5 │     5 │")
	tm.WaitFor("Cell B2")
	menuPick(t, tm, "Move", "Move Column Right")
	tm.WaitFor("2  Apple │     5 │   1 │     5 │")
	tm.WaitFor("C2     │ fx 1")
	menuPick(t, tm, "Sort", "Sort Rows by Column, Descending")
	tm.WaitFor("Sorted rows 2-4 by column C, descending (totals kept in place)")
	tm.WaitFor("2  Pear  │     2 │   3 │     6 │")
	menuPick(t, tm, "Column", "Align Column: Left")
	tm.WaitFor("2  Pear  │     2 │ 3   │     6 │")
	clickMenu(t, tm, "Mathlines")
	tm.ClickText("Column")
	s = tm.WaitFor("Align Column: Left")
	if _, y := find(t, s, "Align Column: Left"); !strings.ContainsAny(s.Line(y), "✓●◉•") {
		t.Fatalf("the current alignment is not checked in the menu: %q", s.Line(y))
	}
	tm.Press("esc", "esc")
	tm.WaitGone("Align Column: Left")
	expectFile(t, tm, "Ledger.md", ledgerBody(
		"| Item  | Price | Qty |       Total |",
		"| ----- | ----: | :-- | ----------: |",
		"| Pear  |     2 |   3 |      =C2*B2 |",
		"| Fig   |     4 |   2 |      =C3*B3 |",
		"| Apple |     5 |   1 |      =C4*B4 |",
		"| Sum   |       |     | =SUM(D2:D4) |",
	))

	palette(tm, "insert row above")
	tm.WaitFor("6 rows × 4 columns")
	palette(tm, "insert column left")
	tm.WaitFor("6 rows × 5 columns")
	palette(tm, "select all cells")
	tm.WaitFor("Range A1:E6")
	tm.WaitFor("SUM 55  AVERAGE 5.5  COUNT 18")
	palette(tm, "clear cells")
	tm.WaitGone("SUM 55")
	tm.ExpectNoText("Pear")
	palette(tm, "Mathlines: Undo")
	tm.WaitFor("SUM 55  AVERAGE 5.5  COUNT 18")
	tm.Press("ctrl+z", "ctrl+z")
	tm.WaitFor("5 rows × 4 columns")
	tm.Press("ctrl+a")
	tm.WaitFor("Range A1:D5")
	tm.Press("ctrl+z", "ctrl+z", "ctrl+z", "ctrl+z", "ctrl+z", "ctrl+z")
	tm.WaitFor("Nothing to undo")
	tm.Press("ctrl+y")
	tm.WaitFor("2  Apple │   1 │     5 │     5 │")
	quitDiscarding(t, tm)
}

func TestHugeDocumentsStayInstant(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("# Huge\n\n")
	for i := 0; i < 50000; i++ {
		fmt.Fprintf(&b, "Line %d of plain prose.\n", i)
	}
	b.WriteString("\n| K | V |\n| - | -: |\n| a | 2 |\n| b | =B2*21 |\n")
	tm := start(t, setup{files: map[string]string{"Huge.md": b.String()}, args: []string{"Huge.md"}})
	tm.WaitFor("# Huge")
	tm.Press("ctrl+end")
	tm.WaitFor("=B2*21 → 42")
	tm.Press("up", "up")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("right")
	tm.Type("3")
	tm.Press("enter")
	tm.WaitFor("3  b   │  63 │")
	tm.Press("esc")
	tm.WaitFor("=B2*21 → 63")
	tm.Press("ctrl+home")
	tm.Type("x")
	tm.WaitFor("x# Huge")
	tm.Press("ctrl+z", "ctrl+z")
	tm.Press("ctrl+end")
	tm.WaitFor("=B2*21 → 42")
	harness.Quit(t, tm)
}
