package mdedit_test

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJInsertTableSaysTheHeaderRowIsExtra(t *testing.T) {
	t.Parallel()
	e := open(t, "", harness.Launch{})
	e.palette("Insert Table…")
	e.WaitFor("plus a header row on top")
	e.Press("ctrl+a")
	e.Type("2x1")
	e.Press("enter")
	e.expectRows("| Column 1 | Column 2 |", "| -------- | -------- |", "|          |          |")
	e.discard()
}
