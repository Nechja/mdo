package studio

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJPrefsTurnsTheDailyUpdateCheckOnAndOff(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	prefsSearch(tm, "updates automatically", "Updates: Check for updates automatically")
	prefsRowHas(tm, "Updates: Check for updates automatically", "[ ]")
	tm.Press("space")
	prefsRowHas(tm, "● Updates: Check for updates automatically", "[✓]")
	prefsWaitConfig(tm, "[plugins.updates]\ncheck_automatically = true\nenabled = true")
	tm.Press("space")
	prefsRowHas(tm, "Updates: Check for updates automatically", "[ ]")
	qaPrefsConfigLacks(t, tm, "check_automatically")
	prefsClose(tm)
}
