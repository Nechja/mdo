package mathlines_test

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestQAF4CyclesTheReferenceUnderTheCaret(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{config: autosaveOff})
	jump(tm, "D2")
	tm.Press("f2", "f4")
	tm.WaitFor("fx =B2*$C$2")
	tm.Press("f4")
	tm.WaitFor("fx =B2*C$2")
	tm.Press("f4")
	tm.WaitFor("fx =B2*$C2")
	tm.Press("home", "right", "right", "f4")
	tm.WaitFor("fx =$B$2*$C2")
	tm.Press("end", "f4")
	tm.WaitFor("fx =$B$2*C2 ")
	tm.Type("+")
	tm.Press("down", "shift+down", "f4")
	tm.WaitFor("fx =$B$2*C2+$D$3:$D$4")
	tm.Press("esc")
	s := tm.WaitFor("D2     │ fx =B2*C2 ")
	if !s.Contains("2  Pear  │   3 │     2 │     6 │") {
		t.Fatalf("Esc did not restore the cell exactly:\n%s", s.Text())
	}
	tm.ExpectNoText("Ledger.md ●")
	harness.Quit(t, tm)
}

func TestQATabThenEnterReturnsToTheStartingColumn(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{config: autosaveOff})
	tm.Type("x")
	tm.Press("tab")
	tm.Type("7")
	tm.Press("tab")
	tm.Type("8")
	tm.Press("enter")
	tm.WaitFor("2  x     │   7 │     8 │    56 │")
	tm.WaitFor("Cell A3")
	tm.Type("y")
	tm.Press("enter")
	tm.WaitFor("Cell A4")
	tm.Press("right")
	tm.Type("1")
	tm.Press("tab")
	tm.WaitFor("Cell C4")
	tm.Press("up")
	tm.Type("2")
	tm.Press("enter")
	tm.WaitFor("Cell C4")
	quitDiscarding(t, tm)
}

func TestQANameBoxSelectsRangesSheetsAndClosesOnBadInput(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{}, "Linked.md", linkedSheets, "6")
	tm.Press("ctrl+g")
	tm.Type("b2:a3")
	tm.Press("enter")
	tm.WaitFor("Range A2:B3")
	tm.Press("ctrl+g")
	tm.Type("zz9")
	tm.Press("enter")
	s := tm.WaitFor("No such cell: zz9")
	if !s.Contains("A2:B3  │ fx") || !s.Contains("Range A2:B3") {
		t.Fatalf("a bad address closes the name box and leaves the selection alone:\n%s", s.Text())
	}
	tm.Press("ctrl+g")
	tm.Type("report!b3")
	tm.Press("enter")
	tm.WaitFor("B3     │ fx =SUM(Data!B2:B4)+B2")
	tm.WaitFor("3 rows × 2 columns")
	tm.Press("ctrl+g")
	tm.Type("nowhere!A1")
	tm.Press("enter")
	tm.WaitFor("No sheet is named nowhere")
	tm.Press("esc")
	s = tm.WaitFor("B3     │ fx =SUM(Data!B2:B4)+B2")
	if !s.Contains("Cell B3") {
		t.Fatalf("Esc in the name box moved the selection:\n%s", s.Text())
	}
	harness.Quit(t, tm)
}

func TestQAPastingLinesIntoTheCellEditorStaysInTheCell(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{config: autosaveOff})
	tm.Press("f2")
	tm.Paste("two\nlines\tand tab\n")
	tm.WaitFor("fx Peartwo<br>lines and tab")
	tm.Press("enter")
	s := tm.WaitFor("2  Peartwo<br>lines and tab │   3 │")
	if !s.Contains("3  Apple") || !s.Contains("5 rows × 4 columns") {
		t.Fatalf("a multi-line paste into the editor spilled into other cells:\n%s", s.Text())
	}
	quitDiscarding(t, tm)
}

func TestQAUndoSelectsWhatItChanged(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{config: autosaveOff})
	jump(tm, "C3")
	tm.Type("50")
	tm.Press("enter")
	tm.WaitFor("3  Apple │   1 │    50 │    50 │")
	jump(tm, "A2")
	tm.Press("ctrl+z")
	tm.WaitFor("3  Apple │   1 │     5 │     5 │")
	tm.WaitFor("Cell C3")
	tm.Press("ctrl+y")
	tm.WaitFor("3  Apple │   1 │    50 │    50 │")
	tm.WaitFor("Cell C3")
	tm.Press("ctrl+z")
	tm.WaitFor("3  Apple │   1 │     5 │     5 │")
	tm.Press("esc")
	tm.WaitFor("# Ledger")
	tm.Press("ctrl+home")
	tm.Type("Z")
	tm.WaitFor("Z# Ledger")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("ctrl+z")
	s := tm.WaitFor("Undid a change outside this sheet")
	if !s.Contains("Cell A2") {
		t.Fatalf("an undo outside the sheet moved the selection:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("# Ledger")
	tm.ExpectNoText("Z# Ledger")
	tm.ExpectNoText("Ledger.md ●")
	harness.Quit(t, tm)
}

func TestQAInsertingWithARangeAddsThatManyAndRefusalsAreExplained(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{config: autosaveOff})
	tm.Press("down", "shift+down", "alt+r")
	tm.WaitFor("7 rows × 4 columns")
	s := tm.WaitFor("Range A5:A6")
	if !s.Contains("7  Sum   │     │       │    19 │") {
		t.Fatalf("two selected rows must insert two rows and keep the total:\n%s", s.Text())
	}
	tm.Press("ctrl+z")
	tm.WaitFor("5 rows × 4 columns")
	tm.Press("ctrl+z")
	tm.WaitFor("Nothing to undo")
	jump(tm, "B1")
	tm.Press("shift+right", "alt+c")
	tm.WaitFor("5 rows × 6 columns")
	tm.WaitFor("Range D1:E1")
	tm.Press("ctrl+z")
	tm.WaitFor("5 rows × 4 columns")
	tm.Press("ctrl+home", "insert")
	tm.WaitFor("Rows cannot go above the header row")
	tm.Press("down", "alt+up")
	tm.WaitFor("The header row stays on top")
	tm.Press("alt+left")
	tm.WaitFor("This is already the first column")
	tm.Press("ctrl+end", "alt+down")
	tm.WaitFor("This row cannot move further down")
	tm.Press("alt+right")
	s = tm.WaitFor("This is already the last column")
	if !s.Contains("5 rows × 4 columns") {
		t.Fatalf("a refused edit changed the sheet:\n%s", s.Text())
	}
	tm.ExpectNoText("Ledger.md ●")
	harness.Quit(t, tm)
}

func TestQAClipboardValuesMovesAndGrowth(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{config: autosaveOff})
	tm.Press("shift+right", "shift+right", "shift+right", "shift+down", "ctrl+c")
	tm.ExpectClipboard("Pear\t3\t2\t6\nApple\t1\t5\t5")
	jump(tm, "D2")
	palette(tm, "copy values only")
	tm.WaitFor("Copied the values of D2")
	jump(tm, "A5")
	tm.Press("ctrl+v")
	tm.WaitFor("A5     │ fx 6")
	tm.Press("ctrl+z")
	tm.WaitFor("5  Sum   │")

	jump(tm, "D2")
	tm.Press("ctrl+x")
	tm.WaitFor("Cut D2, paste to move it")
	jump(tm, "A5")
	tm.Press("ctrl+v")
	tm.WaitFor("A5     │ fx =B2*C2")
	tm.WaitFor("2  Pear  │   3 │     2 │       │")
	tm.Press("ctrl+z")
	tm.WaitFor("2  Pear  │   3 │     2 │     6 │")

	jump(tm, "C4")
	tm.Paste("a,\"b \"\"q\"\"\",c\r\n1,\"line1\nline2\",=A2&\"!\"\r\n9,8,7\r\n")
	tm.WaitFor("Pasted C4:E6")
	s := tm.WaitFor("6 rows × 5 columns")
	for _, row := range []string{"│     a │          b \"q\" │ c     │", "│     1 │ line1<br>line2 │ Pear! │", "6        │     │     9 │              8 │     7 │"} {
		if !s.Contains(row) {
			t.Fatalf("pasted CSV is wrong (%q):\n%s", row, s.Text())
		}
	}
	tm.Press("ctrl+z")
	s = tm.WaitFor("5 rows × 4 columns")
	if !s.Contains("4  Fig   │   2 │     4 │     8 │") {
		t.Fatalf("one undo did not take back the whole paste:\n%s", s.Text())
	}
	tm.ExpectNoText("Ledger.md ●")
	harness.Quit(t, tm)
}

func TestQANarrowTerminalsKeepTheSelectionSummary(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{cols: 40, rows: 10}, "Run.md", running, "5")
	tm.Press("right", "shift+down", "shift+right")
	s := tm.WaitFor("Range B2:C3")
	if !s.Contains("SUM 110") {
		t.Fatalf("the selection summary vanished at 40 columns:\n%s", s.Text())
	}
	harness.Quit(t, tm)
}

func TestQAHeaderOnlyAndQuotedTablesCanBeEditedGrownAndNamed(t *testing.T) {
	t.Parallel()
	doc := "# Head\n\n| a | b |\n|---|---|\n\n> | q | r |\n> |---|---|\n> | 1 | 2 |\n"
	tm := openFileGrid(t, setup{}, "Head.md", doc, "8")
	tm.Type("zz")
	tm.Press("enter", "alt+r", "alt+n")
	tm.WaitFor("Name This Sheet")
	tm.Type("qq")
	tm.Press("enter")
	tm.WaitFor("Table 1   qq")
	tm.Press("alt+pgup")
	tm.WaitFor("1 rows × 2 columns")
	tm.WaitFor("Cell A1")
	tm.Press("alt+r")
	tm.WaitFor("2 rows × 2 columns")
	want := "# Head\n\n| a | b |\n|---|---|\n|   |   |\n\n> <!-- sheet: qq -->\n> | q  | r |\n> |----|---|\n> | zz | 2 |\n> |    |   |\n"
	expectSaved(t, tm, "Head.md", want, "a header-only table and a quoted table after edits")
	harness.Quit(t, tm)
}
