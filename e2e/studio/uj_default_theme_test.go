package studio

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJPrefsResetThemeGoesToGothicGirlz(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Config: "theme = \"trans-light\"\n[ui]\nreduced_motion = true\n", Cols: wideEnoughForThemeName})
	prefsSearch(tm, "colour theme", "Colour theme")
	prefsRowHas(tm, "● Colour theme", "Trans Light")
	tm.WaitFor("Default: Gothic gIrLz Dark")
	tm.Press("ctrl+r")
	prefsRowHas(tm, "Colour theme", "Gothic gIrLz Dark")
	tm.ExpectNoText("● Colour theme")
	tm.WaitFor("◐ Gothic gIrLz Dark")
	prefsWaitConfig(tm, `theme = "gothic-girlz-dark"`)
}
