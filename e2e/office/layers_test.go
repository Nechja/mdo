package office_test

import (
	"testing"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const mixed = `# Mixed

A teh [[Roadmap]] here.

B teh [[Roadmap]] there.
`

func rigColour(c theme.Color) rig.Color {
	r, g, b := c.RGB8()
	return rig.RGB(r, g, b)
}

func cellOn(t testing.TB, s *rig.Screen, row, text string, offset int) rig.Cell {
	t.Helper()
	_, y := find(t, s, row)
	for _, at := range s.FindAll(text) {
		if at.Y == y {
			return s.Cell(at.X+offset, y)
		}
	}
	t.Fatalf("%q is not on the row of %q:\n%s", text, row, s.Text())
	return rig.Cell{}
}

func TestSpellingLinksAndFindMatchesStackOnTheSameText(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"trans-dark", "lesbian-light"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			th := theme.NewRegistry().GetOrDefault(id)
			match, active := th.Style(theme.FindMatch), th.Style(theme.FindMatchActive)
			squiggle := rigColour(th.Style(theme.DiagSpelling).UnderlineColor)
			link := th.Style(theme.MDWikilink).FG
			files := vault()
			files["Mixed.md"] = mixed
			tm := start(t, office{files: files, open: "Mixed.md", config: "theme = \"" + id + "\"\n[ui]\n" + noSidebar})
			tm.WaitFor("Spelling: 2")
			misspelt := func(c rig.Cell) bool { return c.Underline == rig.UnderlineCurly && c.UnderlineColor == squiggle }
			tm.ExpectStyleAt("teh", misspelt)

			tm.Press("ctrl+f")
			tm.Type("teh")
			s := tm.WaitFor("1 of 2")
			first, second := cellOn(t, s, "A teh", "teh", 1), cellOn(t, s, "B teh", "teh", 1)
			if first.Bg != rigColour(active.BG) || !misspelt(first) {
				t.Fatalf("the active match keeps the spelling underline on the active background: %+v", first)
			}
			if second.Bg != rigColour(match.BG) || !misspelt(second) {
				t.Fatalf("a misspelt word inside a match shows both the match background and the squiggle: %+v", second)
			}
			if gutter := s.Cell(0, mustRow(t, s, "B teh")); gutter.Bg != rigColour(match.BG) {
				t.Fatalf("the gutter marks the line of a match: %+v", gutter)
			}

			tm.Press("ctrl+a")
			tm.Type("Roadmap")
			tm.WaitFor("› Roadmap")
			s = tm.WaitFor("1 of 2")
			linked := cellOn(t, s, "B teh", "Roadmap", 2)
			want := link
			if theme.Contrast(link, match.BG) < 4.5 {
				want = match.FG
			}
			if linked.Bg != rigColour(match.BG) || linked.Fg != rigColour(want) {
				t.Fatalf("a link inside a match keeps a readable link colour on the match background, want fg %v: %+v", want, linked)
			}
			if typo := cellOn(t, s, "B teh", "teh", 1); !misspelt(typo) || typo.Bg == rigColour(match.BG) {
				t.Fatalf("the squiggle outside the match is untouched: %+v", typo)
			}
			tm.Press("esc")
			tm.WaitGone("1 of 2")
			tm.ExpectStyleAt("teh", misspelt)
		})
	}
}

func mustRow(t testing.TB, s *rig.Screen, text string) int {
	t.Helper()
	_, y := find(t, s, text)
	return y
}
