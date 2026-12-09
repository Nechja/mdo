package mdedit_test

import (
	"path/filepath"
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
	e.WaitFor("2 rows × 2 columns")
	e.Press("esc")
	e.expectRows("| Column 1 | Column 2 |", "| -------- | -------- |", "|          |          |")
	e.discard()
}

func TestUJLeavingATableWithEnterLeavesABlankLineBeforeTheNextParagraph(t *testing.T) {
	t.Parallel()
	e := open(t, "| a | b |\n|--|--|\n| x | 1 |\n\nafter\n", harness.Launch{})
	e.goTo(3, 4)
	e.Press("enter")
	e.expectRow(3, "|     |     |")
	e.Press("enter")
	e.at(5, 1)
	e.Type("free")
	e.expectSaved("| a   | b   |\n| --- | --- |\n| x   | 1   |\n\nfree\n\nafter\n")
	e.discard()
}

func TestUJWikilinkCompletionWorksInsideATableCell(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "Roadmap.md"), "# Roadmap\n")
	e := openIn(t, dir, "| Item | Link |\n| ---- | ---- |\n| Pen  | x    |\n", harness.Launch{})
	e.goTo(3, 12)
	e.Type("[[Roa")
	e.WaitFor("Roadmap.md")
	e.Press("enter")
	e.expectRows("| Item | Link          |", "| ---- | ------------- |", "| Pen  | x [[Roadmap]] |")
	e.at(3, 23)
	e.discard()
}

func TestUJAnAliasPickedInsideATableCellKeepsTheCell(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "Roadmap.md"), "---\naliases: [Plan]\n---\n# Roadmap\n")
	e := openIn(t, dir, "| Item | Link |\n| ---- | ---- |\n| Pen  | x    |\n", harness.Launch{})
	e.goTo(3, 12)
	e.Type("[[Pla")
	e.WaitFor("Plan")
	e.Press("enter")
	e.expectRows("| Item | Link                |", "| ---- | ------------------- |", "| Pen  | x [[Roadmap\\|Plan]] |")
	e.expectSaved("| Item | Link                |\n| ---- | ------------------- |\n| Pen  | x [[Roadmap\\|Plan]] |\n")
	e.discard()
}
