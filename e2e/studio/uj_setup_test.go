package studio

import (
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func TestUJSetupDateFormatTakesLettersWithALivePreview(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	prefsSearch(tm, "date_format", "Date format")
	tm.Press("enter")
	tm.WaitFor("Enter save")
	tm.Press("ctrl+a")
	tm.Type("DD/MM/YYYY")
	today := time.Now().Format("02/01/2006")
	tm.WaitFor("Insert Date gives " + today)
	tm.Press("enter")
	prefsRowHas(tm, "Date format", "DD/MM/YYYY")
	prefsWaitConfig(tm, `date_format = "DD/MM/YYYY"`)
	if s := tm.Screen(); s.Contains("Go time layout") || s.Contains("reference date") {
		t.Fatalf("Preferences still talks about Go layouts:\n%s", s.Text())
	}
	prefsClose(tm)
	tm.Press("alt+d")
	tm.WaitFor(today)
}

func TestUJSetupSessionThemeSaysItIsOnlyForThisSession(t *testing.T) {
	t.Parallel()
	tm := prefsStart(t, harness.Launch{Cols: wideEnoughForThemeName})
	tm.Press("f8")
	tm.WaitFor("for this session")
	prefsShow(tm)
	prefsSearch(tm, "colour theme", "Colour theme")
	prefsRowHas(tm, "Colour theme", "(this session — Keep?)")
	tm.Press("enter")
	tm.WaitGone("(this session — Keep?)")
	if strings.Contains(configFile(t, tm), `theme = "`+theme.DefaultID+`"`) {
		t.Fatalf("Enter did not keep the session theme:\n%s", configFile(t, tm))
	}
}

func TestUJSetupThemeToastLeavesTheMenuBarAlone(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Cols: wideEnoughForThemeName})
	tm.Press("f8")
	s := tm.WaitForFunc("the session theme toast", func(s *rig.Screen) bool { return s.Contains("for this session") })
	if line := s.Line(0); !strings.Contains(line, "File") || strings.Contains(line, "Keep") || strings.Contains(line, "session") {
		t.Fatalf("the toast covers the menu bar: %q\n%s", line, s.Text())
	}
}

func TestUJSetupDatePreviewShowsWhatInsertDateGivesWhenTheDailyFormatWins(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Config: "[plugins.daily]\nformat = \"YYYY-MM-DD\"\n"})
	prefsSearch(tm, "date_format", "Date format")
	tm.Press("enter")
	tm.WaitFor("Enter save")
	tm.Press("ctrl+a")
	tm.Type("DD/MM/YYYY")
	iso := time.Now().Format("2006-01-02")
	sc := tm.WaitFor("Insert Date gives " + iso)
	if sc.Contains("Insert Date gives " + time.Now().Format("02/01/2006")) {
		t.Fatalf("the preview shows a date Insert Date does not give:\n%s", sc.Text())
	}
	tm.Press("enter")
	prefsClose(tm)
	tm.Press("alt+d")
	tm.WaitFor(iso)
}
