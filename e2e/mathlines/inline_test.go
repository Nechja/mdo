package mathlines_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const troubled = `# Trouble

| Item  | Value   | Check          |
| ----- | ------: | -------------- |
| zero  | 0       | =1/B2          |
| loop  | =B3     | =NOPE(1)       |
| typo  | =SUM(   | =B2+1          |

` + "```" + `
| A | B      |
| - | ------ |
| 1 | =A2*2  |
` + "```" + `
`

func fgAt(s *rig.Screen, t testing.TB, text string) rig.Color {
	x, y := find(t, s, text)
	return s.Cell(x, y).Fg
}

func TestInlineValuesAreShownAndFollowEdits(t *testing.T) {
	t.Parallel()
	for _, id := range []string{darkTheme, lightTheme} {
		tm := openBudget(t, setup{theme: id})
		s := tm.WaitFor("=SUM(D2:D3) → 960")
		tm.SnapshotPNG("inline-" + id)
		th := themeOf(id)
		if got, want := fgAt(s, t, "→ 400"), color(th.On(theme.TextMuted, theme.EditorBG).FG); got != want {
			t.Fatalf("%s: the inline value is drawn in %v, want the muted text colour %v", id, got, want)
		}
		if !s.Contains("=B2-C2 → 400") || !s.Contains("=B3-C3 → 560") {
			t.Fatalf("%s: computed values are missing:\n%s", id, s.Text())
		}
		gotoLine(tm, "7")
		tm.Press("home")
		for i := 0; i < 16; i++ {
			tm.Press("right")
		}
		tm.Type("0")
		tm.WaitFor("=B2-C2 → 11200")
		tm.WaitFor("=SUM(D2:D3) → 11760")
		tm.Press("ctrl+z")
		tm.WaitFor("=SUM(D2:D3) → 960")
		tm.ExpectNoText("11200")
		harness.Quit(t, tm)
	}
}

func TestInlineErrorsUseTheErrorRoleAndExplainOnHover(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Trouble.md": troubled}, args: []string{"Trouble.md"}, theme: darkTheme})
	s := tm.WaitFor("=1/B2 → #DIV/0!")
	tm.SnapshotPNG("inline-errors")
	th := themeOf(darkTheme)
	failure := color(th.Style(theme.DiagError).FG)
	for _, text := range []string{"→ #DIV/0!", "→ #CYCLE!", "→ #NAME?", "→ #ERR!"} {
		if got := fgAt(s, t, text); got != failure {
			t.Fatalf("%q is drawn in %v, want the error colour %v:\n%s", text, got, failure, s.Text())
		}
	}
	if !s.Contains("=B2+1 → 1") {
		t.Fatalf("a healthy formula next to errors lost its value:\n%s", s.Text())
	}
	_, fenced := find(t, s, "=A2*2")
	if strings.Contains(s.Line(fenced), "→") {
		t.Fatalf("a table inside a code fence was computed: %q", s.Line(fenced))
	}
	x, y := find(t, s, "=1/B2")
	tm.MouseMove(x+2, y)
	tm.WaitFor("Division by zero")
	tm.WaitFor("#DIV/0! in C2")
	x, y = find(t, s, "=SUM(")
	tm.MouseMove(x+2, y)
	tm.WaitFor("#ERR! in B4")
	tm.SnapshotPNG("inline-hover")
	x, y = find(t, s, "=B2+1")
	tm.MouseMove(x+2, y)
	tm.WaitGone("#ERR! in B4")
	tm.ExpectNoText("in C4")
	harness.Quit(t, tm)
}

func TestInlineValuesCanBeSwitchedOffAndUseAsciiArrows(t *testing.T) {
	t.Parallel()
	off := openBudget(t, setup{config: "[plugins.mathlines]\ninline_values = false\n"})
	off.WaitFor("=SUM(D2:D3)|")
	off.ExpectNoText("→")
	gotoLine(off, "7")
	off.Press("alt+a")
	off.WaitFor("Cell A2")
	off.WaitFor("960")
	harness.Quit(t, off)

	ascii := openBudget(t, setup{env: []string{"MDO_ICONS=ascii"}})
	ascii.WaitFor("=SUM(D2:D3) -> 960")
	ascii.ExpectNoText("→")
	harness.Quit(t, ascii)
}
