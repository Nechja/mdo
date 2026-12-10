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

func paletteNear(t testing.TB, tm *rig.Term, query, want string, within int) {
	t.Helper()
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type(query)
	tm.WaitFor("⌕ " + query)
	s := tm.WaitFor(want)
	_, y := find(t, s, "⌕ "+query)
	if _, at := find(t, s, want); at-(y+2) >= within {
		t.Errorf("%q lists %q at row %d, want it within the first %d:\n%s", query, want, at-(y+2)+1, within, s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Type a command")
}

func TestUJPaletteSlidesAndDeckOfferToMakeAPresentation(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 120, rows: 40, files: map[string]string{"notes.md": "# Soil\n\nIntro.\n\n## Question\n\nWhy?\n"}})
	tm.WaitFor("# Soil")
	paletteNear(t, tm, "slides", "Deck: New Presentation from This Document…", 5)
	paletteNear(t, tm, "deck", "Deck: New Presentation from This Document…", 3)
	paletteNear(t, tm, "presentation", "Deck: New Presentation from This Document…", 3)
	quit(t, tm)
}

func TestUJPaletteInADeckExportsAndPresents(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{cols: 120, rows: 40})
	paletteTop(t, tm, "export", "File: Export…")
	paletteNear(t, tm, "slides", "Deck: Present from First Slide", 8)
	paletteNear(t, tm, "deck", "Deck: Present from First Slide", 3)
	paletteNear(t, tm, "slideshow", "Deck: Present from First Slide", 1)
	quit(t, tm)
}
