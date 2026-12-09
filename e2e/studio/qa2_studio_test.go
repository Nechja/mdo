package studio

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const qa2Quiet = 150 * time.Millisecond

const (
	qa2OceanDark  = "id = \"ocean-dark\"\nname = \"Ocean Dark\"\nbase = \"midnight\"\ndark = true\nstripes = [\"#2288ff\", \"#22ddcc\"]\n"
	qa2OceanLight = "id = \"ocean-light\"\nname = \"Ocean Light\"\nbase = \"paper\"\ndark = false\nstripes = [\"#2288ff\", \"#22ddcc\"]\n"
)

func TestQA2RenamingOneHalfOfATwinRenamesTheOtherAndKeepsThePair(t *testing.T) {
	t.Parallel()
	home := userThemeHome(t, map[string]string{"ocean-dark.toml": qa2OceanDark, "ocean-light.toml": qa2OceanLight})
	tm := start(t, harness.Launch{Args: []string{"README.md"}, Home: home, Cols: wideEnoughForThemeName, Config: "theme = \"ocean-dark\"\n" + reducedMotion})
	tm.WaitFor(headingText)
	openStudio(tm)
	tm.WaitFor("Preview: Ocean Dark")
	tm.Press("r")
	tm.WaitFor("light twin Ocean Light")
	tm.Press("ctrl+a")
	tm.Type("Sea Dark")
	tm.Press("enter")
	tm.WaitFor("Renamed the twins to Sea Dark and Sea Light")
	waitFile(tm, themeFile(tm, "sea-dark"), `name = "Sea Dark"`)
	waitFile(tm, themeFile(tm, "sea-light"), `name = "Sea Light"`)
	waitFile(tm, themeFile(tm, "sea-light"), `base = "paper"`)
	qaStudioWaitGone(tm, themeFile(tm, "ocean-dark"))
	qaStudioWaitGone(tm, themeFile(tm, "ocean-light"))
	waitConfig(tm, `theme = "sea-dark"`)
	tm.Press("esc")
	tm.WaitGone("Preview: ")
	tm.Press("f9")
	tm.WaitFor("for this session only")
	tm.Press("alt+shift+a")
	waitConfig(tm, `theme = "sea-light"`)
	tm.ExpectNoText("has no light counterpart")
	tm.Press("f9")
	tm.WaitFor("for this session only")
	tm.Press("alt+shift+a")
	waitConfig(tm, `theme = "sea-dark"`)
	harness.Quit(t, tm)
}

func TestQA2RenameRefusesANameWhoseTwinIdIsTaken(t *testing.T) {
	t.Parallel()
	home := userThemeHome(t, map[string]string{
		"ocean-dark.toml": qa2OceanDark, "ocean-light.toml": qa2OceanLight,
		"sea-light.toml": "id = \"sea-light\"\nname = \"Sea Light\"\nbase = \"paper\"\ndark = false\n",
	})
	tm := start(t, harness.Launch{Args: []string{"README.md"}, Home: home, Cols: wideEnoughForThemeName, Config: "theme = \"ocean-dark\"\n" + reducedMotion})
	tm.WaitFor(headingText)
	openStudio(tm)
	tm.WaitFor("Preview: Ocean Dark")
	tm.Press("r")
	tm.WaitFor("are renamed too.")
	tm.Press("ctrl+a")
	tm.Type("Sea Dark")
	tm.Press("enter")
	tm.WaitFor("The light twin id sea-light is taken")
	tm.Press("esc")
	tm.WaitGone("are renamed too.")
	tm.Press("esc")
	tm.WaitGone("Preview: ")
	if _, err := os.Stat(themeFile(tm, "ocean-light")); err != nil {
		t.Fatalf("a refused rename touched the twin: %v", err)
	}
	harness.Quit(t, tm)
}

var qa2RoleColour = regexp.MustCompile(`(?s)\[roles\."md\.h1"\][^\[]*fg = "(#[0-9a-fA-F]{6})"`)

func TestQA2CreatedCounterpartKeepsColourOverridesRefittedForContrast(t *testing.T) {
	t.Parallel()
	home := userThemeHome(t, map[string]string{
		"solo.toml": "id = \"solo\"\nname = \"Solo\"\nbase = \"midnight\"\nstripes = [\"#33cc99\", \"#ffffff\"]\n\n[roles.\"md.h1\"]\nfg = \"#ffe0e0\"\nitalic = true\n",
	})
	tm := start(t, harness.Launch{Args: []string{"README.md"}, Home: home, Cols: wideEnoughForThemeName, Config: "theme = \"solo\"\n" + reducedMotion})
	tm.WaitFor(headingText)
	tm.Press("f9")
	tm.WaitFor("Create Light Counterpart")
	tm.Press("enter")
	tm.WaitFor("Created the theme Solo Light")
	waitConfig(tm, `theme = "solo-light"`)
	file := harness.ReadFile(t, themeFile(tm, "solo-light"))
	m := qa2RoleColour.FindStringSubmatch(file)
	if m == nil || !strings.Contains(file, "italic = true") {
		t.Fatalf("the counterpart dropped the md.h1 override:\n%s", file)
	}
	fg := theme.MustHex(m[1])
	light := resolveTheme(t, theme.Definition{ID: "solo-light", Base: "midnight", Dark: boolPtr(false), Stripes: []string{"#33cc99", "#ffffff"}})
	if ratio := theme.Contrast(fg, light.Style(theme.EditorBG).BG); ratio < 4.5 {
		t.Fatalf("the refitted heading colour %s has contrast %.2f on the light background", m[1], ratio)
	}
	if _, _, hue := fg.OKLCH(); hue < 0 || hue > 60 && hue < 330 {
		t.Fatalf("the refitted heading colour %s lost its red hue (%.0f)", m[1], hue)
	}
	tm.ExpectStyleAt("Markdown Office sample vault", func(c rig.Cell) bool { return c.Fg == rigColor(fg) })
	harness.Quit(t, tm)
}

func TestQA2ClickingOutsideTheStudioClosesItButGuardsUnsavedEdits(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Args: []string{"README.md"}, Cols: 100, Config: reducedMotion})
	tm.WaitFor(headingText)
	tm.Press("down", "down", "end")
	tm.WaitForFunc("the status bar to settle", func(s *rig.Screen) bool {
		_, rows := s.Size()
		return strings.Contains(s.Line(rows-1), "Ln 3, Col 21") && !strings.Contains(s.Line(rows-1), "…")
	})
	before := caretIn(lastRow(tm))
	openStudio(tm)
	scr := tm.WaitFor("╭─ Theme Studio")
	left, top := find(t, scr, "╭─ Theme Studio")
	_, rows := scr.Size()
	tm.Click(left, rows/2)
	tm.Click(left+2, top+2)
	tm.Click(left+1, rows-3)
	tm.WaitStable(qa2Quiet)
	tm.ExpectText("Preview: ")
	if left == 0 {
		t.Fatal("the studio fills the screen; widen the terminal so there is an outside to click")
	}
	tm.Click(left-1, rows/2)
	tm.WaitGone("Preview: ")
	tm.ExpectText(headingText)
	if after := caretIn(lastRow(tm)); after != before {
		t.Fatalf("closing the studio by clicking outside moved the caret: %q, was %q", after, before)
	}

	newTheme(tm, "Kite", "Pansexual Dark")
	tm.Click(left-1, rows/2)
	tm.WaitFor("Kite has unsaved changes.")
	tm.Press("enter")
	tm.WaitGone("has unsaved changes.")
	tm.ExpectText("Preview: Kite")
	tm.Click(left-1, rows/2)
	tm.WaitFor("Kite has unsaved changes.")
	clickLast(t, tm, "Discard")
	tm.WaitGone("Preview: ")
	if _, err := os.Stat(themeFile(tm, "kite")); !os.IsNotExist(err) {
		t.Fatalf("discarding still saved the theme: %v", err)
	}
	harness.Quit(t, tm)
}

func TestQA2ImportErrorsReadAsSentencesNotOSErrors(t *testing.T) {
	t.Parallel()
	vault := vaultWith(t, map[string]string{"folder.toml/inner.txt": "x"})
	tm := start(t, harness.Launch{Dir: vault, Args: []string{"README.md"}})
	tm.WaitFor(headingText)
	openStudio(tm)
	for file, message := range map[string]string{
		"missing.toml": "Import: missing.toml does not exist",
		"folder.toml":  "Import: folder.toml is a folder",
	} {
		tm.Press("i")
		tm.WaitFor("Path of a theme .toml file")
		tm.Type(file)
		tm.Press("enter")
		tm.WaitGone("Path of a theme .toml file")
		tm.WaitFor(message)
		for _, raw := range []string{"no such file", "open /", "read /", "is a directory"} {
			tm.ExpectNoText(raw)
		}
	}
	tm.Press("esc")
	tm.WaitGone("Preview: ")
	harness.Quit(t, tm)
}

var caretPosition = regexp.MustCompile(`Ln \d+, Col \d+`)

func caretIn(status string) string { return caretPosition.FindString(status) }
