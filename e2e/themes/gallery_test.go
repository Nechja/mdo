package themes

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const galleryNote = "# Field notes\n\n" +
	"Prose with **bold**, *italic*, `inline code` and a [[link]].\n" +
	"- [ ] a task to do\n" +
	"> A quiet quote.\n\n" +
	"```go\n" +
	"// Sum adds the numbers.\n" +
	"func Sum(xs []int) int {\n" +
	"\ttotal := 0\n" +
	"\tfor _, x := range xs { total += x }\n" +
	"\treturn total + len(\"done\")\n" +
	"}\n" +
	"```\n\n" +
	"```json\n" +
	"{\"name\": \"demo\", \"count\": 3, \"ok\": true}\n" +
	"```\n\n" +
	"```diff\n" +
	"-old line\n" +
	"+new line\n" +
	"```\n\n" +
	"| Item | Qty |\n" +
	"|------|----:|\n" +
	"| Tea  |   2 |\n" +
	"| Sum  | =SUM(B1:B1) |\n"

func galleryThemes() []*theme.Theme {
	var out []*theme.Theme
	for _, t := range theme.Builtins() {
		if c := theme.CollectionOf(t); c == theme.CollectionCore || c == theme.CollectionClassic {
			out = append(out, t)
		}
	}
	return out
}

func TestFencedCodeUsesEachThemesSyntaxColours(t *testing.T) {
	t.Parallel()
	for _, th := range galleryThemes() {
		t.Run(th.ID, func(t *testing.T) {
			t.Parallel()
			s := openFile(t, "notes.md", galleryNote, th.ID)
			s.expectFg("func", fgOf(th, theme.CodeKeyword))
			s.expectFg(`"done"`, fgOf(th, theme.CodeString))
			s.expectFg("// Sum adds the numbers.", fgOf(th, theme.CodeComment))
			s.expectFg(`"name"`, fgOf(th, theme.CodeTag))
			s.expectFg("true", fgOf(th, theme.CodeConstant))
			s.expectFg("-old line", fgOf(th, theme.CodeDeleted))
			s.expectFg("+new line", fgOf(th, theme.CodeInserted))
			s.expectFg("Field notes", fgOf(th, theme.MDHeading1))
			if th.Style(theme.CodeKeyword).FG == th.Style(theme.CodeString).FG {
				t.Fatalf("%s: keywords and strings share a colour", th.ID)
			}
			s.settled()
			s.SnapshotPNG("write")
			s.Press("f5")
			s.WaitForFunc("presenting", func(scr *rig.Screen) bool { return !strings.Contains(scr.Text(), "Ln ") })
			s.expectFg("func", fgOf(th, theme.CodeKeyword))
			s.expectFg(`"done"`, fgOf(th, theme.CodeString))
			s.expectFg(`"name"`, fgOf(th, theme.CodeTag))
			s.SnapshotPNG("slide")
		})
	}
}

func (s *session) settled() {
	s.WaitForFunc("a settled status bar", func(scr *rig.Screen) bool {
		status := s.statusLine()
		return strings.Contains(status, "Ln ") && !strings.Contains(status, "…")
	})
}

const gallerySheet = "# Budget\n\n| Item | Qty | Price | Total |\n|------|----:|------:|------:|\n| Tea | 2 | 4.50 | =B2*C2 |\n| Cake | 3 | 2.00 | =B3*C3 |\n| Sum | | | =SUM(D2:D3) |\n"

func TestGallerySheetsInEveryCoreTheme(t *testing.T) {
	t.Parallel()
	for _, th := range galleryThemes() {
		t.Run(th.ID, func(t *testing.T) {
			t.Parallel()
			s := openFile(t, "budget.md", gallerySheet, th.ID)
			s.expectFg("Budget", fgOf(th, theme.MDHeading1))
			s.Press("ctrl+g")
			s.WaitFor("Go to Line")
			s.Type("5")
			s.Press("enter")
			s.WaitGone("Go to Line")
			s.Press("alt+a")
			s.WaitFor("Cell A2")
			s.WaitFor("15")
			s.SnapshotPNG("sheet")
		})
	}
}
