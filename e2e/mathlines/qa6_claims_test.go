package mathlines_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestQA6ALongFunctionHintStillShowsInANarrowFormulaBar(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{config: autosaveOff, cols: 80, rows: 24})
	tm.Type("=SUMIFS(")
	tm.WaitForFunc("the SUMIFS hint in the formula bar", func(s *rig.Screen) bool {
		_, y, ok := s.Find("SUMIFS(sum_range")
		return ok && y == 2
	})
	tm.Press("escape")
	tm.WaitGone("SUMIFS(sum_range")
	tm.WaitFor("fx Jan")
	harness.Quit(t, tm)
}

func TestQA6AGermanDocumentReadsDecimalCommasInsideFormulas(t *testing.T) {
	t.Parallel()
	doc := "---\nnumber_locale: de\n---\n# Rechnung\n\n| Posten | Betrag |\n| --- | --: |\n| Netto | 1.000,00 |\n| Brutto | =B2*1,19 |\n| Gerundet | =ROUND(2,5;0) |\n"
	tm := start(t, setup{files: map[string]string{"R.md": doc}, args: []string{"R.md"}, config: autosaveOff})
	tm.WaitFor("=B2*1,19 → 1.190,00")
	tm.WaitFor("=ROUND(2,5;0) → 3")
	gotoLine(tm, "8")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("down", "down", "right")
	tm.WaitFor("Cell B4")
	tm.Type("=B2*0,075")
	tm.Press("tab")
	tm.WaitFor("75,00 │")
	tm.WaitFor("1.190,00 │")
	quitDiscarding(t, tm)
}

func TestQA6EditingACompactTableKeepsItCompactWithoutTrailingPadding(t *testing.T) {
	t.Parallel()
	doc := "|Item|Cost|\n|-|-:|\n|Tea|1200|\n|Cake|=SUM(1,2)|\n"
	tm := start(t, setup{files: map[string]string{"T.md": doc}, args: []string{"T.md"}, config: autosaveOff})
	tm.WaitFor("|Item|Cost|")
	gotoLine(tm, "3")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("right")
	tm.Type("7")
	tm.Press("down")
	tm.Type("9")
	tm.Press("up")
	tm.WaitFor("Cell B2")
	tm.Press("escape")
	tm.WaitGone("Cell B2")
	if got := save(t, tm, "T.md"); got != "|Item|Cost|\n|-|-:|\n|Tea|7|\n|Cake|9|\n" {
		t.Fatalf("the edited cells were padded to their old widths:\n%q", got)
	}
	harness.Quit(t, tm)
}

func TestQA6RightClickingATableInWriteOffersToOpenItAsASheet(t *testing.T) {
	t.Parallel()
	tm := openBudget(t, setup{config: autosaveOff, cols: 80, rows: 24})
	s := tm.Screen()
	x, y := find(t, s, "Back to")
	tm.RightClick(x+2, y)
	tm.WaitFor("Select All")
	tm.ExpectNoText("Open Sheet")
	tm.Press("escape")
	tm.WaitGone("Select All")
	x, y = find(t, s, "1350")
	tm.RightClick(x+1, y)
	tm.WaitFor("Open Sheet")
	tm.ClickText("Open Sheet")
	tm.WaitFor("Cell B3")
	harness.Quit(t, tm)
}

const qa6TwoSheets = `<!-- sheet: prices -->
| Item  | Price |
| ----- | ----: |
| Pear  |     2 |
| Apple |     5 |
| Sum   | =SUM(B2:B3) |

<!-- sheet: orders -->
| Item | Qty |
| ---- | --: |
| Pear |   3 |
`

func TestQA6AnUnusedNewRowDisappearsWhenYouSwitchToAnotherSheet(t *testing.T) {
	t.Parallel()
	for _, byMouse := range []bool{false, true} {
		t.Run(map[bool]string{false: "keys", true: "mouse"}[byMouse], func(t *testing.T) {
			t.Parallel()
			tm := start(t, setup{files: map[string]string{"Shop.md": qa6TwoSheets}, args: []string{"Shop.md"}, config: autosaveOff})
			tm.WaitFor("<!-- sheet: prices -->")
			gotoLine(tm, "5")
			tm.Press("alt+a")
			tm.WaitFor("Cell A3")
			tm.Press("enter")
			tm.Press("tab")
			tm.Type("6")
			tm.Press("enter")
			tm.WaitFor("5 rows × 2 columns")
			tm.WaitFor("Cell A4")
			if byMouse {
				tm.ClickText("orders")
			} else {
				tm.Press("alt+pgdown")
			}
			tm.WaitFor("2 rows × 2 columns")
			tm.Press("alt+pgup")
			tm.WaitFor("4 rows × 2 columns")
			got := save(t, tm, "Shop.md")
			if !strings.Contains(got, "| Apple |     6 |\n| Sum   | =SUM(B2:B3) |\n") {
				t.Fatalf("the unused row stayed in the first sheet:\n%s", got)
			}
			harness.Quit(t, tm)
		})
	}
}

func TestQA6AnUnusedNewRowLeavesAHandWrittenTableExactlyAsItWas(t *testing.T) {
	t.Parallel()
	doc := "|Item|Qty|\n|-|-:|\n|Pens|2|\n|Ink|4|\n"
	tm := start(t, setup{files: map[string]string{"T.md": doc}, args: []string{"T.md"}, config: autosaveOff})
	tm.WaitFor("|Item|Qty|")
	gotoLine(tm, "4")
	tm.Press("alt+a")
	tm.WaitFor("Cell A3")
	tm.Press("enter")
	tm.Press("tab")
	tm.Type("9")
	tm.Press("enter")
	tm.WaitFor("4 rows × 2 columns")
	tm.Press("up")
	tm.WaitFor("3 rows × 2 columns")
	if got := save(t, tm, "T.md"); got != "|Item|Qty|\n|-|-:|\n|Pens|2|\n|Ink|9|\n" {
		t.Fatalf("adding and dropping a spare row reformatted the table:\n%q", got)
	}
	harness.Quit(t, tm)
}

func TestQA6TotalsKeepTheThousandsGroupingAndDecimalsOfTheirInputs(t *testing.T) {
	t.Parallel()
	doc := "| Item | Amount |\n| ---- | -----: |\n| Rent | 1,234.50 |\n| Food | 99.9 |\n| Sum | =SUM(B2:B3) |\n"
	tm := start(t, setup{files: map[string]string{"T.md": doc}, args: []string{"T.md"}, config: autosaveOff})
	tm.WaitFor("=SUM(B2:B3) → 1,334.40")
	gotoLine(tm, "3")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.WaitFor("1,334.40 │")
	harness.Quit(t, tm)
}

func TestQA6AltSpaceSelectsTheRowAndCtrlSpaceTheColumn(t *testing.T) {
	t.Parallel()
	for _, kitty := range []bool{false, true} {
		t.Run(map[bool]string{false: "legacy", true: "kitty"}[kitty], func(t *testing.T) {
			t.Parallel()
			tm := openGrid(t, setup{config: autosaveOff, kitty: kitty})
			tm.Press("right")
			tm.WaitFor("Cell B2")
			tm.Press("alt+space")
			tm.WaitFor("Range A2:D2")
			tm.WaitFor("Ctrl+Space selects a column")
			tm.Press("esc")
			tm.WaitFor("Esc again returns to Write")
			tm.WaitFor("Cell A2")
			tm.Press("right")
			tm.WaitFor("Cell B2")
			tm.Press("ctrl+space")
			tm.WaitFor("Range B1:B4")
			if kitty {
				tm.WaitFor("Shift+Space selects a row")
			} else {
				tm.WaitFor("Alt+Space selects a row")
			}
			tm.Press("esc")
			tm.WaitFor("Cell B1")
			harness.Quit(t, tm)
		})
	}
}

func TestQA6DuplicatingASheetKeepsTheNumbersOfTheOtherSheets(t *testing.T) {
	t.Parallel()
	doc := "| A | B |\n|---|---|\n| 1 | 2 |\n\nMiddle.\n\n| X | Y |\n|---|---|\n| 9 | 8 |\n"
	tm := start(t, setup{files: map[string]string{"T.md": doc}, args: []string{"T.md"}, config: autosaveOff})
	tm.WaitFor("Middle.")
	gotoLine(tm, "3")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	palette(tm, "duplicate sheet")
	tm.WaitFor("This is a copy of Table 1")
	tm.WaitFor("Table 1   Table 2   Table 3")
	tm.Press("alt+pgup")
	tm.WaitFor("fx 9")
	want := doc + "\n| A | B |\n|---|---|\n| 1 | 2 |\n"
	if got := save(t, tm, "T.md"); got != want {
		t.Fatalf("the copy did not go after the last sheet:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestQA6TheFirstSheetOfASessionSaysHowToEditAndLeave(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{config: autosaveOff})
	s := tm.WaitFor("Enter edit · = formula · F3 functions · Esc Write")
	_, y := find(t, s, "Table 1")
	if strings.Contains(s.Line(y), "Esc") {
		t.Fatalf("the sheet tab bar should not duplicate the Esc hint:\n%s", s.Text())
	}
	tm.Press("right")
	tm.WaitFor("Cell B2")
	tm.Press("esc")
	tm.WaitGone("Cell B2")
	tm.Press("alt+a")
	tm.WaitFor("Cell B2")
	tm.WaitFor("Enter edit · = formula · F3 functions · Esc Write")
	harness.Quit(t, tm)
}

func TestQA8QuittingDuringACellEditCanFinishTheEditAndSaveIt(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{})
	tm.Type("March")
	tm.WaitFor("fx March")
	tm.Press("ctrl+q")
	tm.WaitFor("Edit in progress")
	tm.ClickText("Finish Edit")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "Budget.md")); !strings.Contains(got, "| March |") {
		t.Fatalf("the finished cell was not saved:\n%s", got)
	}
}

func TestQA8CtrlWInACellEditorClosesTheTabAfterOfferingToFinishTheEdit(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Budget.md": budget, "Other.md": "# Other\n"}, args: []string{"Other.md", "Budget.md"}})
	tm.WaitFor("# Budget")
	gotoLine(tm, "7")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Type("Two words")
	tm.WaitFor("fx Two words")
	tm.Press("ctrl+w")
	tm.WaitFor("Edit in progress")
	if !tm.Screen().Contains("fx Two words") {
		t.Fatalf("Ctrl+W edited the cell instead of closing:\n%s", tm.Screen().Text())
	}
	tm.ClickText("Finish Edit")
	tm.WaitFor("# Other")
	tm.WaitForFunc("the Budget.md tab to close", func(s *rig.Screen) bool { return !strings.Contains(s.Line(1), "Budget.md") })
	if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "Budget.md")); !strings.Contains(got, "| Two words |") {
		t.Fatalf("the finished cell was not saved when the tab closed:\n%s", got)
	}
	harness.Quit(t, tm)
}
