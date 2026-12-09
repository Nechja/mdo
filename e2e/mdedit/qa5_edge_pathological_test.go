package mdedit_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestQA5PathologicalNoteOpensEditsAndSavesByteExact(t *testing.T) {
	t.Parallel()
	doc := "\ufeff---\ntitle: a --- b\n---\n# First\n" +
		strings.Repeat(">", 10_000) + " deep\n" +
		strings.Repeat("word **b** [[l|a]] ", 10_000) + "\n" +
		"| 名前 | a \\| b |\n|--|--|\n| 日本 | x |\n\n" +
		"Setext\n===\n## Second ##\n<div>\n# not html heading\n</div>\n" +
		"```go\nunclosed fence at EOF\n# not a heading"
	e := open(t, doc, harness.Launch{})
	e.showOutline()
	e.expectOutline("   First", " ⌄ Setext", "     Second", "")
	e.Click(e.x+2, e.y)
	e.Press("ctrl+end")
	e.WaitFor("# not a heading")
	e.Type("!")
	e.WaitFor("# not a heading!")
	e.Press("ctrl+home")
	e.Type("x")
	e.expectSaved("\ufeffx" + strings.TrimPrefix(doc, "\ufeff") + "!")
	e.Press("ctrl+z")
	e.Press("ctrl+z")
	e.expectSaved(doc)
}
