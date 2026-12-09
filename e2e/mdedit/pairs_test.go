package mdedit_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestPairsCloseBracketsStepOverAndDeleteTogether(t *testing.T) {
	t.Parallel()
	e := open(t, "word here\n\n", harness.Launch{})
	e.Press("ctrl+end")
	e.Type("(")
	e.expectRow(2, "()")
	e.at(3, 2)
	e.Type("a")
	e.Type(")")
	e.expectRow(2, "(a)")
	e.at(3, 4)
	e.Type(")")
	e.expectRow(2, "(a))")
	e.Press("ctrl+z")
	e.expectRow(2, "(a)")
	e.Press("ctrl+z")
	e.expectRow(2, "()")
	e.Press("ctrl+z")
	e.expectRow(2, "")
	e.at(3, 1)
	e.Type("[")
	e.Type("[")
	e.expectRow(2, "[[]]")
	e.at(3, 3)
	e.Press("backspace")
	e.expectRow(2, "[]")
	e.Press("backspace")
	e.expectRow(2, "")
	e.Type("{")
	e.expectRow(2, "{}")
	e.Press("right")
	e.at(3, 3)
	e.Press("left", "backspace")
	e.expectRow(2, "}")
	e.Press("delete")
	e.Type("`")
	e.expectRow(2, "``")
	e.Type("x")
	e.Type("`")
	e.expectRow(2, "`x`")
	e.at(3, 4)
	e.expectSaved("word here\n\n`x`\n")
	e.quit()
}

func TestPairsStayOutOfTheWayNextToTextAndInCode(t *testing.T) {
	t.Parallel()
	e := open(t, "word here\n```\ncode\n```\ndon\n", harness.Launch{})
	e.Type("(")
	e.expectRow(0, "(word here")
	e.Press("end")
	e.Type("(")
	e.expectRow(0, "(word here()")
	e.Type("x")
	e.Press("left", "left")
	e.Type(")")
	e.expectRow(0, "(word here)(x)")
	e.goTo(3, 5)
	e.Type("`")
	e.expectRow(2, "code`")
	e.Type("(")
	e.expectRow(2, "code`()")
	e.goTo(5, 4)
	e.Type("`")
	e.expectRow(4, "don`")
	e.expectSaved("(word here)(x)\n```\ncode`()\n```\ndon`\n")
	e.quit()
}

func TestPairsWrapASelectionWithTheTypedCharacter(t *testing.T) {
	t.Parallel()
	e := open(t, "word here\n", harness.Launch{})
	e.Press("ctrl+shift+right")
	e.Type("*")
	e.expectRow(0, "*word* here")
	e.selected("4")
	e.Type("*")
	e.expectRow(0, "**word** here")
	for _, c := range []string{"\"", "(", "[", "_", "`"} {
		e.Type(c)
	}
	e.expectRow(0, "**\"([_`word`_])\"** here")
	e.selected("4")
	e.Press("ctrl+z")
	e.expectRow(0, "**\"([_word_])\"** here")
	e.selected("4")
	e.Type("x")
	e.expectRow(0, "**\"([_x_])\"** here")
	e.Press("ctrl+z", "ctrl+z", "ctrl+z", "ctrl+z", "ctrl+z", "ctrl+z", "ctrl+z")
	e.expectRow(0, "word here")
	e.Press("shift+down")
	e.Type("(")
	e.expectRows("(word here", ")")
	e.discard()
}

func TestPairsCanBeSwitchedOffFromTheMenuAndTheChoicePersists(t *testing.T) {
	t.Parallel()
	dir, home := t.TempDir(), t.TempDir()
	e := openIn(t, dir, "\n", harness.Launch{Home: home})
	e.openMenu("Format")
	scr := e.WaitFor("Auto-Pair Brackets and Quotes")
	at := scr.FindAll("Auto-Pair Brackets and Quotes")[0]
	if !strings.Contains(scr.Line(at.Y), "✓") {
		t.Fatalf("auto-pairing is not shown as on: %q", scr.Line(at.Y))
	}
	e.Click(at.X+1, at.Y)
	e.WaitGone("Auto-Pair Brackets and Quotes")
	e.Type("(")
	e.expectRow(0, "(")
	e.Press("shift+home")
	e.Type("[")
	e.expectRow(0, "[")
	e.openMenu("Format")
	scr = e.WaitFor("Auto-Pair Brackets and Quotes")
	at = scr.FindAll("Auto-Pair Brackets and Quotes")[0]
	if strings.Contains(scr.Line(at.Y), "✓") {
		t.Fatalf("auto-pairing is still shown as on: %q", scr.Line(at.Y))
	}
	e.Press("esc")
	config, err := os.ReadFile(filepath.Join(e.ConfigDir(), "config.toml"))
	if err != nil || !strings.Contains(string(config), "[plugins.mdedit]\nauto_pair = false") {
		t.Fatalf("the choice is not in the config file (%v):\n%s", err, config)
	}
	e.discard()

	again := openIn(t, dir, "\n", harness.Launch{Home: home})
	again.Type("(")
	again.expectRow(0, "(")
	again.palette("Auto-Pair Brackets and Quotes")
	again.Type("(")
	again.expectRow(0, "(()")
	again.discard()
}

func TestPairsReadTheOptionFromTheConfigFile(t *testing.T) {
	t.Parallel()
	e := open(t, "word\n", harness.Launch{Config: "[plugins.mdedit]\nauto_pair = false\n"})
	e.Press("end")
	e.Type(" (")
	e.expectRow(0, "word (")
	e.Press("shift+home")
	e.Type("*")
	e.expectRow(0, "*")
	e.discard()
}
