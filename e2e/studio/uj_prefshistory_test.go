package studio

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJPrefsPrivacyFindsOneHistorySwitchThatSaysWhereItApplies(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Cols: 80, Rows: 30})
	tm.Press("ctrl+f")
	tm.Type("privacy")
	s := tm.WaitFor("Keep version history in every folder")
	if !s.Contains("Clear History for This Folder") {
		t.Errorf("privacy does not find the clear button:\n%s", s.Text())
	}
	tm.Press("ctrl+a")
	tm.Type("version history")
	s = tm.WaitFor("Keep version history in every folder")
	if n := strings.Count(strings.ToLower(s.Text()), "version history"); n != 1 {
		t.Errorf("version history shows on %d rows:\n%s", n, s.Text())
	}
	tm.Press("down")
	tm.WaitFor("kept 30 days")
	tm.WaitFor("until you clear them.")
}

func TestUJPrefsFolderSettingsSayWhatEachFolderIsFor(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Cols: 120, Rows: 40})
	tm.Press("ctrl+f")
	tm.Type("folder")
	s := tm.WaitFor("Folder for new notes")
	if !s.Contains("Start folder") || s.Contains("New notes folder") {
		t.Errorf("folder settings:\n%s", s.Text())
	}
}

func TestUJPrefsHistoryFolderHelpFitsAtEightyColumns(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Cols: 80, Rows: 30})
	tm.Press("ctrl+f")
	tm.Type("history folder")
	tm.WaitFor("Open History Folder")
	tm.Press("down")
	tm.WaitFor("for 30 days.")
}
