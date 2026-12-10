package mdedit_test

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJAHandTypedTableRowStartingWithAPipeFillsTheEmptyRow(t *testing.T) {
	t.Parallel()
	e := open(t, "", harness.Launch{})
	e.Type("| Item | Qty |")
	e.Press("enter")
	e.Type("|---|---|")
	e.Press("enter")
	e.expectRows("| Item | Qty |", "| ---- | --- |", "|      |     |")
	e.Type("| Scarf | 2 |")
	e.Press("enter")
	e.expectRows("| Item  | Qty |", "| ----- | --- |", "| Scarf | 2   |", "|       |     |")
	e.Type("| Hat | 1 |")
	e.Press("enter")
	e.expectRows("| Item  | Qty |", "| ----- | --- |", "| Scarf | 2   |", "| Hat   | 1   |", "|       |     |")
	e.discard()
}

func TestUJAPipeTypedAtTheEndOfACellStepsOverTheExistingOne(t *testing.T) {
	t.Parallel()
	e := open(t, "| a | b |\n|---|---|\n| x | 1 |\n", harness.Launch{})
	e.goTo(3, 4)
	e.Type("|")
	e.at(3, 6)
	e.expectRow(2, "| x | 1 |")
	e.discard()
}

func TestUJAPipeTypedInsideAFilledCellStaysText(t *testing.T) {
	t.Parallel()
	e := open(t, "| ab | 1 |\n|---|---|\n| xy | 2 |\n", harness.Launch{})
	e.goTo(3, 4)
	e.Type("|")
	e.expectRow(2, "| x|y | 2 |")
	e.discard()
}

func TestUJAnEscapedPipeTypedAtTheEndOfACellStaysInTheCell(t *testing.T) {
	t.Parallel()
	e := open(t, "| a | b |\n|---|---|\n| x\\ | 1 |\n", harness.Launch{})
	e.goTo(3, 5)
	e.Type("|")
	e.expectRow(2, "| x\\| | 1 |")
	e.discard()
}
