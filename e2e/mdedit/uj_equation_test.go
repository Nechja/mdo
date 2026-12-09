package mdedit_test

import (
	"testing"

	"mdoffice/e2e/harness"
)

func (e *editor) paletteTopHit(query string) {
	e.t.Helper()
	e.Press("f1")
	e.WaitFor("Type a command")
	e.Type(query)
	e.WaitFor("⌕ " + query)
	e.Press("enter")
	e.WaitGone("Command Palette")
}

func TestUJPaletteEquationInsertsADisplayMathBlock(t *testing.T) {
	t.Parallel()
	e := open(t, "Energy\n", harness.Launch{})
	e.Press("ctrl+end")
	e.paletteTopHit("equation")
	e.Type("E = mc^2")
	e.expectSaved("Energy\n\n$$\nE = mc^2\n$$\n")
	e.quit()
}

func TestUJPaletteEquationWrapsASelectionInline(t *testing.T) {
	t.Parallel()
	e := open(t, "so x^2 grows\n", harness.Launch{})
	e.goTo(1, 4)
	e.Press("shift+right", "shift+right", "shift+right")
	e.paletteTopHit("equation")
	e.expectSaved("so $x^2$ grows\n")
	e.quit()
}

func TestUJPaletteCitationInsertsAFootnote(t *testing.T) {
	t.Parallel()
	e := open(t, "A claim\n", harness.Launch{})
	e.Press("end")
	e.paletteTopHit("citation")
	e.Type("Source.")
	e.expectSaved("A claim[^1]\n\n[^1]: Source.\n")
	e.quit()
}
