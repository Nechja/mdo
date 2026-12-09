package e2e

import (
	"testing"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func TestQA2ThemePickerOffersTheStudioAndRestoresThePreview(t *testing.T) {
	t.Parallel()
	second := theme.NewRegistry().Next(chromeDark)
	tm := start(t, launch{args: []string{"Long.md"}})
	chromeStatusSettled(tm, "Rainbow Dark")
	qa2RunCommand(tm, "Color Theme…")
	tm.WaitFor("Pick a theme")
	tm.Press("down")
	themePickerHighlight(tm, second.ID)
	tm.Press("ctrl+end")
	tm.WaitFor("Open Theme Studio…")
	tm.Press("enter")
	tm.WaitFor("Preview: ")
	tm.ExpectNoText("Pick a theme")
	tm.Press("esc")
	tm.WaitGone("Preview: ")
	themeApplied(t, tm, chromeDark)
	qa2RunCommand(tm, "Color Theme…")
	tm.WaitFor("Pick a theme")
	tm.Type("studio")
	tm.WaitForFunc("only the studio action to match", func(s *rig.Screen) bool {
		return s.Contains("Open Theme Studio…") && !s.Contains("Rainbow Dark ")
	})
	x, y, _ := tm.Screen().Find("Open Theme Studio…")
	tm.DoubleClick(x+len("Open Theme Studio")-1, y)
	tm.WaitFor("Preview: ")
	tm.Press("esc")
	tm.WaitGone("Preview: ")
	quit(t, tm)
}

func TestQA2ThemePickerHidesTheStudioWhenItIsDisabled(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}, config: disabledConfig("themestudio")})
	tm.WaitFor("# Long file")
	qa2RunCommand(tm, "Color Theme…")
	tm.WaitFor("Pick a theme")
	tm.Type("studio")
	tm.WaitFor("No matches")
	tm.ExpectNoText("Open Theme Studio…")
	tm.Press("esc")
	quit(t, tm)
}
