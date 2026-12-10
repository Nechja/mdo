package studio

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJTurningHistoryOffSaysWhatIsLostFirst(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Cols: 120, Rows: 40})
	prefsSearch(tm, "history.enabled", "Keep version history in every folder")
	prefsRowHas(tm, "Keep version history in every folder", "[✓]")
	tm.Press("space")
	s := tm.WaitFor("Turn Off Version History")
	if !s.Contains("Undo only works until the note is closed") || !s.Contains("a merge, git or another program") {
		t.Fatalf("turning history off does not say what is lost:\n%s", s.Text())
	}
	tm.Press("enter")
	tm.WaitGone("Turn Off Version History")
	prefsRowHas(tm, "Keep version history in every folder", "[✓]")
	tm.Press("space")
	tm.WaitFor("Turn Off Version History")
	tm.ClickText("Turn Off  ")
	prefsRowHas(tm, "Keep version history in every folder", "[ ]")
	prefsWaitConfig(tm, "enabled = false")
	if config := configFile(t, tm); !strings.Contains(config, "[history]") {
		t.Fatalf("history switch not saved:\n%s", config)
	}
}
