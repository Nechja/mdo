package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const headingText = "Markdown Office sample vault"

func openStudio(tm *rig.Term) {
	runFromPalette(tm, "Theme: Open Studio")
	tm.WaitFor("Preview: ")
}

func newTheme(tm *rig.Term, name, base string) {
	runFromPalette(tm, "Theme: New Theme")
	tm.WaitFor("Theme name")
	tm.Type(name)
	tm.Press("enter")
	tm.WaitFor("Start from which theme?")
	tm.Type(base)
	tm.WaitFor(base)
	tm.Press("enter")
	tm.WaitFor("Dark or light?")
	tm.Press("enter")
	tm.WaitFor("Preview: " + name)
}

func resolveTheme(t testing.TB, def theme.Definition) *theme.Theme {
	t.Helper()
	th, err := theme.NewRegistry().Resolve(def)
	if err != nil {
		t.Fatal(err)
	}
	return th
}

func boolPtr(v bool) *bool { return &v }

func fgIs(c theme.Color) func(rig.Cell) bool {
	return func(cell rig.Cell) bool { return cell.Fg == rigColor(c) }
}

func bgIs(c theme.Color) func(rig.Cell) bool {
	return func(cell rig.Cell) bool { return cell.Bg == rigColor(c) }
}

func expectDocumentThemed(tm *rig.Term, th *theme.Theme) {
	heading, editor := th.Style(theme.MDHeading1).FG, th.Style(theme.EditorBG).BG
	tm.ExpectStyleAt(headingText, func(c rig.Cell) bool {
		return c.Fg == rigColor(heading) && c.Bg == rigColor(editor) && c.Bold
	})
	cols, _ := tm.Screen().Size()
	tm.ExpectCellBg(cols-1, 0, rigColor(th.Style(theme.StatusBar).BG))
}

func themeFile(tm *rig.Term, id string) string {
	return filepath.Join(tm.ConfigDir(), "themes", id+".toml")
}

func stripeRows(s *rig.Screen) []string {
	var out []string
	for _, line := range s.Lines() {
		for _, word := range strings.Fields(line) {
			if len(word) == 7 && word[0] == '#' && strings.ToUpper(word) == word {
				out = append(out, word)
				break
			}
		}
	}
	return out
}

func waitStripes(tm *rig.Term, want ...string) {
	tm.WaitForFunc("stripe list "+strings.Join(want, " "), func(s *rig.Screen) bool {
		x, _, ok := s.Find("Preview: ")
		if !ok {
			return false
		}
		cols, rows := s.Size()
		_ = cols
		got := stripeRows(s.Region(0, 0, x, rows))
		return strings.Join(got, " ") == strings.Join(want, " ")
	})
}

func TestStudioCustomFlagLifecycle(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Args: []string{"README.md"}})
	tm.WaitFor(headingText)
	expectDocumentThemed(tm, builtinTheme("rainbow-dark"))

	newTheme(tm, "Sunset Flag", "Trans Dark")
	waitStripes(tm, "#5BCEFA", "#F5A9B8", "#FFFFFF", "#F5A9B8", "#5BCEFA")
	tm.WaitFor("Body text contrast")
	tm.Press("enter")
	tm.WaitFor("Flag colours")
	tm.Type("#ff0080")
	tm.Press("enter")
	waitStripes(tm, "#FF0080", "#F5A9B8", "#FFFFFF", "#F5A9B8", "#5BCEFA")
	tm.Press("end", "delete")
	waitStripes(tm, "#FF0080", "#F5A9B8", "#FFFFFF", "#F5A9B8")
	tm.Press("home", "alt+down")
	waitStripes(tm, "#F5A9B8", "#FF0080", "#FFFFFF", "#F5A9B8")
	tm.Press("insert")
	waitStripes(tm, "#F5A9B8", "#FF0080", "#FF0080", "#FFFFFF", "#F5A9B8")

	def := theme.Definition{
		ID: "sunset-flag", Name: "Sunset Flag", Base: "trans-dark", Dark: boolPtr(true),
		Stripes: []string{"#f5a9b8", "#ff0080", "#ff0080", "#ffffff", "#f5a9b8"},
	}
	want := resolveTheme(t, def)
	tm.ExpectStyleAt("Heading 1", fgIs(want.Style(theme.MDHeading1).FG))
	tm.SnapshotPNG("flag-built")

	tm.ClickText("Save & Apply")
	tm.WaitFor("Saved the theme Sunset Flag and applied it")
	tm.WaitFor("My themes")
	tm.WaitFor("✓ Sunset Flag")
	file := harness.ReadFile(t, themeFile(tm, "sunset-flag"))
	for _, line := range []string{
		`id = "sunset-flag"`, `name = "Sunset Flag"`, `base = "trans-dark"`, `dark = true`,
		`stripes = ["#f5a9b8", "#ff0080", "#ff0080", "#ffffff", "#f5a9b8"]`,
	} {
		if !strings.Contains(file, line) {
			t.Fatalf("theme file misses %s:\n%s", line, file)
		}
	}
	if cfg := configFile(t, tm); !strings.Contains(cfg, `theme = "sunset-flag"`) {
		t.Fatalf("the theme was not persisted:\n%s", cfg)
	}
	tm.Press("esc")
	tm.WaitGone("Preview: ")
	expectDocumentThemed(tm, want)
	tm.SnapshotPNG("flag-active")
	harness.Quit(t, tm)

	tm = start(t, harness.Launch{Args: []string{"README.md"}, Home: tm.Home(), Dir: tm.Dir(), Cols: wideEnoughForThemeName})
	tm.WaitFor(headingText)
	tm.WaitFor("Sunset Flag")
	expectDocumentThemed(tm, want)

	openStudio(tm)
	tm.WaitFor("Preview: Sunset Flag")
	tm.Press("delete")
	tm.WaitFor("Active theme will revert")
	tm.Press("esc")
	tm.WaitGone("Active theme will revert")
	if _, err := os.Stat(themeFile(tm, "sunset-flag")); err != nil {
		t.Fatalf("cancelling the confirmation deleted the file: %v", err)
	}
	tm.Press("delete")
	tm.WaitFor("Active theme will revert")
	tm.Press("left", "enter")
	tm.WaitFor("Deleted the theme Sunset Flag")
	tm.WaitFor("Deleted the theme Sunset Flag")
	tm.WaitFor("None yet")
	tm.ExpectNoText("✓ Sunset Flag")
	if _, err := os.Stat(themeFile(tm, "sunset-flag")); !os.IsNotExist(err) {
		t.Fatalf("the theme file survived deletion: %v", err)
	}
	if cfg := configFile(t, tm); !strings.Contains(cfg, `theme = "gothic-girlz-dark"`) {
		t.Fatalf("deleting the active theme did not fall back to the default:\n%s", cfg)
	}
	tm.Press("esc")
	tm.WaitGone("Preview: ")
	expectDocumentThemed(tm, builtinTheme("gothic-girlz-dark"))
	harness.Quit(t, tm)

	tm = start(t, harness.Launch{Args: []string{"README.md"}, Home: tm.Home(), Dir: tm.Dir()})
	tm.WaitFor(headingText)
	expectDocumentThemed(tm, builtinTheme("gothic-girlz-dark"))
	harness.Quit(t, tm)
}
