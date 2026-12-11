package studio

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const reducedMotion = "[ui]\nreduced_motion = true\n"

func waitConfig(tm *rig.Term, want string) {
	waitFile(tm, filepath.Join(tm.ConfigDir(), "config.toml"), want)
}

func lastRow(tm *rig.Term) string {
	s := tm.Screen()
	_, rows := s.Size()
	return s.Line(rows - 1)
}

func TestStudioOpensFromMenusAndEscCloses(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Args: []string{"README.md"}})
	tm.WaitFor(headingText)

	clickMenu(t, tm, "View")
	tm.WaitFor("Theme Studio…")
	tm.ClickText("Theme Studio…")
	tm.WaitFor("Preview: Rainbow Dark")
	tm.Press("esc")
	tm.WaitGone("Preview: Rainbow Dark")

	tm.Press("alt+t")
	tm.WaitFor("Themes")
	tm.ClickText("Themes")
	tm.WaitFor("Random Pride Theme")
	tm.ClickText("New Theme…")
	tm.WaitFor("Name your theme")
	tm.Press("esc")
	tm.WaitGone("Name your theme")
	tm.WaitFor("Preview: Rainbow Dark")
	tm.Press("esc")
	tm.WaitGone("Preview: Rainbow Dark")

	runFromPalette(tm, "Theme: Import Theme")
	tm.WaitFor("Path of a theme .toml file")
	tm.Press("esc")
	tm.WaitFor("Preview: Rainbow Dark")
	tm.Press("esc")
	tm.WaitGone("Preview: Rainbow Dark")
	expectDocumentThemed(tm, builtinTheme("rainbow-dark"))
	harness.Quit(t, tm)
}

func TestStudioToggleDarkLightByKeyMenuAndPalette(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Args: []string{"README.md"}})
	tm.WaitFor(headingText)

	tm.Press("f9")
	tm.WaitFor("Rainbow Light for this session only")
	expectDocumentThemed(tm, builtinTheme("rainbow-light"))
	if cfg := configFile(t, tm); strings.Contains(cfg, "rainbow-light") {
		t.Fatalf("F9 alone must not rewrite the config:\n%s", cfg)
	}
	tm.Press("alt+shift+a")
	waitConfig(tm, `theme = "rainbow-light"`)

	clickMenu(t, tm, "View")
	tm.WaitFor("Toggle Dark/Light Theme")
	x, y := find(t, tm.Screen(), "Toggle Dark/Light Theme")
	if line := tm.Screen().Line(y); !strings.Contains(line, "F9") {
		t.Fatalf("the menu does not show the F9 shortcut: %q", line)
	}
	tm.Click(x+2, y)
	expectDocumentThemed(tm, builtinTheme("rainbow-dark"))
	tm.Press("esc")
	expectDocumentThemed(tm, builtinTheme("rainbow-light"))
	tm.Press("f9")
	expectDocumentThemed(tm, builtinTheme("rainbow-dark"))

	runFromPalette(tm, "Theme: Toggle Dark/Light")
	expectDocumentThemed(tm, builtinTheme("rainbow-light"))
	harness.Quit(t, tm)
}

func TestStudioToggleReportsMissingCounterpart(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	harness.WriteFile(t, filepath.Join(home, ".config", "mdo", "themes", "solo.toml"),
		"id = \"solo\"\nname = \"Solo\"\nbase = \"midnight\"\nstripes = [\"#33cc99\", \"#ffffff\"]\n")
	tm := start(t, harness.Launch{Args: []string{"README.md"}, Home: home, Cols: wideEnoughForThemeName, Config: "theme = \"solo\"\n" + reducedMotion})
	tm.WaitFor(headingText)
	tm.WaitFor("Solo")
	tm.Press("f9")
	tm.WaitFor("Solo has no light counterpart")
	if cfg := configFile(t, tm); !strings.Contains(cfg, `theme = "solo"`) {
		t.Fatalf("a failed toggle changed the theme:\n%s", cfg)
	}
	tm.Press("esc")
	tm.WaitGone("Solo has no light counterpart")
	harness.Quit(t, tm)
}

func TestStudioRandomPrideThemeKeepsDarkness(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Args: []string{"README.md"}, Config: "theme = \"trans-light\"\n" + reducedMotion})
	tm.WaitFor(headingText)
	runFromPalette(tm, "Theme: Random Pride Theme")
	tm.WaitForFunc("another light pride theme in the status bar", func(s *rig.Screen) bool {
		_, rows := s.Size()
		line := s.Line(rows - 1)
		return strings.Contains(line, " Light") && !strings.Contains(line, "Trans Light")
	})
	var active *theme.Theme
	for _, th := range theme.Builtins() {
		if strings.Contains(lastRow(tm), th.Name+" ") {
			active = th
		}
	}
	if active == nil || active.Dark || active.ID == "paper" {
		t.Fatalf("unexpected random theme in %q", lastRow(tm))
	}
	expectDocumentThemed(tm, active)
	waitConfig(tm, `theme = "`+active.ID+`"`)
	harness.Quit(t, tm)
}

func previewCell(t testing.TB, tm *rig.Term, text string) rig.Cell {
	t.Helper()
	s := tm.Screen()
	px, _ := find(t, s, "Preview: ")
	for _, p := range s.FindAll(text) {
		if p.X >= px-1 {
			return s.Cell(p.X, p.Y)
		}
	}
	t.Fatalf("%q is not in the preview:\n%s", text, s.Text())
	return rig.Cell{}
}

func expectPreviewOf(t testing.TB, tm *rig.Term, th *theme.Theme) {
	t.Helper()
	tm.WaitFor("Preview: " + th.Name)
	tm.WaitForFunc("preview painted with "+th.ID, func(s *rig.Screen) bool {
		x, y, ok := s.Find("Heading 1")
		return ok && s.Cell(x, y).Fg == rigColor(th.Style(theme.MDHeading1).FG)
	})
	checks := []struct {
		text string
		ok   func(rig.Cell) bool
	}{
		{"Heading 2", fgIs(th.Style(theme.MDHeading2).FG)},
		{"Heading 6", fgIs(th.Style(theme.MDHeading6).FG)},
		{"Heading 1", bgIs(th.Style(theme.EditorBG).BG)},
		{"Plain text", bgIs(th.Style(theme.CurrentLine).BG)},
		{"Selected text", bgIs(th.Style(theme.Selection).BG)},
		{"find match", bgIs(th.Style(theme.FindMatch).BG)},
		{"active match", bgIs(th.Style(theme.FindMatchActive).BG)},
		{"Wikilink", fgIs(th.Style(theme.MDWikilink).FG)},
		{"Missing note", fgIs(th.Style(theme.MDWikilinkBroken).FG)},
		{"#tag", fgIs(th.Style(theme.MDTag).FG)},
		{"total", fgIs(th.Style(theme.CodeVariable).FG)},
		{"\"ok\"", fgIs(th.Style(theme.CodeString).FG)},
		{"add them up", fgIs(th.Style(theme.CodeComment).FG)},
		{"WRITE", bgIs(th.Style(theme.StatusMode).BG)},
		{"Cancel", bgIs(th.Style(theme.Button).BG)},
		{"Saved", bgIs(th.Style(theme.ToastSuccess).BG)},
		{"Tooltip", bgIs(th.Style(theme.Tooltip).BG)},
		{"speling", func(c rig.Cell) bool {
			return c.Underline == rig.UnderlineCurly && c.UnderlineColor == rigColor(th.Style(theme.DiagSpelling).UnderlineColor)
		}},
		{"are slip", func(c rig.Cell) bool {
			return c.Underlined() && c.UnderlineColor == rigColor(th.Style(theme.DiagGrammar).UnderlineColor)
		}},
	}
	for _, check := range checks {
		if cell := previewCell(t, tm, check.text); !check.ok(cell) {
			t.Fatalf("preview of %s: %q has the wrong style: %+v", th.ID, check.text, cell)
		}
	}
	stripes := th.Stripes()
	first := previewCell(t, tm, strings.ToUpper(stripes[0].Hex()))
	if first.Bg != rigColor(stripes[0]) {
		t.Fatalf("stripe band of %s: first stripe is %v, want %s", th.ID, first.Bg, stripes[0].Hex())
	}
}

func TestStudioBrowsePreviewsEveryRoleLive(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Args: []string{"README.md"}})
	tm.WaitFor(headingText)
	openStudio(tm)
	expectPreviewOf(t, tm, builtinTheme("rainbow-dark"))
	tm.Press("down")
	expectPreviewOf(t, tm, builtinTheme("progress-dark"))
	tm.ClickText("Trans Light")
	expectPreviewOf(t, tm, builtinTheme("trans-light"))
	tm.ExpectStyleAt("Themes", bgIs(builtinTheme("trans-light").Style(theme.Dialog).BG))
	tm.SnapshotPNG("browse-light")
	tm.Press("end")
	expectPreviewOf(t, tm, builtinTheme("high-contrast"))
	tm.Press("home")
	expectPreviewOf(t, tm, builtinTheme("cyberpunk-tokyo-dark"))
	x, y := find(t, tm.Screen(), "Cat Cafe Dark")
	tm.Wheel(x, y, 60)
	tm.WaitFor("Paper")
	tm.Wheel(x, y, -90)
	tm.WaitFor("Core")

	tm.Press("down", "down", "down")
	expectPreviewOf(t, tm, builtinTheme("lemon-deamon-dark"))
	tm.Press("esc")
	tm.WaitGone("Preview: ")
	expectDocumentThemed(tm, builtinTheme("rainbow-dark"))
	if cfg := configFile(t, tm); strings.Contains(cfg, "theme =") && !strings.Contains(cfg, `theme = "rainbow-dark"`) {
		t.Fatalf("previewing persisted a theme:\n%s", cfg)
	}
	harness.Quit(t, tm)
}

func TestStudioAppliesByEnterDoubleClickAndButton(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Args: []string{"README.md"}})
	tm.WaitFor(headingText)
	openStudio(tm)
	tm.Press("down", "down", "enter")
	tm.WaitFor("✓ Trans Dark")
	waitConfig(tm, `theme = "trans-dark"`)

	x, y := find(t, tm.Screen(), "Lesbian Dark")
	tm.DoubleClick(x, y)
	tm.WaitFor("✓ Lesbian Dark")
	waitConfig(tm, `theme = "lesbian-dark"`)

	tm.ClickText("Asexual Dark")
	tm.WaitFor("Preview: Asexual Dark")
	tm.ClickText("Apply")
	tm.WaitFor("✓ Asexual Dark")
	waitConfig(tm, `theme = "asexual-dark"`)

	tm.Press("down")
	tm.WaitFor("Preview: Aromantic Dark")
	tm.Press("tab")
	tm.ExpectStyleAt("Apply", bgIs(builtinTheme("aromantic-dark").Style(theme.ButtonFocused).BG))
	tm.Press("enter")
	tm.WaitFor("✓ Aromantic Dark")
	tm.Press("a")
	tm.Press("esc")
	tm.WaitGone("Preview: ")
	expectDocumentThemed(tm, builtinTheme("aromantic-dark"))
	harness.Quit(t, tm)
}
