package mdedit_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

const qc6Sheet = "| Month | Income | Costs | Net         |\n| ----- | -----: | ----: | ----------- |\n| Jan   |   1200 |   800 | =B2-C2      |\n| Feb   |   1350 |   790 | =B3-C3      |\n| Total |        |       | =SUM(D2:D3) |\n"

func TestQC6WriteTableRowAndColumnCommandsKeepSheetFormulasPointingAtTheirCells(t *testing.T) {
	t.Parallel()
	cases := []struct {
		command string
		line    int
		col     int
		want    []string
	}{
		{"Insert Row Above", 4, 3, []string{"| Feb   |   1350 |   790 | =B4-C4      |", "| Total |        |       | =SUM(D2:D4) |"}},
		{"Delete Row", 3, 3, []string{"| Feb   |   1350 |   790 | =B2-C2      |", "| Total |        |       | =SUM(D2:D2) |"}},
		{"Move Row Down", 3, 3, []string{"| Feb   |   1350 |   790 | =B2-C2      |", "| Jan   |   1200 |   800 | =B3-C3      |"}},
		{"Insert Column Left", 3, 3, []string{"|     | Jan   |   1200 |   800 | =C2-D2      |", "|     | Total |        |       | =SUM(E2:E3) |"}},
		{"Move Column Right", 3, 12, []string{"| Jan   |   800 |   1200 | =C2-B2      |"}},
	}
	for _, c := range cases {
		t.Run(c.command, func(t *testing.T) {
			t.Parallel()
			e := open(t, qc6Sheet, harness.Launch{Cols: 120})
			e.goTo(c.line, c.col)
			e.palette(c.command)
			got := e.save()
			for _, want := range c.want {
				if !strings.Contains(got, want+"\n") {
					t.Errorf("after %s the file lacks %q:\n%s", c.command, want, got)
				}
			}
			e.discard()
		})
	}
}

func TestQC6WriteSortOnASheetOrdersByValuesKeepsTheTotalRowAndShiftsFormulas(t *testing.T) {
	t.Parallel()
	e := open(t, qc6Sheet, harness.Launch{Cols: 120})
	e.goTo(3, 37)
	e.palette("Sort Rows by Column (Ascending)")
	e.expectSaved("| Month | Income | Costs | Net         |\n| ----- | -----: | ----: | ----------- |\n| Jan   |   1200 |   800 | =B2-C2      |\n| Feb   |   1350 |   790 | =B3-C3      |\n| Total |        |       | =SUM(D2:D3) |\n")
	e.palette("Sort Rows by Column (Descending)")
	e.expectSaved("| Month | Income | Costs | Net         |\n| ----- | -----: | ----: | ----------- |\n| Feb   |   1350 |   790 | =B2-C2      |\n| Jan   |   1200 |   800 | =B3-C3      |\n| Total |        |       | =SUM(D2:D3) |\n")
	e.WaitFor("=SUM(D2:D3) → 960")
	e.quit()
}

func TestQC6OutlineClickRightAfterAnEditJumpsToWhereTheHeadingIsNow(t *testing.T) {
	t.Parallel()
	e := open(t, treeDoc, harness.Launch{})
	e.showOutline()
	e.expectOutline(treeRows...)
	e.Press("esc")
	e.Paste("a\nb\nc\n")
	e.Click(8, outlineTop+5)
	e.at(18, 1)
	e.discard()
}

func TestQC6FormatTableLeavesAHeadingRightAfterTheTableAlone(t *testing.T) {
	t.Parallel()
	e := open(t, "|a|b|\n|-|-|\n|1|2|\n## Next | step\n", harness.Launch{})
	e.goTo(3, 2)
	e.palette("Format Table")
	e.expectSaved("| a   | b   |\n| --- | --- |\n| 1   | 2   |\n## Next | step\n")
	e.quit()
}

func TestQC6EditingATableThatStartsOnAListMarkerKeepsTheListItem(t *testing.T) {
	t.Parallel()
	e := open(t, "- |a|b|\n  |-|-|\n  |1|2|\n", harness.Launch{})
	e.goTo(3, 5)
	e.Type("9")
	e.Press("up", "up")
	e.expectSaved("- |a|b|\n  |-|-|\n  |19|2|\n")
	e.quit()
}

func TestQC6OutlineClickRightAfterAddingAHeadingDoesNotJumpToAnotherHeading(t *testing.T) {
	t.Parallel()
	e := open(t, treeDoc, harness.Launch{})
	e.showOutline()
	e.expectOutline(treeRows...)
	e.Press("esc")
	e.Paste("# New\n")
	e.Click(8, outlineTop+5)
	e.expectOutline(append([]string{"   New"}, treeRows...)...)
	e.at(2, 1)
	e.Click(8, outlineTop+6)
	e.at(16, 1)
	e.discard()
}
