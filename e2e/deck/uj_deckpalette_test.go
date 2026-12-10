package deck

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func paletteTop(t testing.TB, tm *rig.Term, query, want string) {
	t.Helper()
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type(query)
	tm.WaitFor("⌕ " + query)
	s := tm.WaitFor(want)
	_, y := find(t, s, "⌕ "+query)
	if top := s.Line(y + 2); !strings.Contains(top, want) {
		t.Errorf("%q ranks %q first, want %q:\n%s", query, strings.TrimSpace(top), want, s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Type a command")
}

func TestUJPaletteSlidesAndDeckOfferToMakeAPresentation(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 120, rows: 40, files: map[string]string{"notes.md": "# Soil\n\nIntro.\n\n## Question\n\nWhy?\n"}})
	tm.WaitFor("# Soil")
	paletteTop(t, tm, "slides", "Deck: New Presentation from This Document…")
	paletteTop(t, tm, "deck", "Deck: New Presentation from This Document…")
	quit(t, tm)
}

func TestUJPaletteInADeckExportsAndPresents(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{cols: 120, rows: 40})
	paletteTop(t, tm, "export", "File: Export…")
	paletteTop(t, tm, "slides", "Deck: Present from First Slide")
	paletteTop(t, tm, "deck", "Deck: Present from First Slide")
	quit(t, tm)
}
