package mdedit_test

import (
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestEnterBetweenBracketsInAFenceOpensAnIndentedMiddleLine(t *testing.T) {
	t.Parallel()
	e := open(t, "```js\nif (x) {}\nlog(\n```\n", harness.Launch{})
	e.goTo(2, 9)
	e.Press("enter")
	e.Type("y();")
	e.WaitFor("    y();")
	e.goTo(5, 5)
	e.Press("enter")
	e.Type("z")
	e.expectSaved("```js\nif (x) {\n    y();\n}\nlog(\n    z\n```\n")
}

func TestEnterBetweenBracketsInACodeFileKeepsItsTabs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "main.go")
	harness.WriteFile(t, path, "package main\n\nfunc f() {\n\tx := []int{}\n}\n")
	tm := harness.Start(t, harness.Launch{Dir: dir, Cmd: binary, Args: []string{"--theme", darkTheme, "main.go"}})
	tm.WaitForFunc("the editor cursor", func(s *rig.Screen) bool { return s.CursorVisible && s.Contains("Ln 1, Col 1") })
	tm.Press("down", "down", "down", "end", "left")
	tm.WaitFor("Ln 4")
	tm.Press("enter")
	tm.Type("1,")
	tm.Press("ctrl+s")
	tm.WaitForFunc("main.go saved with the bracket opened", func(*rig.Screen) bool {
		return harness.ReadFile(t, path) == "package main\n\nfunc f() {\n\tx := []int{\n\t\t1,\n\t}\n}\n"
	})
}
