package e2e

import (
	"testing"
)

func TestUJTemplatesStayOutOfTagsAndSearchButOpen(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"a.md":              "alpha #real\n",
		"Templates/Plan.md": "# {{title}} plan\n\nsee [[{{title}} notes]] #template\n",
	})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 40})
	tm.WaitFor("alpha")
	tm.Press("alt+shift+t")
	tm.WaitFor("Find Anything")
	tm.WaitFor("real")
	tm.ExpectNoText("template")
	tm.Press("esc")
	tm.WaitGone("Find Anything")
	tm.Press("ctrl+t")
	tm.WaitFor("Find Anything")
	tm.Type("plan")
	tm.WaitFor("No ")
	tm.ExpectNoText("Templates/Plan")
	tm.Press("esc")
	tm.WaitGone("Find Anything")
	tm.Press("ctrl+p")
	tm.WaitFor("Quick Open")
	tm.Type("Plan")
	tm.WaitFor("Templates/Plan.md")
	tm.Press("enter")
	tm.WaitFor("{{title}} plan")
	quit(t, tm)
}
