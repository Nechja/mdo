package mathlines_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestExportWritesValuesOrFormulasAndConfirmsOverwrites(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, setup{})
	dir := tm.Dir()
	clickMenu(t, tm, "Mathlines")
	tm.ClickText("Import and Export")
	tm.ClickText("Export Sheet to CSV (Values)…")
	s := tm.WaitFor("Save as")
	if !s.Contains("Ledger-table-1.csv") {
		t.Fatalf("the export prompt does not suggest a file name:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Save as")
	if _, err := os.Stat(filepath.Join(dir, "Ledger-table-1.csv")); err == nil {
		t.Fatalf("a cancelled export wrote a file")
	}
	palette(tm, "export sheet to csv (values)")
	tm.WaitFor("Save as")
	tm.Press("enter")
	tm.WaitFor("Exported Table 1 to Ledger-table-1.csv")
	values := "Item,Qty,Price,Total\nPear,3,2,6\nApple,1,5,5\nFig,2,4,8\nSum,,,19\n"
	if got := harness.ReadFile(t, filepath.Join(dir, "Ledger-table-1.csv")); got != values {
		t.Fatalf("exported values:\n%q\nwant\n%q", got, values)
	}

	palette(tm, "export sheet to csv (formulas)")
	tm.WaitFor("Save as")
	tm.Press("enter")
	tm.WaitFor("Replace File?")
	tm.Press("esc")
	tm.WaitGone("Replace File?")
	if got := harness.ReadFile(t, filepath.Join(dir, "Ledger-table-1.csv")); got != values {
		t.Fatalf("a declined overwrite changed the file:\n%q", got)
	}
	palette(tm, "export sheet to csv (formulas)")
	tm.WaitFor("Save as")
	tm.Press("enter")
	tm.WaitFor("Replace File?")
	tm.ClickText("Replace  ")
	tm.WaitGone("Replace File?")
	formulas := "Item,Qty,Price,Total\nPear,3,2,=B2*C2\nApple,1,5,=B3*C3\nFig,2,4,=B4*C4\nSum,,,=SUM(D2:D4)\n"
	tm.WaitForFunc("the formulas export on disk", func(*rig.Screen) bool {
		data, err := os.ReadFile(filepath.Join(dir, "Ledger-table-1.csv"))
		return err == nil && string(data) == formulas
	})

	tm.Press("esc")
	tm.WaitFor("# Ledger")
	palette(tm, "export sheet to csv (values)")
	tm.WaitFor("Save as")
	tm.Press("ctrl+a")
	tm.Type("out/ledger.tsv")
	tm.Press("enter")
	tm.WaitFor("Exported Table 1 to out/ledger.tsv")
	if got, want := harness.ReadFile(t, filepath.Join(dir, "out", "ledger.tsv")), strings.ReplaceAll(values, ",", "\t"); got != want {
		t.Fatalf("exported TSV:\n%q\nwant\n%q", got, want)
	}
	gotoLine(tm, "1")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("export sheet to csv")
	tm.WaitFor("No matching commands")
	tm.Press("esc")
	tm.WaitGone("Command Palette")
	harness.Quit(t, tm)
}

func TestImportCreatesATableHereOrANewDocument(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{
		"Notes.md":       "# Notes\n\nBefore.\nAfter.\n",
		"data/fruit.csv": "Fruit,Count,Note\nPear,3,\"sweet, soft\"\nFig,12,a|b\n",
		"tabs.tsv":       "K\tV\nx\t1\ny\t=B2+1\n",
	}, args: []string{"Notes.md"}, config: autosaveOff})
	tm.WaitFor("# Notes")
	gotoLine(tm, "3")
	clickMenu(t, tm, "File")
	tm.ClickText("Import and Export Sheets")
	tm.ClickText("Import CSV/TSV as a Table Here…")
	tm.WaitFor("Pick a .csv or .tsv file")
	tm.WaitFor("fruit.csv")
	tm.WaitFor("tabs.tsv")
	tm.Type("nope.csv")
	tm.WaitFor("Import nope.csv")
	tm.Press("enter")
	tm.WaitGone("Pick a .csv or .tsv file")
	tm.Press("enter")
	tm.WaitFor("No such file")
	tm.Press("esc")
	tm.WaitGone("No such file")
	tm.ExpectNoText("Notes.md ●")

	palette(tm, "import csv/tsv as a table here")
	tm.WaitFor("Pick a .csv or .tsv file")
	tm.Type("data/fruit.csv")
	tm.Press("enter")
	tm.WaitFor("Imported 2 rows × 3 columns from fruit.csv")
	s := tm.WaitFor("Cell A2")
	if !s.Contains("2  Pear  │     3 │ sweet, soft │") || !s.Contains("3  Fig   │    12 │ a|b         │") {
		t.Fatalf("the imported sheet is wrong:\n%s", s.Text())
	}
	want := "# Notes\n\nBefore.\n\n" +
		"| Fruit | Count | Note        |\n" +
		"| ----- | ----: | ----------- |\n" +
		"| Pear  |     3 | sweet, soft |\n" +
		"| Fig   |    12 | a\\|b        |\n" +
		"\nAfter.\n"
	if got := save(t, tm, "Notes.md"); got != want {
		t.Fatalf("file after the import:\n%s\nwant\n%s", got, want)
	}
	tm.Press("ctrl+z")
	tm.WaitFor("The table is gone, back to Write")
	tm.WaitFor("Before.")
	if got := save(t, tm, "Notes.md"); got != "# Notes\n\nBefore.\nAfter.\n" {
		t.Fatalf("undo did not remove the imported table in one step:\n%s", got)
	}

	palette(tm, "import csv/tsv as a new document")
	tm.WaitFor("Pick a .csv or .tsv file")
	tm.Type("tabs.tsv")
	tm.Press("enter")
	tm.WaitFor("Imported 2 rows × 2 columns from tabs.tsv")
	s = tm.WaitFor("3  y   │   2 │")
	if !s.Contains("Untitled") {
		t.Fatalf("the import did not open a new document:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("=B2+1 → 2 |")
	quitDiscarding(t, tm)
}
