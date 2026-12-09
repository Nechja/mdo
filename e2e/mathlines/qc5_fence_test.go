package mathlines_test

import "testing"

func TestQC5PinTablesInsideQuotedCodeAreNotSheets(t *testing.T) {
	t.Parallel()
	doc := "# Doc\n\n| C |\n|---|\n| =40+2 |\n\n> ```\n> | A | B |\n> |---|---|\n> | 1 | =A2*2 |\n> ```\n"
	tm := start(t, setup{files: map[string]string{"Doc.md": doc}, args: []string{"Doc.md"}, cols: 100, rows: 24})
	s := tm.WaitFor("=40+2 → 42")
	if s.Contains("=A2*2 →") {
		t.Fatalf("quoted code computed as a sheet:\n%s", s.Text())
	}
}

func TestQC5PinTablesInsideListItemCodeAreNotSheets(t *testing.T) {
	t.Parallel()
	doc := "# Doc\n\n| C |\n|---|\n| =40+2 |\n\n1. Step\n\n    ```\n    | A | B |\n    |---|---|\n    | 1 | =A2*2 |\n    ```\n"
	tm := start(t, setup{files: map[string]string{"Doc.md": doc}, args: []string{"Doc.md"}, cols: 100, rows: 24})
	s := tm.WaitFor("=40+2 → 42")
	if s.Contains("=A2*2 →") {
		t.Fatalf("list-item code computed as a sheet:\n%s", s.Text())
	}
}

func TestQC5PinATableAfterAnOverIndentedCloserStaysInsideTheCode(t *testing.T) {
	t.Parallel()
	doc := "# Doc\n\n| C |\n|---|\n| =40+2 |\n\n```\ncode\n    ```\n\n| A | B |\n|---|---|\n| 1 | =A2*2 |\n"
	tm := start(t, setup{files: map[string]string{"Doc.md": doc}, args: []string{"Doc.md"}, cols: 100, rows: 24})
	s := tm.WaitFor("=40+2 → 42")
	if s.Contains("=A2*2 →") {
		t.Fatalf("Write and the sheet disagree about where the code block ends:\n%s", s.Text())
	}
}

func TestAnUnclosedFenceInsideACommentDoesNotHideTheSheetsAfterIt(t *testing.T) {
	t.Parallel()
	doc := "# Doc\n\n<!-- draft\n```\n-->\n\n| C |\n|---|\n| =40+2 |\n\n```\n| A |\n|---|\n| =A2*2 |\n```\n"
	tm := start(t, setup{files: map[string]string{"Doc.md": doc}, args: []string{"Doc.md"}, cols: 100, rows: 24})
	s := tm.WaitFor("=40+2 → 42")
	if s.Contains("=A2*2 →") {
		t.Fatalf("the code block after the sheet was computed:\n%s", s.Text())
	}
}
