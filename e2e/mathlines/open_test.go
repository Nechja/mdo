package mathlines_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

const twoTables = `# Two

Intro.

<!-- sheet: prices -->
| Item | Price |
| ---- | ----: |
| Tea  |     3 |
| Cake |     5 |

Between.

| Item | Qty | Cost             |
| ---- | --: | ---------------: |
| Tea  |   2 | =B2*prices!B2    |
| Cake |   4 | =B3*prices!B3    |
| All  |     | =SUM(C2:C3)      |
`

const noTables = "# Notes\n\nNothing tabular here.\n"

func TestOpenSheetAtTheCursorByKeyMenuAndPalette(t *testing.T) {
	t.Parallel()
	tm := openBudget(t, setup{config: autosaveOff})
	original := harness.ReadFile(t, filepath.Join(tm.Dir(), "Budget.md"))
	gotoLine(tm, "8")
	tm.Press("home")
	for i := 0; i < 14; i++ {
		tm.Press("right")
	}
	tm.WaitFor("Ln 8, Col 15")
	tm.Press("alt+a")
	s := tm.WaitFor("Cell B3")
	if !strings.Contains(s.Line(0), " Go  Mathlines  Help") {
		t.Fatalf("the Mathlines menu is not in the menu bar: %q", s.Line(0))
	}
	if s.Contains("Back to [[Roadmap]]") {
		t.Fatalf("the Write editor is still drawn under the grid:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("Back to [[Roadmap]].")
	tm.WaitFor("Ln 8, Col 13")

	clickMenu(t, tm, "View")
	tm.WaitFor("Open As")
	x, y := find(t, tm.Screen(), "Open Sheet")
	if line := tm.Screen().Line(y); !strings.Contains(line, "Alt+A") {
		t.Fatalf("the View menu entry shows no shortcut: %q", line)
	}
	tm.Click(x, y)
	tm.WaitFor("Cell B3")
	tm.Press("ctrl+e")
	tm.WaitFor("Back to [[Roadmap]].")

	clickMenu(t, tm, "View")
	tm.ClickText("Open As")
	tm.WaitFor("Write")
	tm.ClickText("  Mathlines")
	tm.WaitFor("Cell B3")
	tm.ClickText("¶ Write")
	tm.WaitFor("Back to [[Roadmap]].")

	palette(tm, "open sheet")
	tm.WaitFor("Cell B3")
	tm.Press("esc")
	tm.WaitFor("Back to [[Roadmap]].")
	tm.ExpectNoText("Budget.md ●")
	if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "Budget.md")); got != original {
		t.Fatalf("opening and leaving the grid changed the file:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestOpenSheetOffersAPickerOutsideATable(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Two.md": twoTables}, args: []string{"Two.md"}})
	tm.WaitFor("# Two")
	tm.Press("alt+a")
	s := tm.WaitFor("Pick a table of this document")
	tm.SnapshotPNG("picker")
	if !s.Contains("prices") || !s.Contains("Table 2") || !s.Contains("3 rows × 2 columns · line 6") {
		t.Fatalf("the picker does not describe both tables:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Pick a table of this document")
	tm.WaitFor("Ln 1, Col 1")

	tm.Press("alt+a")
	tm.WaitFor("Pick a table of this document")
	tm.Type("table")
	tm.Press("enter")
	s = tm.WaitFor("Cell A2")
	tm.WaitFor("4 rows × 3 columns")
	if !s.Contains("Cost") {
		t.Fatalf("the second table is not the one shown:\n%s", s.Text())
	}
	tm.Press("alt+a")
	tm.WaitFor("Pick a table of this document")
	tm.Type("prices")
	tm.Press("enter")
	tm.WaitFor("3 rows × 2 columns")
	harness.Quit(t, tm)
}

func TestOpenSheetCreatesOneWhenTheDocumentHasNone(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Notes.md": noTables}, args: []string{"Notes.md"}, config: autosaveOff})
	tm.WaitFor("# Notes")
	clickMenu(t, tm, "View")
	tm.WaitFor("Open As")
	tm.ClickText("Open As")
	tm.WaitFor("Write")
	tm.Press("esc", "esc")
	tm.WaitGone("Open As")

	tm.Press("ctrl+end")
	tm.Press("alt+a")
	tm.WaitFor("Size (columns x rows)")
	tm.SnapshotPNG("new-sheet-prompt")
	tm.Press("esc")
	tm.WaitGone("Size (columns x rows)")
	tm.ExpectNoText("Notes.md ●")

	tm.Press("alt+a")
	tm.WaitFor("Size (columns x rows)")
	tm.Press("ctrl+a")
	tm.Type("lots")
	tm.Press("enter")
	tm.WaitFor("Type columns x rows, up to 52x2000")
	tm.Press("ctrl+a")
	tm.Type("3x2")
	tm.Press("enter")
	tm.WaitFor("Cell A1")
	tm.WaitFor("3 rows × 3 columns")
	want := noTables + "\n| A   | B   | C   |\n| --- | --- | --- |\n|     |     |     |\n|     |     |     |\n"
	if got := save(t, tm, "Notes.md"); got != want {
		t.Fatalf("file after creating a sheet:\n%q\nwant\n%q", got, want)
	}
	tm.Press("ctrl+z")
	tm.WaitFor("The table is gone, back to Write")
	tm.WaitFor("Nothing tabular here.")
	if got := save(t, tm, "Notes.md"); got != noTables {
		t.Fatalf("undo did not restore the document exactly:\n%q", got)
	}
	harness.Quit(t, tm)
}

func TestNewSpreadsheetFromTheWelcomeScreen(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{config: autosaveOff})
	s := tm.WaitFor("Spreadsheets in markdown tables")
	tm.SnapshotPNG("welcome")
	_, y := find(t, s, "Spreadsheets in markdown tables")
	if line := s.Line(y); !strings.Contains(line, "Mathlines") || !strings.Contains(line, "New Spreadsheet") {
		t.Fatalf("the welcome app row does not offer a new spreadsheet: %q", line)
	}
	tm.ClickText("New Spreadsheet")
	tm.WaitFor("What kind of sheet?")
	tm.Type("inventory")
	tm.Press("enter")
	s = tm.WaitFor("Cell A1")
	tm.SnapshotPNG("starter")
	tm.WaitFor("4 rows × 4 columns")
	if !s.Contains("Item") || !s.Contains("Qty") || !s.Contains("Value") {
		t.Fatalf("the starter sheet is missing:\n%s", s.Text())
	}
	tm.Press("down")
	tm.WaitFor("Cell A2")
	tm.Press("right")
	tm.Type("3")
	tm.Press("tab")
	tm.Type("2.5")
	tm.Press("enter")
	tm.WaitFor("7.5")
	tm.Press("esc")
	tm.WaitFor("=B2*C2 → 7.5")
	quitDiscarding(t, tm)
}

func TestOpenSheetOnTheWelcomeScreen(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{config: autosaveOff})
	tm.WaitFor("Spreadsheets in markdown tables")
	tm.Press("alt+a")
	tm.WaitFor("Cell A1")
	tm.WaitFor("5 rows × 4 columns")
	quitDiscarding(t, tm)
}
