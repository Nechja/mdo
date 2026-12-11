package mathlines_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const ledger = `# Ledger

| Item  | Qty | Price |       Total |
| ----- | --: | ----: | ----------: |
| Pear  |   3 |     2 |      =B2*C2 |
| Apple |   1 |     5 |      =B3*C3 |
| Fig   |   2 |     4 |      =B4*C4 |
| Sum   |     |       | =SUM(D2:D4) |
`

func openLedger(t testing.TB, s setup) *rig.Term {
	t.Helper()
	s.files = map[string]string{"Ledger.md": ledger}
	s.args = []string{"Ledger.md"}
	tm := start(t, s)
	tm.WaitFor("# Ledger")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	return tm
}

func ledgerBody(rows ...string) string {
	return "# Ledger\n\n" + strings.Join(rows, "\n") + "\n"
}

func expectFile(t testing.TB, tm *rig.Term, name, want string) {
	t.Helper()
	if got := save(t, tm, name); got != want {
		t.Fatalf("file %s:\n%s\nwant\n%s", name, got, want)
	}
}

func TestCopyCutPasteUseTheSystemClipboardAsTSV(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{})
	tm.Press("ctrl+g")
	tm.Type("B2:D3")
	tm.Press("enter")
	tm.WaitFor("Range B2:D3")
	tm.Press("ctrl+c")
	tm.WaitFor("Copied B2:D3")
	tm.ExpectClipboard("3\t2\t6\n1\t5\t5")

	tm.Press("ctrl+g")
	tm.Type("D3")
	tm.Press("enter")
	tm.Press("ctrl+c")
	tm.WaitFor("Copied D3")
	tm.ExpectClipboard("5")
	tm.Press("down", "ctrl+v")
	tm.WaitFor("Pasted D4")
	tm.WaitFor("D4     │ fx =B4*C4")
	tm.Press("ctrl+g")
	tm.Type("C2:C4")
	tm.Press("enter")
	tm.Press("ctrl+v")
	tm.WaitFor("Pasted C2:C4")
	tm.WaitFor("C2:C4  │ fx =A2*B2")
	tm.Press("ctrl+z")
	tm.WaitFor("C2:C4  │ fx 2")

	tm.Press("ctrl+g")
	tm.Type("A3:B3")
	tm.Press("enter")
	tm.Press("ctrl+x")
	tm.WaitFor("Cut A3:B3")
	tm.ExpectClipboard("Apple\t1")
	tm.WaitFor("3  Apple │   1 │     5 │     5 │")
	tm.Press("ctrl+g")
	tm.Type("A5")
	tm.Press("enter")
	tm.Press("ctrl+v")
	tm.WaitFor("Moved A3:B3 to A5:B5")
	tm.WaitFor("5  Apple │   1 │       │")
	tm.WaitFor("3        │     │     5 │     5 │")
	tm.Press("ctrl+z")
	tm.WaitFor("3  Apple │   1 │     5 │     5 │")
	tm.WaitFor("5  Sum   │")
	tm.Press("ctrl+y")
	tm.WaitFor("5  Apple │   1 │       │")
	expectFile(t, tm, "Ledger.md", ledgerBody(
		"| Item  | Qty | Price |       Total |",
		"| ----- | --: | ----: | ----------: |",
		"| Pear  |   3 |     2 |      =B2*C2 |",
		"|       |     |     5 |      =B5*C3 |",
		"| Fig   |   2 |     4 |      =B4*C4 |",
		"| Apple |   1 |       | =SUM(D2:D4) |",
	))
	harness.Quit(t, tm)
}

func TestPastingTextFromOutsideFillsAndGrowsTheSheet(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{config: autosaveOff})
	tm.Press("ctrl+end", "home")
	tm.WaitFor("Cell A5")
	tm.Paste("Kiwi\t7\t1\nLime\t8\t2\nPlum\t9\t3")
	tm.WaitFor("Pasted A5:C7")
	tm.WaitFor("7 rows × 4 columns")
	s := tm.WaitFor("7  Plum  │   9 │     3 │")
	if !s.Contains("5  Kiwi  │   7 │     1 │    19 │") {
		t.Fatalf("the pasted block is wrong:\n%s", s.Text())
	}
	tm.Press("ctrl+z")
	tm.WaitFor("5 rows × 4 columns")
	tm.WaitFor("5  Sum   │     │       │    19 │")

	tm.Press("ctrl+g")
	tm.Type("A2")
	tm.Press("enter")
	tm.Paste("name,count\n\"Nut, big\",12\n")
	tm.WaitFor("Pasted A2:B3")
	tm.WaitFor("3  Nut, big │    12 │     5 │")
	tm.Press("ctrl+z")
	tm.WaitFor("3  Apple │   1 │     5 │")
	tm.Paste("one, two")
	tm.WaitFor("Pasted A2")
	tm.WaitFor("2  one, two │")
	tm.Press("ctrl+z")
	tm.Press("f2")
	tm.Paste("ripe\n")
	tm.WaitFor("fx Pearripe")
	tm.Press("esc")
	tm.Press("ctrl+g")
	tm.Type("B2:C4")
	tm.Press("enter")
	tm.Paste("9")
	tm.WaitFor("Pasted B2:C4")
	tm.WaitFor("5  Sum   │     │       │   243 │")
	tm.Press("ctrl+z")
	tm.WaitFor("5  Sum   │     │       │    19 │")
	tm.WaitGone("Ledger.md ●")
	harness.Quit(t, tm)
}

func TestClearAndFillRanges(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{})
	tm.Press("ctrl+g")
	tm.Type("B2:C3")
	tm.Press("enter")
	tm.Press("delete")
	tm.WaitFor("3  Apple │     │       │       │")
	tm.Press("ctrl+z")
	tm.WaitFor("3  Apple │   1 │     5 │     5 │")
	tm.Press("right", "backspace")
	tm.WaitFor("2  Pear  │   3 │       │     0 │")
	tm.Press("ctrl+z")

	tm.Press("ctrl+g")
	tm.Type("D2")
	tm.Press("enter")
	tm.Type("=B2*C2*2")
	tm.Press("enter")
	tm.Press("up", "shift+down", "shift+down")
	tm.WaitFor("Range D2:D4")
	tm.Press("ctrl+d")
	tm.WaitFor("4  Fig   │   2 │     4 │    16 │")
	tm.Press("up")
	tm.WaitFor("D3     │ fx =B3*C3*2")
	tm.Press("ctrl+z")
	tm.WaitFor("D3     │ fx =B3*C3")

	tm.Press("ctrl+g")
	tm.Type("B5")
	tm.Press("enter")
	tm.Type("=SUM(B2:B4)")
	tm.Press("enter")
	tm.Press("shift+right")
	tm.WaitFor("Range B5:C5")
	clickMenu(t, tm, "Mathlines")
	x, y := find(t, tm.WaitFor("Fill Right"), "Fill Right")
	if line := tm.Screen().Line(y); !strings.Contains(line, "Ctrl+R") {
		t.Fatalf("Fill Right shows no shortcut in the menu: %q", line)
	}
	tm.Click(x, y)
	tm.WaitFor("5  Sum   │   6 │    11 │")
	tm.Press("left", "right")
	tm.WaitFor("C5     │ fx =SUM(C2:C4)")
	tm.Press("up", "ctrl+r")
	tm.WaitFor("C4     │ fx 2")
	tm.Press("down", "right", "ctrl+d")
	tm.WaitFor("D5     │ fx =B5*C5")
	expectFile(t, tm, "Ledger.md", ledgerBody(
		"| Item  |         Qty |       Price |       Total |",
		"| ----- | ----------: | ----------: | ----------: |",
		"| Pear  |           3 |           2 |    =B2*C2*2 |",
		"| Apple |           1 |           5 |      =B3*C3 |",
		"| Fig   |           2 |           2 |      =B4*C4 |",
		"| Sum   | =SUM(B2:B4) | =SUM(C2:C4) |      =B5*C5 |",
	))
	harness.Quit(t, tm)
}

func TestInsertDeleteAndMoveRowsAndColumns(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{config: autosaveOff})
	tm.Press("down")
	tm.WaitFor("Cell A3")
	tm.Press("alt+r")
	tm.WaitFor("Cell A4")
	tm.WaitFor("6 rows × 4 columns")
	tm.Press("insert")
	tm.WaitFor("7 rows × 4 columns")
	tm.WaitFor("Cell A4")
	tm.Press("alt+delete")
	tm.WaitFor("6 rows × 4 columns")
	tm.Press("ctrl+end")
	tm.WaitFor("D6     │ fx =SUM(D2:D5)")
	tm.Press("ctrl+z", "ctrl+z", "ctrl+z")
	tm.WaitFor("5 rows × 4 columns")
	tm.WaitGone("Ledger.md ●")

	tm.Press("ctrl+g")
	tm.Type("B3")
	tm.Press("enter")
	tm.Press("alt+c")
	tm.WaitFor("Cell C3")
	tm.WaitFor("5 rows × 5 columns")
	tm.Press("right", "right")
	tm.WaitFor("E3     │ fx =B3*D3")
	tm.Press("alt+insert")
	tm.WaitFor("5 rows × 6 columns")
	tm.WaitFor("Cell E3")
	tm.Press("alt+backspace")
	tm.WaitFor("5 rows × 5 columns")
	tm.Press("left", "left", "alt+backspace")
	tm.WaitFor("5 rows × 4 columns")
	tm.Press("ctrl+z", "ctrl+z", "ctrl+z", "ctrl+z")
	tm.WaitGone("Ledger.md ●")

	tm.Press("ctrl+g")
	tm.Type("A2")
	tm.Press("enter")
	tm.Press("alt+up")
	tm.WaitFor("Cell A2")
	tm.Press("alt+down")
	tm.WaitFor("Cell A3")
	s := tm.WaitFor("3  Pear  │   3 │     2 │     6 │")
	_, apple := find(t, s, "Apple │")
	_, pear := find(t, s, "Pear  │")
	if apple >= pear {
		t.Fatalf("the row did not move down:\n%s", s.Text())
	}
	tm.Press("right", "right", "right")
	tm.WaitFor("D3     │ fx =B3*C3")
	tm.Press("alt+left")
	tm.WaitFor("Cell C3")
	tm.WaitFor("C3     │ fx =B3*D3")
	tm.Press("alt+right")
	tm.WaitFor("D3     │ fx =B3*C3")
	tm.Press("alt+up")
	tm.WaitFor("Cell D2")
	tm.Press("ctrl+home", "alt+delete")
	tm.WaitFor("The header row cannot be deleted")
	tm.WaitFor("Ledger.md ●")
	tm.Press("ctrl+z", "ctrl+z", "ctrl+z", "ctrl+z")
	tm.WaitGone("Ledger.md ●")
	harness.Quit(t, tm)
}

func TestHeaderContextMenusSortAlignAndEdit(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{theme: darkTheme, config: autosaveOff})
	s := tm.Screen()
	bx, by := find(t, s, " B ")
	tm.RightClick(bx+1, by)
	s = tm.WaitFor("Sort Rows by Column, Descending")
	tm.SnapshotPNG("column-menu")
	tm.WaitFor("Range B1:B5")
	for _, entry := range []string{"Insert Column Left", "Delete Column", "Align", "Auto-fit Column Width"} {
		if !s.Contains(entry) {
			t.Fatalf("the column menu lacks %q:\n%s", entry, s.Text())
		}
	}
	tm.Press("esc")
	tm.WaitGone("Sort Rows by Column, Descending")
	tm.RightClick(bx+1, by)
	tm.ClickText("Sort Rows by Column, Descending")
	tm.WaitFor("Sorted rows 3-4 by column B, descending · row 5 kept in place")
	s = tm.WaitFor("4  Apple │   1 │     5 │     5 │")
	_, pear := find(t, s, "Pear  │")
	_, fig := find(t, s, "Fig   │")
	_, apple := find(t, s, "Apple │")
	_, sum := find(t, s, "Sum   │")
	if !(pear < fig && fig < apple && apple < sum) {
		t.Fatalf("rows are not sorted by quantity, descending, above the totals:\n%s", s.Text())
	}
	expectFile(t, tm, "Ledger.md", ledgerBody(
		"| Item  | Qty | Price |       Total |",
		"| ----- | --: | ----: | ----------: |",
		"| Pear  |   3 |     2 |      =B2*C2 |",
		"| Fig   |   2 |     4 |      =B3*C3 |",
		"| Apple |   1 |     5 |      =B4*C4 |",
		"| Sum   |     |       | =SUM(D2:D4) |",
	))
	tm.Press("alt+shift+up")
	tm.WaitFor("Sorted rows 2 and 4 by column B, ascending · row 5 kept in place")
	tm.Press("ctrl+z", "ctrl+z")
	tm.WaitFor("3  Apple │   1 │     5 │     5 │")

	tm.RightClick(bx+1, by)
	tm.ClickText("Align")
	tm.ClickText("Align Column: Center")
	tm.WaitFor("│  3  │")
	tm.Press("alt+l")
	tm.WaitFor("│   3 │")
	tm.Press("alt+l", "alt+l")
	tm.WaitFor("│ 3   │")
	expectFile(t, tm, "Ledger.md", ledgerBody(
		"| Item  | Qty | Price |       Total |",
		"| ----- | :-- | ----: | ----------: |",
		"| Pear  |   3 |     2 |      =B2*C2 |",
		"| Apple |   1 |     5 |      =B3*C3 |",
		"| Fig   |   2 |     4 |      =B4*C4 |",
		"| Sum   |     |       | =SUM(D2:D4) |",
	))

	s = tm.Screen()
	rx, ry := find(t, s, "3  Apple")
	tm.RightClick(rx, ry)
	s = tm.WaitFor("Insert Row Above")
	tm.WaitFor("Range A3:D3")
	if !s.Contains("Move Row Down") || !s.Contains("Delete Row") {
		t.Fatalf("the row menu is incomplete:\n%s", s.Text())
	}
	tm.ClickText("Delete Row")
	tm.WaitFor("4 rows × 4 columns")
	tm.ExpectNoText("Apple")
	cx, cy := find(t, tm.Screen(), "3  Fig")
	tm.RightClick(cx+3, cy)
	tm.WaitFor("Clear Cells")
	tm.ClickText("Clear Cells")
	tm.WaitFor("Cell A3")
	tm.ExpectNoText("Fig")
	tm.Press("ctrl+home")
	tm.Type("Thing")
	tm.Press("enter")
	tm.WaitFor("1  Thing")
	tm.Press("esc")
	tm.WaitFor("| Thing | Qty | Price |")
	quitDiscarding(t, tm)
}
