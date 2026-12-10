package mathlines_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestQA2CSVEdgeCasesSurviveImportAndExport(t *testing.T) {
	t.Parallel()
	var big strings.Builder
	big.WriteString("id,value\r\n")
	for i := 1; i <= 10000; i++ {
		fmt.Fprintf(&big, "%d,%d\r\n", i, i*2)
	}
	tm := start(t, setup{cols: 100, rows: 20, files: map[string]string{
		"Notes.md": "# Notes\n",
		"odd.csv":  "\xEF\xBB\xBFName,Note,Qty\r\n\"Ann\",\"two\r\nlines\",3\r\nBob,short\r\nCy,\"a \"\"q\"\" | pipe\",4,extra\r\n\r\n,,\r\n",
		"big.csv":  big.String(),
	}, args: []string{"Notes.md"}, config: autosaveOff})
	tm.WaitFor("# Notes")

	palette(tm, "import csv/tsv as a new document")
	tm.WaitFor("Pick a .csv or .tsv file")
	tm.Type("odd.csv")
	tm.Press("enter")
	s := tm.WaitFor("Imported 4 rows × 4 columns from odd.csv")
	for _, row := range []string{"│ 1  Name │ Note         │ Qty │       │", "│ 2  Ann  │ two<br>lines │   3 │       │", "│ 3  Bob  │ short        │     │       │", "│ 4  Cy   │ a \"q\" | pipe │   4 │ extra │"} {
		if !s.Contains(row) {
			t.Fatalf("BOM, CRLF, quoted newline or ragged row imported wrongly (%q):\n%s", row, s.Text())
		}
	}
	palette(tm, "export sheet to csv (values)")
	tm.WaitFor("Save as")
	tm.Press("ctrl+a")
	tm.Type("out.csv")
	tm.Press("enter")
	tm.WaitFor("Exported Table 1 to out.csv")
	want := "Name,Note,Qty,\nAnn,\"two\nlines\",3,\nBob,short,,\nCy,\"a \"\"q\"\" | pipe\",4,extra\n,,,\n"
	if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "out.csv")); got != want {
		t.Fatalf("export of the odd sheet:\n%q\nwant\n%q", got, want)
	}

	palette(tm, "import csv/tsv as a new document")
	tm.WaitFor("Pick a .csv or .tsv file")
	tm.Type("big.csv")
	tm.Press("enter")
	tm.WaitFor("Imported 10000 rows × 2 columns from big.csv")
	tm.Press("ctrl+end")
	tm.WaitFor("Cell B10001")
	tm.WaitFor("10001  10000 │ 20000 │")
	tm.Type("=SUM(B2:B10000)")
	tm.Press("enter", "shift+up")
	tm.WaitFor("SUM 100009998  AVERAGE 50004999  COUNT 2")
	tm.Press("ctrl+q")
	tm.WaitFor("2 files have unsaved changes")
	tm.ClickText("Don't Save")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
}

func TestQA2ExternalChangeWaitsForTheCellEditToFinish(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{cols: 100, rows: 16})
	path := filepath.Join(tm.Dir(), "Budget.md")
	jump(tm, "B2")
	tm.Type("777")
	tm.WaitFor("fx 777")
	harness.WriteFile(t, path, strings.Replace(budget, "| Feb   |", "| FEB   |", 1))
	tm.Press("enter")
	tm.WaitFor("File changed on disk", 15*time.Second)
	tm.ClickText("Merge Both")
	tm.WaitFor("3  FEB")
	tm.WaitFor("│ 2  Jan   │    777 │")

	tm.Press("ctrl+s")
	tm.WaitFor("Saved Budget.md")
	jump(tm, "C2")
	tm.Type("555")
	tm.WaitFor("fx 555")
	moved := strings.Replace(budget, "| Jan   |", "| Dec   |   1 |  1 | =B2-C2 |\n| Jan   |", 1)
	harness.WriteFile(t, path, moved)
	tm.Press("esc")
	s := tm.WaitForFunc("the change on disk", func(s *rig.Screen) bool {
		return s.Contains("File changed on disk") || s.Contains("│ 2  Dec   │")
	}, 15*time.Second)
	if s.Contains("File changed on disk") {
		tm.ClickText("Reload from disk")
	}
	tm.WaitFor("│ 2  Dec   │      1 │     1 │")
	tm.Press("esc")
	harness.Quit(t, tm)
}
