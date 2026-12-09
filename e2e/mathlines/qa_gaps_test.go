package mathlines_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func openFileGrid(t testing.TB, s setup, name, content, line string) *rig.Term {
	t.Helper()
	s.files = map[string]string{name: content}
	s.args = []string{name}
	tm := start(t, s)
	tm.WaitFor(strings.SplitN(content, "\n", 2)[0])
	gotoLine(tm, line)
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	return tm
}

func jump(tm *rig.Term, address string) {
	tm.Press("ctrl+g")
	tm.Type(address)
	tm.Press("enter")
	tm.WaitFor("Cell " + address)
}

func fileOf(t testing.TB, tm *rig.Term, name string) string {
	t.Helper()
	return harness.ReadFile(t, filepath.Join(tm.Dir(), name))
}

func expectSaved(t testing.TB, tm *rig.Term, name, want, context string) {
	t.Helper()
	if got := save(t, tm, name); got != want {
		t.Fatalf("%s:\n%s\nwant\n%s", context, got, want)
	}
}

func TestQAGridEditsKeepTheHandAlignedLayout(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{config: autosaveOff})
	head := "# Budget\n\nBack to [[Roadmap]].\n\n"
	tm.Press("right")
	tm.WaitFor("Cell B2")
	tm.Type("5")
	tm.Press("enter")
	tm.WaitFor("│      5 │   800 │ -795 │")
	expectSaved(t, tm, "Budget.md", head+
		"| Month | Income | Costs | Net        |\n"+
		"|-------|-------:|------:|------------|\n"+
		"| Jan   |      5 |   800 | =B2-C2     |\n"+
		"| Feb   |   1350 |   790 | =B3-C3     |\n"+
		"| Total |        |       | =SUM(D2:D3)|\n", "a shorter value must only change its own cell")

	tm.Press("down")
	tm.WaitFor("Cell B4")
	tm.Type("=B2+B3+1000000")
	tm.Press("enter")
	tm.WaitFor("1001355")
	expectSaved(t, tm, "Budget.md", head+
		"| Month |         Income | Costs | Net        |\n"+
		"|-------|---------------:|------:|------------|\n"+
		"| Jan   |              5 |   800 | =B2-C2     |\n"+
		"| Feb   |           1350 |   790 | =B3-C3     |\n"+
		"| Total | =B2+B3+1000000 |       | =SUM(D2:D3)|\n", "a longer value must widen only its own column")

	jump(tm, "D4")
	tm.Type("=D2")
	tm.Press("enter")
	tm.WaitFor("D4     │ fx =D2")
	tm.Press("alt+l")
	tm.WaitFor("│ 560  │")
	expectSaved(t, tm, "Budget.md", head+
		"| Month |         Income | Costs | Net        |\n"+
		"|-------|---------------:|------:|:-----------|\n"+
		"| Jan   |              5 |   800 | =B2-C2     |\n"+
		"| Feb   |           1350 |   790 | =B3-C3     |\n"+
		"| Total | =B2+B3+1000000 |       | =D2        |\n", "alignment must only rewrite the delimiter cell")

	tm.Press("ctrl+z", "ctrl+z", "ctrl+z", "ctrl+z")
	tm.WaitFor("│   1200 │   800 │ 400 │")
	if got := save(t, tm, "Budget.md"); got != budget {
		t.Fatalf("four undo steps did not restore the file byte for byte:\n%s", got)
	}
	harness.Quit(t, tm)
}

const nestedTables = "# Nested\n\n> | A | B |\n> |---|---|\n> | 1 | =A2*2 |\n\n- item\n- | C | D |\n  |---|---|\n  | 3 | =A2+1 |\n\nEnd\n"

func TestQATablesInQuotesAndListItemsAreSheets(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Nested.md": nestedTables}, args: []string{"Nested.md"}})
	tm.WaitFor("> | 1 | =A2*2 → 2 |")
	tm.WaitFor("  | 3 | =A2+1 → 4 |")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.WaitFor("2    1 │   2 │")
	tm.Type("500")
	tm.Press("enter")
	tm.WaitFor("2  500 │ 1000 │")
	tm.Press("alt+pgdown")
	tm.WaitFor("2    3 │   4 │")
	tm.Press("right")
	tm.WaitFor("B2     │ fx =A2+1")
	tm.Press("left")
	tm.Type("7")
	tm.Press("enter")
	tm.WaitFor("2    7 │   8 │")
	want := "# Nested\n\n> | A   | B |\n> |-----|---|\n> | 500 | =A2*2 |\n\n- item\n- | C | D |\n  |---|---|\n  | 7 | =A2+1 |\n\nEnd\n"
	expectSaved(t, tm, "Nested.md", want, "cell edits in nested tables")
	tm.Press("alt+r")
	tm.WaitFor("3 rows × 2 columns")
	want = strings.Replace(want, "  | 7 | =A2+1 |\n", "  | 7 | =A2+1 |\n  |   | =A3+1 |\n", 1)
	want = strings.Replace(want, "- | C | D |\n  |---|---|", "- | C | D     |\n  |---|-------|", 1)
	expectSaved(t, tm, "Nested.md", want, "a row inserted in a list table must keep the item's indentation")
	tm.Press("up", "right")
	tm.WaitFor("Cell B2")
	tm.Press("esc")
	s := tm.WaitFor("  | 7 | =A2+1 → 8 |")
	if !s.Contains("> | 500 | =A2*2 → 1000 |") {
		t.Fatalf("the quoted table shows no inline value after leaving the grid:\n%s", s.Text())
	}
	x, y := find(t, s, "=A2+1 → 8")
	tm.ExpectCursorAt(x, y)
	harness.Quit(t, tm)
}

const linkedSheets = `# Linked

<!-- sheet: data -->
| k | v |
|---|---|
| a | 1 |
| b | 2 |
| c | 3 |

<!-- sheet: report -->
| what | value               |
|------|---------------------|
| last | =data!B4            |
| sum  | =SUM(Data!B2:B4)+B2 |
`

func TestQARenamingAndRestructuringASheetRewritesReferencesToIt(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff}, "Linked.md", linkedSheets, "6")
	tm.Press("alt+n")
	tm.WaitFor("Name This Sheet")
	tm.Press("ctrl+a")
	tm.Type("facts")
	tm.Press("enter")
	tm.WaitFor(" facts   report")
	renamed := strings.NewReplacer(
		"sheet: data", "sheet: facts",
		"| value               |", "| value                |",
		"|---------------------|", "|----------------------|",
		"=data!B4            |", "=facts!B4            |",
		"=SUM(Data!B2:B4)+B2 |", "=SUM(facts!B2:B4)+B2 |",
	).Replace(linkedSheets)
	expectSaved(t, tm, "Linked.md", renamed, "renaming a sheet must rewrite references in the other tables")

	tm.Press("insert")
	tm.WaitFor("5 rows × 2 columns")
	tm.Press("alt+pgdown")
	tm.WaitFor("2  last │     3 │")
	tm.WaitFor("3  sum  │     9 │")
	tm.Press("right")
	tm.WaitFor("B2     │ fx =facts!B5")
	tm.Press("down")
	tm.WaitFor("B3     │ fx =SUM(facts!B3:B5)+B2")

	tm.Press("ctrl+z")
	tm.WaitFor("Range B2:B3")
	tm.WaitFor("B2:B3  │ fx =facts!B4")
	tm.Press("ctrl+z")
	tm.WaitFor("B2:B3  │ fx =data!B4")
	tm.WaitFor(" data   report")
	if got := save(t, tm, "Linked.md"); got != linkedSheets {
		t.Fatalf("two undo steps did not undo the insert and the rename everywhere:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestQAPointModeReachesOtherSheets(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff}, "Linked.md", linkedSheets, "13")
	jump(tm, "B3")
	tm.Type("=B2+")
	tm.WaitFor("B3     │ fx =B2+")
	tm.Press("alt+pgup")
	tm.WaitFor("report!B3 │ fx =B2+")
	tm.WaitFor("4 rows × 2 columns")
	tm.Press("down", "right")
	tm.WaitFor("fx =B2+data!B3")
	tm.Press("shift+down")
	s := tm.WaitFor("fx =B2+data!B3:B4")
	if _, _, ok := s.Find("3  sum  │"); ok {
		t.Fatalf("the grid still shows the edited sheet while pointing at another:\n%s", s.Text())
	}
	tm.Type("+")
	tx, ty := find(t, tm.Screen(), "data   report")
	tm.Click(tx+8, ty)
	tm.WaitFor("B3     │ fx =B2+data!B3:B4+")
	tm.WaitFor("3 rows × 2 columns")
	tm.Press("up")
	tm.WaitFor("fx =B2+data!B3:B4+B2")
	tm.Press("backspace", "backspace", "backspace")
	tm.WaitFor("B3     │ fx =B2+data!B3:B4")
	tm.Press("backspace", "backspace", "backspace")
	tm.WaitFor("B3     │ fx =B2+data!B3")
	tm.Press("enter")
	tm.WaitFor("3  sum  │     5 │")
	tm.Press("ctrl+z")
	tm.WaitFor("3  sum  │     9 │")

	tm.Press("up")
	tm.WaitFor("Cell B2")
	tm.Type("=")
	tm.Press("alt+pgup")
	tm.WaitFor("report!B2 │ fx =")
	dx, dy := find(t, tm.Screen(), "3  b")
	tm.Click(dx+9, dy)
	tm.WaitFor("fx =data!B3")
	tm.Press("esc")
	s = tm.WaitFor("B2     │ fx =data!B4")
	if !s.Contains("2  last │     3 │") {
		t.Fatalf("Esc while pointing at another sheet did not return to the edited cell untouched:\n%s", s.Text())
	}
	tm.ExpectNoText("Linked.md ●")
	harness.Quit(t, tm)
}

const fillSheet = `# Fill

| n | date       | f     | g |
|---|------------|-------|---|
| 1 | 2026-01-30 | =A2*2 |   |
| 2 | 2026-01-31 |       |   |
|   |            |       |   |
|   |            |       |   |
| 9 |            |       |   |
`

func TestQAFillHandleDragsSeriesAndFormulas(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{theme: darkTheme, config: autosaveOff}, "Fill.md", fillSheet, "5")
	tm.Press("shift+down", "shift+right")
	s := tm.WaitFor("Range A2:B3")
	x, y := find(t, s, "2 │ 2026-01-31")
	hx := x + 15
	focus := color(themeOf(darkTheme).Style(theme.BorderFocused).FG)
	if bg := s.Cell(hx, y).Bg; !bg.Near(focus, 8) {
		t.Fatalf("no fill handle at the selection's corner: background %v, want %v", bg, focus)
	}
	if bg := s.Cell(hx, y-1).Bg; bg.Near(focus, 8) {
		t.Fatalf("the fill handle is drawn on more than the corner")
	}
	tm.Drag(hx, y, hx-6, y+2)
	tm.WaitFor("Filled A2:B5")
	s = tm.WaitFor("Range A2:B5")
	for _, row := range []string{"4    3 │ 2026-02-01 │", "5    4 │ 2026-02-02 │", "6    9 │            │"} {
		if !s.Contains(row) {
			t.Fatalf("dragging the handle down did not continue the series (%q):\n%s", row, s.Text())
		}
	}
	jump(tm, "C2")
	s = tm.Screen()
	x, y = find(t, s, "│   2 │")
	tm.DoubleClick(x+6, y)
	tm.WaitFor("Filled C2:C5")
	s = tm.WaitFor("5    4 │ 2026-02-02 │   8 │")
	if !s.Contains("6    9 │            │     │") {
		t.Fatalf("double-click filled past the neighbouring column's data:\n%s", s.Text())
	}
	tm.Press("down", "down", "down")
	tm.WaitFor("C5     │ fx =A5*2")
	x, y = find(t, tm.Screen(), "│   8 │")
	tm.Drag(x+6, y, x+10, y)
	tm.WaitFor("Filled C5:D5")
	tm.Press("right")
	tm.WaitFor("D5     │ fx =B5*2")
	tm.Press("ctrl+z")
	tm.WaitFor("5    4 │ 2026-02-02 │   8 │     │")
	tm.Press("ctrl+z")
	tm.WaitFor("5    4 │ 2026-02-02 │     │")
	tm.Press("ctrl+z")
	tm.WaitFor("4      │            │     │")
	tm.ExpectNoText("Fill.md ●")

	jump(tm, "D2")
	x, y = find(t, tm.Screen(), "3    2 │")
	tm.DoubleClick(x+7, y)
	tm.WaitFor("A3     │ fx 2")
	tm.Type("7")
	tm.WaitFor("A3     │ fx 27")
	tm.Press("esc")
	s = tm.WaitFor("A3     │ fx 2 ")
	if !s.Contains("4      │") {
		t.Fatalf("double-clicking a cell's border to edit it filled the column instead:\n%s", s.Text())
	}
	tm.ExpectNoText("Fill.md ●")
	harness.Quit(t, tm)
}

func TestQAInlineValuesAreNeverStale(t *testing.T) {
	t.Parallel()
	tm := openBudget(t, setup{config: autosaveOff})
	tm.WaitFor("=SUM(D2:D3) → 960")
	gotoLine(tm, "7")
	tm.Press("end")
	for i := 0; i < len(" |   800 | =B2-C2     |"); i++ {
		tm.Press("left")
	}
	tm.Type("9")
	s := tm.WaitFor("|   12009 |")
	if !s.Contains("=B2-C2 → 11209") || !s.Contains("=SUM(D2:D3) → 11769") {
		t.Fatalf("the frame that shows the keystroke still shows values computed before it:\n%s", s.Text())
	}
	tm.Press("backspace", "backspace", "backspace", "backspace", "backspace")
	s = tm.WaitFor("|    |   800")
	if !s.Contains("=B2-C2 → -800") {
		t.Fatalf("stale value after deleting the input:\n%s", s.Text())
	}
	tm.Press("ctrl+z")
	s = tm.WaitFor("|   12009 |")
	if !s.Contains("=B2-C2 → 11209") {
		t.Fatalf("stale value after undo:\n%s", s.Text())
	}
	quitDiscarding(t, tm)
}

const running = `# Run

| Item | Amount | Running     | Share        |
|------|-------:|------------:|-------------:|
| c    |     30 | =B2         | =B2/$B$5     |
| a    |     10 | =C2+B3      | =B3/$B$5     |
| b    |     20 | =C3+B4      | =B4/$B$5     |
| Sum  | =SUM(B2:B4) |        |              |
`
