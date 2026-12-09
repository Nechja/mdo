package studio

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func TestStudioRoleOverridesWithKeys(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Args: []string{"README.md"}})
	tm.WaitFor(headingText)
	newTheme(tm, "Roles", "Trans Dark")
	tm.Press("ctrl+pgdown")
	tm.WaitFor("Type to filter")
	waitLeft(tm, "UI")
	tm.Type("zzzz")
	tm.WaitFor("No role matches the filter")
	tm.Press("ctrl+a")
	tm.Type("md.h1")
	tm.WaitForFunc("only md.h1 listed", func(s *rig.Screen) bool {
		left := leftPane(s)
		return left.Contains("md.h1") && !left.Contains("md.h2") && !left.Contains("editor")
	})
	tm.Press("down", "enter")
	tm.WaitFor("Reset to derived")
	tm.Press("enter")
	tm.WaitFor("md.h1 foreground")
	tm.Press("ctrl+a")
	tm.Type("#333333")
	tm.Press("enter")
	tm.WaitFor("Reset to derived")
	waitLeft(tm, "#333333")
	waitLeft(tm, "md.h1 on")
	tm.ExpectStyleAt("Heading 1", fgIs(theme.MustHex("#333333")))
	tm.SnapshotPNG("role-contrast-warning")

	tm.Press("down", "down", "space")
	tm.ExpectStyleAt("Heading 1", func(c rig.Cell) bool { return !c.Bold })
	tm.Press("down", "right")
	tm.ExpectStyleAt("Heading 1", func(c rig.Cell) bool { return c.Italic })
	tm.Press("down", "right", "right")
	tm.ExpectStyleAt("Heading 1", func(c rig.Cell) bool { return c.Underlined() })
	tm.Press("down", "down", "space")
	tm.ExpectStyleAt("Heading 1", func(c rig.Cell) bool { return c.Strike })
	tm.Press("esc")
	tm.WaitFor("Type to filter")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved the theme Roles")
	file := harness.ReadFile(t, themeFile(tm, "roles"))
	for _, want := range []string{`[roles."md.h1"]`, `fg = "#333333"`, "bold = false", "italic = true", "strike = true", `underline = "`} {
		if !strings.Contains(file, want) {
			t.Fatalf("theme file lacks %q:\n%s", want, file)
		}
	}

	tm.Press("enter")
	tm.WaitFor("Reset to derived")
	tm.Press("home", "delete")
	waitLeft(tm, "derived #")
	tm.WaitForFunc("contrast warning gone", func(s *rig.Screen) bool { return !leftPane(s).Contains("md.h1 on") })
	tm.Press("tab", "left", "enter")
	tm.ExpectStyleAt("Heading 1", func(c rig.Cell) bool { return c.Bold && !c.Italic && !c.Strike })
	tm.Press("right", "enter")
	tm.WaitFor("Type to filter")
	tm.Press("ctrl+s")
	waitFile(tm, themeFile(tm, "roles"), `base = "trans-dark"`)
	tm.WaitForFunc("overrides removed from the file", func(*rig.Screen) bool {
		return !strings.Contains(harness.ReadFile(t, themeFile(tm, "roles")), "md.h1")
	})
	tm.Press("esc")
	tm.WaitFor("Filter roles")
	tm.Press("esc")
	tm.WaitFor("R rename")
	tm.Press("esc")
	harness.Quit(t, tm)
}

func TestStudioRoleOverridesWithMouse(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Args: []string{"README.md"}})
	tm.WaitFor(headingText)
	newTheme(tm, "Pointer", "Midnight")
	clickLeft(t, tm, "Roles")
	tm.WaitFor("Filter roles")
	x, y := findLeft(t, tm, "text.muted")
	tm.Wheel(x, y, 40)
	waitLeft(tm, "code.keyword")
	tm.Wheel(x, y, -40)
	waitLeft(tm, "text.muted")
	clickLeft(t, tm, "Filter roles")
	tm.WaitFor("Type to filter")
	tm.Type("md.h2")
	tm.WaitForFunc("only md.h2 listed", func(s *rig.Screen) bool {
		left := leftPane(s)
		return left.Contains("md.h2") && !left.Contains("md.h3")
	})
	tm.WaitForFunc("md.h2 as the only row", func(s *rig.Screen) bool {
		left := leftPane(s)
		_, ry, found := left.Find("Aa  md.h2")
		return found && strings.Contains(left.Line(ry-1), "Markdown") && !strings.Contains(left.Line(ry+1), "Aa")
	})
	x, y = findLeft(t, tm, "Aa  md.h2")
	tm.DoubleClick(x+6, y)
	tm.WaitFor("Reset to derived")
	clickLeft(t, tm, "Italic")
	tm.ExpectStyleAt("Heading 2", func(c rig.Cell) bool { return c.Italic })
	clickLeft(t, tm, "Background")
	tm.WaitFor("md.h2 background")
	_, gy := findLeft(t, tm, "Flag colours")
	tm.Click(3, gy+1)
	waitLeft(tm, "#E40303")
	clickLeft(t, tm, "OK ")
	tm.WaitFor("Reset to derived")
	tm.ExpectStyleAt("Heading 2", bgIs(theme.MustHex("#e40303")))
	x, y = findLeft(t, tm, "Italic")
	s := tm.Screen()
	end, _, _ := s.Find("Preview: ")
	tm.Click(end-5, y)
	tm.ExpectStyleAt("Heading 2", func(c rig.Cell) bool { return !c.Italic })
	clickLeft(t, tm, "Done")
	tm.WaitFor("Save & Apply")
	clickLeft(t, tm, "Save & Apply")
	tm.WaitFor("✓ Pointer")
	file := harness.ReadFile(t, themeFile(tm, "pointer"))
	if !strings.Contains(file, `bg = "#e40303"`) || strings.Contains(file, "italic") {
		t.Fatalf("unexpected theme file:\n%s", file)
	}
	tm.Press("esc")
	tm.WaitGone("Preview: ")
	tm.ExpectStyleAt("Tasks", bgIs(theme.MustHex("#e40303")))
	harness.Quit(t, tm)
}
