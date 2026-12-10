package mathlines_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func insertSheet(t testing.TB, size string) *rig.Term {
	t.Helper()
	tm := start(t, setup{files: map[string]string{"Notes.md": "# Notes\n"}, args: []string{"Notes.md"}, config: autosaveOff})
	tm.WaitFor("# Notes")
	tm.Press("ctrl+end")
	palette(tm, "insert sheet")
	tm.WaitFor("Size (columns x rows)")
	tm.Press("ctrl+a")
	tm.Type(size)
	tm.Press("enter")
	tm.WaitFor("Cell A1")
	return tm
}

func TestUJEnterOnTheLastRowAfterATabRunAlwaysStartsANewRow(t *testing.T) {
	t.Parallel()
	tm := insertSheet(t, "4x6")
	jump(tm, "A6")
	tm.Type("Mean")
	tm.Press("tab")
	tm.Type("=AVERAGE(B2:B5)")
	tm.Press("enter")
	tm.WaitFor("Cell A7")
	tm.Type("SD")
	tm.Press("enter")
	got := save(t, tm, "Notes.md")
	if !strings.Contains(got, "| Mean ") || !strings.Contains(got, "=AVERAGE(B2:B5)") || !strings.Contains(got, "| SD ") {
		t.Fatalf("the SD row must go below the Mean row, not over it:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJANewSheetHasEmptyHeadingsThatInviteTyping(t *testing.T) {
	t.Parallel()
	tm := insertSheet(t, "3x2")
	tm.WaitFor("Type a heading for column A")
	tm.Type("Item")
	tm.Press("tab")
	tm.Type("Amount")
	tm.Press("enter")
	got := save(t, tm, "Notes.md")
	if !strings.Contains(got, "| Item | Amount |     |\n") {
		t.Fatalf("the typed headings replace the empty ones and the rest stay empty:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJInsertTableOpensTheGridLikeInsertSheet(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Notes.md": "# Notes\n"}, args: []string{"Notes.md"}, config: autosaveOff})
	tm.WaitFor("# Notes")
	tm.Press("ctrl+end")
	harness.RunPalette(tm, "insert table", "Insert Table…")
	tm.WaitFor("Columns × rows")
	tm.Press("ctrl+a")
	tm.Type("2x1")
	tm.Press("enter")
	tm.WaitFor("Cell A1")
	tm.WaitFor("2 rows × 2 columns")
	tm.Type("Item")
	tm.Press("tab")
	tm.Type("Cost")
	tm.Press("enter")
	tm.WaitFor("Cell A2")
	got := save(t, tm, "Notes.md")
	if !strings.Contains(got, "| Item ") || !strings.Contains(got, "| Cost ") {
		t.Fatalf("typing in the grid fills the new table's headings:\n%s", got)
	}
	harness.Quit(t, tm)
}

const teamBudget = `# Team

| Item     | Budget | Actual |
|----------|-------:|-------:|
| Travel   |    500 |    420 |
| Training |    300 |    300 |
| Total    | =SUM(B2:B3) | =SUM(C2:C3) |
`

const mergedBudget = `# Team

| Item     | Budget | Actual |
|----------|-------:|-------:|
| Travel   |    500 |    420 |
| Training |    300 |    300 |
| Software |    200 |    150 |
| Total    | =SUM(B2:B3) | =SUM(C2:C3) |
`

func TestUJAReloadThatLeavesARowOutOfTheTotalOffersToExtendIt(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Team.md": teamBudget}, args: []string{"Team.md"}, config: autosaveOff, cols: 140})
	tm.WaitFor("# Team")
	harness.WriteFile(t, filepath.Join(tm.Dir(), "Team.md"), mergedBudget)
	tm.Blur()
	tm.Focus()
	tm.WaitFor("2 totals leave out row 4")
	tm.ClickText("Extend all")
	got := save(t, tm, "Team.md")
	if !strings.Contains(got, "=SUM(B2:B4)") || !strings.Contains(got, "=SUM(C2:C4)") {
		t.Fatalf("the action extends both totals over the new row:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJTheGridMarksATotalThatLeavesOutRowsAndTheCellMenuExtendsIt(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 140}, "Team.md", mergedBudget, "5")
	jump(tm, "C5")
	tm.WaitFor("C5 adds up C2:C3 and leaves out row 4 · the cell menu extends it")
	tm.Press("shift+f10")
	tm.WaitFor("Extend C5 to Include Row 4")
	tm.ClickText("Extend C5 to Include Row 4")
	tm.WaitFor("870")
	got := save(t, tm, "Team.md")
	if !strings.Contains(got, "=SUM(C2:C4)") || !strings.Contains(got, "=SUM(B2:B3)") {
		t.Fatalf("only C5 is extended:\n%s", got)
	}
	harness.Quit(t, tm)
}

const scores = `# Scores

| Name | Points |
| ---- | -----: |
| Ann  |     12 |
| Bob  |      7 |
`

func paletteTop(tm *rig.Term, query string) {
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type(query)
	tm.WaitFor("⌕ " + query)
	tm.WaitFor("Mathlines: ")
	tm.Press("enter")
	tm.WaitGone("─ Command Palette ─")
}

func TestUJThePaletteInASheetFindsRowsAndTotalsByEverydayWords(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 120, rows: 36}, "Scores.md", scores, "5")
	paletteTop(tm, "add row")
	tm.WaitFor("4 rows × 2 columns")
	tm.Press("ctrl+z")
	tm.WaitFor("3 rows × 2 columns")
	paletteTop(tm, "sum")
	tm.WaitFor("4 rows × 2 columns")
	tm.WaitFor("Cell B4")
	got := save(t, tm, "Scores.md")
	if !strings.Contains(got, "| Total |") || !strings.Contains(got, "=SUM(B2:B3)") {
		t.Fatalf("sum adds a total row:\n%s", got)
	}
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("merge")
	s := tm.WaitFor("⌕ merge")
	if strings.Contains(s.Text(), "Mathlines: ") {
		t.Fatalf("merge suggests a sheet command that merges nothing:\n%s", s.Text())
	}
	tm.Press("esc")
	harness.Quit(t, tm)
}

func TestUJAFileLastUsedInTheGridReopensInTheGrid(t *testing.T) {
	t.Parallel()
	home, dir := t.TempDir(), t.TempDir()
	harness.WriteTree(t, dir, map[string]string{"Team.md": teamBudget})
	launch := func() *rig.Term {
		return harness.Start(t, harness.Launch{Cmd: binary, Dir: dir, Home: home, Args: []string{"Team.md"}, Config: autosaveOff})
	}
	tm := launch()
	tm.WaitFor("# Team")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	harness.Quit(t, tm)

	tm = launch()
	tm.WaitFor("Cell A2")
	tm.Press("esc")
	tm.WaitFor("Back to editing text")
	harness.Quit(t, tm)

	tm = launch()
	s := tm.WaitFor("# Team")
	if s.Contains("Cell A2") {
		t.Fatalf("a file left in Write reopens in Write:\n%s", s.Text())
	}
	harness.Quit(t, tm)
}

func TestUJCompareASheetNamesTheChangedCells(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 140, rows: 36}, "Team.md", teamBudget, "5")
	jump(tm, "C3")
	tm.Type("1100")
	tm.Press("enter")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("Compare with Saved")
	tm.WaitFor("Compare with Saved Version")
	tm.Press("enter")
	tm.WaitFor("Team.md · Saved → Now")
	s := tm.WaitFor("Training Actual 300 → 1100")
	if !s.Contains("b take back") {
		t.Fatalf("the cell note pushes out the actions:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Saved → Now")
	quitDiscarding(t, tm)
}

func TestUJANewSpreadsheetSavedFromTheGridReopensInTheGrid(t *testing.T) {
	t.Parallel()
	home, dir := t.TempDir(), t.TempDir()
	launch := func(args ...string) *rig.Term {
		return harness.Start(t, harness.Launch{Cmd: binary, Dir: dir, Home: home, Args: args, Config: autosaveOff})
	}
	tm := launch()
	tm.WaitFor("New Spreadsheet…")
	harness.RunPalette(tm, "new spreadsheet", "New Spreadsheet…")
	tm.WaitFor("What kind of sheet?")
	tm.Type("budget")
	tm.Press("enter")
	tm.WaitFor("Cell B2")
	tm.Press("ctrl+s")
	tm.WaitFor("Budget.md")
	tm.Press("enter")
	tm.WaitGone("Save As")
	harness.Quit(t, tm)

	tm = launch("Budget.md")
	tm.WaitFor("Cell A")
	harness.Quit(t, tm)
}
