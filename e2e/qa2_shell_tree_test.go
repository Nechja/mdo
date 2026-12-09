package e2e

import (
	"testing"

	"mdoffice/internal/core/theme"
)

func TestQA2TreeTypeToFindJumpsCyclesAndRefines(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}})
	tm.WaitFor("# Long file")
	_, selected := themeColor("rainbow-dark", theme.SidebarItemSelected)
	tm.Press("ctrl+e")
	tm.ExpectCellBg(treeNameX, treeRowOf(t, tm, "Long.md"), selected)
	tm.Type("r")
	tm.ExpectCellBg(treeNameX, treeRowOf(t, tm, "README.md"), selected)
	tm.Type("r")
	tm.ExpectCellBg(treeNameX, treeRowOf(t, tm, "Roadmap.md"), selected)
	tm.Type("r")
	tm.ExpectCellBg(treeNameX, treeRowOf(t, tm, "README.md"), selected)
	tm.Press("home")
	tm.ExpectCellBg(treeNameX, treeRowOf(t, tm, "assets"), selected)
	tm.Type("ro")
	tm.ExpectCellBg(treeNameX, treeRowOf(t, tm, "Roadmap.md"), selected)
	tm.ExpectText("Go to file: ro")
	tm.Press("up")
	tm.ExpectCellBg(treeNameX, treeRowOf(t, tm, "README.md"), selected)
	tm.Type("P")
	tm.ExpectCellBg(treeNameX, treeRowOf(t, tm, "projects"), selected)
	tm.Press("enter")
	treeRowOf(t, tm, "Budget.md")
	tm.Press("home")
	tm.Type("zq")
	tm.ExpectText("No file or folder starts with zq")
	tm.ExpectCellBg(treeNameX, treeRowOf(t, tm, "assets"), selected)
	tm.ExpectText("# Long file")
	tm.ExpectNoText("New File")
	quit(t, tm)
}

func TestQA2TreeExpandAndCollapseAllFromTheContextMenuAndPalette(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}})
	tm.WaitFor("# Long file")
	expectTree(tm, collapsedSampleTree...)
	rightClickTree(t, tm, "journal")
	tm.ClickText("Expand All Folders")
	expanded := []string{" ▾ assets", "   ≡ notes.txt", " ▾ journal", "   ▪ 2026-12-01.md", " ▾ projects", "   ▪ Budget.md", "   ▪ Slides.md", " ▪ Long.md", " ▪ README.md", " ▪ Roadmap.md"}
	expectTree(tm, expanded...)
	qa2RunCommand(tm, "Collapse All Folders")
	expectTree(tm, collapsedSampleTree...)
	qa2RunCommand(tm, "Expand All Folders")
	expectTree(tm, expanded...)
	quit(t, tm)
}
