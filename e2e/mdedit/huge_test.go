package mdedit_test

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func hugeDoc() string {
	var sb strings.Builder
	for i := 1; i <= 500; i++ {
		fmt.Fprintf(&sb, "## Chapter %d\n", i)
		for j := 1; j <= 99; j++ {
			fmt.Fprintf(&sb, "paragraph %d of chapter %d with some words in it\n", j, i)
		}
	}
	sb.WriteString("## Lists and tables\n\n1. one\n2. two\n3. three\n\n| a | b |\n|--|--|\n| 1 | 2 |\n")
	return sb.String()
}

func TestHugeDocumentKeepsListsTablesOutlineAndGoToHeadingResponsive(t *testing.T) {
	t.Parallel()
	e := open(t, hugeDoc(), harness.Launch{})
	e.showOutline()
	e.WaitFor("   Chapter 1")
	e.Press("esc", "ctrl+end")
	e.at(50010, 1)
	scr := e.WaitFor("   Lists and tables")
	at := scr.FindAll("   Lists and tables")[0]
	e.expectCurrentLineIn(at)
	e.Press("up", "up", "up", "up", "up", "up", "end", "enter")
	e.at(50005, 4)
	e.WaitFor("50006 4. three")
	e.Type("new")
	e.Press("tab")
	e.WaitFor("50005    1. new")
	e.WaitFor("50006 3. three")
	e.Press("ctrl+z", "ctrl+z", "ctrl+z")
	e.WaitFor("50005 3. three")
	e.Press("ctrl+end", "up", "end", "tab")
	e.WaitFor("50010 |     |     |")
	e.Type("x")
	e.Press("ctrl+b")
	e.WaitFor("| **x**")
	e.Press("ctrl+home")
	e.at(1, 1)
	e.Type("# Book")
	e.Press("enter")
	e.WaitFor(" ⌄ Book")
	e.Press("alt+m")
	e.WaitFor("Type to filter headings")
	e.Type("chapter 250")
	e.WaitFor("Ln 24902")
	e.Press("enter")
	e.at(24902, 1)
	scr = e.WaitFor("     Chapter 250")
	e.expectCurrentLineIn(scr.FindAll("     Chapter 250")[0])
	e.discard()
}
