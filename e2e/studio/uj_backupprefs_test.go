package studio

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJBackupOptionsLiveOnTheVaultPage(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Rows: 60})
	prefsPage(tm, "This Folder", "Set Up This Folder")
	tm.Press("right", "end")
	tm.WaitFor("Earlier versions & backup")
	tm.WaitFor("Keep version history")
	tm.WaitFor("Also back up with git")
	tm.WaitFor("Also copy each backup to another place")
	tm.WaitFor("Backed-up folders")
	if tm.Screen().Contains("Git: Also") || tm.Screen().Contains("Git: Backed") {
		t.Fatalf("backup options still carry the plugin prefix:\n%s", tm.Screen().Text())
	}
}
