package git_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

const stockTable = "# Stock\n\n| Item   | Qty | Price | Value     |\n|--------|----:|------:|----------:|\n| Bolts  |  10 |   2 | =B2*C2 |\n| Nuts   |  20 |   1 | =B3*C3 |\n\nfooter line\n"

func TestUJPullWithRowsAddedAboveKeepsTheCellBeingEdited(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"stock.md": stockTable})
	remote := filepath.Join(s.root, "remote.git")
	s.gitIn(s.root, "init", "-q", "--bare", remote)
	s.git("remote", "add", "origin", remote)
	s.git("push", "-qu", "origin", "main")
	other := filepath.Join(s.root, "other")
	s.gitIn(s.root, "clone", "-q", remote, other)
	harness.WriteFile(t, filepath.Join(other, "stock.md"), strings.Replace(stockTable, "| Bolts ", "| Washer |  77 |   3 | =B2*C2 |\n| Bolts ", 1))
	s.gitIn(other, "commit", "-qam", "washers")
	s.gitIn(other, "push", "-q")

	tm := s.open("stock.md", harness.Launch{Config: "theme = \"" + darkTheme + "\"\n[autosave]\nmode = \"off\"\n"})
	waitStatus(tm, "main")
	harness.GoToLine(tm, "5")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("right")
	tm.WaitFor("Cell B2")
	tm.Type("4242")
	tm.WaitFor("4242")
	harness.ClickMenu(t, tm, "Git")
	tm.WaitFor("Pull")
	tm.ClickText("Pull")
	waitGit(t, "the pull landed", func() bool { return strings.Contains(s.read("stock.md"), "Washer") }, tm)
	tm.WaitStable(300*1e6, 5*1e9)
	tm.ExpectNoText("edit cancelled")
	tm.Press("enter")
	tm.WaitFor("File changed on disk")
	tm.ClickText("Merge Both")
	tm.WaitGone("File changed on disk")
	tm.WaitFor("4242")
	tm.ExpectText("Washer")
	tm.Press("a")
	tm.Press("esc")
	tm.Press("ctrl+s")
	waitGit(t, "the cell and the pulled row both saved", func() bool {
		got := s.read("stock.md")
		return strings.Contains(got, "Washer") && strings.Contains(got, "4242")
	}, tm)
}
